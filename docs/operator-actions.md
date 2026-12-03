# Operator action contract (M3, M4)

Operator mode is **off by default**. The catalog (`cli/actions.json`) now holds seven actions, each
enabled only when the host lists it: `operator.noop` (changes nothing), the test actions
`operator.sleep` and `operator.exclusiveSleep` (section 8), the monitor controls
`monitor.cadence` and `monitor.diagnostics` (section 7), and the cache actions
`cache.flush` and `cache.size` (section 9). No other database or server administration exists;
backup, session and process actions are not implemented.

This contract was first written, for the three actions of M3/M4, before the implementation and is the reference for
both the Go CLI (`cli/operator.go`) and the 4D component
(`_DashboardOperator.4dm`). Owner decisions recorded here:

| Decision | Choice |
| --- | --- |
| Operator credential | A second, independent 256-bit operator token minted by the CLI, delivered only to the host's `onStatus` callback as `operatorUrl` |
| Audit location | Host `Logs` folder: `Logs/dashboard/audit.jsonl`, rotated at 1 MiB, 4 files kept |
| Limits | Operator session 15 min idle / 60 min absolute; confirmation 60 s, single use; 1 action in flight; 6 action requests per minute; 30 s action timeout |
| Exercising action | Built-in `operator.noop`, enabled only when the host lists it; two-step browser confirmation |
| M4 controls | Both `monitor.cadence` and `monitor.diagnostics`, each host-listed |
| Cadence values | 2, 5 or 10 s; default 2 s; never faster than the default; resets on restart; 15 s staleness unchanged |
| Cadence approval | Through 4D (validation and audit); Go switches its real ticker only on 4D's in-time `completed` |

## 1. Opt-in and negotiation

- Host code opts in explicitly:
  `start(New object("operator"; New object("actions"; New collection("operator.noop"))))`.
  Without `operator`, the CLI starts with no operator token and every
  `/api/operator/*` route answers 404. Viewer behavior is unchanged either way.
- `operator` accepts only `actions`: a collection of 1..8 unique IDs from the
  closed catalog. Anything else fails `start()`.
- The component passes `--operator-actions <comma list>`. The CLI validates
  each ID against its own closed catalog.
- The CLI's `ready` frame adds `operator: {version: 1, actions: [...]}` and
  `operatorUrl` (`<origin>/#token=<viewer>&operator=<operator token>`). The
  component rejects a `ready` whose operator actions differ from what it
  requested, or whose URL does not match the strict pattern.
- The component's `hello` adds `operator: {version: 1, actions: [...]}`. The CLI
  rejects a hello that declares operator mode it did not enable, omits operator
  mode it did enable, or lists different actions. Protocol 1 refresh frames are
  unchanged and are never reinterpreted as actions.

## 2. Authority

- Authority comes only from the operator token. It is never inferred from the
  viewer cookie, Designer, 4D users/groups, WebAdmin, Data Explorer or Session
  privileges.
- `POST /api/operator/session` with `{"token": "..."}` (constant-time compare)
  creates a per-browser operator session: an `HttpOnly`, `SameSite=Strict`
  cookie scoped to `/api/operator/`, `Secure` under HTTPS. At most 4 sessions;
  15 minutes idle and 60 minutes absolute expiry. The viewer cookie is also
  required.
- The audit **actor** is the first 16 hex digits of SHA-256 of the session ID:
  stable per browser session, not reversible, and not a person's identity.

## 3. Requests

Every operator `POST` needs the viewer cookie, the exact `Origin`, header
`X-Dashboard-Action: operator`, `Content-Type: application/json`, a body of at
most 1024 bytes holding exactly one JSON object, and no unknown fields.

| Route | Body | Effect |
| --- | --- | --- |
| `POST /api/operator/session` | `{"token"}` | Create operator session (no operator cookie needed) |
| `GET /api/operator/status` | — | Enabled actions, generation, this actor's confirmations and recent actions |
| `POST /api/operator/request` | `{"action", "args"}` | Validate, then issue a confirmation (`requested`) |
| `POST /api/operator/confirm` | `{"confirmation", "action", "args"}` | Consume the confirmation; dispatch (`accepted`) |
| `POST /api/operator/cancel` | `{"id"}` | Withdraw a `requested` action (`cancelled`) |
| `POST /api/operator/logout` | `{}` | End this operator session; its confirmations are cancelled |

- Unknown action ID: 400. Catalog action not enabled by the host: 403
  (default deny).
- `operator.noop` args: exactly `{"note": "<1..32 of A-Z a-z 0-9 space _ . ->"}`.
- Rate: at most 6 `request` calls per rolling minute and 4 outstanding
  confirmations; otherwise 429.

## 4. Confirmation

A confirmation binds **actor, action, canonical arguments, epoch, generation
and expiry (60 s)**. It is consumed on the first `confirm` attempt, whether
that attempt succeeds or not. `confirm` fails, and the action becomes
`cancelled` with a reason code, when any of these differ or hold:

| Reason | Condition |
| --- | --- |
| `unknown_confirmation` | Never issued, already used, or withdrawn (no record changes) |
| `wrong_actor` | Another operator session presents it |
| `expired` | Past its expiry |
| `argument_mismatch` | Restated action or canonical arguments differ |
| `stale_target` | Epoch changed, generation advanced, or the stream is stale |
| `busy` | Another action is already in flight |

**Generation** advances whenever an action finishes, times out, or the stream
becomes stale. It does not follow the metric sequence, which advances every
sample. A confirmation issued before another action finished cannot be used.

## 5. Dispatch and states

`requested → accepted → running → completed | failed`, and
`requested → cancelled`.

- `accepted` means the CLI wrote the action frame. **It is not a postcondition.**
- CLI → 4D: `{"protocol":1,"kind":"action","epoch","id","action","args","actor"}`.
  `id` is a fresh 64-hex value; the component rejects a wrong epoch, an
  unknown action, unknown fields, or a duplicate `id`.
- 4D → CLI: `actionState` frames carrying `id`, `state` (`running`,
  `completed` or `failed`) and, when failed, an `error` code (`[a-z_]{1,64}`).
  `completed` may carry only `audit_incomplete`; `running` carries none.
- In flight beyond 30 s → `failed` with `outcome_unknown`, because it may still
  have run. A later result is recorded as `lateState` and never changes the
  state again. Duplicate and late frames for recent IDs (last 32) are ignored;
  frames for unknown IDs are protocol errors.
- No automatic retry. Dispatched actions cannot be cancelled in M3, because
  `operator.noop` is atomic. Interruptible actions must define their own
  cancellation when they are added.
- Refresh and actions use separate pending slots and do not block each other.

## 6. Audit

- The component appends one JSON line per transition it handles (`running`,
  `completed`, `failed`) to `Logs/dashboard/audit.jsonl` in the **host**'s Logs
  folder. When the file reaches 1 MiB it rotates to `audit.1.jsonl` ..
  `audit.3.jsonl`, and the oldest is deleted.
- Record: `{"v":1,"at":<UTC>,"epoch","action","id":<sha256(id) 16 hex>,"actor","args":<sha256(canonical args) 16 hex>,"state"}`.
  No tokens, cookies, nonces, URLs, raw arguments or native payloads.
- **Fail closed:** if the `running` record cannot be written, the action is not
  executed and fails with `audit_unavailable`. If the final record cannot be
  written, the action's state is reported and `audit_incomplete` is added.
- Confirmation lifecycle events (issued, withdrawn, rejected) are not
  audited, because nothing was dispatched to 4D.

## 7. Monitor controls (M4)

| Action | Args | 4D does | Go does on in-time `completed` |
| --- | --- | --- | --- |
| `monitor.cadence` | exactly `{"seconds": 2 \| 5 \| 10}` (integer) | Validates and audits; changes nothing itself | Resets the real sampling ticker (`schedule` in `cli/monitor.go`); result `{seconds, appliedAt}` |
| `monitor.diagnostics` | exactly `{}` | Validates and audits | Snapshots 20 owned counters into the result |

- **Owner approval:** each action must be listed by host code in
  `operator.actions`, is confirmed by an operator, then validated and audited by
  4D before Go applies anything. `accepted` or `running` never applies a change.
  A `failed`, timed-out (`outcome_unknown`) or late completion is never applied.
- **Scheduler:** the Go scheduler samples at the current cadence and runs
  housekeeping (timeouts, staleness, expiry) on its own one-second ticker, so
  slower sampling never delays expiry. The cadence lasts for this CLI run only
  and starts at 2 s. Every allowed value is under the 15-second staleness
  threshold, so freshness rules are unchanged. Cadence cannot go below 2 s, so
  collector caches (60 s encryption and backup reads) are never bypassed.
- **Proof:** operator status carries `cadence: {seconds, since,
  observedIntervalsMs}`: the measured gaps between the last emitted
  scheduled requests, reset at each change. These are measured times, not
  the setting.
- **Diagnostics fields:** `version`, `uptimeSeconds`, `stream`,
  `lastFrameAgeMs`, `cadence`, `scheduledRequests`, `scheduledBusySkips`,
  `refreshResults`, `refreshTimeouts`, `lateRefreshResults`, `viewers`,
  `stdoutQueue`, `stdoutCapacity`, `metrics`, `processes`, `sessions`,
  `operatorSessions`, `pendingConfirmations`, `actionStates`,
  `lateActionFrames`. They contain no URLs, tokens, cookies, epochs, IDs or
  arguments, and are shown only to the operator who requested them.
- **Not offered:** cancelling an owned operation. Both actions complete
  atomically, so no cancellation path exists to test. Also excluded: global
  cache flush or tuning, PID or session termination, restart or shutdown,
  SQL/web lifecycle, license or key operations, and real database operations.

## 8. A0 foundations (admin phase)

See `docs/admin-actions-design.md`. Changes to this contract:

- **One catalog:** `cli/actions.json` is embedded in the CLI, and a byte-identical
  copy is at `component/dashboard/Resources/actions.json`; a test checks both.
  Each entry declares tier, scope, `deadlineMs`, `exclusive`, `progress`,
  `verify` (`none`, `cli` or `native`), approval, transport and argument specs
  (anchored text patterns, or integer enums or ranges). Go and 4D validate
  arguments generically from it, and the action timeout is per entry.
- **Executor:** 4D runs actions on a cooperative worker,
  `Dashboard.admin.<epoch>`, never on `.workers`, which keeps serving the pipe.
  Results return through `_DashboardRelay` to the agent of the same epoch. A
  result for an epoch that has ended is audited as `orphaned` and never sent.
- **Frame fields:** `actionState` may carry `exclusive` (on `running`, and
  required exactly when declared), `progress {phase, percent}` (on `running`,
  only when declared) and `unverified` (on `completed`, exactly when
  `verify:"none"`). The CLI rejects any undeclared field.
- **Exclusive actions** pause scheduled sampling. Viewers see status
  `maintenance`, distinct from `stale`, and history records an anonymous
  maintenance band `{from, to}`. Sampling resumes at the final state or the
  deadline, and a refresh during a pause gets 409.
- **Slow samples:** a refresh that 4D can't collect within 5 s is answered
  `collector_busy`. Only the first sample, or six slow samples in a row, ends
  the instance.
- **Host authority:** the optional `operator.authorize` formula is called on the
  executor with `{action, args, actor, tier}`; it is required for tier B/C. Any
  answer other than `True`, an error, or more than 5 s means `host_denied`,
  which is audited.
- **Transport:** tier B/C requests need TLS or a loopback origin.
- **Test actions:** `operator.sleep` (1–20 s) and `operator.exclusiveSleep`
  (1–10 s, pauses sampling) change nothing. They prove the executor, progress,
  pause and deadlines.
- **Native gate:** `scripts/probe_native.py` runs candidate commands in a
  throwaway tool4d project and reports `passed`, `error`, `crashed` or
  `not_run` per case. A crash keeps a command out of the catalog.

## 9. A1: cache actions (issue #18)

| Action | Tier | Args | Effect | Verify |
| --- | --- | --- | --- | --- |
| `cache.flush` | A | `{}` | `FLUSH CACHE` in its plain form: writes pending changes to disk and keeps the cache. The size and `*` forms are documented as reserved for testing and are never used | `none`: completes as `unverified` |
| `cache.size` | **B** (first tier B action) | `{"sizeMiB": 100..1048576}` | `SET CACHE SIZE`, applied immediately. **Lowering** is always allowed down to 4D's 100 MiB floor. **Raising** is capped at 75% of physical memory and refused otherwise (`cache_size_policy`), with nothing changed | `native`: `Get cache size` must equal the request within 1 MiB, or the action fails `postcondition_unmet` |

- Both have scope `local`: 4D refuses them in remote mode, so listing them on a remote client fails `start()`.
- `cache.size` requires the host's `authorize` formula. Listing it without one fails `start()`, and an action reaching the executor without one is `host_denied`.
- Probe on tool4d 21.1 (no crash): raising is exact, requests below 100 MiB come back as exactly 100 MiB, and `Cache info.maxMem` equals `Get cache size`, so the `cache.maxMem` metric shows the result.
- Not offered: `REFRESH LICENSE`. License operations stay out of scope (owner decision on #18).

## 10. Never

No arbitrary method, formula, SQL, shell, file, PID, session or selector
execution. No action results in SSE: viewers see nothing new. Operator status
is served only to operator sessions and lists only that actor's actions.
