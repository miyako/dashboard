package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type logsFixture struct {
	t     *testing.T
	s     *service
	c     *client
	root  string
	audit string
}

func newLogsFixture(t *testing.T) *logsFixture {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "dashboard")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	audit := filepath.Join(dir, "audit.jsonl")
	var lines []string
	for i := 1; i <= 150; i++ {
		lines = append(lines, fmt.Sprintf(`{"v":1,"n":%d}`, i))
	}
	// The last line has no newline yet: it must be held back.
	write(t, audit, strings.Join(lines, "\n")+"\n"+`{"v":1,"partial":true}`)
	write(t, filepath.Join(dir, "audit.1.jsonl"), "old\n")
	write(t, filepath.Join(dir, "audit.9.jsonl"), "not in catalog\n")
	write(t, filepath.Join(root, "other.txt"), "not in catalog\n")
	outside := filepath.Join(t.TempDir(), "secret.txt")
	write(t, outside, "secret\n")
	if err := os.Symlink(outside, filepath.Join(dir, "audit.2.jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "audit.3.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := newService("http://127.0.0.1:8123", viewerToken)
	s.op = newOperator(map[string]bool{"operator.noop": true})
	families, _ := parseLogFamilies("dashboard.audit")
	logs, err := newLogs(root, families)
	if err != nil {
		t.Fatal(err)
	}
	s.logs = logs
	h := frame("hello", 1)
	h.Operator = &operatorCaps{Version: 1, Actions: []string{"operator.noop"}}
	h.Logs = &logsCaps{Version: 1, Families: []string{"dashboard.audit"}}
	if err := s.apply(h); err != nil {
		t.Fatal(err)
	}
	return &logsFixture{t: t, s: s, c: login(t, s), root: root, audit: audit}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// answer replies to the next logAccess frame the way 4D does, and returns the frame.
func (f *logsFixture) answer(ok bool, code string) chan map[string]any {
	seen := make(chan map[string]any, 1)
	go func() {
		v := <-f.s.out
		body, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		seen <- m
		if code == "silent" {
			return
		}
		f.s.mu.Lock()
		seq := f.s.current.Seq + 1
		f.s.mu.Unlock()
		r := frame("logAccessResult", seq)
		r.ID, r.OK, r.Error = m["id"].(string), &ok, code
		if err := f.s.apply(r); err != nil {
			f.t.Error(err)
		}
	}()
	return seen
}

func (f *logsFixture) files() []map[string]any {
	w := f.c.call("GET", "logs/files", "")
	if w.Code != 200 {
		f.t.Fatal(w.Code, w.Body)
	}
	var body struct{ Files []map[string]any }
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return body.Files
}

func (f *logsFixture) fileID(name string) string {
	for _, file := range f.files() {
		if file["name"] == name {
			return file["id"].(string)
		}
	}
	f.t.Fatal("no file", name)
	return ""
}

func (f *logsFixture) open(name string) map[string]any {
	f.t.Helper()
	f.answer(true, "")
	w := f.c.call("POST", "logs/open", `{"file":"`+f.fileID(name)+`"}`)
	if w.Code != 200 {
		f.t.Fatal(w.Code, w.Body)
	}
	return decode(f.t, w)
}

func (f *logsFixture) page(view, cursor, direction string, limit int) (int, map[string]any) {
	q := url.Values{"view": {view}, "cursor": {cursor}, "direction": {direction}, "limit": {fmt.Sprint(limit)}}
	w := f.c.call("GET", "logs/page?"+q.Encode(), "")
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func texts(page map[string]any) []string {
	var out []string
	for _, l := range page["lines"].([]any) {
		out = append(out, l.(map[string]any)["text"].(string))
	}
	return out
}

func TestLogCatalogAndRoot(t *testing.T) {
	diag := logFamilies["4d.diagnostic"]
	if len(logFamilies) != 7 || logFamilies["dashboard.audit"].Dir != "dashboard" || diag == nil || diag.Sensitivity != "sensitive" || diag.Parse != "diagnostic" {
		t.Fatal(logFamilies)
	}
	for name, want := range map[string]bool{"4DDiagnosticLog.txt": true, "4DDiagnosticLog_1.txt": true, "4DDiagnosticLogTool_12.txt": true,
		"4DDiagnosticLogServer.txt": true, "4DDiagnosticLog.txt.bak": false, "4DDiagnosticLogX_1.txt": false, "x4DDiagnosticLog.txt": false,
		"4DDebugLog.txt": false, "Logweb.txt": false, "4DDiagnosticLog_1.txt\n": false} {
		if diag.re.MatchString(name) != want {
			t.Fatal(name, want)
		}
	}
	// L4: the request log and the process-info log are sensitive (SQL, logins, host and user names), disjoint,
	// and use the tab-separated parser, so they get paging, search and a time jump, but no level filter.
	requests, process := logFamilies["4d.requests"], logFamilies["4d.requests.process"]
	if requests == nil || process == nil || requests.Sensitivity != "sensitive" || process.Sensitivity != "sensitive" ||
		requests.Parse != "tsv" || process.Parse != "tsv" || requests.Dir != "" || process.Dir != "" {
		t.Fatal(logFamilies)
	}
	for name, want := range map[string]struct{ requests, process bool }{
		"4DRequestsLogServer_1.txt": {true, false}, "4DRequestsLog.txt": {true, false}, "4DRequestsLog_2.txt": {true, false},
		"4DRequestsLog_ProcessInfoServer_1.txt": {false, true}, "4DRequestsLog_ProcessInfo.txt": {false, true},
		"4DRequestsLog_ProcessInfo_3.txt": {false, true}, "4DRequestsLog_Other.txt": {false, false},
		"4DRequestsLog.txt.bak": {false, false}, "x4DRequestsLog.txt": {false, false}, "4DRequestsLog_1.txt\n": {false, false},
		"4DDiagnosticLogServer_1.txt": {false, false}, "Logweb.txt": {false, false}, "4DTCPUDPLog.txt": {false, false},
	} {
		if requests.re.MatchString(name) != want.requests || process.re.MatchString(name) != want.process {
			t.Fatal(name, want)
		}
		if strings.HasPrefix(name, "4DRequestsLog") && diag.re.MatchString(name) {
			t.Fatal("families overlap on", name)
		}
	}
	// The debug and TCP/UDP logs (observed on tool4d 21.1) are the last sensitive families: tab-separated, disjoint from the rest.
	debug, tcpudp := logFamilies["4d.debug"], logFamilies["4d.tcpudp"]
	if debug == nil || tcpudp == nil || debug.Sensitivity != "sensitive" || tcpudp.Sensitivity != "sensitive" ||
		debug.Parse != "tsv" || tcpudp.Parse != "tsv" || debug.Dir != "" || tcpudp.Dir != "" {
		t.Fatal(logFamilies)
	}
	for name, want := range map[string][2]bool{
		"4DDebugLogServer_1.txt": {true, false}, "4DDebugLog.txt": {true, false}, "4DDebugLogTool_3.txt": {true, false},
		"4DTCPUDPLog_1.txt": {false, true}, "4DTCPUDPLog.txt": {false, true}, "4DTCPUDPLogServer_1.txt": {false, false},
		"4DDebugLog.txt.bak": {false, false}, "4DDebugLogX_1.txt": {false, false}, "x4DTCPUDPLog.txt": {false, false},
		"HTTPDebugLog.txt": {false, false}, "4DHTTPClientLog.txt": {false, false}, "4DSMTPLog.txt": {false, false},
		"4DRequestsLogServer_1.txt": {false, false}, "4DDiagnosticLogServer_1.txt": {false, false}, "Logweb.txt": {false, false},
	} {
		if debug.re.MatchString(name) != want[0] || tcpudp.re.MatchString(name) != want[1] {
			t.Fatal(name, want)
		}
	}
	if _, err := parseLogCatalog([]byte(`{"version":1,"families":[{"id":"x","dir":"","pattern":"^a$","format":"text","sensitivity":"normal","parse":"regex"}]}`)); err == nil {
		t.Fatal("an unknown parser was accepted")
	}
	for _, bad := range []string{
		`{"version":1,"families":[{"id":"x","dir":"..","pattern":"^a$","format":"text","sensitivity":"normal"}]}`,
		`{"version":1,"families":[{"id":"x","dir":"","pattern":"a","format":"text","sensitivity":"normal"}]}`,
		`{"version":1,"families":[{"id":"x","dir":"","pattern":"^a$","format":"html","sensitivity":"normal"}]}`,
		`{"version":1,"families":[{"id":"x","dir":"","pattern":"^a$","format":"text","sensitivity":"public"}]}`,
		`{"version":1,"families":[{"id":"x","dir":"a/b","pattern":"^a$","format":"text","sensitivity":"normal"}]}`,
	} {
		if _, err := parseLogCatalog([]byte(bad)); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := parseLogFamilies("4d.httpDebug"); err == nil {
		t.Fatal("a non-catalog family was accepted")
	}
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	_ = os.Symlink(root, link)
	for name, path := range map[string]string{"relative": "Logs", "missing": filepath.Join(root, "none"), "symlink": link} {
		if _, err := newLogs(path, logFamilies); err == nil {
			t.Fatal(name)
		}
	}
}

func TestLogFileMapIsConfined(t *testing.T) {
	f := newLogsFixture(t)
	files := f.files()
	var names []string
	for _, file := range files {
		names = append(names, file["name"].(string))
		if len(file) != 5 || strings.Contains(fmt.Sprint(file), f.root) {
			t.Fatal("file map leaks a path or extra field", file)
		}
	}
	if fmt.Sprint(names) != "[audit.1.jsonl audit.jsonl]" && fmt.Sprint(names) != "[audit.jsonl audit.1.jsonl]" {
		t.Fatal("only regular catalog files are listed", names)
	}
	// Viewer cookie alone, logs off, or a plain-HTTP LAN origin get nothing.
	if w := (&client{s: f.s}).call("GET", "logs/files", ""); w.Code != 401 {
		t.Fatal("viewer-only", w.Code)
	}
	f.s.logs = nil
	if w := f.c.call("GET", "logs/files", ""); w.Code != 404 {
		t.Fatal("logs disabled", w.Code)
	}
}

func TestLogOpenIsAuthorizedAndAuditedFirst(t *testing.T) {
	f := newLogsFixture(t)
	id := f.fileID("audit.jsonl")
	seen := f.answer(true, "")
	w := f.c.call("POST", "logs/open", `{"file":"`+id+`"}`)
	frameSeen := <-seen
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if frameSeen["kind"] != "logAccess" || frameSeen["op"] != "open" || frameSeen["family"] != "dashboard.audit" ||
		frameSeen["file"] != "audit.jsonl" || frameSeen["actor"] != actorOf(f.c.operator) || len(frameSeen) != 8 {
		t.Fatal(frameSeen)
	}
	body := decode(t, w)
	lines := texts(body["page"].(map[string]any))
	if len(lines) != defaultTailLines || lines[len(lines)-1] != `{"v":1,"n":150}` || lines[0] != `{"v":1,"n":51}` {
		t.Fatal("tail", len(lines), lines[0], lines[len(lines)-1])
	}
	// Denied and timed-out opens serve nothing.
	f.answer(false, "host_denied")
	if w := f.c.call("POST", "logs/open", `{"file":"`+id+`"}`); w.Code != 403 || decode(t, w)["error"] != "host_denied" {
		t.Fatal("denied", w.Code)
	}
	logAccessTimeout = 100 * time.Millisecond
	defer func() { logAccessTimeout = 5 * time.Second }()
	pending := f.answer(false, "silent")
	if w := f.c.call("POST", "logs/open", `{"file":"`+id+`"}`); w.Code != 504 {
		t.Fatal("timeout", w.Code)
	}
	late := frame("logAccessResult", f.s.current.Seq+1)
	ok := true
	late.ID, late.OK = (<-pending)["id"].(string), &ok
	if err := f.s.apply(late); err != nil {
		t.Fatal("a late result must be dropped, not fatal", err)
	}
	if err := f.s.apply(frameWithID("logAccessResult", f.s.current.Seq+1, strings.Repeat("e", 64))); err == nil {
		t.Fatal("uncorrelated logAccessResult accepted")
	}
	if w := f.c.call("POST", "logs/open", `{"file":"`+strings.Repeat("0", 32)+`"}`); w.Code != 404 {
		t.Fatal("unknown file id", w.Code)
	}
	if w := f.c.call("POST", "logs/open", `{"file":"../../etc/passwd"}`); w.Code != 404 {
		t.Fatal("path as id", w.Code)
	}
}

func frameWithID(kind string, seq uint64, id string) message {
	m := frame(kind, seq)
	ok := true
	m.ID, m.OK = id, &ok
	return m
}

func TestWaitingForFourDDoesNotHoldTheLock(t *testing.T) {
	f := newLogsFixture(t)
	id := f.fileID("audit.jsonl")
	pending := f.answer(false, "silent")
	done := make(chan int, 1)
	go func() { done <- f.c.call("POST", "logs/open", `{"file":"`+id+`"}`).Code }()
	<-pending
	start := time.Now()
	if w := f.c.call("GET", "status", ""); w.Code != 200 || time.Since(start) > time.Second {
		t.Fatal("status blocked while an open waits for 4D")
	}
	if w := f.c.call("POST", "logs/open", `{"file":"`+id+`"}`); w.Code != 429 {
		t.Fatal("second open while one is pending", w.Code)
	}
	if code := <-done; code != 504 {
		t.Fatal(code)
	}
}

func TestLogPagingTailAndCursors(t *testing.T) {
	f := newLogsFixture(t)
	opened := f.open("audit.jsonl")
	view, page := opened["view"].(string), opened["page"].(map[string]any)
	code, older := f.page(view, page["before"].(string), "backward", 500)
	if code != 200 || len(texts(older)) != 50 || texts(older)[0] != `{"v":1,"n":1}` || older["atStart"] != true {
		t.Fatal(code, len(texts(older)))
	}
	// Follow: complete the partial line and append more; forward from "after" returns them.
	fh, _ := os.OpenFile(f.audit, os.O_APPEND|os.O_WRONLY, 0)
	_, _ = fh.WriteString("\n" + `{"v":1,"n":151}` + "\n" + `{"v":1,"n":152}`)
	fh.Close()
	code, newer := f.page(view, page["after"].(string), "forward", 500)
	if code != 200 || fmt.Sprint(texts(newer)) != `[{"v":1,"partial":true} {"v":1,"n":151}]` {
		t.Fatal(code, texts(newer))
	}
	// Tampered, foreign or malformed cursors are refused.
	cursor := page["before"].(string)
	for name, q := range map[string][4]string{
		"tampered": {view, "1" + cursor, "backward", "10"},
		"no mac":   {view, "0", "forward", "10"},
		"limit":    {view, cursor, "forward", "501"},
		"dir":      {view, cursor, "sideways", "10"},
	} {
		w := f.c.call("GET", "logs/page?"+url.Values{"view": {q[0]}, "cursor": {q[1]}, "direction": {q[2]}, "limit": {q[3]}}.Encode(), "")
		if w.Code != 400 {
			t.Fatal(name, w.Code)
		}
	}
	other := f.open("audit.1.jsonl")
	if code, _ := f.page(other["view"].(string), cursor, "backward", 10); code != 400 {
		t.Fatal("a cursor from another view was accepted", code)
	}
	if code, _ := f.page(view, cursor, "backward", 10); code != 404 {
		t.Fatal("a replaced view still answered", code)
	}
}

func TestLogRotationTruncationAndSwap(t *testing.T) {
	for name, change := range map[string]func(f *logsFixture){
		"rotated": func(f *logsFixture) {
			_ = os.Rename(f.audit, filepath.Join(filepath.Dir(f.audit), "audit.1.jsonl"))
			write(f.t, f.audit, "new\n")
		},
		"truncated": func(f *logsFixture) { _ = os.Truncate(f.audit, 0) },
		"symlink swap": func(f *logsFixture) {
			outside := filepath.Join(f.t.TempDir(), "x")
			write(f.t, outside, "secret\n")
			_ = os.Remove(f.audit)
			_ = os.Symlink(outside, f.audit)
		},
	} {
		f := newLogsFixture(t)
		opened := f.open("audit.jsonl")
		view, page := opened["view"].(string), opened["page"].(map[string]any)
		change(f)
		code, body := f.page(view, page["before"].(string), "backward", 10)
		want := map[string]string{"rotated": errRotated, "truncated": errTruncated, "symlink swap": errRotated}[name]
		if code != 410 || body["error"] != want {
			t.Fatal(name, code, body)
		}
	}
}

func TestLogLineHandling(t *testing.T) {
	f := newLogsFixture(t)
	long := strings.Repeat("x", maxLineBytes+10)
	huge := strings.Repeat("y", maxPageBytes+10)
	write(t, f.audit, "a\r\n"+string([]byte{0xff, 'b'})+"\n"+long+"\n"+huge+"\nz\n")
	opened := f.open("audit.jsonl")
	lines := opened["page"].(map[string]any)["lines"].([]any)
	if len(lines) != 5 {
		t.Fatal(len(lines))
	}
	get := func(i int) map[string]any { return lines[i].(map[string]any) }
	if get(0)["text"] != "a" || get(1)["text"] != "�b" || len(get(2)["text"].(string)) != maxLineBytes || get(2)["truncated"] != true ||
		get(3)["truncated"] != true || get(4)["text"] != "z" {
		t.Fatal(get(0), get(1), get(2)["truncated"], get(3)["truncated"], get(4))
	}
}

func TestLogFramesAreNegotiatedAndScoped(t *testing.T) {
	s := newService("http://127.0.0.1:8123", viewerToken)
	h := frame("hello", 1)
	h.Logs = &logsCaps{Version: 1, Families: []string{"dashboard.audit"}}
	if s.apply(h) == nil {
		t.Fatal("hello declared logs the CLI did not enable")
	}
	f := newLogsFixture(t)
	m := frame("snapshot", f.s.current.Seq+1)
	m.Logs = &logsCaps{Version: 1}
	if f.s.apply(m) == nil {
		t.Fatal("logs outside hello")
	}
	for _, caps := range []*logsCaps{nil, {Version: 2, Families: []string{"dashboard.audit"}}, {Version: 1}} {
		s := newService("http://127.0.0.1:8123", viewerToken)
		s.op = newOperator(map[string]bool{"operator.noop": true})
		s.logs = f.s.logs
		h := frame("hello", 1)
		h.Operator = &operatorCaps{Version: 1, Actions: []string{"operator.noop"}}
		h.Logs = caps
		if s.apply(h) == nil {
			t.Fatal("mismatched logs negotiation", caps)
		}
	}
	_ = http.StatusOK
}

func TestLogsNeedTLSOrLoopback(t *testing.T) {
	f := newLogsFixture(t)
	s := newService("http://192.0.2.10:8123", viewerToken)
	s.op, s.logs = newOperator(map[string]bool{"operator.noop": true}), f.s.logs
	h := frame("hello", 1)
	h.Operator = &operatorCaps{Version: 1, Actions: []string{"operator.noop"}}
	h.Logs = &logsCaps{Version: 1, Families: []string{"dashboard.audit"}}
	if err := s.apply(h); err != nil {
		t.Fatal(err)
	}
	c := loginAt(t, s, "192.0.2.10:8123")
	if w := c.call("GET", "logs/files", "", hostIs("192.0.2.10:8123")); w.Code != 403 || decode(t, w)["error"] != "transport_not_allowed" {
		t.Fatal("plain-HTTP LAN log access", w.Code)
	}
}

// diagnosticFixture builds a 4D-style diagnostic log: seq time [component] LEVEL - message, one line per
// minute from 2026-11-15T10:00, with a mix of levels, multibyte text, a continuation line and an unparsable banner.
func diagnosticText(n int) string {
	levels := []string{"INFO", "ERROR", "WARN", "DEBUG"}
	var b strings.Builder
	b.WriteString("-- startup banner without a timestamp --\n")
	start := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		at := start.Add(time.Duration(i) * time.Minute).Format("2006-01-02T15:04:05.000")
		fmt.Fprintf(&b, "%d %s [tool4d.APPL] %s - message %d 日本語\n", i+1, at, levels[i%len(levels)], i)
		if i%50 == 7 {
			b.WriteString("    continuation line of the previous message\n")
		}
	}
	return b.String()
}

type diagFixture struct {
	*logsFixture
	view string
}

func newDiagFixture(t *testing.T, text string) *diagFixture {
	t.Helper()
	f := newLogsFixture(t)
	families, _ := parseLogFamilies("dashboard.audit,4d.diagnostic")
	f.s.logs.families = families
	write(t, filepath.Join(f.root, "4DDiagnosticLogTool_1.txt"), text)
	opened := f.open("4DDiagnosticLogTool_1.txt")
	return &diagFixture{f, opened["view"].(string)}
}

func (d *diagFixture) get(q url.Values) (int, map[string]any) {
	q.Set("view", d.view)
	w := d.c.call("GET", "logs/page?"+q.Encode(), "")
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func TestDiagnosticLineParsing(t *testing.T) {
	stamp, level, ok := parseDiagnostic("33 2026-11-15T11:57:46.101 [tool4d.APPL] ERROR - dashboard probe message one ()")
	if !ok || stamp != "2026-11-15T11:57:46.101" || level != "ERROR" {
		t.Fatal(stamp, level, ok)
	}
	if s, _, ok := parseDiagnostic("5 2026-11-15T11:57:46 [a b] INFO - x"); !ok || s != "2026-11-15T11:57:46.000" {
		t.Fatal("a missing fraction is padded", s, ok)
	}
	if s, _, _ := parseDiagnostic("5 2026-11-15T11:57:46.5 [a] INFO - x"); s != "2026-11-15T11:57:46.500" {
		t.Fatal("a short fraction is padded to the right", s)
	}
	for _, bad := range []string{"", "    continuation", "-- banner --", "5 2026-13-15T11:57:46.101 [a] INFO - x",
		"5 2026-11-15T25:57:46.101 [a] INFO - x", "x 2026-11-15T11:57:46.101 [a] INFO - x", "5 2026-11-15T11:57:46.101 [a] info - x",
		"5 2026-11-15T11:57:46.101 [a] INFO x", "5 2026-11-15T11:57:46.101 INFO - x"} {
		if _, _, ok := parseDiagnostic(bad); ok {
			t.Fatalf("%q parsed", bad)
		}
	}
	for in, want := range map[string]string{"2026-11-15T10:30": "2026-11-15T10:30:00.000", "2026-11-15T10:30:15": "2026-11-15T10:30:15.000",
		"2026-11-15T10:30:15.2": "2026-11-15T10:30:15.200", "2026-11-15T10:30:15.25": "2026-11-15T10:30:15.250"} {
		if got, ok := normalizeStamp(in); !ok || got != want {
			t.Fatal(in, got, ok)
		}
	}
	if _, ok := normalizeStamp("2026-02-30T10:00"); ok {
		t.Fatal("an impossible date was accepted")
	}
}

func TestDiagnosticFilesAdvertiseFilters(t *testing.T) {
	d := newDiagFixture(t, diagnosticText(10))
	for _, file := range d.files() {
		filters, has := file["filters"]
		if (file["family"] == "4d.diagnostic") != has || (has && fmt.Sprint(filters) != "[level time]") {
			t.Fatal(file)
		}
	}
}

func TestDiagnosticLevelFilterForwardAndBackward(t *testing.T) {
	d := newDiagFixture(t, diagnosticText(400))
	code, all := d.get(url.Values{"cursor": {d.firstCursor(t)}, "direction": {"forward"}, "limit": {"500"}, "level": {"ERROR"}})
	if code != 200 {
		t.Fatal(code, all)
	}
	got := texts(all)
	if len(got) != 100 || all["limited"] != false || all["atEnd"] != true {
		t.Fatal("forward filter", len(got), all["limited"], all["atEnd"])
	}
	for _, line := range got {
		if !strings.Contains(line, "] ERROR - ") {
			t.Fatal(line)
		}
	}
	// Paging with a small limit continues exactly where it stopped, with no gaps or repeats.
	var seen []string
	cursor := d.firstCursor(t)
	for i := 0; i < 20 && len(seen) < 100; i++ {
		_, page := d.get(url.Values{"cursor": {cursor}, "direction": {"forward"}, "limit": {"30"}, "level": {"ERROR"}})
		seen = append(seen, texts(page)...)
		cursor = page["after"].(string)
	}
	if fmt.Sprint(seen) != fmt.Sprint(got) {
		t.Fatal("paged filter differs", len(seen))
	}
	// Backward from the end returns the newest matches, oldest first.
	_, end := d.get(url.Values{"cursor": {all["after"].(string)}, "direction": {"backward"}, "limit": {"5"}, "level": {"WARN"}})
	back := texts(end)
	if len(back) != 5 || !strings.Contains(back[4], "message 398 ") || !strings.Contains(back[0], "message 382 ") || end["atStart"] != false {
		t.Fatal("backward", back)
	}
	// Walking backward to the start sees every WARN once.
	var walked []string
	cursor = all["after"].(string)
	for i := 0; i < 40; i++ {
		_, page := d.get(url.Values{"cursor": {cursor}, "direction": {"backward"}, "limit": {"7"}, "level": {"WARN"}})
		walked = append(append([]string{}, texts(page)...), walked...)
		cursor = page["before"].(string)
		if page["atStart"] == true {
			break
		}
	}
	if len(walked) != 100 {
		t.Fatal("walked", len(walked))
	}
	// Continuation lines and the banner never match a level.
	for _, line := range walked {
		if !strings.Contains(line, "] WARN - ") {
			t.Fatal(line)
		}
	}
}

// firstCursor is a signed cursor for the start of the file, obtained the way the browser does: by paging
// backward from the opened tail until the start is reached.
func (d *diagFixture) firstCursor(t *testing.T) string {
	t.Helper()
	_, page := d.get(url.Values{"time": {"2000-01-01T00:00"}, "limit": {"1"}})
	return page["before"].(string)
}

func TestDiagnosticFilterAndTimeAreValidated(t *testing.T) {
	d := newDiagFixture(t, diagnosticText(20))
	cursor := d.firstCursor(t)
	base := func(extra url.Values) url.Values {
		q := url.Values{"cursor": {cursor}, "direction": {"forward"}, "limit": {"10"}}
		for k, v := range extra {
			q[k] = v
		}
		return q
	}
	for name, q := range map[string]url.Values{
		"unknown level":   base(url.Values{"level": {"error"}}),
		"expression":      base(url.Values{"level": {"ERROR|INFO"}}),
		"empty level":     base(url.Values{"level": {""}}),
		"unknown key":     base(url.Values{"regex": {"x"}}),
		"time and cursor": base(url.Values{"time": {"2026-11-15T10:00"}}),
		"bad time":        {"time": {"yesterday"}, "limit": {"10"}},
		"impossible time": {"time": {"2026-02-30T10:00"}, "limit": {"10"}},
		"zone suffix":     {"time": {"2026-11-15T10:00:00Z"}, "limit": {"10"}},
		"time backward":   {"time": {"2026-11-15T10:00"}, "direction": {"backward"}, "limit": {"10"}},
		"no cursor":       {"direction": {"forward"}, "limit": {"10"}},
		"no direction":    {"cursor": {cursor}, "limit": {"10"}},
	} {
		if code, body := d.get(q); code != 400 {
			t.Fatal(name, code, body)
		}
	}
	// The audit family has no parsed columns, so filters are refused there rather than ignored.
	audit := newLogsFixture(t)
	opened := audit.open("audit.jsonl")
	q := url.Values{"view": {opened["view"].(string)}, "cursor": {opened["page"].(map[string]any)["before"].(string)},
		"direction": {"backward"}, "limit": {"10"}, "level": {"ERROR"}}
	if w := audit.c.call("GET", "logs/page?"+q.Encode(), ""); w.Code != 400 || decode(t, w)["error"] != "unsupported_filter" {
		t.Fatal("level on a family without a parser", w.Code)
	}
	q = url.Values{"view": {opened["view"].(string)}, "time": {"2026-11-15T10:00"}, "limit": {"10"}}
	if w := audit.c.call("GET", "logs/page?"+q.Encode(), ""); w.Code != 400 {
		t.Fatal("time on a family without a parser", w.Code)
	}
}

func TestDiagnosticJumpToTime(t *testing.T) {
	text := diagnosticText(3000)
	d := newDiagFixture(t, text)
	first := func(target string) (string, map[string]any) {
		code, page := d.get(url.Values{"time": {target}, "limit": {"3"}})
		if code != 200 {
			t.Fatal(target, code, page)
		}
		lines := texts(page)
		if len(lines) == 0 {
			return "", page
		}
		return lines[0], page
	}
	// 1500 minutes after 10:00 is 11:00 the next day: message 1500, exactly.
	line, page := first("2026-11-16T11:00")
	if !strings.Contains(line, "2026-11-16T11:00:00.000") || !strings.Contains(line, "message 1500 ") || page["atTime"] != true {
		t.Fatal(line)
	}
	// Between two lines: the next line at or after the time.
	if line, _ := first("2026-11-16T11:00:30"); !strings.Contains(line, "message 1501 ") {
		t.Fatal(line)
	}
	// Before the first line: the first timestamped line (the banner has no timestamp, so a jump skips it).
	if line, page := first("2000-01-01T00:00"); !strings.Contains(line, "message 0 ") || page["atStart"] != false {
		t.Fatal(line, page["atStart"])
	}
	// After the last line: nothing at or after, and the page says so.
	if line, page := first("2099-01-01T00:00"); line != "" || page["atTime"] != false || page["atEnd"] != true {
		t.Fatal("past the end", line, page["atEnd"])
	}
	// Every minute in a sample resolves to its own line (binary search against a linear reference).
	for _, i := range []int{0, 1, 2, 63, 64, 999, 1234, 2998, 2999} {
		at := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Minute).Format("2006-01-02T15:04")
		if line, _ := first(at); !strings.Contains(line, fmt.Sprintf("message %d ", i)) {
			t.Fatal(i, line)
		}
	}
	// A jump combined with a level filter returns matches from that point only.
	code, page := d.get(url.Values{"time": {"2026-11-16T11:00"}, "limit": {"2"}, "level": {"ERROR"}})
	lines := texts(page)
	if code != 200 || len(lines) != 2 || !strings.Contains(lines[0], "message 1501 ") || !strings.Contains(lines[1], "message 1505 ") {
		t.Fatal(code, lines)
	}
}

func TestDiagnosticScansAreBounded(t *testing.T) {
	// 20 MiB of INFO lines with a single ERROR at the very end: one request must stop at the scan budget and
	// say so, and following its continuation cursor must reach the match.
	var b strings.Builder
	start := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	line := func(i int, level string) string {
		return fmt.Sprintf("%d %s [x] %s - %s\n", i, start.Add(time.Duration(i)*time.Millisecond).Format("2006-01-02T15:04:05.000"), level, strings.Repeat("p", 200))
	}
	n := (20 << 20) / 260
	for i := 0; i < n; i++ {
		b.WriteString(line(i, "INFO"))
	}
	b.WriteString(line(n, "ERROR"))
	d := newDiagFixture(t, b.String())
	cursor := d.firstCursor(t)
	hits, hops := 0, 0
	for ; hops < 20; hops++ {
		code, page := d.get(url.Values{"cursor": {cursor}, "direction": {"forward"}, "limit": {"5"}, "level": {"ERROR"}})
		if code != 200 {
			t.Fatal(code, page)
		}
		hits += len(texts(page))
		if hops == 0 && (page["limited"] != true || len(texts(page)) != 0) {
			t.Fatal("the first request must stop at the scan budget", page["limited"])
		}
		cursor = page["after"].(string)
		if page["atEnd"] == true {
			break
		}
	}
	if hits != 1 || hops < 2 || hops > 4 {
		t.Fatal("hits", hits, "hops", hops)
	}
	// Backward from the end with no match in the budget also stops and continues.
	code, page := d.get(url.Values{"cursor": {cursor}, "direction": {"backward"}, "limit": {"5"}, "level": {"TRACE"}})
	if code != 200 || page["limited"] != true || len(texts(page)) != 0 || page["atStart"] == true {
		t.Fatal("backward budget", code, page["limited"])
	}
}

func TestDiagnosticMultibyteAndLongLines(t *testing.T) {
	long := "9 2026-11-15T10:00:09.000 [x] ERROR - " + strings.Repeat("あ", 10000) + "\n"
	text := "1 2026-11-15T10:00:01.000 [x] ERROR - 日本語のメッセージ\n" + long + "2 2026-11-15T10:00:10.000 [x] ERROR - after\n"
	d := newDiagFixture(t, text)
	_, page := d.get(url.Values{"cursor": {d.firstCursor(t)}, "direction": {"forward"}, "limit": {"10"}, "level": {"ERROR"}})
	got := page["lines"].([]any)
	if len(got) != 3 || !strings.Contains(got[0].(map[string]any)["text"].(string), "日本語のメッセージ") ||
		got[1].(map[string]any)["truncated"] != true || got[2].(map[string]any)["text"] != "2 2026-11-15T10:00:10.000 [x] ERROR - after" {
		t.Fatal(len(got))
	}
}

// searchFixture opens a file and gives a helper that answers one search request the way 4D does.
type searchFixture struct {
	*diagFixture
}

func (d *searchFixture) search(text, direction, from string, insensitive bool, ok bool, code string) (int, map[string]any, map[string]any) {
	d.t.Helper()
	seen := d.answer(ok, code)
	body, _ := json.Marshal(map[string]any{"view": d.view, "text": text, "caseInsensitive": insensitive, "direction": direction, "from": from})
	w := d.c.call("POST", "logs/search", string(body))
	var frameSeen map[string]any
	select {
	case frameSeen = <-seen:
	case <-time.After(50 * time.Millisecond):
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, frameSeen
}

func newSearchFixture(t *testing.T, text string) *searchFixture {
	return &searchFixture{newDiagFixture(t, text)}
}

func TestSearchIsAuthorizedAndAuditedWithADigestNotTheText(t *testing.T) {
	d := newSearchFixture(t, diagnosticText(300))
	code, out, frameSeen := d.search("message 123 ", "forward", "start", false, true, "")
	if code != 200 {
		t.Fatal(code, out)
	}
	if frameSeen["kind"] != "logAccess" || frameSeen["op"] != "search" || frameSeen["family"] != "4d.diagnostic" ||
		frameSeen["file"] != "4DDiagnosticLogTool_1.txt" || len(frameSeen) != 9 {
		t.Fatal(frameSeen)
	}
	digest, _ := frameSeen["queryDigest"].(string)
	if len(digest) != 16 || strings.Contains(fmt.Sprint(frameSeen), "message 123") {
		t.Fatal("the frame must carry a digest, never the text", frameSeen)
	}
	if got := texts(map[string]any{"lines": out["matches"]}); len(got) != 1 || !strings.Contains(got[0], "message 123 ") {
		t.Fatal(got)
	}
	// The same text and case flag give the same digest; different text or flag do not.
	_, _, again := d.search("message 123 ", "forward", "start", false, true, "")
	_, _, other := d.search("message 124 ", "forward", "start", false, true, "")
	_, _, flagged := d.search("message 123 ", "forward", "start", true, true, "")
	if again["queryDigest"] != digest || other["queryDigest"] == digest || flagged["queryDigest"] == digest {
		t.Fatal("digest stability")
	}
	// Denied, audit-failed and unanswered searches serve nothing.
	if code, out, _ := d.search("message", "forward", "start", false, false, "host_denied"); code != 403 || out["error"] != "host_denied" || out["matches"] != nil {
		t.Fatal("denied", code, out)
	}
	if code, out, _ := d.search("message", "forward", "start", false, false, "audit_unavailable"); code != 403 || out["matches"] != nil {
		t.Fatal("audit", code, out)
	}
	logAccessTimeout = 100 * time.Millisecond
	defer func() { logAccessTimeout = 5 * time.Second }()
	if code, out, _ := d.search("message", "forward", "start", false, false, "silent"); code != 504 || out["matches"] != nil {
		t.Fatal("timeout", code, out)
	}
}

func TestSearchSemanticsAndCursors(t *testing.T) {
	d := newSearchFixture(t, diagnosticText(1000))
	matches := func(out map[string]any) []string { return texts(map[string]any{"lines": out["matches"]}) }
	// Plain substring, case-sensitive by default: "info" matches no level, "INFO" does.
	if _, out, _ := d.search("] info - ", "forward", "start", false, true, ""); len(matches(out)) != 0 || out["complete"] != true {
		t.Fatal("case-sensitive")
	}
	if _, out, _ := d.search("] info - ", "forward", "start", true, true, ""); len(matches(out)) != 200 || out["complete"] != false {
		t.Fatal("case-insensitive", len(matches(out)))
	}
	// Regex metacharacters are plain text.
	if _, out, _ := d.search(".*", "forward", "start", false, true, ""); len(matches(out)) != 0 {
		t.Fatal("regular expressions must not be interpreted")
	}
	// Multibyte text.
	if _, out, _ := d.search("message 5 日本語", "forward", "start", false, true, ""); len(matches(out)) != 1 {
		t.Fatal("multibyte")
	}
	// At most 200 matches per request; following `next` finds every one exactly once.
	var all []string
	from := "start"
	for i := 0; i < 20; i++ {
		_, out, _ := d.search("] WARN - ", "forward", from, false, true, "")
		all = append(all, matches(out)...)
		if out["complete"] == true {
			break
		}
		from = out["next"].(string)
	}
	if len(all) != 250 {
		t.Fatal("paged search found", len(all))
	}
	// Backward from the end returns the newest matches first-page, oldest first within the page.
	_, out, _ := d.search("] ERROR - ", "backward", "end", false, true, "")
	got := matches(out)
	if len(got) != 200 || !strings.Contains(got[len(got)-1], "message 997 ") || out["complete"] != false {
		t.Fatal("backward", len(got))
	}
	_, out, _ = d.search("] ERROR - ", "backward", out["next"].(string), false, true, "")
	if len(matches(out)) != 50 || out["complete"] != true {
		t.Fatal("backward continuation", len(matches(out)))
	}
	// A match's cursor opens a page at that line.
	_, out, _ = d.search("message 777 ", "forward", "start", false, true, "")
	cursor := out["matches"].([]any)[0].(map[string]any)["cursor"].(string)
	if code, page := d.get(url.Values{"cursor": {cursor}, "direction": {"forward"}, "limit": {"2"}}); code != 200 || !strings.Contains(texts(page)[0], "message 777 ") {
		t.Fatal("cursor", code)
	}
}

func TestSearchValidationAndLimits(t *testing.T) {
	d := newSearchFixture(t, diagnosticText(50))
	post := func(body string) (int, map[string]any) {
		w := d.c.call("POST", "logs/search", body)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	good := func(extra string) string {
		return `{"view":"` + d.view + `","text":"x","caseInsensitive":false,"direction":"forward","from":"start"` + extra + `}`
	}
	if code, _ := post(good(`,"regex":true`)); code != 400 {
		t.Fatal("unknown field", code)
	}
	for name, body := range map[string]string{
		"empty text":   `{"view":"` + d.view + `","text":"","caseInsensitive":false,"direction":"forward","from":"start"}`,
		"long text":    `{"view":"` + d.view + `","text":"` + strings.Repeat("a", 129) + `","caseInsensitive":false,"direction":"forward","from":"start"}`,
		"newline":      `{"view":"` + d.view + `","text":"a\nb","caseInsensitive":false,"direction":"forward","from":"start"}`,
		"nul":          `{"view":"` + d.view + `","text":"a\u0000b","caseInsensitive":false,"direction":"forward","from":"start"}`,
		"bad dir":      `{"view":"` + d.view + `","text":"x","caseInsensitive":false,"direction":"sideways","from":"start"}`,
		"missing from": `{"view":"` + d.view + `","text":"x","caseInsensitive":false,"direction":"forward"}`,
		"missing case": `{"view":"` + d.view + `","text":"x","direction":"forward","from":"start"}`,
		"not json":     `text=x`,
	} {
		if code, _ := post(body); code != 400 {
			t.Fatal(name, code)
		}
	}
	if code, out := post(strings.Replace(good(""), d.view, strings.Repeat("0", len(d.view)), 1)); code != 404 || out["error"] != "unknown_view" {
		t.Fatal("unknown view", code)
	}
	if code, out := post(strings.Replace(good(""), `"start"`, `"7.deadbeef"`, 1)); code != 400 || out["error"] != errInvalidCursor {
		t.Fatal("forged cursor", code)
	}
	// Nothing above reached 4D (no logAccess frame was emitted), so nothing was audited.
	select {
	case v := <-d.s.out:
		t.Fatal("a rejected search reached 4D", v)
	default:
	}
	// 30 searches per minute and session.
	limited := 0
	for i := 0; i < 40; i++ {
		if code, _, _ := d.search("zzz", "forward", "start", false, true, ""); code == 429 {
			limited++
		}
	}
	if limited < 8 {
		t.Fatal("rate limit", limited)
	}
}

func TestSearchRefusesWhileAnotherIsInFlight(t *testing.T) {
	d := newSearchFixture(t, diagnosticText(20))
	pending := d.answer(false, "silent")
	done := make(chan int, 1)
	body := `{"view":"` + d.view + `","text":"x","caseInsensitive":false,"direction":"forward","from":"start"}`
	logAccessTimeout = 300 * time.Millisecond
	defer func() { logAccessTimeout = 5 * time.Second }()
	go func() { done <- d.c.call("POST", "logs/search", body).Code }()
	<-pending
	if w := d.c.call("POST", "logs/search", body); w.Code != 429 {
		t.Fatal("a second search while one waits for 4D", w.Code)
	}
	if code := <-done; code != 504 {
		t.Fatal(code)
	}
}

func TestSearchNeedsALiveUnrotatedView(t *testing.T) {
	d := newSearchFixture(t, diagnosticText(20))
	path := filepath.Join(d.root, "4DDiagnosticLogTool_1.txt")
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	write(t, path, diagnosticText(5))
	if code, out, _ := d.search("message", "forward", "start", false, true, ""); code != 410 || out["error"] != errRotated {
		t.Fatal("rotated", code, out)
	}
}

// TestSearchScanBudget builds a file several times the per-request budget and checks that one request stops at
// the budget, that continuation finds the match beyond it, and that memory stays bounded.
func TestSearchScanBudget(t *testing.T) {
	total, wantHops := 200<<20, 3
	if os.Getenv("DASHBOARD_LARGE_LOG") == "1" { // the design's 1 GiB fixture, too slow for every CI run
		total, wantHops = 1<<30, 16
	}
	line := "1 2026-11-15T10:00:00.000 [x] INFO - " + strings.Repeat("p", 200) + "\n"
	root := t.TempDir()
	path := filepath.Join(root, "4DDiagnosticLog_1.txt")
	fh, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	block := strings.Repeat(line, 4096)
	for written := 0; written < total; written += len(block) {
		if _, err := fh.WriteString(block); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = fh.WriteString("2 2026-11-15T10:00:01.000 [x] ERROR - the needle at the very end\n")
	fh.Close()
	f := newLogsFixture(t)
	families, _ := parseLogFamilies("dashboard.audit,4d.diagnostic")
	f.s.logs.families = families
	f.s.logs.root = root
	opened := f.open("4DDiagnosticLog_1.txt")
	d := &searchFixture{&diagFixture{f, opened["view"].(string)}}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	hops, hits, peak := 0, 0, uint64(0)
	from := "start"
	for ; hops < 20; hops++ {
		start := time.Now()
		code, out, _ := d.search("needle at the very end", "forward", from, false, true, "")
		if code != 200 {
			t.Fatal(code, out)
		}
		if took := time.Since(start); took > 20*time.Second {
			t.Fatal("one request took", took)
		}
		if scanned := int64(out["scanned"].(float64)); scanned > searchScanBudget+(512<<10) {
			t.Fatal("scanned beyond the budget", scanned)
		}
		hits += len(out["matches"].([]any))
		runtime.ReadMemStats(&after)
		if after.HeapAlloc > peak {
			peak = after.HeapAlloc
		}
		if out["complete"] == true {
			break
		}
		if hops == 0 && out["limited"] != true {
			t.Fatal("the first request must stop at the budget")
		}
		from = out["next"].(string)
	}
	if hits != 1 || hops != wantHops {
		t.Fatal("hits", hits, "hops", hops)
	}
	if peak > before.HeapAlloc+(48<<20) {
		t.Fatalf("heap grew from %d to %d", before.HeapAlloc, peak)
	}
}

// Log L4 (owner decision 2026-11-26): an authorized operator may see the request log and the process-info log,
// including their host and user names. Both are sensitive and have no parser: plain paging and search only.
// The synthetic files copy the shape observed on 4D Server 21.2 (banner, `nth log opened`, TSV header, rows).
const requestsLogText = "Log Session Identifer\t0123456789ABCDEF0123456789ABCDEF\tHostname\t\"synthetic-host\"\tUser Login Name\t\"synthetic-login\"\n" +
	"1 nth log opened on Thursday, November 26, 2026 01:53:48 PM\n" +
	"sequence_number\ttime\tsystemID\tcomponent\tprocess_info_index\trequest\tbytes_out\tbytes_in\texec_duration\twrite_duration\ttask_kind\trtt\textra\n" +
	"3\t2026-11-26T13:53:48.615\t6439923712\t'mess'\t1\tsynthetic request event\t0\t\t\t\t\t\t\n" +
	"4\t2026-11-26T13:53:49.001\t6439923712\t'mess'\t1\t日本語 synthetic\t0\t\t\t\t\t\t\n"

const processLogText = "Log Session Identifer\t0123456789ABCDEF0123456789ABCDEF\tHostname\t\"synthetic-host\"\tUser Login Name\t\"synthetic-login\"\n" +
	"sequence_number\ttime\tprocess_info_index\tCDB4DBaseContext\tsystemID\tserver_process_id\tremote_process_id\tprocess_name\tcID\tuID\tIP\thost_name\tuser_name\tconnection_uuid\tserver_process_unique_id\n" +
	"2\t2026-11-26T13:53:48.615\t1\tD96F768FDFD44BF59C6E131ED612503B\t6439923712\t4\t4\t\"Client Manager\"\t0x0\t0x0\t192.0.2.7\t\"synthetic-client\"\t\"synthetic-user\"\t\t4\n"

func newRequestsFixture(t *testing.T) *searchFixture {
	t.Helper()
	f := newLogsFixture(t)
	families, err := parseLogFamilies("dashboard.audit,4d.diagnostic,4d.requests,4d.requests.process")
	if err != nil {
		t.Fatal(err)
	}
	f.s.logs.families = families
	write(t, filepath.Join(f.root, "4DRequestsLogServer_1.txt"), requestsLogText)
	write(t, filepath.Join(f.root, "4DRequestsLog_ProcessInfoServer_1.txt"), processLogText)
	write(t, filepath.Join(f.root, "Logweb.txt"), "#Fields: cs(cookie)\nsecret\n") // never offered
	return &searchFixture{&diagFixture{logsFixture: f}}
}

func TestRequestAndProcessLogsAreSensitiveFamiliesWithPlainBrowsing(t *testing.T) {
	d := newRequestsFixture(t)
	family := map[string]string{}
	for _, file := range d.files() {
		name := file["name"].(string)
		family[name] = file["family"].(string)
		filters, has := file["filters"]
		want := map[string]string{"4d.diagnostic": "[level time]", "4d.requests": "[time]", "4d.requests.process": "[time]"}[file["family"].(string)]
		if has != (want != "") || (has && fmt.Sprint(filters) != want) {
			t.Fatal("unexpected filters", file)
		}
	}
	if family["4DRequestsLogServer_1.txt"] != "4d.requests" || family["4DRequestsLog_ProcessInfoServer_1.txt"] != "4d.requests.process" ||
		family["Logweb.txt"] != "" {
		t.Fatal(family)
	}
	// Opening asks 4D (host authorize) and carries the right family; a denial serves nothing.
	seen := d.answer(false, "host_denied")
	w := d.c.call("POST", "logs/open", `{"file":"`+d.fileID("4DRequestsLogServer_1.txt")+`"}`)
	if w.Code != 403 {
		t.Fatal("a denied open served", w.Code, w.Body)
	}
	if frame := <-seen; frame["family"] != "4d.requests" || frame["op"] != "open" {
		t.Fatal(frame)
	}
	opened := d.open("4DRequestsLog_ProcessInfoServer_1.txt")
	d.view = opened["view"].(string)
	page := opened["page"].(map[string]any)
	all := strings.Join(texts(page), "\n")
	for _, want := range []string{"synthetic-user", "synthetic-client", "192.0.2.7", "Client Manager"} {
		if !strings.Contains(all, want) {
			t.Fatal("authorized operator should see", want, all)
		}
	}
	// Tab-separated logs have timestamps but no levels: a level filter is refused, never silently ignored.
	if code, body := d.get(url.Values{"level": {"ERROR"}, "cursor": {page["after"].(string)}, "direction": {"backward"}, "limit": {"10"}}); code != 400 || body["error"] != "unsupported_filter" {
		t.Fatal(code, body)
	}
	// A time jump lands on the first data row at or after the time and skips the banner and header.
	code, jumped := d.get(url.Values{"time": {"2026-11-26T13:53"}, "direction": {"forward"}, "limit": {"10"}})
	if got := texts(jumped); code != 200 || len(got) != 1 || !strings.HasPrefix(got[0], "2\t2026-11-26T13:53:48.615\t") {
		t.Fatal(code, jumped)
	}
	if code, jumped = d.get(url.Values{"time": {"2026-11-27T00:00"}, "direction": {"forward"}, "limit": {"10"}}); code != 200 || len(texts(jumped)) != 0 {
		t.Fatal("a time after the log returned lines", code, jumped)
	}
	// Search works and is audited with a digest, not the text.
	code, out, frame := d.search("synthetic-user", "forward", "start", false, true, "")
	if code != 200 || len(out["matches"].([]any)) != 1 || frame["family"] != "4d.requests.process" || frame["op"] != "search" {
		t.Fatal(code, out, frame)
	}
	if strings.Contains(fmt.Sprint(frame), "synthetic-user") {
		t.Fatal("the authorization frame carried the query text", frame)
	}
}

func TestRequestLogOpensAndSearchesMultibyteRows(t *testing.T) {
	d := newRequestsFixture(t)
	d.view = d.open("4DRequestsLogServer_1.txt")["view"].(string)
	code, out, _ := d.search("日本語", "forward", "start", false, true, "")
	if code != 200 || len(out["matches"].([]any)) != 1 {
		t.Fatal(code, out)
	}
}

func TestTSVTimeSearchMatchesAReferenceScan(t *testing.T) {
	var b strings.Builder
	b.WriteString("Log Session Identifer\tID\tHostname\t\"synthetic-host\"\n1 nth log opened on Thursday\nsequence_number\ttime\trequest\n")
	start := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	var stamps []string
	for i := 0; i < 3000; i++ {
		at := start.Add(time.Duration(i) * 7 * time.Second).Format("2006-01-02T15:04:05.000")
		stamps = append(stamps, at)
		fmt.Fprintf(&b, "%d\t%s\t%s\n", i+1, at, strings.Repeat("x", 40+i%90))
	}
	path := filepath.Join(t.TempDir(), "4DRequestsLogServer_1.txt")
	write(t, path, b.String())
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, _ := f.Stat()
	for _, i := range []int{0, 1, 17, 999, 1500, 2998, 2999} {
		target := stamps[i]
		offset, err := findTime(f, info.Size(), target, tsvStamp)
		if err != nil {
			t.Fatal(err)
		}
		lines, _, err := readForward(f, offset, info.Size(), 1)
		if err != nil || len(lines) != 1 || !strings.HasPrefix(lines[0].Text, fmt.Sprintf("%d\t%s\t", i+1, target)) {
			t.Fatal(i, offset, lines, err)
		}
	}
	for text, want := range map[string]bool{"5\t2026-11-26T10:00:00.000\tx": true, "5\t2026-11-26T10:00:00\tx": true,
		"sequence_number\ttime\trequest": false, "Log Session Identifer\tID": false, "5 2026-11-26T10:00:00.000 x": false,
		"5\t2026-13-26T10:00:00.000\tx": false, "5\t2026-11-26T10:00:00.000": false, "x\t2026-11-26T10:00:00.000\tx": false} {
		if _, ok := tsvStamp(text); ok != want {
			t.Fatal(text, want)
		}
	}
}

// Real shapes observed on tool4d 21.1 (synthetic content): the tabular debug log and the TCP/UDP log.
const debugLogText = "-- Startup on: Monday, November 30, 2026 10:09:30 AM --\n" +
	"sequence_number\ttime\tprocessID\tunique_processID\tstack_level\toperation_type\toperation\toperation_parameters\tform_event\tstack_opening_sequence_number\tstack_level_execution_time\n" +
	"1\t2026-11-30T10:09:30.141\t1\t1\t0\t1\t155\t\"\";0\t0\t\t\n" +
	"63\t2026-11-30T10:09:30.141\t1\t1\t0\t1\t1601\t\"Length(\"synthetic secret argument\")\"\t0\t\t\n"

const tcpudpLogText = "---=== Opening 4DTCPUDPLog on 2026-11-30T10:09:53.011 ===---\r\n" +
	"1\t2026-11-30T10:09:53.013\t0.0.0.0\t48123\t\t0\tTCP\tlisten\t0\t\tListening to incoming connections\n" +
	"2\t2026-11-30T10:09:56.040\t192.0.2.7\t59491\t192.0.2.8\t48123\tTCP\tshutdown\t0\t\tConnection shutdowned by host\n" +
	"---=== Closing 4DTCPUDPLog ===---\r\n"

func TestDebugAndTCPUDPLogsBrowseSearchAndJump(t *testing.T) {
	f := newLogsFixture(t)
	families, err := parseLogFamilies("dashboard.audit,4d.debug,4d.tcpudp")
	if err != nil {
		t.Fatal(err)
	}
	f.s.logs.families = families
	write(t, filepath.Join(f.root, "4DDebugLogServer_1.txt"), debugLogText)
	write(t, filepath.Join(f.root, "4DTCPUDPLog_1.txt"), tcpudpLogText)
	d := &searchFixture{&diagFixture{logsFixture: f}}
	family := map[string]string{}
	for _, file := range f.files() {
		family[file["name"].(string)] = file["family"].(string)
		if file["family"] != "dashboard.audit" && fmt.Sprint(file["filters"]) != "[time]" {
			t.Fatal("tab-separated logs advertise only the time filter", file)
		}
	}
	if family["4DDebugLogServer_1.txt"] != "4d.debug" || family["4DTCPUDPLog_1.txt"] != "4d.tcpudp" {
		t.Fatal(family)
	}
	// Debug log: command arguments are visible to the authorized operator, a jump skips the banner and header.
	opened := f.open("4DDebugLogServer_1.txt")
	d.view = opened["view"].(string)
	if !strings.Contains(strings.Join(texts(opened["page"].(map[string]any)), "\n"), "synthetic secret argument") {
		t.Fatal("the authorized operator should see the operation parameters")
	}
	code, jumped := d.get(url.Values{"time": {"2026-11-30T10:09:30.141"}, "direction": {"forward"}, "limit": {"1"}})
	if got := texts(jumped); code != 200 || len(got) != 1 || !strings.HasPrefix(got[0], "1\t2026-11-30T10:09:30.141\t") {
		t.Fatal(code, jumped)
	}
	// TCP/UDP log: CRLF banners, tab rows with IP addresses; the CR is not shown and search finds the row.
	opened = f.open("4DTCPUDPLog_1.txt")
	d.view = opened["view"].(string)
	all := texts(opened["page"].(map[string]any))
	for _, line := range all {
		if strings.Contains(line, "\r") {
			t.Fatal("a carriage return reached the browser", line)
		}
	}
	code, out, frame := d.search("192.0.2.8", "forward", "start", false, true, "")
	if code != 200 || len(out["matches"].([]any)) != 1 || frame["family"] != "4d.tcpudp" || strings.Contains(fmt.Sprint(frame), "192.0.2.8") {
		t.Fatal(code, out, frame)
	}
	// Banner lines have no time; the jump lands on the first data row.
	code, jumped = d.get(url.Values{"time": {"2026-11-30T10:09:54"}, "direction": {"forward"}, "limit": {"5"}})
	if got := texts(jumped); code != 200 || len(got) != 2 || !strings.HasPrefix(got[0], "2\t2026-11-30T10:09:56.040\t") {
		t.Fatal(code, jumped)
	}
}

const backupJournalText = "*** Full Backup\r\n" +
	"Creating archive : Macintosh HD:Users:synthetic:Archives:Sample[0001].4BK\r\n" +
	"Starting 2026/11/30 10:09\r\n" +
	"Ending 2026/11/30 10:10\r\n"

func TestBackupJournalIsASensitivePlainFamily(t *testing.T) {
	journal := logFamilies["4d.backup.journal"]
	if journal == nil || journal.Sensitivity != "sensitive" || journal.Parse != "" || journal.Dir != "" {
		t.Fatal(journal)
	}
	for name, want := range map[string]bool{
		"Backup Journal[001].txt": true, "Backup Journal[12].txt": true, "Backup Journal.txt": false,
		"Backup Journal[a].txt": false, "Backup Journal[001].txt.bak": false, "backup journal[001].txt": false,
	} {
		if journal.re.MatchString(name) != want {
			t.Fatal(name, want)
		}
	}
	f := newLogsFixture(t)
	families, err := parseLogFamilies("dashboard.audit,4d.backup.journal")
	if err != nil {
		t.Fatal(err)
	}
	f.s.logs.families = families
	write(t, filepath.Join(f.root, "Backup Journal[001].txt"), backupJournalText)
	d := &searchFixture{&diagFixture{logsFixture: f}}
	opened := f.open("Backup Journal[001].txt")
	d.view = opened["view"].(string)
	page := texts(opened["page"].(map[string]any))
	if len(page) != 4 || !strings.Contains(strings.Join(page, "\n"), "Users:synthetic") || strings.Contains(strings.Join(page, ""), "\r") {
		t.Fatal(page)
	}
	code, out, frame := d.search("Archives", "forward", "start", false, true, "")
	if code != 200 || len(out["matches"].([]any)) != 1 || frame["family"] != "4d.backup.journal" || strings.Contains(fmt.Sprint(frame), "Archives") {
		t.Fatal(code, out, frame)
	}
}

// Observed on tool4d 21.1 (2026-12-04, 4D.TCPConnection over loopback, synthetic payload, addresses replaced):
// send and receive rows carry the byte count, a hex dump of the first 10 bytes and the same bytes as printable
// ASCII, with '.' for anything else (tab, newline, NUL, non-ASCII), so a payload never splits or corrupts a row.
const tcpudpPayloadText = "---=== Opening 4DTCPUDPLog on 2026-12-04T00:05:36.066 ===---\r\n" +
	"7\t2026-12-04T00:05:36.068\t192.0.2.7\t50396\t192.0.2.8\t18090\tTCP\topen\t0\t\tConnection successfully established without encryption\n" +
	"8\t2026-12-04T00:05:36.068\t192.0.2.7\t50396\t192.0.2.8\t18090\tTCP\tsend\t12\t41 09 0A 00 FF 1B 0D C3 42 7F A.......B.\tSending data...\n" +
	"10\t2026-12-04T00:05:36.069\t192.0.2.7\t50396\t192.0.2.8\t18090\tTCP\treceive\t17\t53 59 4E 54 48 45 54 49 43 2D SYNTHETIC-\tData successfully received\n" +
	"11\t2026-12-04T00:05:36.070\t192.0.2.7\t50396\t192.0.2.8\t18090\tTCP\tclose\t0\t\tConnection closed by peer\n" +
	"---=== Closing 4DTCPUDPLog ===---\r\n"

func TestTCPUDPPayloadRows(t *testing.T) {
	f := newLogsFixture(t)
	families, _ := parseLogFamilies("dashboard.audit,4d.tcpudp")
	f.s.logs.families = families
	write(t, filepath.Join(f.root, "4DTCPUDPLog_1.txt"), tcpudpPayloadText)
	d := &searchFixture{&diagFixture{logsFixture: f}}
	opened := f.open("4DTCPUDPLog_1.txt")
	d.view = opened["view"].(string)
	all := texts(opened["page"].(map[string]any))
	if len(all) != 6 {
		t.Fatal(all)
	}
	for _, line := range all[1:5] {
		if fields := strings.Split(line, "\t"); len(fields) != 11 {
			t.Fatal("a payload row should keep its 11 columns", len(fields), line)
		}
	}
	// The printable payload preview is searchable, so the family stays sensitive.
	code, out, _ := d.search("SYNTHETIC-", "forward", "start", false, true, "")
	if matches := out["matches"].([]any); code != 200 || len(matches) != 1 ||
		!strings.Contains(matches[0].(map[string]any)["text"].(string), "\treceive\t17\t") {
		t.Fatal(code, out)
	}
	code, jumped := d.get(url.Values{"time": {"2026-12-04T00:05:36.069"}, "direction": {"forward"}, "limit": {"1"}})
	if got := texts(jumped); code != 200 || len(got) != 1 || !strings.HasPrefix(got[0], "10\t") {
		t.Fatal(code, jumped)
	}
}

// 4D rotates by starting a new numbered file, not by renaming: an open view stays valid, follow sees no more lines,
// and the file map lists the newer sibling first so the operator can reopen it.
func TestFourDStyleRotationKeepsTheOldViewAndListsTheNewFileFirst(t *testing.T) {
	d := newDiagFixture(t, "1 2026-12-04T10:00:00.000 [x] INFO - first\n2 2026-12-04T10:00:01.000 [x] INFO - second\n")
	old := filepath.Join(d.root, "4DDiagnosticLogTool_1.txt")
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(d.root, "4DDiagnosticLogTool_2.txt"), "1 2026-12-04T10:05:00.000 [x] INFO - after rotation\n")
	var order []string
	for _, file := range d.files() {
		if file["family"] == "4d.diagnostic" {
			order = append(order, file["name"].(string))
		}
	}
	if fmt.Sprint(order) != "[4DDiagnosticLogTool_2.txt 4DDiagnosticLogTool_1.txt]" {
		t.Fatal("newest first", order)
	}
	code, page := d.get(url.Values{"cursor": {d.firstCursor(t)}, "direction": {"forward"}, "limit": {"10"}})
	if got := texts(page); code != 200 || len(got) != 2 || page["atEnd"] != true {
		t.Fatal("the old view still pages to its end", code, page)
	}
	code, tail := d.get(url.Values{"cursor": {page["after"].(string)}, "direction": {"forward"}, "limit": {"10"}})
	if code != 200 || len(tail["lines"].([]any)) != 0 {
		t.Fatal("follow on the old file sees nothing from the new one", code, tail)
	}
}

func TestLogEncodings(t *testing.T) {
	// A UTF-8 byte order mark (4D's File.setText(...; "UTF-8") writes one) is not shown and does not hide line 1
	// from the level filter, the time jump or search.
	d := newSearchFixture(t, "\xEF\xBB\xBF1 2026-12-04T10:00:00.000 [x] ERROR - first\n2 2026-12-04T10:00:01.000 [x] INFO - second\n")
	code, page := d.get(url.Values{"level": {"ERROR"}, "cursor": {d.firstCursor(t)}, "direction": {"forward"}, "limit": {"5"}})
	if got := texts(page); code != 200 || len(got) != 1 || got[0] != "1 2026-12-04T10:00:00.000 [x] ERROR - first" {
		t.Fatal(code, page)
	}
	code, page = d.get(url.Values{"time": {"2026-12-04T10:00:00"}, "direction": {"forward"}, "limit": {"1"}})
	if got := texts(page); code != 200 || len(got) != 1 || !strings.HasPrefix(got[0], "1 ") {
		t.Fatal(code, page)
	}
	if code, out, _ := d.search("1 2026", "forward", "start", false, true, ""); code != 200 || len(out["matches"].([]any)) != 1 {
		t.Fatal(code, out)
	}
	// UTF-16 (either byte order) is refused after authorization rather than shown as garbage.
	for name, bom := range map[string]string{"4DDiagnosticLogTool_7.txt": "\xFF\xFE", "4DDiagnosticLogTool_8.txt": "\xFE\xFF"} {
		write(t, filepath.Join(d.root, name), bom+"1\x00 \x00\n\x00")
		d.answer(true, "")
		w := d.c.call("POST", "logs/open", `{"file":"`+d.fileID(name)+`"}`)
		if w.Code != 422 || decode(t, w)["error"] != errEncoding {
			t.Fatal(name, w.Code, w.Body)
		}
	}
}
