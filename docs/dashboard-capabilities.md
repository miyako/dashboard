# Dashboard capability inventory and implementation order

Research date: 2026-11-14 JST. Target: `miyako/dashboard`, **4D 21 LTS** minimum.
This is an operational-family inventory, not every information-producing
expression in the language and not a promise that every overload is supported.
Business methods, private application records and generic execution are excluded.
The inventory itself implements no administration; the guarded actions that were built later are listed in
`docs/operator-actions.md`, and the roadmap rows below record each increment as it landed.

## Evidence and status

The read-only reference catalog HEAD was
`8a9945b0f91f368b6e6e0be0f1ad49f3ea1bdc10`: **21 R5 BETA**, build
`21R5.100156`, with 1,460 classic commands, 528 OOP members and 51 classes
(including namespaces/pseudo-classes). The 579 OOP top-level records are
51 classes plus 528 members, not 579 members. The snapshot names upstream docs
commit `78952faa7ceba81909b6b757a76108afa76f8993` and syntax resource SHA256
`ee27d9689e834bd1990d60d289d8c4e86e39beb723fe88c55b719e9d1e8bc411`.
These are recorded research provenance, not freshly recomputed source hashes
or 21 LTS runtime evidence.

The [complete per-API research catalog](dashboard-capability-catalog.md)
is preserved verbatim, including source/location/unit/thread/privacy/risk/cadence
profiles, uncertainty, provenance and exclusions. This document is its concise
overview and current implementation roadmap. The original inventory's SHA256 is
`018f59c49648fd132e177c79bd273df14d07bd4ec796c76243790e9dd21c263a`.
The catalog describes the research-time evidence and proposals, not current
runtime acceptance or a new public metric envelope. The implementation uses the
existing normalized metric contract described in README.
That research used official indexed excerpts and captured version-21 HTML;
it did not execute 4D. For this first increment, the official version-21
[DataStore.getInfo](https://developer.4d.com/docs/21/API/DataStoreClass#getinfo),
[DataClass.getInfo](https://developer.4d.com/docs/21/API/DataClassClass#getinfo),
[ds](https://developer.4d.com/docs/21/commands/ds),
[ORDA mapping](https://developer.4d.com/docs/21/ORDA/dsmapping) and
[component boundaries](https://developer.4d.com/docs/21/Extensions/develop-components)
were read directly. Actual acceptance must use the pinned **21.1 build 100562**,
not beta syntax checks.

**21** means the operation is documented in version 21; it does not verify
every selector, privilege, thread context or deployment. **Partial** means an
API exists but the stated contract must be completed before enabling it.
**Unknown** means insufficient version-21 evidence; **later** is excluded from
the LTS baseline. All unimplemented entries are candidates, not enabled features.
Specific privilege requirements remain unresolved unless stated below; that
never means unrestricted access. Dashboard authorization is a separate control.

**Local** means the collecting application/machine, not Server-wide information
when run on a client. **Engine** requires the eligible standalone/Server database;
**process** means current or explicitly identified process. Web metadata belongs
to the selected host/component web server, not this dashboard's Go HTTP service.
Owned-object status is only for integration-owned handles, never arbitrary probes.

## Observational information candidates

Each linked classic command uses the official `/docs/21/commands/` reference.
Grouped rows share their stated boundary; verify individual overloads before use.
Cadences are engineering proposals, not vendor guarantees or measured costs:
static once/manual refresh, small volatile scalars 5-15 seconds, bounded
enumerations 30-60 seconds, scans/history/diagnostics manual-only.

| Family / exact APIs and official reference | Evidence | Safe result, scope and unresolved boundary |
| --- | --- | --- |
| [Application info](https://developer.4d.com/docs/21/commands/application-info), Application type, Application version, Version type, Is compiled mode, Is macOS, Is Windows | 21; OS details partial | Local CPU percent, uptime seconds, network B/s, role/version/native bitfield; Windows warmup and OS CPU convention. Omit IPs, debugger IDs. Component/host compiled mode differs. |
| [System info](https://developer.4d.com/docs/21/commands/system-info) | 21 | Local core/thread/memory/OS metadata; verify each unit. No accounts, machine names, interfaces, volume/device paths. |
| [COMPONENT LIST](https://developer.4d.com/docs/21/commands/component-list), PLUGIN LIST | 21 | Bounded counts, not names/IDs. A component cannot privately install a host plug-in. |
| [Application file](https://developer.4d.com/docs/21/commands/application-file), Data file, Structure file, Get 4D file, Get 4D folder | 21 | Derive approved presence/size locally, never paths. Host/component and selector scope differ. No arbitrary filesystem scan. |
| [License info](https://developer.4d.com/docs/21/commands/license-info) | 21 | **Reloads rights from disk**, so cached/manual, not a pure polling getter. Null outside local licensing; omit keys, numbers, identity/company/email. |
| [License usage](https://developer.4d.com/docs/21/commands/license-usage), Is license available | 21 | Server retained-record counts, not current capacity; retention-time balances must not be summed. Availability is not free-client census; plugin assignments matter. |
| [Last errors](https://developer.4d.com/docs/21/commands/last-errors), Call chain, Last query plan, Last query path | errors 21; chain unknown; query diagnostics partial | Errors only inside handler/Try context; process-specific, redacted codes only. No stacks, code names, query literals/record keys. |
| [Cache info](https://developer.4d.com/docs/21/commands/cache-info), Get cache size, MEMORY STATISTICS, Database measures | 21 | Engine memory bytes and selected cumulative I/O bytes/counts; selector units differ. Remote client unsupported/empty is not zero. No native detailed objects/history initially. History has 200-sample cap and unavailable `-1`. |
| [Get adjusted blobs cache priority](https://developer.4d.com/docs/21/commands/get-adjusted-blobs-cache-priority), Get adjusted index cache priority, Get adjusted table cache priority | 21 | Effective priorities; exact field/table/thread scope unresolved. |
| [Process activity](https://developer.4d.com/docs/21/commands/process-activity), Process info, Process state, Process number, Current process, Current process name, Process aborted, Count tasks, Count user processes, Count users | 21; user count scope partial | Local visible activity vs internal tasks; Server session enumeration distinct. Process CPU fraction 0..1, CPU time seconds. Count inclusion/thread scope needs verification; no names/stale identity control. |
| [Session](https://developer.4d.com/docs/21/commands/session), Session info, Session storage | 21 | Current/server-session context, not arbitrary private storage. Session info docs' Integer input vs returned Text UUID remains unresolved; no guessed overload. |
| [Locked records info](https://developer.4d.com/docs/21/commands/locked-records-info), Is record locked, Is data file locked, In transaction, Transaction level, Semaphore | 21/partial per context | Aggregate lock state only; write-protected file is not record locking. Process transactions are not global inventory. Semaphore testing can acquire ownership: not a pure getter. No records loaded just to probe. |
| [GET TABLE TITLES](https://developer.4d.com/docs/21/commands/get-table-titles), GET FIELD TITLES, Last table number, Last field number, Table, Field, Table name, Field name, GET TABLE PROPERTIES, GET FIELD PROPERTIES, GET FIELD ENTRY PROPERTIES, GET RELATION PROPERTIES, GET MISSING TABLE NAMES, Is table number valid, Is field number valid | 21/partial | Bounded table/field/indexed/relation counts; upper table/field numbers are not counts. Physical vs virtual/ORDA mapping differs. Names/IDs remain private. Field indexed flags are not a complete index inventory. |
| [GET AUTOMATIC RELATIONS](https://developer.4d.com/docs/21/commands/get-automatic-relations), GET FIELD RELATION, TRIGGER PROPERTIES, Records in table, Table fragmentation, Get external data path | automatic relations unknown; others 21/partial | Process relation/trigger context is not global integrity. Record counts require consistency review; logical-record fragmentation percent is a potentially costly manual check, not index/disk fragmentation. External-storage paths private. |
| [GET DOCUMENT PROPERTIES](https://developer.4d.com/docs/21/commands/get-document-properties), Get document size, VOLUME LIST, VOLUME ATTRIBUTES, EXPORT STRUCTURE, Export structure file | 21/partial; document size unknown | Fixed metadata only; verify volume units. Structure export can be large/private and file export writes disk; unnecessary for first increment. No structure XML returned. |
| [BACKUP INFO](https://developer.4d.com/docs/21/commands/backup-info), RESTORE INFO | 21/partial | Last/next/status/duration; cooperative where documented, duration milliseconds, date/time normalization required. Omit archive/data paths. No trigger merely to create metrics. |
| [Log file](https://developer.4d.com/docs/21/commands/log-file), Last update log path, CHECK LOG FILE | 21/partial | Journal/update-log presence/approved sizes only; consistency check manual, exact result/UI/side effects unresolved. Logs and journal record contents excluded. |
| [Get database parameter](https://developer.4d.com/docs/21/commands/get-database-parameter), Get database localization | 21; selector contracts partial | Closed read-selector allowlist, separate read/write units, persistence and application/component scope. No arbitrary selector IDs. |
| [WEB Get server info](https://developer.4d.com/docs/21/commands/web-get-server-info), WEB Is server running, WEB GET STATISTICS, WEB GET OPTION, WEB Server, WEB Server list, WEB Is secured connection, SOAP Get info | 21/partial | Effective runtime differs from configured options. `withCache:false`; large web-cache descriptions forbidden. Current-request TLS is not global posture. Host/component selection and Server deployment required. |
| [HTTP GET OPTION](https://developer.4d.com/docs/21/commands/http-get-option), HTTP Get certificates folder | partial | Outbound client context, not inbound web health; fixed configuration presence only, no paths. |
| [SQL GET OPTION](https://developer.4d.com/docs/21/commands/sql-get-option), SQL GET LAST ERROR, SQL Get current data source, SQL GET DATA SOURCE LIST | 21; selector units partial | Current SQL context; error codes/local driver counts only. DSNs, driver error text and credentials private; configured port does not prove running service. |
| [GET /rest/$info](https://developer.4d.com/docs/21/REST/info) | 21; supplemental REST API | Aggregate cache/entity-set counts only after access-policy verification; no IDs, users, labels or progress/privilege objects. |
| [Data file encryption status](https://developer.4d.com/docs/21/commands/data-file-encryption-status) | 21 | Prefer eligible main datastore booleans; no key material or arbitrary file paths. |
| [Current user](https://developer.4d.com/docs/21/commands/current-user), Current system user, Current client authentication, Get default user | 21/partial | Identity excluded; SSO may contact domain controller (Windows-specific), not a harmless cross-platform scalar. Alias is not security identity. |
| [GET USER LIST](https://developer.4d.com/docs/21/commands/get-user-list), GET USER PROPERTIES, GET GROUP LIST, GET GROUP PROPERTIES, Get group access, User in group, Is user deleted, Get plugin access | 21/partial | Count/approved membership flags only; cooperative commands, access-privilege/password-system contention errors. Project group IDs ephemeral; binary-only properties differ. No invented universal Designer rule. |

### Configuration selector sub-inventory

Source: [Get database parameter](https://developer.4d.com/docs/21/commands/get-database-parameter)
and separately [SET DATABASE PARAMETER](https://developer.4d.com/docs/21/commands/set-database-parameter).
Some GET selectors are read-only. Verify selector-specific thread safety, scope,
range and persistence; never automatically round-trip GET values into SET.

| Selectors | Evidence and meaning |
| --- | --- |
| Is current database a project (112), Is host database a project (113), Is host database writable (117) | 21, read-only 0/1; structure writability is not data-file permission. |
| Libldap version (114), Libsasl version (115), Libzip version (120), OpenSSL version (94) | 21, local library version only. |
| Cache flush periodicity (95) | 21 GET and SET both document seconds, >1, standalone/Server, thread-safe, session override. No supposed unit mismatch. |
| Cache unload minimum size (66), 4D Server timeout (13) | Partial: unload unit needs verification; timeout SET minutes/sign persistence known, GET equivalence not established. |
| 4D Remote mode timeout (14), Idle connections timeout (54), Remote connection sleep timeout (98) | 21: first is legacy-network-only; others seconds, sign/connection scope differs, Server sleep check may lag 300 seconds. |
| 4D Server log recording (28), Client log recording (45), Debug log recording (34), Current process debug log recording (111), Diagnostic log recording (79), Diagnostic log level (86), Log command list (80), Circular log limitation (90), Pause logging (121), TCPUDP log recording (131) | Mostly partial; process/client/Server scope distinct. Log contents/code filters private. Debug standard timestamps milliseconds vs tabbed microseconds. Pausing logging can hide evidence. |
| SQL Server Port ID (88), Client Server port ID (35), Server base process stack size (53) | 21/partial; configured ports not live service; stack bytes, no tuning initially. |
| Min TLS version (105), SSL cipher list (64), Use legacy network layer (87) | Partial except cipher text-out shape (numeric return 0 is not disabled TLS); verify enum/runtime transport. |
| Table sequence number (31), Times inside objects (109) | 21: sequence not row count; setter changes future IDs. Object time conversion does not override ORDA/SQL seconds. |

### OOP metadata and owned objects

| Exact members / official version-21 class | Evidence / boundary |
| --- | --- |
| [DataStore](https://developer.4d.com/docs/21/API/DataStoreClass): getInfo(), encryptionStatus(), locked(), getGlobalStamp(), getAllRemoteContexts(), getRemoteContextInfo(), getRequestLog(), isAdminProtected() | 21; type/networked safe; encryption/lock eligibility local/Server only. Stamps not activity rates. Context/log objects may contain names, attributes and request contents: aggregate only after bounded-contract review. The full [isAdminProtected() body](https://developer.4d.com/docs/21/API/DataStoreClass#isadminprotected) documents a Boolean since 18 R6: True if Data Explorer access is disabled for the working session. This is not dashboard authorization and has no new runtime proof here. |
| [DataClass](https://developer.4d.com/docs/21/API/DataClassClass): getInfo(), getCount(), getDataStore(), attributeName, getRemoteCache() | 21; `getInfo` exposes `{exposed,name,primaryKey,tableNumber}` internally. First PR counts only. `getCount` is record access, not needed for metadata. Attributes describe schema, not values; remote cache contains entities/keys, excluded. |
| [Entity](https://developer.4d.com/docs/21/API/EntityClass): getStamp(), isNew(), touched(), touchedAttributes() | Partial, existing-record context only; no arbitrary entity creation/loading for telemetry. |
| [Session](https://developer.4d.com/docs/21/API/SessionClass): info, id, userName, storage, expirationDate, idleTimeout, getPrivileges(), hasPrivilege(), isGuest() | 21; current-session context. Expiry date/time and idle minutes distinct. Privilege getters omit promoted process privileges; web/REST enforcement is not desktop authorization. IDs/identity/storage excluded. |
| [WebServer](https://developer.4d.com/docs/21/API/WebServerClass): isRunning, name, HTTPEnabled, HTTPPort, HTTPSEnabled, HTTPSPort, HTTPTrace, HTTPCompressionLevel, HTTPCompressionThreshold, HSTSEnabled, HSTSMaxAge, CORSEnabled, CORSSettings, minTLSVersion, cipherSuite, perfectForwardSecrecy, openSSLVersion, accessKeyDefined, certificateFolder, IPAddressToListen, rootFolder, defaultHomepage, characterSet, debugLog, logRecording, maxRequestSize, maxConcurrentProcesses, maxSessions, keepSession, scalableSession, inactiveSessionTimeout, inactiveProcessTimeout, sessionCookieDomain, sessionCookieName, sessionCookiePath, sessionCookieSameSite, sessionIPAddressValidation, handlers, rules | 21/partial per property; getter/setter/startup/thread semantics must be completed. Counts/flags only for origins, routes, handlers; no names/keys/cookie IDs/IPs/paths. maxRequestSize bytes; legacy session limits/timeouts not scalable quotas. |
| [Document/File](https://developer.4d.com/docs/21/API/Document): exists, size, modificationDate, modificationTime, creationDate, creationTime, extension; [Directory/Folder](https://developer.4d.com/docs/21/API/Directory): exists, files(), folders(); [FileHandle](https://developer.4d.com/docs/21/API/FileHandleClass): getSize(), eof, offset, mode | Partial; owned fixed files only, nonrecursive bounded counts, bytes and separately normalized dates/times. No content, aliases, paths or arbitrary constructors. |
| [SystemWorker](https://developer.4d.com/docs/21/API/SystemWorkerClass): pid, exitCode, terminated, errors, timeout; [HTTPAgent](https://developer.4d.com/docs/21/API/HTTPAgentClass): requestsCount, freeSocketsCount; [HTTPRequest](https://developer.4d.com/docs/21/API/HTTPRequestClass): terminated, errors; [TCPListener](https://developer.4d.com/docs/21/API/TCPListenerClass): port, errors; [TCPConnection](https://developer.4d.com/docs/21/API/TCPConnectionClass): closed, port, errors | Partial; existing integration-owned objects, not OS/global socket inventory. No command lines, responses, payloads, addresses, credentials or new connectivity probes. |

**Later, not enabled:** `DataClass.getIndexes()` (21 R5),
`Session.quotas` / `Session.info.unreachableSince` (21 R4),
`WebServer.quotas` and quota-start settings (21 R5). The 51-class beta catalog
is not a supported LTS class list.
`GET INDEXES` was not a classic catalog command and is **not proposed**.
Use documented indexed field flags or separately scoped structure metadata;
neither is equivalent to `DataClass.getIndexes()` or index-build progress.

## Administrative candidates, never polling

These are classifications, **not authorization to implement or execute**.
Every mutation needs exact per-API contracts, operator authorization, target
binding, redacted audit, finite execution, postconditions and recovery.

| Exact APIs / official family reference | Risk / proposed disposition |
| --- | --- |
| [FLUSH CACHE](https://developer.4d.com/docs/21/commands/flush-cache), SET CACHE SIZE, SET/ADJUST BLOBS CACHE PRIORITY, SET/ADJUST INDEX CACHE PRIORITY, SET/ADJUST TABLE CACHE PRIORITY | 21, disruptive engine tuning/eviction; never routine dashboard maintenance. Synthetic CRUD flushes are test-only. |
| [PAUSE PROCESS](https://developer.4d.com/docs/21/commands/pause-process), RESUME PROCESS, ABORT PROCESS, SET PROCESS PRIORITY, SEND MESSAGE TO REMOTE USER | 21/partial; consequential control/notification. Never internal/system targets or stale/recycled identifiers. |
| [START TRANSACTION](https://developer.4d.com/docs/21/commands/start-transaction), VALIDATE TRANSACTION, CANCEL TRANSACTION, UNLOAD RECORD; Entity.lock()/unlock() | Process/record ownership changes, not global unlock/admin endpoints. Catalog-only absent explicit application requirements. |
| [DataStore](https://developer.4d.com/docs/21/API/DataStoreClass): flushAndLock(), unlock(), clearAllRemoteContexts(), setRemoteContextInfo(), startRequestLog(), stopRequestLog(), setGlobalStamp(), provideDataKey(), setAdminProtection(), startTransaction(), cancelTransaction(), validateTransaction(), makeSelectionsAlterable(); DataClass.clearRemoteCache()/setRemoteCacheSettings() | 21/partial: locks same-process/nested, backup/VSS/MSC owners not released. Logging writes sensitive contents. Admin protection distinct from operator roles. Cache clearing causes load; keys/transactions/global stamps excluded from general surface. |
| [BACKUP](https://developer.4d.com/docs/21/commands/backup), SET DATABASE PARAMETER, SET DATABASE LOCALIZATION, LOG EVENT, ACTIVITY SNAPSHOT | 21/partial; backup async completion/recovery; config persistence; snapshots/logging potentially sensitive disk writes. Bounded redacted owned audit may be useful later. |
| [WEB START SERVER](https://developer.4d.com/docs/21/commands/web-start-server), WEB STOP SERVER, WEB SET OPTION, WEB SET ROOT FOLDER, WEB SET HOME PAGE, WEB LEGACY CLOSE SESSION, SOAP REJECT NEW REQUESTS; WebServer.start()/stop() | 21/partial; legacy close/SOAP admission unknown. May remove own transport; require independent recovery. No automatic service restart. |
| [HTTP SET OPTION](https://developer.4d.com/docs/21/commands/http-set-option), HTTP SET CERTIFICATES FOLDER, SQL SET OPTION, START SQL SERVER, STOP SQL SERVER, SQL LOGIN, SQL LOGOUT | 21/partial, service/connection/trust or credential changes; not telemetry. Arbitrary SQL EXECUTE/SCRIPT/export explicitly excluded. |
| [Session](https://developer.4d.com/docs/21/API/SessionClass): setPrivileges(), clearPrivileges(), promote(), demote(), createOTP(), restore() | 21; security/identity mutations, not authentication-by-assignment or generic privilege escalation. OTP/storage/identity private. |
| [Set user properties](https://developer.4d.com/docs/21/commands/set-user-properties), Set group properties, DELETE USER, CHANGE CURRENT USER, CHANGE PASSWORD, SET USER ALIAS, SET GROUP ACCESS, SET PLUGIN ACCESS, USERS TO BLOB, BLOB TO USERS | 21/partial; explicit access errors, project/binary behavior differs. Component has unusable commands; no universal component admin wrapper. Credentials/import/destructive changes excluded. |
| [Refresh license](https://developer.4d.com/docs/21/commands/refresh-license), CHANGE LICENSES, Create deployment license | Partial; entitlement/network changes and licensing material, not telemetry. |
| [VERIFY CURRENT DATA FILE](https://developer.4d.com/docs/21/commands/verify-current-data-file), VERIFY DATA FILE | 21; potentially heavy scans/physical index checks, manual maintenance only, approved targets and bounded diagnostics. |
| [RESTORE](https://developer.4d.com/docs/21/commands/restore), INTEGRATE MIRROR LOG FILE, Compact data file, OPEN DATA FILE, CREATE DATA FILE, OPEN DATABASE, SET UPDATE FOLDER, Encrypt data file, Discover data key, Register data key, New data key, TRUNCATE TABLE | Destructive/offline/code-supply/key operations: catalog-only, no general dashboard endpoint. |
| [CREATE INDEX](https://developer.4d.com/docs/21/commands/create-index), DELETE INDEX, SET INDEX, PAUSE INDEXES, RESUME INDEXES, IMPORT STRUCTURE, REGENERATE MISSING TABLE, SET EXTERNAL DATA PATH, RELOAD EXTERNAL DATA | 21/partial; costly schema/recovery/index/storage changes, catalog-only. Beta vector-index overloads are not LTS evidence. |
| [New log file](https://developer.4d.com/docs/21/commands/new-log-file), SELECT LOG FILE, LOG FILE TO JSON | 21; journal rollover/recovery-chain changes or private record export, not ordinary diagnostics. |
| [RELOAD PROJECT](https://developer.4d.com/docs/21/commands/reload-project), RESTART 4D, QUIT 4D, TRACE | Disruptive; TRACE unknown headless contract. Separate opt-in, recovery access and actual Server/client tests required. |
| SystemWorker.terminate(), HTTPRequest.terminate(), TCPListener.terminate(), TCPConnection.shutdown() | Partial, owned objects only after lifecycle/recovery validation; never arbitrary PID/connection control. |

## Ordered small-PR roadmap

| Order | Implementation boundary | Acceptance before merging |
| --- | --- | --- |
| 1: merged | Static main-datastore type/networked and mapped/exposed/unexposed dataclass counts in existing metrics; cache once, cap 512, redact all identifiers. No new envelope, actions, queries or later APIs. | Focused null/error/malformed/privacy/512/513 tests; dataless host plus genuine synthetic data host; real 21.1 compile and exact unpacked compiled ZIP host calls. Native Server/client/Windows remain separate `not_run` boundaries. |
| 2a: this increment (host scope blocked) | Cooperative allowlisted `BACKUP INFO` normalization: host-local last/next times, uninterpreted status code, milliseconds duration and validated UTC begin timestamp. Deployed host metrics fail closed as unsupported until component-to-host targeting is established. Cache eligibility outcomes >=60 seconds; no rate graphs/actions. | Exact positive/absent/invalid/error/privacy/unit/midnight/zero-duration normalizer assertions; independent dataless and fresh direct-host/component no-backup source/compiled fixtures. These canonical fixtures initiate no backup, and matching absent histories cannot prove target. Separate opt-in native `BACKUP` probes in path-verified disposable hosts were attempted and `failed` at the 45-second timeout, without an archive or backup-specific diagnostic. Positive host history/targeting was later established on 4D Server 21.2 (see "Backup scope and journal evidence" below); scheduled backup verification and real Server/client/IDE remain `not_run`. |
| 2b: this increment | Host main-datastore engine posture: `encryptionStatus()` encrypted/key-provided flags and encryptable/encrypted table counts (60-second cache, 512-entry cap, no names/numbers/keys), plus per-sample `locked()` write-freeze and `isAdminProtected()` flags. Remote clients and dataless hosts unsupported; no setter, key or lock call. | Exact plain/encrypted/key-missing/failed/absent/remote/invalid/malformed-map/malformed-entry/512/513 and private-sentinel normalizer assertions; strict flag cases; cache/refresh; source and exact compiled-ZIP dataless hosts; plain local data host (CRUD preview) observed unencrypted with zero listed tables and both flags false. Encrypted/key-provided, frozen and admin-protected live states, and Server/client, remain `not_run`. |
| 2c: this increment | Host web server posture through `WEB Server(Web server host database)`: sampled running flag plus a closed list of current settings (HTTP/HTTPS enabled and ports, HSTS enabled and max age in seconds, minimum TLS version mapped from the 1..4 enum, perfect forward secrecy, OpenSSL version). No start/stop/configure, no `WEB Get server info`, no paths/addresses/ciphers/cookies/CORS/handlers/access key. | Exact populated/private-sentinel/failed/absent/non-object/per-field invalid/TLS enum/unimplemented normalizer assertions; closed Go allowlist with port, seconds, enum and library-text bounds. tool4d implements no `WEB Server`: source and exact compiled-ZIP hosts observe all ten fields unsupported and record host targeting `not_run`. Host-versus-component targeting, live values on full 4D, Server/client and running web deployments remain `not_run`. |
| 2d: this increment | Closed `Get database parameter` allowlist: host is a project (113), host structure writable (117), OpenSSL (94) and libzip (120) versions read once; cache unload minimum (66, bytes) and cache flush periodicity (95, seconds) read every sample. Read-only, no caller-supplied selector, no server timeout (13), no current-database (112) flag (always the component). Libldap (114) and Libsasl (115) excluded: both SIGSEGV tool4d 21.1. | Exact flag/version/number/negative/fraction/overflow/failed/unimplemented/remote/non-object normalizer assertions; closed Go allowlist with 0/1 flags, version-text pattern and bytes/seconds bounds. Source and exact compiled-ZIP tool4d hosts observe all six fields available. Values on full 4D, Server/client and Windows remain `not_run`; 114/115 behavior on full 4D is untested and not called. |
| 2e: physical structure counts (this increment) | `schema.tables`, `schema.fields`, `schema.indexedFields` from `Last table number`/`Is table number valid`/`Last field number`/`Is field number valid`/`GET FIELD PROPERTIES`; 60 s cache, 512 table and 65536 field caps, aggregate only, remote unsupported. Owned CLI health follows in its own PR. | Normalizer cases (valid, empty, failed, remote, absent, overflow, wrong type, negative, fraction, malformed, private sentinel), cache and refresh, Go unit bounds. Real data host (`samples/crud`, one table, five fields, two indexes) reports 1 / 5 / 2; a dataless open of the same project reports 0 indexed fields. Source and compiled tool4d hosts pass. Not run: Server/client, Windows, a composite or multi-field index case. |
| 3: this increment | Default-deny operator substrate, contract first in `docs/operator-actions.md`: host opt-in `operator.actions`, separate CLI-minted operator token and expiring per-browser sessions, closed catalog with strict typed args, single-use confirmations bound to actor/action/canonical args/epoch/generation/expiry, `requested/accepted/running/completed/failed/cancelled` with timeout as `outcome_unknown`, negotiated `action`/`actionState` frames, fail-closed hashed audit in the host Logs folder with 1 MiB x4 rotation. Only `operator.noop` (changes nothing). | Go: disabled-by-default, negotiation, auth boundaries (viewer-only/wrong token/origin/host/header/content type/size/unknown fields), session idle/absolute expiry and limit, default deny, rate/confirmation limits, replay/wrong actor/expired/argument/epoch/generation/busy/stale, timeout plus late result, duplicate/out-of-order frames, refresh interleaving, stdout backpressure, per-actor status and secret absence (`-race`). 4D: option validation, frame violations, audit fields/digests/no private sentinels, audit unavailable/incomplete, rotation, host-Logs targeting; live tool4d end-to-end HTTP flow with real audit file. Not run: full 4D, Server/client, Windows, a rendered-browser check of the operator panel. |
| 4: this increment | First bounded integration-owned controls, both host-listed: `monitor.cadence` (2/5/10 s, default 2 s, never faster, per CLI run, applied to the real Go scheduler only on 4D's in-time `completed`; housekeeping on its own 1 s ticker; staleness unchanged) and `monitor.diagnostics` (20 owned sanitized counters, operator-only). No cache/tuning/PID/session/restart/SQL/web/license/database operations; no cancellation (atomic). | Go: arguments, default deny, not applied while accepted/running or on failure/timeout/late completion, sanitized diagnostics, **real-time scheduler test** (1.1 s → 2.2 s measured). 4D: argument validation and digests. Live tool4d source and compiled hosts: owner-side measured sample intervals ~2 s before and ~5 s after the approved change, diagnostics observing the same, four host audit records, clean shutdown. Not run: full 4D, Server/client, Windows, rendered-browser panel. |
| 5: this increment | Navigable history (contract in `docs/history.md`): Go in-memory tiers, every sample for 1 h (max 1800) and 1-minute buckets for 24 h (min/max/mean/last; counters with elapsed-time rate and resets), 64 series, about 9 MB at worst. Read-only `GET /api/history` (viewer login, strict query, span limits, 240/min). Range picker 15 min to 24 h with Earlier/Later/Back to live, min–max bands, gaps kept, recording-start note. No disk or browser storage; resets per CLI run. | Go: gauge buckets and gaps, counter rate/reset/15 s gap and bucket attribution, 25 h simulated retention and memory bounds, only dynamic numbers recorded, viewer state unchanged, API login/query/span/404/405/rate limits. Node: views, bucket midpoints, gaps, bands, notes. Live tool4d hosts: history API from real 4D, raw covers samples, buckets match raw, no private data. Not run: hours-long soak on 4D, full 4D, Windows, rendered-browser check. |
| 6: A0 (this increment) | Administrative-action foundations, with no admin action enabled: shared catalog file with per-action deadlines, exclusivity, progress and verify; cooperative executor worker and epoch-routed relay; orphan auditing; non-fatal `collector_busy` samples; maintenance pause and anonymous bands; host `authorize` callback (required for tiers B/C); TLS-or-loopback rule; native probe harness. | Go (`-race`): catalog strictness, declared frame fields, pause/resume/deadline, collector busy, transport rule, published catalog. Node: generated forms, progress and unverified text. 4D unit: option validation, executor progress, the authorize deny/non-boolean/throws/allow paths, audit. Live tool4d hosts: sampling continues during a 4 s executor action; an exclusive action shows maintenance and resumes with a closed band; an 8 s collector block is answered busy without ending the monitor; stopping mid-action gives an orphaned audit; authorize sees no secrets. Probe: selector 114 reported `crashed`. Not run: full 4D, Windows, rendered browser. |
| 7: A1 (this increment, #18) | `cache.flush` (tier A, plain `FLUSH CACHE`, unverified) and `cache.size` (tier B, the first host-approved action: `SET CACHE SIZE` in MiB, lowering down to the 100 MiB floor, raising capped at 75% of physical memory, verified by `Get cache size`). Both are local-only. License refresh is dropped by owner decision. | Probe: no crash on tool4d 21.1, with exact raise and the 100 MiB floor observed. Go: argument bounds, tier B rules, TLS or loopback, default deny. 4D unit: raise, floor, over-policy refusal, no authorize, denied, restore, flush, audit. Live tool4d hosts: start refused without authorize; raise applied and read back; over-policy refused with the cache unchanged; original restored; flush unverified; authorize consulted for every action. Not run: full 4D, 4D Server, Windows. |
| 8 | A2 per `docs/admin-actions-design.md` (write freeze with automatic unlock, admin protection, request log), separately authorized. | Per-action contract, probe pass, verified postcondition. |
| L1: log browsing (this increment, #19) | Operator-only Logs tab for the `dashboard.audit` family: a closed log catalog (`cli/logs.json`, byte-identical copy in Resources), file map with base names only, open approved and audited by 4D (fail-closed, waiting outside the service lock), HMAC-signed cursors bound to the view, backward paging, forward follow, 410 on rotation, truncation or symlink swap, 16 KiB line cap, invalid UTF-8 replaced, partial last line held back, TLS-or-loopback only, rate limits. | Go (`-race`): catalog strictness, confinement (patterns, symlinks, directories, swaps), open authorized, denied or timed out with the lock free, late or uncorrelated results, paging, tail and cursor tampering, line handling, negotiation, transport. 4D unit: option, frame validation, authorize and audit paths, including audit failure. Live tool4d hosts: refused without operator mode; viewer-only 401; file map without paths; open of the real audit returns JSON lines; older page; follow shows an action's records; tampered cursor 400; open audited. Browser: mock harness. Not run: full 4D, Windows, 4D's own log families (L0/L2). |
| 5 | Higher-risk opt-in PRs: backup trigger, admission/disconnect/abort, cache/config/security changes, SQL/web lifecycle, reload/restart/quit. | Real Server plus client fixtures, consequential confirmation and async postcondition; independent recovery transport, no internal targets. |
| 6 | Destructive/offline restore/replay/compaction/encryption/key/schema/index/import/truncate/data-file/user-import work remains catalog-only. | Separate authorized requirements and disposable backup/restore/recovery evidence, never inferred from read-only telemetry. |

### Deployment evidence: 4D Server 21.2 (build 21.100711, macOS ARM, 2026-11-26)

The exact unpacked compiled component (`build/release-test/dashboard.4dbase`, mode `compiled:true`) was loaded by
**4D Server 21.2** instead of tool4d, using the unchanged host test (`Smoke`, `--dataless`). The smoke test ran to
`success:true`, `finished:true`; the generic execution probes, the renamed-executable launch and the live service
phases behaved as under tool4d. The run is **exploratory, not an accepted gate**: Server exited with status 139 after
the startup method's `QUIT 4D` (after the report was written), and the runner stopped at the first contract
mismatch, which is expected because the contract describes tool4d.

The one deliberate difference is the web server. 4D Server implements `WEB Server`, so the ten `web.*` fields are
**available** (`web.running` false, HTTP enabled on 80, HTTPS on 443, HSTS off, minimum TLS 1.3, OpenSSL 3.5.9)
and the targeting check **passes** against the host's own web server, not the component's, closing the 2c
"host-versus-component targeting `not_run`" gap for macOS ARM Server. Not covered: a Server with a real data
file, real clients, the 4D IDE, Windows and native Intel. The host test contract stays tool4d-specific; running
the full contract on Server needs its own `web.*` expectations and a Server exit-status policy, which is not done.

### Deployment evidence: Dependency Manager install (4D Server 21.2, 2026-11-26)

A disposable host project (no code beyond a three-line startup method) declared
`{"dashboard": {"github": "miyako/dashboard", "version": "0.1.9"}, "workers": {"github": "miyako/workers", "version": "20.0.23"}, "tcp": {"github": "miyako/tcp", "version": "20.0.14"}}` and was opened with 4D Server 21.2
(`--dataless`). The Dependency Manager downloaded the three published release assets itself (no staging in
`Components/`): the lock file records each with `loaded: true`, `found: true`, the exact tag and the
`.../releases/download/<tag>/<name>.zip` archive URL, and lists `workers`/`tcp` as dashboard's own declared
dependencies at the same pins. `cs.Dashboard.Dashboard.new("macOS-universal").version()` then ran the bundled
native CLI from the downloaded package and returned `{"protocol":1,"version":"0.1.9"}`.

This is the first `passed` Dependency Manager install for macOS ARM Server, for the **unsigned** 0.1.9
release. It exercises the install and CLI launch only: not the live monitoring service, not a signed or
notarized release (0.1.9 predates signing), not the 4D IDE, not Windows, not native Intel. Exit status of
Server after `QUIT 4D` was 139 as in the earlier exploratory run.

### Backup scope and journal evidence: 4D Server 21.2 (build 21.100711, macOS ARM, 2026-11-30)

The repo's guarded harness (`scripts/test_backup_scope.py`, unchanged) was run with **4D Server 21.2** instead of
tool4d, in a freshly staged synthetic host (`samples/crud`, empty data file, backup destination inside the fixture).
Its safety gate first required every native path (backup settings, data file, Logs folder) to equal the fixture's,
then ran one `BACKUP`.

- `BACKUP` completed (`OK = 1`) and wrote `CrudSample[0001].4BK` (sha256 `a4256ddb...f97128`) plus `backupHistory.json`.
- The harness's positive check **passed**: the component's `backup.lastAt`, `.statusCode`, `.duration` and `.beginUTC`
  equal the host's own `BACKUP INFO` values, so the component reads the host's backup history on 4D Server (the gate the
  earlier tool4d probes could not clear; they timed out at 45 s). This is `passed` for **4D Server on macOS ARM with a
  synthetic data file only**. Scheduled backups, real clients, the IDE, Windows and native Intel remain `not_run`, and
  nothing in the product starts a backup.
- Backup journal text file: `Data/Logs/Backup Journal[001].txt` (the Logs folder next to the data file), ASCII with
  CRLF line endings: `*** Full Backup`, `Creating archive : <HFS path to the .4BK>`, `Scheduled <date time>`,
  `Starting <yyyy/mm/dd hh:mm>`, `Ending <yyyy/mm/dd hh:mm>`. It is free text without the `seq<TAB>time` grammar, and it
  contains **full HFS paths** (OS user name, project location). It is the `4d.backup.journal` catalog family (`^Backup Journal\[[0-9]+\]\.txt$`, sensitive, `authorize` required, plain paging and
  search; added on the owner's decision). The binary data journal (`.4DL`, only written when journaling is enabled, which this
  fixture disables) is never offered.

### Deployment evidence: 4D IDE 21.3 LTS (build 100715, macOS ARM, 2026-12-04)

Item 1b of #47 / #49. A disposable standalone host (the `samples/crud` catalog and classes, synthetic data file:
1 table, 5 fields, 2 indexed fields) was opened in the full **4D 21.3 LTS** IDE, interpreted (`app.compiled` false).
The component was the exact unpacked package from local acceptance of `main` 2e4be22 (`dist/dashboard.zip`, sha256
`8a0e92dc...8a31fe4`, 19092559 bytes; `result:"partial"`, `finished:true`, `release_ready:false`), mapped through
`environment4d.json`; `workers` 20.0.23 and `tcp` 20.0.14 came from the Dependency Manager. The source version is
still 0.1.9, so `version()` reports 0.1.9. The startup method set diagnostic level `Log trace`, diagnostic, request
(28) and debug (34 = 7) recording, then called `start()` with operator mode (`operator.noop`, `monitor.cadence`,
`monitor.diagnostics`, `authorize` formula) and all seven log families; `On Exit` called `terminate()`. Only shapes
and statuses were recorded; no token, URL or log line leaves the machine.

| Check | Status | Evidence |
| --- | --- | --- |
| Dependency Manager install of release 0.1.9 in the IDE | passed | Separate disposable host: lock file `loaded`/`found` for all three at the exact tags and archive URLs; `version()` returned `{"protocol":1,"version":"0.1.9"}`; exit 0 after `QUIT 4D` (no 139). Resolved from the existing DM cache, not a fresh download. |
| Start, readiness and port check | passed | CLI is a child of the 4D process; `running` with `portCheck` `available`/`listening`. |
| Browser views on standalone | passed | Header "standalone / macOS (not automatically server-wide)"; 18 processes (names redacted); sessions unavailable ("server-only"); DB parameters, web fields (`web.running` false), schema counts, encryption false and license product available; backup fields unsupported, as documented. Measured cadence 2.0 s. Address bar cleared of the token. |
| One hour of history | passed | `GET /api/history` after 62 min: 1800 raw points (the 1 h cap), every interval 2 s, no null; 63 minute buckets from the start with no gaps; the 1 h range picker drew it with the recording-start note. |
| CLI crash and restart | passed | `kill -9` of only the dashboard CLI child: `restarting`, then `running` 2 s later on a new port with a new token; the old URL refused connections; the new run's history started at the restart. Instance `epoch` unchanged, as `docs/restart-strategy.md` defines. |
| Stop through `On Exit` | passed | Two quits from the IDE menu and one `QUIT 4D`: `terminate()` true (3623, 431 and 3019 ms), `stopped` with `finished:true`, CLI gone, 4D exit 0. |
| `dashboard.audit`, `4d.diagnostic`, `4d.debug` families | passed | Files `4DDiagnosticLog_1.txt` (ASCII, 4D's own `TRACE` lines; the level filter showed them) and `4DDebugLog_1.txt` (UTF-8, `-- Startup on:` banner plus tab header; time jump and plain-text search worked). Each open and search called `authorize` with tier `logs`; `audit.jsonl` holds one record per call, without the search text. |
| Debug log rotation under real 4D | passed | Rotated at about 10 MB: `4DDebugLog_1.txt` stayed, `4DDebugLog_2.txt` starts with data rows (no banner or header). |
| `4d.requests`, `4d.requests.process`, `4d.tcpudp`, `4d.backup.journal` | not_run | Standalone 4D wrote no request or process-info log even with selector 28 on; no TCP/UDP or backup journal was produced. |
| Code Editor completion of `cs.Dashboard.Dashboard` | not_run | Not checked visually. The package's `syntaxEN.json` lists the class (file evidence only). |
| Compiled host, Server and remote clients, Windows, native Intel, Rosetta, signing, fresh DM download | not_run | Not exercised in this run. |

**Finding: the viewer token reached the 4D debug log (fixed after this run).** With debug log recording 7
(parameters logged), 4D logs the first 100 characters of every command, method and callback argument. The component's
own `New object(...)` status calls, its URL validation and the CLI's `ready` line carried the private viewer URL
(`#token=...`) inside that prefix; the operator URL was cut off. Anyone with access to the host's Logs folder could read
a live viewer token. Fixed for the next release: the ready frame now starts with a fixed padding field, the URLs are the
last state and status properties, and validation runs only behind padding; a tool4d host test at level 7 checks that
neither token appears. Still exposed: host code that passes the URL to a command, and any 4D version that logs more than
100 characters per argument.

Each coherent increment is implemented, verified, committed and reviewed/merged
before the next PR. This document does not authorize release/version changes.

## Validation and exclusions

`passed` means actual execution on the named revision/artifact/platform;
`failed` means executed failure; `not_run` is neither success nor waiver.
Required separate deployments include 21 LTS standalone, Server + remote client,
web/scalable sessions/REST, host/component web servers and Windows-only
counter/SSO/VSS behavior. Tool4d evidence is not IDE/Server/Dependency Manager
installation evidence; beta catalog controls prove only beta syntax.

Use sentinel native objects containing names, IPs, paths, keys, tokens,
persistent IDs, record/query contents and storage, and assert they cannot cross
CLI/HTTP/log/audit boundaries. Only allowlisted scalars and bounded aggregate
counts are permitted; never raw native-object serialization. Empty/Null/denied/
unsupported/invalid/overflow results must not invent zero or partial success.
Local client metrics remain local; configured ports/settings are not effective
service state; schema exposure is not access authorization.

Excluded: application `cs.*` business members; entity/selection queries and
CRUD/navigation/serialization; generic SQL/method/formula/path execution; private
logs/stacks/record keys/session storage; credentials/license keys/OTP/key rotation;
UI/windows/forms/menus/printing/Write Pro/View Pro; mail/LDAP/payload transports;
generic compiler/class-store/design introspection, collection/math/JSON/XML/BLOB/
resource manipulation; filesystem changes and recursive scans; arbitrary network
constructors/probes. None becomes an admin endpoint just because it is in the
1,460-command or 528-member catalog.
