package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const version = "0.1.12"

func nonce() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func run(args []string, input io.Reader, output, diagnostic io.Writer) error {
	for _, arg := range args {
		if !utf8.ValidString(arg) {
			return errors.New("arguments must be UTF-8")
		}
	}
	if len(args) == 1 && args[0] == "--version" {
		_, err := fmt.Fprintf(output, "{\"protocol\":1,\"version\":\"%s\"}\n", version)
		return err
	}
	if len(args) == 3 && args[0] == "inspect" && args[1] == "--text" && args[2] != "" && utf8.ValidString(args[2]) {
		// Finite protocol probe also exercises native 4D argument quoting.
		encoder := json.NewEncoder(output)
		encoder.SetEscapeHTML(false)
		return encoder.Encode(map[string]any{"protocol": 1, "text": args[2]})
	}
	if len(args) == 0 || args[0] != "serve" {
		return errors.New("expected serve [--listen IP:port] [--allow-lan --tls-cert file --tls-key file] [--operator-actions ids [--logs-root dir --log-families ids]], inspect --text text, or --version")
	}
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	listen := flags.String("listen", "127.0.0.1:0", "literal local IP and port")
	lan := flags.Bool("allow-lan", false, "explicitly permit non-loopback HTTPS")
	cert := flags.String("tls-cert", "", "TLS certificate")
	key := flags.String("tls-key", "", "TLS key")
	operatorActions := flags.String("operator-actions", "", "comma-separated operator action IDs; operator mode stays off when omitted")
	logsRoot := flags.String("logs-root", "", "host Logs folder (absolute); log browsing stays off when omitted")
	logFamilyList := flags.String("log-families", "", "comma-separated log family IDs from the log catalog")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional argument")
	}
	host, port, err := net.SplitHostPort(*listen)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	n, portErr := strconv.Atoi(port)
	if ip == nil || ip.IsUnspecified() || portErr != nil || n < 0 || n > 65535 {
		return errors.New("listen requires a concrete literal IP and valid port; wildcard binds are forbidden")
	}
	var actions map[string]bool
	if *operatorActions != "" {
		if actions, err = parseOperatorActions(*operatorActions); err != nil {
			return err
		}
	}
	var logs *logsConfig
	if (*logsRoot == "") != (*logFamilyList == "") {
		return errors.New("--logs-root and --log-families must be given together")
	}
	if *logsRoot != "" {
		if actions == nil {
			return errors.New("log browsing requires operator mode (--operator-actions)")
		}
		families, err := parseLogFamilies(*logFamilyList)
		if err != nil {
			return err
		}
		if logs, err = newLogs(*logsRoot, families); err != nil {
			return err
		}
	}
	if (*cert == "") != (*key == "") {
		return errors.New("TLS certificate and key must be supplied together")
	}
	if !ip.IsLoopback() && (!*lan || *cert == "") {
		return errors.New("LAN access requires --allow-lan and TLS certificate/key")
	}
	var tlsConfig *tls.Config
	if *cert != "" {
		pair, err := tls.LoadX509KeyPair(*cert, *key)
		if err != nil {
			return fmt.Errorf("TLS configuration: %w", err)
		}
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	scheme := "http"
	if *cert != "" {
		scheme = "https"
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	service := newService(scheme+"://"+listener.Addr().String(), nonce())
	if actions != nil {
		service.op = newOperator(actions)
	}
	service.logs = logs
	server := &http.Server{Handler: service.handler(), TLSConfig: tlsConfig, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	failures := make(chan error, 3)
	go func() {
		encoder := json.NewEncoder(output)
		for {
			select {
			case <-ctx.Done():
				return
			case message := <-service.out:
				if err := encoder.Encode(message); err != nil {
					failures <- fmt.Errorf("stdout: %w", err)
					return
				}
			}
		}
	}()
	go func() {
		if *cert == "" {
			failures <- server.Serve(listener)
		} else {
			failures <- server.ServeTLS(listener, "", "")
		}
	}()
	go func() { failures <- service.read(input) }()
	ready := newReadyFrame(service)
	if err := service.emit(ready); err != nil {
		return err
	}
	defer func() {
		timeout, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = server.Shutdown(timeout)
	}()
	return service.schedule(ctx, failures)
}

// readyPadding keeps the private URLs out of the argument prefix that the host's
// 4D debug log records. With parameter logging (Debug log recording 7), 4D logs
// the first 100 characters of every argument, including the SystemWorker onData
// event and the JSON Parse input that carry this frame.
const readyPadding = 512

// readyFrame is ordered: Go encodes struct fields in declaration order (a map
// would sort "operatorUrl" and "url" near the start of the line).
type readyFrame struct {
	Protocol    int           `json:"protocol"`
	Kind        string        `json:"kind"`
	Version     string        `json:"version"`
	Operator    *operatorCaps `json:"operator,omitempty"`
	Logs        *logsCaps     `json:"logs,omitempty"`
	Padding     string        `json:"padding"`
	URL         string        `json:"url"`
	OperatorURL string        `json:"operatorUrl,omitempty"`
}

func newReadyFrame(service *service) readyFrame {
	ready := readyFrame{Protocol: 1, Kind: "ready", Version: version, Padding: strings.Repeat(" ", readyPadding),
		URL: service.origin + "/#token=" + service.token}
	if service.op != nil {
		caps := service.op.caps()
		ready.Operator = &caps
		ready.OperatorURL = service.origin + "/#token=" + service.token + "&operator=" + service.op.token
	}
	if service.logs != nil {
		caps := service.logs.caps()
		ready.Logs = &caps
	}
	return ready
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		_ = json.NewEncoder(os.Stderr).Encode(map[string]any{"protocol": 1, "error": map[string]string{"code": "dashboard_error", "message": err.Error()}})
		os.Exit(2)
	}
}
