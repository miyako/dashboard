# dashboard

A **CLI-backed 4D component for 4D 21 LTS and later**. Each participating
4D client, standalone application or server launches its own bundled Go
executable. That executable serves the dashboard; **4D's web server is not
started or used**.

Monitoring is read-only: measurements, local process/session summaries,
refresh, bounded history and light/dark/system appearance. Separately enabled,
guarded **operator mode** (off by default) adds a closed action catalog (see
[Operator mode](#operator-mode-off-by-default)) and a log browser over a closed
list of seven log families: the dashboard's own audit log and, only with the host's approval formula, 4D's diagnostic,
debug, request, request process-info, TCP/UDP and backup-journal logs. No arbitrary method, SQL, shell, file path or
process/session selector is ever executed.
The researched [capability inventory and ordered roadmap](docs/dashboard-capabilities.md)
separates 21 LTS observations from later APIs and future, separately gated administration.
The mobile-aware interface uses system fonts, semantic HTML, keyboard-accessible
controls, high-contrast themes and incremental SSE updates without page reloads.
No CDN, JavaScript package manager or external runtime is needed.

**Live graphs** is the default view: scrolling stock/seismic-style traces with
time and value axes, actual sample dots and a rolling two-minute window.
Static metadata lives in **Instance information**; **Database** has its own
graphs and a rate-per-second / cumulative-total selector. Rates use elapsed
sample time, not an assumed frequency; resets, unavailable data and pauses over
15 seconds break the trace instead of inventing zero or interpolation.
The latest scalar is secondary to the graph. Changing tabs never stops collection.
Uptime remains an updating readout in **Instance information**, not a graph.
Live license-usage graphs count retained records returned by **4D Server**,
in total and by product; client, standalone and tool4d contexts show unsupported.
Record counts use whole-number axes and step traces, not fractional licenses.
The protocol rejects fractional/negative/unsafe record counts.
Network inbound/outbound rates share one overlapping chart; cache used/capacity
share another. Both use a common scale, separate colored/dashed traces and
individual readouts, not a misleading sum of capacity and usage.
Database cache reads, cache misses and disk reads overlay above a centered
horizontal time axis, with disk writes below it and equal scales on both sides.
The three read-side measures are related, not disjoint: they are **not summed**
or additively stacked. Each has its own color, line pattern and readout.
Bytes and operation counts have separate combined graphs. Rate/total switching,
missing-data gaps and counter resets are preserved; negative positioning is
presentation only, and readouts/tooltips retain positive I/O magnitudes.

**Processes & sessions** provides **Snapshot** tables and **Tracking** views:
counts over time, summed visible process CPU, per-process CPU, and per-identity
state/presence timelines, including recently disappeared identities. Missing
CPU is not zero; summed CPU is unavailable if any visible process lacks CPU.
An identity absent from a capped enumeration is not proof of termination.
Tool4d's unsupported process/session enumeration remains explicitly unavailable.

## Use from 4D

Install `dashboard.4dbase` in the host's `Components/` folder, or add the
`miyako/dashboard` GitHub dependency when an accepted release is available.
This revision also requires separately installed **workers 20.0.23** and
**tcp 20.0.14** components. Dependency Manager resolves the declared dependencies;
manual `Components/` installation must include all three `.4dbase` packages.
4D ignores nested dependency declarations for that manual installation path.
These are components, not native 4D plug-ins or private Resources backends.
The component, project, catalog and ZIP names are exactly `dashboard`.
The independently chosen namespace is `Dashboard`; ensure it does not conflict
with another component installed in your host.

For an accepted published asset, a host dependency entry is:

```json
{"version":2100,"dependencies":{"dashboard":{"github":"miyako/dashboard","tag": "0.1.9"}}}
```

New component tags are **prefix-free** SemVer (`0.1.0`, never `v0.1.0`).
This is not [Follow 4D version](https://blog.4d.com/follow-4d-version-a-smarter-way-to-manage-your-dependencies/):
that separate convention uses host-aligned tags such as `20.2.3` and `20R3.2`.
Do not select Follow 4D for this component's ordinary SemVer releases.

```4d
#DECLARE($params : Object)

If (Count parameters=0)
    
    // Process 1 exists in standalone 4D and on clients, not on 4D Server: use a named worker there.
    CALL WORKER((Application type=4D Server) ? "Dashboard" : 1; Current method name; {listen: "127.0.0.1:8443"})
    
Else
    
    var $target : Text
    $target:="macOS-universal"
    If (Is Windows)
        $target:="Windows-x64"
    End if
    
    var $event : Object
    $event:=New object("onStatus"; Formula(On_dashboard_status($1; $2)))
    
    var $monitor : cs.Dashboard.Dashboard
    $monitor:=cs.Dashboard.Dashboard.new($target)
    $monitor.start($params; $event)
    
End if
```

Define the host's `On_dashboard_status` method:

```4d
#DECLARE($status : Object; $monitor : cs.Dashboard.Dashboard)
Case of
    : ($status.kind="starting")
        // $status.url is not usable yet.
    : ($status.kind="running")
        // $status.url is now usable. Do not log its private token.
        OPEN URL($status.url; *)
    : ($status.kind="sample")
        // Measurements have been sent; $status.samples has increased.
    : ($status.kind="failed")
        // Retain/report $status.error without disclosing the private URL.
    : ($status.kind="stopped")
        // The owned CLI has exited and its registration has been removed.
End case
```

**Where to start and stop it.** Collectors measure the instance they run in, so start the
dashboard where you want measurements:

| Host | Start from | Stop from |
| --- | --- | --- |
| Standalone 4D | `On Startup` | `On Exit` |
| 4D Server | `On Server Startup` | `On Server Shutdown` |
| Remote client | Usually nowhere. `On Startup` also runs on clients, so guard it, for example with `If (Application type=4D Local mode)`, unless you want that client's own metrics | `On Exit` |

Stop it with `cs.Dashboard.Dashboard.new().terminate()`, which ends this instance's dashboard
whichever object started it.

`start(options; event)` returns immediately. The callback receives immutable
notification snapshots with `kind`, `status`, `url`, `error`, `samples`, `epoch`,
`port` and `finished`. Kinds are `starting`, `running`, `sample`, `failed` and
`stopped`. `running` requires the CLI's real readiness message **and** successful
registration of that same SystemWorker in `cs.workers.worker`. The default
remains authenticated `127.0.0.1:0`: the OS chooses the port; no fixed/fake
registry port or check-then-bind reservation is used. TCP observation appears
as `portCheck` on the running event, with explicit availability and listening
status; it does not establish health or expose process inventory.

The CLI/SystemWorker stays on `.workers`. Collection and custom host callbacks
run on the deliberately **cooperative** `Dashboard.callbacks.<epoch>` worker,
not on the UI process. `This` is the listener; ordinary listener/controller
objects are copied across workers. Use shared objects/collections for results
that must reach the original host owner, or deliberately dispatch UI work to
your own host worker. Do not assume a copied listener mutates a form object.
The callback's `$monitor` owns that specific generation and may call `stop()`
or restart after a terminal notification. Stale handles cannot stop a replacement.
Callback exceptions are contained and recorded separately in `callbackError`,
with the primary CLI error preserved. A callback must return promptly; do not
block collection, busy-wait, or manipulate UI from this background context.

When running, open `$status.url` in your browser. This URL contains a
private, randomly generated access token in its fragment. Treat it as a
password; do not log it or include it in support reports. The page exchanges it
for an HttpOnly, SameSite=Strict session cookie and removes it from the address
bar. The token/session expires when the CLI stops. The component never starts
the browser itself; the example callback above does it with `OPEN URL`, which
returns immediately.

**4D debug log.** With `SET DATABASE PARAMETER(Debug log recording; 7)` (or any
level that logs command parameters), 4D writes the arguments of every command,
method and callback call to `4DDebugLog_N.txt`, the first 100 characters of
each. The component never passes `url` or `operatorUrl` on its own as an
argument: the CLI's ready frame starts with a fixed padding field, the URLs are
the last properties of the shared state and status objects, and the component
validates them only behind leading padding. A real host test enables level 7,
runs a dashboard with operator mode and a status callback, and checks that
neither token (nor its first 12 characters) is in the debug log. This relies
on the 100-character limit measured with tool4d 21.1 (the 4D 21.3 IDE truncated
the same way); a 4D version that logged longer arguments would expose the URLs
again. **Your own code** that passes the URL to a command, method or function
(`OPEN URL($status.url)`, `Substring`, `LOG EVENT`) is logged too, and a viewer
URL fits in 100 characters. Treat a debug log with parameters, and anyone who
can read the host Logs folder (including the `4d.debug` log browsing family),
as holding the private URLs, and avoid parameter logging while a dashboard runs.

```4d
// Call during your host's shutdown handling, and whenever monitoring ends.
$monitor.stop()
```

To shut down from code that does not hold the facade, use a fresh one.
`terminate()` stops whichever dashboard is active in this instance and waits
until it is released, so the host's `On Exit` database method can be:

```4d
var $monitor : cs.Dashboard.Dashboard
$monitor:=cs.Dashboard.Dashboard.new()
$monitor.terminate()
```

There is one active monitor per application instance. Duplicate starts fail
explicitly. `stop()` requests stdin EOF, allows a finite graceful shutdown, then forcibly
terminates a stuck child and drains its registration before allowing replacement.
The callback/collector, startup watchdog and stop worker are pruned; the shared
`.workers` support process is not killed because other components may use it.
An unexpected exit retains meaningful stderr and clears the connection URL.
Terminal notification follows cleanup; restarting needs no manual process-variable
reset. Keep the facade in your application-owned controller for shutdown, or
use the generation-bound facade passed to your callback.

**Migration:** `start(options)` still returns shared `{status,url,error,samples,...}`
state for existing callers, but polling it is no longer the only interface.
It now includes `finished`, `port`, `epoch` and separate callback diagnostics.
Repeated start on the same facade rejects without replacing its owned handle.
`stop()` remains asynchronous and the private URL is cleared on every terminal
transition. Internal `Dashboard.monitor`/`Dashboard_Agent` variables are not an API.

For a one-off normalized measurement without starting HTTP:

```4d
var $sample : Object
$sample:=$monitor.collect()
// Check $sample.ok before using $sample.value.metrics / processes / sessions.
```

### Browser exposure

The default is `127.0.0.1` with an OS-assigned port and mandatory authentication.
For explicitly enabled LAN access:

```4d
$monitor.start(New object(\
    "listen"; "192.168.1.20:8443"; \
    "allowLAN"; True; \
    "tls-cert"; "/absolute/path/server-cert.pem"; \
    "tls-key"; "/absolute/path/server-key.pem"); $event)
```

Use your machine's actual interface IP and a trusted certificate with that IP
in its subject alternative names. Non-loopback binding requires **both**
`allowLAN:true` and TLS. Wildcard binds and hostnames are rejected. There is no
unauthenticated mode, arbitrary shell execution or administrative action API.
Exact Host and Origin checks, same-origin POSTs, bounded bodies and a restrictive
Content Security Policy protect the browser interface. A token grants access
to all the allowlisted measurements for that instance; it is not a multi-user
authorization system. Do not expose it directly to the public internet.

### Operator mode (off by default)

Operator mode is **off** unless host code opts in, listing exactly which
actions an operator may use. The closed catalog (`cli/actions.json`, shared by
Go and 4D) holds monitor-level actions, test actions and two real
administrative actions; the host enables only the ones it lists:

| Action | Effect |
| --- | --- |
| `operator.noop` | Nothing; proves the pipeline |
| `operator.sleep`, `operator.exclusiveSleep` | Test actions (1-20 s, 1-10 s) that exercise progress and maintenance behavior |
| `monitor.cadence` | Sampling interval of 2, 5 or 10 s for this run (default 2 s, never faster) |
| `monitor.diagnostics` | Operator-only snapshot of 20 sanitized monitor counters |
| `cache.flush` | Plain `FLUSH CACHE` (never `*`); local only; result is **unverified** |
| `cache.size` | Tier B, local only, needs the host's `authorize` formula; 100 MiB minimum, increases capped at 75% of physical memory, checked against `Get cache size` |

```4d
$monitor.start(New object("operator"; New object("actions"; New collection("monitor.cadence"; "monitor.diagnostics"))); $event)
```

- The CLI mints a second, independent operator token. `onStatus` (and the
  returned shared state) carries it as `operatorUrl`; the viewer `url` never
  does. Treat `operatorUrl` as a secret: anyone holding it can act.
- Opening `operatorUrl` creates a per-browser operator session (15 min idle,
  60 min absolute, at most 4). The viewer token, Designer, 4D users/groups and
  Data Explorer grant no operator authority.
- Every action is requested, then explicitly confirmed. A confirmation is
  single-use and bound to the operator session, action, exact arguments, the
  4D instance epoch, a target generation and a 60-second expiry. At most one
  action is in flight, at most 6 requests per minute. Acceptance is not a
  result: an action without a result by its catalog deadline (30 s for most,
  60 s for the cache actions) is reported as `outcome_unknown`, never retried.
- Each dispatched action is audited in the **host's** Logs folder,
  `Logs/dashboard/audit.jsonl` (rotated at 1 MiB, 4 files), as hashed IDs
  and argument digests only. If the audit record cannot be written, nothing
  runs.
- Monitor actions take effect only after 4D validates and audits them and
  reports `completed` in time. Operator status then shows the cadence and
  the **measured** intervals between samples.
- Viewers see nothing new. Operator status goes only to that operator session.

The full contract is in [docs/operator-actions.md](docs/operator-actions.md).

### History ranges

Besides the live two-minute view, the graphs can show **15 min, 1 h, 6 h or
24 h**. Use **Earlier**, **Later** and **Back to live** to move through
them. The CLI keeps one shared record in memory, whether or not a browser is
open: every sample for the last hour, then 1-minute buckets (min, max, mean,
last and, for counters, an elapsed-time rate) for 24 hours. It covers at most
72 graphed metrics, about 10 MB at worst. History starts empty each time the
dashboard starts, and nothing is written to disk or browser storage. Gaps stay
gaps, and the chart says where recording began. Viewers fetch windows from
`GET /api/history` (viewer login required, read-only, rate limited). The
contract is in [docs/history.md](docs/history.md).

### CLI restarts

If the CLI crashes, exits unexpectedly or stops responding for 45 s, the
component restarts it, waiting 1, 2, 4, 8 then 16 s, at most 5 times in 10
minutes. It never restarts after a requested stop, a startup or configuration
error, a protocol violation, or an error the CLI reported itself (exit 2).
A restart means new tokens and a new URL, which `onStatus` delivers with
`kind:"running"` after a `kind:"restarting"`. In-memory history starts over,
and any action in flight is audited as orphaned. Tune or disable it with
`New object("restart"; New object("max"; 0))`. See
[docs/restart-strategy.md](docs/restart-strategy.md).

### Log browsing (operator only)

With `New object("logs"; New object("families"; New collection("dashboard.audit")))` and operator
mode, operators get a **Logs** tab that pages through the dashboard's own audit log and can follow
new lines. Adding `"4d.diagnostic"` (which requires the operator `authorize` formula and fails `start()`
without it) also lists 4D's diagnostic log. That viewer has a **level filter** (ERROR, WARN, INFO, DEBUG,
TRACE; only ERROR has been seen in real files so far), a **jump to a host-local time** (the log records
no time zone) and a windowed list, so a large file never fills the page. Filtered and time searches
examine at most 8 MiB per request and say when they stopped early so you can continue.
`"4d.requests"` and `"4d.requests.process"` (also sensitive, also requiring `authorize`) list the
4D Server request log and process-info log, which carry **host names, OS login names, client IP addresses
and user names**: the owner approved showing these to an authorized operator, and the host `authorize`
formula is where a site can refuse them. They get paging, follow, search
and a **jump to a host-local time** on the second (time) column of a data row; there is no level filter, since these logs
have no levels (a level filter is refused as unsupported). The banner and header lines have no time and are skipped by a
jump. 4D writes these files on 4D Server.
`"4d.debug"` (the tabular debug log) and `"4d.tcpudp"` (the TCP/UDP log) are the last two sensitive families and
behave the same way. The debug log's `operation_parameters` column holds the **exact arguments of every command and
the text of `LOG EVENT` messages**, and the TCP/UDP log holds local and remote IP addresses and ports; both
therefore require `authorize`, are never masked, and are audited on every open and search. A host should enable
them only when it intends operators to see that.
`"4d.backup.journal"` (the backup journal text file, `Backup Journal[NNN].txt` in the Logs folder) is a plain-text family with paging and
search only. It holds **full HFS paths** (OS user name, project and archive locations), so it is sensitive, requires `authorize` and is
audited like the others. The binary data journal (`.4DL`) is never offered.
Every opened log (the audit log too) also has a plain-text **search** (at most 128 characters, never a
pattern): up to 200 matches and 64 MiB read per request, newest or oldest first, with a continuation, at most
30 searches a minute and one at a time per operator session. Each search request is approved and recorded
by 4D before any byte is read, and the audit holds only a keyed digest of the text, never the text.
Lines longer than 16 KiB are searched only in their first 16 KiB.
4D approves and records every open before a byte is shown, and fails closed. Files are
read by the CLI, confined to the host Logs folder and refused if a file is a link, has been
swapped, rotated or truncated. There is no export and nothing is kept in the browser. 4D's other logs
(debug, request, TCP/UDP) are not implemented: L0 format confirmation on a 4D Server and phase L4 are
open, and HTTP/web, mail and ORDA logs stay excluded. Logs are sensitive free text and no generic redaction is claimed. See
[docs/log-browsing-design.md](docs/log-browsing-design.md).

### Administrative actions

The first two real administrative actions, both off unless the host lists
them, are `cache.flush` and `cache.size`. Further actions (phases A1-A3 in the
design) are not implemented and need separate owner approval. Setting the cache size needs the host's `authorize` approval
and is capped at 75% of physical memory when raising; see section 9 of
[docs/operator-actions.md](docs/operator-actions.md). Actions come from one catalog,
`cli/actions.json`, shared by Go and 4D. They run on their own cooperative 4D
worker, so the dashboard keeps sampling while one runs. Exclusive actions pause
sampling, and viewers see "maintenance". A slow sample no longer ends the
monitor. Hosts can pass an `authorize` formula, which will be required for
riskier tiers. Candidate native commands must first pass
`scripts/probe_native.py`. Design and phases:
[docs/admin-actions-design.md](docs/admin-actions-design.md).

## What measurements mean

### Synthetic database preview

To exercise the **Database** graphs without touching application data:

```sh
python3 scripts/preview_crud.py --root . \
  --tool4d .tools/tool4d.app/Contents/MacOS/tool4d \
  --component build/release-test/dashboard.4dbase --seconds 120
```

Use an already unpacked accepted component as above, or omit `--component`
to use the current source component with its already-built CLI resources.
The runner copies everything into a unique `build/crud-preview-...` directory
and creates a **fresh** `Data/CrudSample.4DD`. It never opens existing user data.
The sample project is `samples/crud/Project/CrudSample.4DProject`, with a
single indexed `CrudRecords` table, an auto-increment primary key and no journal.
Schema/project/ORDA guidance comes from
[`miyako/skills` at e6b492f](https://github.com/miyako/skills/tree/e6b492fcb81e5e1a7f7db723594b420e63bf6eb9/4d-skills/skills).

Every 16 seconds the workload creates 128 records with 8 KiB text payloads,
reads them through an indexed query, updates and rereads them by primary key,
then deletes them and verifies their absence. Save/drop status and exact
payload/count invariants are checked. Idle phases produce quiet intervals.
The table stays at most 128 records; normal completion leaves it empty.
**Testing only:** explicit `FLUSH CACHE` and `FLUSH CACHE(*)` force writes and
cache eviction to exercise disk-read counters. Never copy these flushes or the
workload into a production database; they deliberately distort performance.
Monitoring itself remains read-only; the synthetic preview never enables operator mode.

The runner reports the isolated directory and readiness without printing the
access token. Its private `preview-status.json` contains the browser bootstrap
URL, current phase, operation counts and real `Database measures`.
Create the directory's `stop` file to finish the current CRUD cycle and stop.
`--seconds` accepts 30..43200; the default is a two-minute finite check.
`verification.json` requires successful CRUD round-trips, an empty final table,
clean CLI shutdown and positive observed disk/cache byte and access-counter
movement. Missing/reset counters fail rather than becoming zero.
These are synthetic local tool4d measurements, not a production benchmark or
4D Server/remote-client acceptance.

Collectors execute **where you start the component**. A client monitor is not a
server monitor. Run a separate monitor on 4D Server to collect server metrics;
this version neither aggregates instances nor executes remote administration.

| Source (4D 21 documentation) | Collected subset / scope |
| --- | --- |
| [Application info](https://developer.4d.com/docs/21/commands/application-info) | Local 4D CPU/uptime and machine network rates; Windows counters warm up before display |
| [Application type](https://developer.4d.com/docs/21/commands/application-type), [Application version](https://developer.4d.com/docs/21/commands/application-version), [Version type](https://developer.4d.com/docs/21/commands/version-type) | Static role, encoded version and version-type bitfield (not a Boolean) |
| [System info](https://developer.4d.com/docs/21/commands/system-info) | Static OS, CPU core count, physical memory in KiB |
| [Cache info](https://developer.4d.com/docs/21/commands/cache-info) | Cache bytes across host and loaded components (`dbFilter:"All"`); unsupported on remote clients |
| [Database measures](https://developer.4d.com/docs/21/commands/database-measures) | Eight top-level byte/access cumulative counters, no table/index names or native history; local/server only |
| [Process activity](https://developer.4d.com/docs/21/commands/process-activity), [Process info](https://developer.4d.com/docs/21/commands/process-info) | Local visible processes, CPU fraction, numeric type/state and opaque identity; activity entries retain internal processes unavailable through Process info |
| [Session info](https://developer.4d.com/docs/21/commands/session-info) | Opaque server session identity, type and state; enumeration requires the server's Process activity sessions list |
| [License info](https://developer.4d.com/docs/21/commands/license-info) | Product name only, once at collector construction; the command itself reloads license rights from disk. Null or command failure stays unavailable |
| [License usage](https://developer.4d.com/docs/21/commands/license-usage) | 4D Server only: total and per-product counts of the currently returned retained-license records, sampled every refresh |
| [Is compiled mode](https://developer.4d.com/docs/21/commands/is-compiled-mode) | Host mode (`*`), independently of the component's mode |
| [Is data file locked](https://developer.4d.com/docs/21/commands/is-data-file-locked) | Write protection, **not** record locks |
| [Is macOS](https://developer.4d.com/docs/21/commands/is-macos), [Is Windows](https://developer.4d.com/docs/21/commands/is-windows) | Collecting platform |
| [DataStore.getInfo()](https://developer.4d.com/docs/21/API/DataStoreClass#getinfo), [DataClass.getInfo()](https://developer.4d.com/docs/21/API/DataClassClass#getinfo) | Cached host main-datastore type/networked scalars and mapped/exposed/unexposed dataclass counts; no entities or schema names |
| [DataStore.encryptionStatus()](https://developer.4d.com/docs/21/API/DataStoreClass#encryptionstatus), [.locked()](https://developer.4d.com/docs/21/API/DataStoreClass#locked), [.isAdminProtected()](https://developer.4d.com/docs/21/API/DataStoreClass#isadminprotected) | Host main-datastore engine posture: encrypted/key-provided flags and encryptable/encrypted table counts (60-second cache), plus per-sample write-freeze and Data Explorer protection flags; no table names, numbers or keys |
| [WEB Server](https://developer.4d.com/docs/21/commands/web-server) (`Web server host database`) | Host web server running flag (every sample) and a closed list of current settings: HTTP/HTTPS enabled and ports, HSTS enabled and max age (seconds), minimum TLS version, perfect forward secrecy and OpenSSL version; no paths, addresses, ciphers, cookies, CORS or handlers |
| [Get database parameter](https://developer.4d.com/docs/21/commands/get-database-parameter) | Closed list of six selectors: host is a project (113) and host structure writable (117), OpenSSL (94) and libzip (120) library versions read once; cache unload minimum (66, bytes) and cache flush periodicity (95, seconds) read every sample; never sets a parameter |
| [BACKUP INFO](https://developer.4d.com/docs/21/commands/backup-info) | Cooperative normalization contract for last/next wall times, uninterpreted status code, milliseconds duration and UTC begin timestamp; host-target scope remains unverified, so deployed host metrics are unsupported |

Every measurement has explicit `available`, `missing`, `unsupported` or `error`
availability. **Missing is not zero.** Empty database counters do not imply
zero I/O. Tool4d does not implement every full-application command; its license
errors and absent process enumeration are reported rather than fabricated.
Static OS/license information is cached for each monitor lifetime; restart the
monitor to refresh it. CPU percentages retain 4D's OS-specific semantics.
Process CPU is a 0..1 fraction; database counters are totals, not rates.

Datastore metadata is also cached per collector, appearing in **Instance information**.
`datastore.type` is the native `"4D"` / `"4D Server"` enum, not the application role;
the main `ds` remains `"4D"` on a remote client while `networked` is true.
Only the host's main `ds` is inspected, never `Open datastore` connections.
`datastore.classes`, `.exposed` and `.unexposed` count ORDA-mapped dataclasses,
not all physical tables, attributes, indexes or records. Tables without a single
primary key are not mapped. REST exposure is a schema flag, not proof of effective
authorization or a running REST server. Enumeration stops before a 513th
`getInfo()` call; overflow or any inaccessible/invalid class invalidates all
three counts, without publishing partial totals. A genuinely empty mapped model
can report zero; an absent datastore reports unsupported, never zero.
Restart monitoring after schema changes. Dataclass names, primary-key names,
table numbers, connection details and local datastore IDs never leave the collector.

Engine posture reads the same host main `ds` on local and Server collectors;
remote clients and dataless hosts report unsupported for all six fields.
`datastore.encrypted` and `.encryptionKeyProvided` come from
`encryptionStatus()`, read at most once per 60 seconds because the native call
builds a per-table map. The key flag is unsupported, not false, when the data
file is not encrypted. `datastore.encryptableTables` / `.encryptedTables` count
entries of that map, which lists **only** encryptable or encrypted tables, never
all physical tables: zero is a valid answer. Iteration stops after 512 entries;
overflow or any malformed entry invalidates both counts with no partial total.
Table names, numbers and key material never leave the collector.
Owned CLI health: the dashboard process measures itself and adds `cli.uptime` (s), `cli.goroutines`,
`cli.heapBytes`, `cli.viewers` (connected browser streams) and `cli.stdoutQueue` (frames waiting for 4D)
to every sample, graphed in history and shown on Instance information. They are measured by the Go
process, never supplied by 4D (a frame that uses the reserved `cli.` prefix is rejected, and 4D cannot
delete them), and contain no URLs, tokens, paths or identities. They describe this CLI run, not 4D.

Structure counts (`schema.tables`, `schema.fields`, `schema.indexedFields`) come from
the classic structure commands (`Last table number`, `Is table number valid`,
`Last field number`, `Is field number valid`, `GET FIELD PROPERTIES`) over the host's
physical tables, independent of the ORDA mapping above (a table without a single
primary key still counts here). They are read at most once per 60 seconds, read no
record, and stop at 512 tables or 65536 fields, which invalidates all three with no
partial total. `schema.indexedFields` counts fields whose indexed flag is set; it is
**not** an index count (a composite index is not visible), and a dataless host reports
zero because its indexes are not active. Remote clients report unsupported. No table or
field name, number or type leaves the collector.

`datastore.locked` is the `flushAndLock()` write freeze, which is also true
while a backup or VSS snapshot holds the datastore. It differs from
`database.locked` (data file write protection) and from record locks.
`datastore.adminProtected` is true when Data Explorer access is disabled with
`setAdminProtection()`; it is not dashboard authorization. Both flags are read
every sample. No `provideDataKey`, `flushAndLock`, `unlock` or
`setAdminProtection` call is made.

Web server fields read `WEB Server(Web server host database)`, which explicitly
selects the **host's** web server; without that option a component would read
its own. Only the host's existing server is observed: the dashboard never
starts, stops or configures a 4D web or SQL server, and its own pages are
served by the Go CLI. `web.running` is read every sample. The other nine are
the server object's **current settings**, not proof of negotiated traffic:
`web.minTLSVersion` maps the 1..4 setting to `"TLS 1.0"`..`"TLS 1.3"`, and
`web.hstsMaxAge` is in seconds. Ports are bounded to 1..65535; any value of the
wrong type or range is an error for that field alone. Root/certificate folders,
listening addresses, cipher suites, session cookies, CORS settings, handlers,
rules and `accessKeyDefined` are never exported. tool4d implements no
`WEB Server` command, so it reports all ten fields as unsupported.

Database parameter fields (`db.*`) call `Get database parameter` with a fixed
list of six read-only or numeric selectors; no selector ID comes from outside
and nothing is ever set. `db.hostIsProject` and `db.hostWritable` must be 0 or
1, version strings must look like versions (no paths), cache unload minimum is
in bytes and flush periodicity in seconds; anything else is an error for that
field alone. On a remote client the host flags and cache settings are
unsupported, because they describe the server's engine. **Selectors 114
(Libldap version) and 115 (Libsasl version) are deliberately excluded:** both
crash tool4d 21.1 with a segmentation fault, which no error handler can catch.

Backup descriptors appear in **Instance information**, not rate graphs.
**Host backup metadata currently reports unsupported even with a local datastore.**
The [component command-scope rule](https://developer.4d.com/docs/21/Extensions/develop-components#scope-of-language-commands)
normally executes commands in component context; `BACKUP INFO` documents no
host-target override. A local main `ds` with `type:"4D"` and `networked:false`
establishes datastore eligibility, **not** the command's data-file target.
Until positive host-target evidence exists, the monitor does not read or present
component-context results as host backup history. Remote clients and dataless
hosts also report unsupported. No server delegation, arbitrary host-method bridge,
backup/restore or settings changes occur. Eligibility outcomes, including
failures, are cached for at least 60 seconds; manual refresh does not bypass
the cache. `backup.observedAt` is the UTC time of that eligibility check,
**not** the time of the current stream sample.

The cooperative read/normalization contract uses the vendor's
`String(date; ISO date; time)` for `backup.lastAt` / `.nextAt`, explicitly
**host-local** wall time without a timezone suffix.
Null dates stay missing; a present date with zero Time is valid midnight.
`backup.beginUTC` accepts only the documented `yyyy-MM-ddTHH:mm:ss.SSSZ`
Timestamp format with a valid calendar date; it is never derived by appending
`Z` to local time. Calendar validation passes a full ISO date/time to
[`Date`](https://developer.4d.com/docs/21/commands/date): a bare `YYYY-MM-DD`
would instead use regional short-date parsing and reject valid values on
US-English hosts. `backup.duration` is integer **milliseconds**, not seconds.
A valid last date or begin timestamp establishes recorded-backup evidence before
duration (including zero) or `backup.statusCode` can be displayed. Neither
evidence nor any numeric status code proves a successful backup; the vendor
does not document code meanings here. Absent history, failures and invalid
outputs never become zero/success or a disabled schedule. Raw status text,
paths, filenames, archive names and record/identity data are never exported.

On the pinned 21.1 Apple Silicon tool4d, independent fresh-data source and
compiled fixtures call `BACKUP INFO` both directly in the host and from the
component. Both return empty last/next/begin dates, with uninterpreted numeric
outputs. **Matching empty histories do not establish the command's target.**
Deployed descriptors remain unsupported; the dataless fixture is unsupported
independently. Positive metadata is exercised only by normalization fixtures,
**not** an actual backup operation. Real positive host targeting/history,
scheduled backup, IDE/Server/remote-client and native Intel/Windows behavior
remain separate unobserved deployment boundaries.

The opt-in `scripts/test_backup_scope.py --tool4d PATH --component PATH` probe
stages a fresh synthetic host and creates **only its own** documented
[21 XML backup settings](https://doc.4d.com/4Dv21/4D/21/4D-XML-Keys-Backup.100-7678272.en.html).
It verifies native data/settings/log paths before making one data-only `BACKUP`
attempt; archive destination uses 4D's native `.platformPath` and automatic
restore/log integration/restart are disabled. It never opens existing data,
starts the dashboard or modifies shared applications/settings. On 21.1 tool4d,
the attempt stayed in `backup` until the **45-second timeout**, created no
archive and produced no backup-specific error diagnostic. The process was
stopped; this is **failed**, not passed target evidence. The
[tool4d CLI reference](https://developer.4d.com/docs/21/Admin/cli#disabled-4d-features)
also explicitly disables its backup scheduler. Positive host targeting therefore
remains blocked on a separately verified supported runtime, not inferred from
empty-history comparisons or lexical component context alone.

License usage sends only product IDs/names and derived record counts. It never
sends license tokens, reasons/callers, retention timestamps or session objects.
The command's `productUsedCount`, `productBalance` and
`globalProductUsedCount` describe values **at retention time**, not a fresh
census; they are not summed or presented as current capacity. Known products
remain at zero when absent from a successful complete enumeration, so releases
remain visible on their graphs. Errors/Null produce gaps, never zero.
At most 64 product identities are retained per monitor lifetime; exceeding
that limit reports an error without accepting partial counts.

Only allowlisted scalar fields leave 4D. User/account names, machine names,
process names, session usernames/IPs, license numbers/keys/email/company,
network interfaces, filesystem paths and table/index details are not sent.
Lists have a 512-entry cap with explicit truncation measurements. Process IDs
are unique within the instance epoch; session IDs are opaque and change with
sessions. Full snapshots replace both lists, deleting disappeared entries.

## Extending independently

`_DashboardCollector` is the 4D-only command/normalization layer;
`_DashboardAgent` owns the stream/lifecycle; the Go `protocol.go` model has no
4D or HTML dependency; `server.go` implements HTTP/auth/SSE; `web/app.js`
renders declarative metric descriptors and `web/style.css` controls appearance.
Add a metric in the collector without adding a server endpoint or editing the
renderer. Add a new widget type in presentation without changing collection.
Public API: [Dashboard](component/dashboard/Documentation/Classes/Dashboard.md).
Generic execution remains in [_CLI](component/dashboard/Documentation/Classes/_CLI.md)
and [_Process](component/dashboard/Documentation/Classes/_Process.md).

### Protocol 1

UTF-8 NDJSON, one JSON object per LF-terminated frame, at most 256 KiB/frame.
Diagnostics go to stderr **only**; stdout is reserved for typed messages.
4D's callback accumulates arbitrary output chunks until LF and rejects oversized
frames. Each producer serializes writes. A stdin protocol error is fatal, not
silently skipped.

CLI to 4D (`ready` keeps this field order; `padding` keeps the private URLs out
of the argument prefix that 4D's debug log records, and 4D ignores it):

```json
{"protocol":1,"kind":"ready","version":"0.1.9","padding":"<512 spaces>","url":"http://127.0.0.1:PORT/#token=PRIVATE"}
{"protocol":1,"kind":"request","epoch":"INSTANCE-UUID","id":"64-lowercase-hex","action":"refresh"}
```

With operator mode negotiated (both `ready` and `hello` carry
`operator:{"version":1,"actions":[...]}`), the CLI may also send
`{"kind":"action","epoch","id","action","args","actor"}` and 4D answers with
`actionState` frames (`running`, then `completed` or `failed`). These are
separate kinds: a refresh `request`/`result` is never reinterpreted as an
action. See [docs/operator-actions.md](docs/operator-actions.md).

4D to CLI: `hello` first (`seq:1`), then `snapshot`, `update` or `result`.
All frames include `protocol:1`, a fixed `epoch`, exactly increasing safe-integer
`seq` and an RFC3339 `sampledAt` timestamp with a timezone. A new monitor creates
a new epoch; restart the CLI to reset the stream. Unknown fields/kinds, invalid
types, sequence gaps/replays and mismatched epochs fail explicitly.

```json
{"protocol":1,"kind":"hello","epoch":"instance-1","seq":1,"sampledAt":"2026-11-13T07:00:00Z","info":{"role":"standalone","platform":"macOS"}}
{"protocol":1,"kind":"snapshot","epoch":"instance-1","seq":2,"sampledAt":"2026-11-13T07:00:02Z","metrics":[{"id":"app.cpuUsage","label":"4D CPU","type":"number","unit":"%","kind":"gauge","availability":"available","value":12.5}],"processes":[],"sessions":[]}
{"protocol":1,"kind":"result","epoch":"instance-1","seq":3,"sampledAt":"2026-11-13T07:00:02Z","id":"request-id","ok":true}
```

`snapshot` replaces all metrics/entities; `update` upserts them by ID and
optionally removes IDs through
`delete:{"metrics":[],"processes":[],"sessions":[]}`.
Metric descriptors specify `type` (`number`, `text`, `boolean`), `unit`, `kind`
(`static`, `gauge`, `counter`) and availability; unavailable entries omit
`value` and include a nonempty `reason`. Process/session objects have `id`,
`type`, `state` and optional process `cpu`.

The normalized store allows 256 metrics, 512 processes and 512 sessions, and
60 timestamped history points per dynamic numeric metric (including explicit
null gaps) and 60 activity samples, each bounded to 512 process and 512 session
state/CPU entries. Activity enumeration is null when unavailable, distinct
from a known empty Object. Snapshot/update frames record samples; action-result
frames do not duplicate history. Histories survive browser reconnects but are
in-memory only and reset with the CLI. The identity selector shows at most
512 recent identities per kind, prioritizing the current snapshot.
At most 16 SSE viewers receive full
normalized state on connect/reconnect and subsequent updates; queued states
coalesce to the latest for slow consumers. Stream writes have finite deadlines.
HTTP POST `/api/refresh` emits a correlated read-only request; one request may
be outstanding, rate limited to one/second, with a ten-second timeout. There is
no automatic replay of browser actions; late results are consumed once through
a bounded 32-ID timeout registry. Sampling stops being fresh after 15 seconds;
the browser distinguishes stale, waiting and disconnected states.

### CLI

| Invocation | Result |
| --- | --- |
| `dashboard serve` | Authenticated loopback server; lifecycle tied to stdin |
| `dashboard serve --operator-actions monitor.cadence,monitor.diagnostics` | Same, with opt-in operator mode for the listed catalog actions |
| `dashboard --version` | `{"protocol":1,"version":"0.1.14"}` + LF |
| `dashboard inspect --text "literal"` | Protocol/argument probe: `{"protocol":1,"text":"literal"}` + LF |
| Invalid arguments/protocol | Exit 2; structured error diagnostics on stderr |

The finite `inspect` command is a quoting/transport probe, not a collector.
The real source and compiled host fixtures additionally start the service,
feed live collected measurements, receive refresh requests and stop it.

## Build and acceptance

Go standard library only, source minimum Go 1.23; CI pin remains 1.26.10.
`support-components.json` pins the separately deployed helper release archives,
source-tag revisions and SHA256 hashes. Acceptance downloads/verifies those
archives, explicitly loads their compiled packages in both host stages, and
passes their `.4DZ` files to the real compiler's `components` option. The helper
lock and exact loaded identities are bound in compiler/host/package evidence
and preserved in the isolated signing mirror. The dashboard ZIP does **not**
bundle the helpers. Their MIT licenses remain upstream; tcp's own `procs` runtime
and redistribution remain part of that separate published package, not this Go CLI.
Verified local integration is tool4d 21.1 on Apple Silicon; upstream 20.7 compiler
metadata alone is not evidence of other 21 LTS host/platform compatibility.
The build embeds HTML/CSS/JavaScript via `go:embed`; there is no separate frontend
dependency installation. macOS ships a universal executable; Windows ships x64.
Native Windows ARM64 is unsupported. Follow the actual 4D host OS requirements.
The free macOS ARM64 tool4d pin is **21.1 / archive build 100562**, fixed URL and
SHA256 in `package.json.tool`. Do not substitute `latest` in acceptance.
The original template's 20.7 compiler cannot validate the 21 LTS floor.

```sh
python3 -m unittest discover -s tests -v
python3 scripts/generate_icons.py --check
(cd cli && go test -race ./... && go vet ./... && node --check web/app.js && node --check web/charts.js && node --check web/operator.js)
node --test tests/test_charts.cjs tests/test_operator.cjs
python3 scripts/ci_config.py download-tool4d --root .
python3 scripts/accept_local.py --root . --repository miyako/dashboard \
  --tool4d .tools/tool4d.app/Contents/MacOS/tool4d --cross
```

`--cross` here produces Go artifacts on macOS, **not** native foreign-platform
execution. Require the exact final ZIP's unpacked source-stripped component to
pass the real compiled-host contract. Preserve `dist/dashboard.zip` alongside
`dist/dashboard.acceptance.json` outside disposable worktrees. Local acceptance
remains **partial / release_ready:false**: native Intel/Windows 4D, actual
client/server sessions, normal IDE/Server loading and Dependency Manager
installation require separate execution. Tool4d evidence is not those checks.
The inherited fresh-template multi-language initializer/version-fixture tests
are skipped after initialization, as their starter sources are intentionally
removed; destination-specific version surfaces are checked separately.

CI is nonpublishing. **Bump version** updates synchronized source metadata on
the selected branch; **Build** publishes only after separate authorization,
main-only immutable-SHA acceptance and the existing provenance/signing gates.
Use **Actions → Bump version → Run workflow**, select the source branch and
patch/minor/major, then separately run **Actions → Build → Run workflow** on
main after the version and implementation are merged. Build does not bump the
version or follow a newer main commit; it builds/tests all three native CLI
targets and accepts the compiled component at the exact dispatch SHA.
`FOURD_ENABLED=true` must be configured as an Actions variable for Build's
required hosted component checks.

Build publishes `dashboard.zip` and `dashboard.acceptance.json`, plus standalone
`dashboard-cli-macos-universal.zip`, `dashboard-cli-windows-x64.zip` and
`dashboard-cli.json`. Extract the appropriate CLI archive to get `dashboard`
or `dashboard.exe`, the MIT license and bundled runtime notices; no 4D installation
is needed to run the CLI itself. A producer must still supply the
[stdin protocol](#protocol-1); the CLI does not collect 4D metrics by itself.
The CLI archives are derived from the exact accepted component ZIP, not rebuilt
or substituted after host acceptance. Their manifest records archive/binary
hashes, shared version, source revision and original component/evidence hashes.
All download bytes are checked before creating the new version tag and release.
CI and Bump version never publish these assets.

Signed Build additionally publishes the existing component DMG and signing
proof. Before signing, an isolated copy retains all compiler input metadata,
including `workflow-contract.json` when present, and must reproduce the accepted
unsigned ZIP byte-for-byte. Changed inputs still fail the original digest gate;
the signing helper never recompiles or rewrites the original compile marker.
The standalone macOS CLI retains the accepted binary's Developer ID
signature; its ZIP is not a stapled container. The component DMG remains the
notarized/stapled download. The bundled Windows CLI (`Resources/bin/Windows/dashboard.exe`)
is Authenticode-signed by the central reusable workflow
`miyako/4d-windows-signing/.github/workflows/sign-windows.yml` pinned at
`64b109de5473650452815bffe045dc2006abfaf4`; `release-policy.json`
`windows_authenticode_versions` is `["*"]`, so every Build signs it after the
central policy authorizes this repository's `build.yml`. No per-repository Azure
credentials are used. Central evidence, original/signed hashes and the locally
verified signature are bound into the Windows build manifest, and the signed
executable then passes the unchanged compile, package and compiled-host gates;
the standalone `dashboard-cli-windows-x64.zip` is derived from that same ZIP.
No tag, release, signing secret or publication is required for local acceptance.
The inherited `workflow-contract.json` is checked with
`python3 scripts/workflow_contract.py --root .`; install its development-only
parser from `tooling/requirements-workflow.txt` if missing.
Signed-release credentials remain
[user-owned](AGENTS.md#user-owned-credential-setup-and-reuse):
only the user runs `scripts/set-release-secrets.sh`; setup does not authorize
publication. `release-policy.json` on `main` is `["*"]`, so every future
Build requires Apple signing and notarization and fails closed without the
credentials. Release 0.1.9 was published **unsigned**, before that policy.
Local acceptance still needs no secrets.
See [AGENTS.md](AGENTS.md) for the full inherited packaging/release playbook.
The MIT license and bundled Go runtime notice are retained; tool4d is not bundled.
