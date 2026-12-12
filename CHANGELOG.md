# Changelog

## [Unreleased]

## [0.84.0] - 2026-12-11

### Added

- ACP `session/set_title`: a new agent session is titled after the conversation's first user message (truncated to 80 chars), when the agent advertises `sessionCapabilities.title`. Set in the background; failures are logged, never fail the turn. deps: `github.com/kfet/acp-kit` v0.54.2 → v0.55.0.

## [0.83.1] - 2026-12-07

### Fixed

- deps: `github.com/kfet/acp-kit` v0.54.0 → v0.54.2: creating two conversation dirs at once no longer fails with "file exists"; a sink wrapped by `TurnLiveness.Wrap` now forwards agent notices (this relay's turn path does not wrap, so it was unaffected; a test now guards it).

## [0.83.0] - 2026-12-07

### Added
- Login preflight: before a conversation gets a new agent session (first message, rebuild, recovery — never per message) the relay asks the agent's ACP `auth/status` via `command.Broker.LoginNeeded`; if the user must sign in, the turn is answered with the login offer and no session is created. Agents without `auth/status`, and pooled hosts (their own agent and sign-in), are unaffected.
- Agent notices (acp-kit notices and stable ACP `notice` updates, e.g. rate-limit retries) now show as the live spinner label during a turn, ⚠️ for warnings/errors; never in the answer, dropped outside a turn. Before, the relay had no `NoticeSink` and dropped them all.
- `!status` shows a "signed in" line when the agent supports `auth/status` (rendered by the acp-kit broker).

### Changed
- acp-kit v0.50.0 → v0.54.0, acp-go-sdk v0.13.5 → v0.20.0: tool-call update fields are read as `acp.Patch` values, `_meta` as `acp.Meta` (status-line `ParseMeta` takes `acp.Meta`). Login waits and paste classification (kit v0.52.4/v0.53.0) come with the broker; poe-acp has no `Poster`, so an out-of-band sign-in is kept back with a note rather than announced.

### Not adopted
- kit v0.51/v0.52 `schedule` budgets and `relaytool` scheduling guidance: poe-acp implements no `command.Scheduler` (one HTTP request per turn, nothing to speak on later).
- kit v0.54 `Logout`: the shared broker does not call the ACP `logout` method (`!logout` stays a passthrough to the agent's `/logout`); a change there belongs in acp-kit `command`, not here.

## [0.82.2] - 2026-11-12

### Changed
- acp-kit v0.50.0; interject now logs a steer the agent refuses (before, the fallback to cancel-and-reprompt was silent).

## [0.82.1] - 2026-11-12

### Changed
- acp-kit v0.49.0 `interject`: verdicts are answer / inform / stop. On fir ≥ 1.53 answer-only is recorded out of the model's view and inform steers the running turn (optional fork note) without cancelling it; other agents keep the next-prompt digest and cancel + re-prompt on inform. The queue verdict is gone.

## [0.82.0] - 2026-11-11

### Added
- Opt-in mid-turn quick replies (`interject: {enabled, min_conf}`, acp-kit v0.48.0 `interject`): a message sent while a turn runs is answered by a session fork whose verdict answers, queues, steers or stops the running turn; falls back to queueing on any fork error.

### Changed
- acp-kit bumped to v0.48.0.

## [0.81.0] - 2026-11-11

### Added
- MCP files tools: inline `send_file` onto the live turn (`command.FilePoster`) and `list_attachments`/`fetch_attachment` over public Poe attachment URLs (`command.DownloadLinker`). No out-of-band uploads: Poe cannot post outside a turn.

### Fixed
- MCP tools (`attach`, relay controls, files) find the conversation under `session_scope: thread_user`: tokens were minted for the hashed cwd name instead of the router key.

### Changed
- acp-kit bumped to v0.45.0.

## [0.80.0] - 2026-10-29

### Added
- Origin `_meta` (`dev.acp-kit.origin/v1`, platform `poe`) on every session/new, load, resume, fork and prompt.
- `session_scope` config: `thread` (default) or `thread_user` (one agent session per conversation and user).
- `cwd_mode` config: `local` (default) or `agent` (opaque placeholder cwd; login commands go to the sender's session).

### Changed
- acp-kit bumped to v0.38.0.

## [0.79.0] - 2026-10-06

### Added
- A branch from an earlier turn forks the source session at that turn's leaf instead of reseeding. Each user turn records the leaf id that the agent reports in the session/prompt response (`_meta.leafId`, fir 1.28.0+).

### Changed
- acp-kit bumped to v0.33.0.

## [0.78.0] - 2026-10-06

### Added
- Poe conversation branches fork the source session (acp-kit `ForkSession`) instead of reseeding from chat text, keeping tool context and the prompt cache. Matches by message_id, else content hash; forks at the leaf only when the branch point is the parent's last turn, else reseeds (per-turn leaf hook ready for fir).

### Changed
- acp-kit bumped to v0.32.0.

## [0.77.0] - 2026-10-02

### Added
- `distro.json`: the defaults shared by every poe-acp bot. `scripts/converge.sh` deep-merges `distro.json` <- the bot's registry file (bot wins; objects merge, arrays replace, `null` unsets; `"managed": false` entries are not merged) before rendering, so a bot file holds only what differs.
- `scripts/check-no-leak.sh`, run by `make all`: fails if any bot-instance identifier from the fleet registry appears in the tracked tree; skipped when the registry is absent.

## [0.76.3] - 2026-10-02

### Changed
- Docs, tests, goldens and fixtures use synthetic bot and host names (bot-a, host-a, example.invalid) instead of real fleet names.

## [0.76.2] - 2026-10-01

### Changed
- `scripts/converge.sh` reads the shared fleet bot registry `~/sync/shared/fleet/bots/` (override `FLEET_BOTS_DIR`) and acts only on `"relay": "poe-acp"` entries; the in-repo `bots/` is gone. Tests use `test/fixtures/bots/`.

## [0.76.1] - 2026-10-01

### Changed
- Bump acp-kit to v0.30.0: no panics in production code, updater survives Homebrew deleting the agent dir, convo nil-outcome crash fixed.

## [0.76.0] - 2026-09-30

### Added
- `!model <query>` resolves fuzzily via acp-kit v0.28.0 (`!m anth/opus55` → `anthropic/claude-opus-5-5`, echoing the full id); ambiguous queries list candidates; `!m` is an alias of `!model`.
- Handled `!model`/`!m` queries log the query and the resolved id (`MODEL conv=… query=… resolved=…`).

### Changed
- Bump acp-kit to v0.28.0.

## [0.75.1] - 2026-09-24

### Changed

- The conversation core now comes from acp-kit v0.24.0's shared `convo`
  package — the sticky `!model` table, the per-session turn queue, turn-scoped
  cancellation, the `!command` intercept and the `!status` / `!relay`
  controller are the same code zulip-acp and slack-acp run. `!status` now also
  shows what the agent reports for the session (context use, cost, last
  activity) and the agent's name and version. No other behaviour change.

## [0.75.0] - 2026-09-18

### Added

- **The `Host` dropdown can now actually move the agent, not just hint at
  placement.** A `hosts[i]` entry may declare its own `agent_cmd` (plus an
  optional `ssh_host`), and the relay then runs a DEDICATED agent process for
  that host, started lazily on the first conversation that picks it. This is
  the only thing that can satisfy "let the user choose which host the agent
  runs on": `fir --mode acp` cannot relocate a running process, so the process
  choice has to be the placement — and a pooled host therefore sends no
  `_meta.host` at all. A conversation is pinned to its host's agent and
  filesystem for its whole life: prompts, cancels, `set_model`, resume,
  release, the per-conversation cwd and attachment staging/fetch-back all go
  to the machine the user picked. Relay-wide surfaces (model catalog and thus
  `parameter_controls`, `!commands`, `!status`, worker-recycle-on-agent-death)
  stay on the default `--agent-cmd` agent; a pooled host with a different
  catalog is not a boot error. A pooled agent that dies is respawned on the
  next conversation and the affected conversations are rebuilt on the
  replacement process (the relay's worker is NOT recycled — that stays the
  default agent's privilege). With no `agent_cmd` configured anywhere,
  behaviour is byte-for-byte the previous single-process relay.


## [0.74.0] - 2026-09-18

### Fixed

- **A release no longer leaves converge installing the previous version.**
  `dist.lock.poe_acp` was a second, hand-maintained copy of this repo's own
  version, and the release flow never bumped it: v0.73.0 shipped while
  converge kept installing 0.72.0 (lock-driven) and the fleet sweep wanted
  0.73.0 (tag-driven), costing a manual `--tot` + commit + full re-converge.
  poe-acp's wanted version is now read from `VERSION`, which the release
  commit bumps in the same step that cuts `vVERSION` — so wanted ≡ latest
  release by construction, with nothing left to forget. `converge.sh` refuses
  to converge to a `VERSION` that has no matching tag locally or on origin.

### Changed

- acp-kit v0.19.1: the `schedule` loopback tool now tells the agent when to
  reach for it. A turn ends when the agent stops writing, and nothing wakes it
  again by itself, so an intention stated in prose never runs. The tool
  description now instructs the agent to schedule the wake-up in the same turn
  it forms the intention — returning to a task, checking a subagent or a job it
  started — and to say what to verify in the prompt text.

- `dist.lock` pins only EXTERNAL deps now (fir, fir-exts); `--tot` no longer
  resolves poe-acp and the `poe_acp` key is gone.

## [0.73.0] - 2026-09-15

### Removed

- **The fleet registry and `converge.sh status` move out of this repo.**
  Three relays that release independently cannot share a desired-state
  lock, and the `.relays` block proved it: it was stale on its first read
  and then had to be bumped three entries at a time purely to stop
  reporting drift that tagging had created. Fleet-wide identity now lives
  in `~/sync/shared/fleet/inventory/`, and the sweep is `fleet.sh status`,
  which resolves each relay's wanted version from `.pin` or its repo's
  latest tag -- so there is nothing to bump and nothing to go stale.
  Removed here: the `status` and `plan-drift` verbs, `dist.lock.relays`
  (and its resolution in `--tot`), the `managed` flag and the two-tier
  guard, and the bot-k / bot-a specs. `converge.sh` is ~290 lines
  smaller and once again does exactly one thing: deploy poe-acp.

### Changed

- `bots/*.json` is now what it always should have been -- deploy payload
  for poe-acp instances only. `dist.lock` still pins poe-acp + fir +
  fir-exts as the bundle converge installs together; it simply no longer
  claims to know anything about the other two relays.

## [0.72.0] - 2026-09-15

### Added

- **`bots/` is now a fleet-wide relay registry, and `converge.sh status`
  sweeps it.** The registry covers all three ACP relays rather than
  poe-acp alone, in two tiers: *managed* instances, which converge can
  `--apply`, and *tracked* ones (slack-acp, zulip-acp), whose drift is
  reported here but whose deploys stay in their own repo. The new
  read-only `status` verb reports every instance's running version
  against `dist.lock`, reads that version from the RUNNING process via
  `/proc/<pid>/exe --version` rather than the on-disk binary, and flags
  any live acp-named unit with no spec as UNREGISTERED. `dist.lock`
  gains a `.relays` section for the tracked relays' wanted versions.

### Fixed

- **`--tot` silently wiped the tracked relays out of `dist.lock`.** The
  selector `(.managed // true) != true` reads as "pick the tracked
  specs", but jq's `//` is a falsy operator, not null-coalescing: for a
  spec with `"managed": false` it evaluates `false // true` to `true`,
  then `true != true` to false. Every tracked spec was skipped, the
  selector matched nothing, and `tot` rewrote the lock with
  `"relays": {}` -- blinding `status` to slack-acp and zulip-acp drift
  the first time it ran. Selection is now by relay name, the same rule
  the converge tier guard already used, with a regression test the old
  expression fails.

### Changed

- `dist.lock` resolved to fir 1.10.0, fir-exts 78398e2, slack-acp 0.7.0
  and zulip-acp 0.29.3. poe-acp stays at 0.71.0, already latest.

## [0.71.0] - 2026-09-09

### Changed

- **The relay no longer runs its own wedge clock.** It kept a private
  `lastWrite` timestamp polled four times a window by a ticker, next to
  its own ceiling-context plumbing, while acp-kit shipped the
  timer-based `client.TurnLiveness` the other two relays use. Stage 1
  aligned the two on the RULE (`client.IsProgress`); this aligns them on
  the MECHANISM, so there is one implementation of "the agent went
  quiet" across all three relays instead of three that drift. Operator
  flags and defaults are unchanged: `-idle-write-timeout` is the
  watcher's no-progress window and `-turn-timeout` its opt-in ceiling.
  The user-facing sentences, with their durations, are unchanged too.
  A wedged turn is now cut ON the window rather than up to a quarter of
  one late, and an absorbed turn stops refreshing its pending marker at
  the cut rather than on the following tick. The window also starts when
  the turn does rather than when the SSE stream is opened, so a
  redrive's wait for an in-flight turn no longer eats into it.

### Added

- The opt-in `-turn-timeout` ceiling now has an end-to-end test proving
  it actually fires, cuts the turn, and names its limit to the user.
  Previously only the branch that CONSTRUCTS the ceiling was covered.

## [0.70.0] - 2026-09-09

### Fixed

- **A wedged turn now tells the user why it stopped.** The idle-write
  backstop was a bare context cancel, indistinguishable from Poe dropping
  the bot-facing connection mid-turn — so the router finalised SILENTLY
  and the user simply watched their answer stop. The cut now carries a
  cause (acp-kit's `client.ErrNoProgress`, or `client.ErrTurnCeiling` for
  the opt-in `-turn-timeout` ceiling) and the stream says what happened.
  A plain cancel still finalises quietly: that one IS the transport drop,
  where the redrive carries the real answer.

- **An agent thinking with `show_thinking` off is no longer cut as
  wedged.** The wedge clock was reset only as a side effect of what the
  router happened to RENDER, so hiding thoughts made a working agent look
  hung — the same agent with `show_thinking` on survived. Progress is now
  classified by `client.IsProgress` on the raw `session/update`, before
  any display filtering.

- **A wedged turn now actually stops the agent.** When the idle-write
  backstop cut a turn the relay only stopped WAITING for it: the
  `session/prompt` request was abandoned and the agent — never told
  anything — kept running its tool. Measured on a sibling relay: files
  written a minute after the relay had given up. Via acp-kit v0.16.2,
  which sends `session/cancel` when a prompt's context is cancelled.
  Proved end-to-end against a real agent subprocess in
  `internal/httpsrv/cancelproof_test.go`.

- **Builtin skills no longer leak a `$TMPDIR` directory per released
  version.** The embedded bundle was extracted under a temp dir keyed to
  its content hash and nothing ever removed the old ones — 11 of them on
  one live host. Extraction now happens under the relay's own state dir
  and prunes both stale generations there and the legacy `$TMPDIR` ones.
  Via acp-kit `skills.LoadBuiltinIn` (v0.14.0).

- **`make publish` no longer released a tag that excluded the notices it
  had just regenerated.** It auto-commits a refreshed
  `THIRD_PARTY_NOTICES.md`, but the tag had already been cut on the
  parent commit, so the published release pointed one commit behind
  `main`. The tag is now moved onto the notices commit when one is made.

### Changed

- The relay shares acp-kit's turn-liveness contract instead of its own
  private copy of the design it donated: `client.IsProgress` is the sole
  classifier for "the agent is working", and cuts are reported with the
  kit's `ErrNoProgress` / `ErrTurnCeiling` causes — the same ones
  slack-acp and zulip-acp classify on.

## [0.69.2] - 2026-09-07

### Fixed

- **`curl … | sh` no longer needs GitHub API quota to find the latest
  release.** The generated `install.sh` resolved `latest` through the REST
  API even with no token, and that limit is 60 requests/hour PER IP — a
  NAT'd fleet spends it between hosts and every later install fails. With
  no token it now reads the tag from the `releases/latest` redirect, which
  costs no quota, falling back to the API when the redirect yields no tag.
  The token path for private repos is unchanged. Via distkit v0.1.4.

- **`poe-acp update` no longer needs GitHub API quota either.** The same
  per-IP limit broke self-update on a NAT'd fleet, with a 403 that reads
  like a permissions error on a public repo — v0.1.4 fixed only the shell
  installer. Anonymously the API is now skipped end to end: a pinned
  `-version` needs no lookup, `latest` comes from the `releases/latest`
  redirect, and the asset and its `checksums.txt` are fetched from the
  download host. Checksum verification and the private-repo token path are
  unchanged. Via distkit v0.1.5.

- **A `VERSION`/`-version` that is not a release tag is refused instead of
  installing something else.** The value was pasted straight into two URL
  paths, so `VERSION=../../other/repo/releases/download/v1` walked out of
  this repo and installed another project's binary — and because
  `checksums.txt` came from the same traversed location it verified against
  itself and printed `checksum ok`. Both `install.sh` and `poe-acp update`
  now validate the tag up front, which also turns a typo into a clear
  message rather than a puzzling 404. Via distkit v0.1.6.

- **A release tag containing a slash no longer resolves to a different
  tag.** `install.sh` reduced the `releases/latest` redirect to its last
  path segment, so a tag like `release/v1` became `v1` — and where a
  separate `v1` tag exists, the wrong binary installed with no error at
  all. Via distkit v0.1.6.

- **`poe-acp update` refuses a dev build again.** Only bare placeholders
  (`dev`, `unknown`, …) counted, so the `-dev` suffix this project actually
  compiles — `v0.1.0-dev` — sailed past the guard, and `update` would have
  renamed a release binary over a developer's own build. Prerelease tags
  (`-rc1`) are real releases and still update. Via distkit v0.1.7.

## [0.69.1] - 2026-09-07

### Fixed

- **A spent GitHub API rate limit no longer looks like a permissions
  error.** Both `install.sh` and `poe-acp update` reported a bare 403 —
  `curl: (22) The requested URL returned error: 403` with no message at
  all, in the installer's case, because it exited on curl's status before
  reaching its own error handler. The unauthenticated limit is per IP
  ADDRESS, so a NAT'd fleet exhausts it between its hosts and then every
  one of them fails with what reads like "you are not allowed". Both paths
  now name the cause and say to set `GITHUB_TOKEN`. Via distkit v0.1.3.

## [0.69.0] - 2026-09-07

### Added

- **Root `install.sh`.** Generated from `install.sh.json` by the shared
  distkit template (`make install.sh`); `make check-installsh` fails the
  build — dev-only, never on a user's machine — when the checked-in copy
  drifts. Handles curl-or-wget, the three 32-bit ARM spellings, sha256
  verification, `BIN_DIR`/`PREFIX`, and a private repo via `GITHUB_TOKEN`.
  Requires distkit v0.1.1, which fixes `installsh.Write` losing the
  executable bit when regenerating over an existing file (found here,
  fixed upstream).

### Fixed

- **README's "Auto-restart on the host (not yet automated)" section** was
  years stale: it told operators to run production bots under `nohup` or
  tmux, when `scripts/converge.sh` has rendered systemd `--user` units and
  launchd plists from `bots/<bot>.json` for a long time.

- **`.gitignore` no longer swallows `internal/dist/`.** The unanchored
  `dist/` entry — meant for goreleaser's root output — matched any
  directory named `dist` at any depth, so a new package would have been
  silently untracked. Anchored to `/dist/` (and `/bin/`).

### Changed

- **`poe-acp update` is now [distkit](https://github.com/kfet/distkit)**;
  `internal/selfupdate` is deleted. Two deliberate behaviour upgrades:
  a Homebrew install is **upgraded, not refused** (the keg is detected
  through symlinks and the fully-qualified formula read from
  `INSTALL_RECEIPT.json`, then `brew update && brew upgrade` runs), and
  every byte — asset payloads included — moves through the GitHub REST
  API with a discovered bearer token (`GITHUB_TOKEN`, `GH_TOKEN`,
  `gh auth token`), so update works against a private repo. Also new:
  `update -check` exits **3** when a release is available, so a timer can
  act without parsing stdout; a dev build is refused rather than having a
  release binary renamed over it; and the download is bounded by a stall
  timeout instead of a total deadline, so a slow link on a Pi no longer
  aborts a large asset mid-transfer. The atomic ETXTBSY-safe swap,
  checksum verification, and the up-front refusal on an install we do not
  own are unchanged. The embedded `update` skill documents `poe-acp update`
  as a supported host-upgrade path for the first time, since it now covers
  brew installs too.

## [0.68.1] - 2026-09-04

### Fixed

- **A remote agent's session cwd and attachments now exist on its own
  host.** With `--agent-cmd "ssh -T <box> fir --mode acp"` the relay was
  creating the per-conversation directory — and staging the prompt's
  attachments — on its OWN disk, then sending that path as
  `session/new.cwd`. The agent takes `cwd` as-is, with no stat and no
  mkdir, so it did not fail: it fell back to `$HOME`. Every conversation
  on the remote box shared one directory, every attachment was missing,
  and nothing on either side reported anything. Set the new
  **`agent_ssh_host`** config key to the machine the agent process runs
  on and the relay provisions the cwd there before acquiring a session —
  before `session/load` and `session/resume` too, not only
  `session/new` — and copies each message's staged attachments across
  before dispatching the prompt. A failure to provision now fails
  session creation loudly with ssh's own stderr quoted, because falling
  through would reproduce exactly the invisible bug this fixes. A failed
  attachment copy degrades that message's `file://` links to their https
  form rather than failing the turn or pointing the agent at nothing.
  Omitted (the default) = the agent is local and behaviour is unchanged.
  Implemented over `acp-kit/remotefs` (ssh/tar, `BatchMode=yes`, argv
  only, bounded timeout) so the sibling relays get the same fix.
  Known limitation: reaping a conversation removes the relay-side
  directory only; the agent-host copy is left in place.
- **Attachments the agent PRODUCES survive the same hop.** A
  `<!--poe-attach path=...-->` directive, and the MCP `attach` tool,
  named a file the agent had just written — on the agent's disk. The
  relay uploaded from its own, so with a remote agent every delivery
  failed. Those files are now fetched back before upload (nothing
  copied, same path, when the agent is local).
- **A conversation id can no longer steer the conv directory.** The id
  arrives in the request and was joined straight into
  `<state-dir>/convs/<id>`; one containing `..` or a separator escaped
  it — and with `agent_ssh_host` set would have done so on a second
  machine. Ordinary ids still map to themselves, so existing directories
  keep resolving; anything path-significant maps to a hash of the id.

## [0.68.0] - 2026-09-02

### Added

- **The status line now names the model.** The provider emoji and a short
  model name render as one unit — `🏛️ opus-4.5` — ahead of mood and plan.
  The short name is derived by the relay from the dispatched model id
  (`acp-kit/statusline.ShortModelName`): `anthropic/claude-opus-4-5-20251001`
  → `opus-4.5`, `openai/gpt-5-codex` → `gpt-5-codex`. The live keepalive
  spinner keeps its `> _…_` form and carries the model too.

### Changed

- **The status line moved from a header to an italic footer.**
  It is appended once at the END of the answer
  (`\n\n_🏛️ opus-4.5 • steady • 2/5_`) instead of being prepended to the
  first chunk. `mood` and `plan` are agent-supplied and normally arrive
  mid-turn, so a header rendered on the first chunk showed a status the
  agent had not published yet; the footer is rendered from the final
  snapshot. It is suppressed on turns that produced no user-visible content
  and on error turns, and it is regenerated (not double-emitted) by the
  redrive replay path. The live keepalive spinner keeps its `> _…_` form and
  gains the model too.
- `router.ChunkSink.SetProviderEmoji(emoji)` widened to
  `SetModelInfo(emoji, model)`, carrying the provider emoji and the short
  model name that render as one segment. The recorded redrive op is
  `opSetModelInfo`.
- acp-kit bumped to v0.10.0 for `statusline.ShortModelName` /
  `statusline.Status.Model`.

## [0.67.0] - 2026-09-01

### Added

- **The relay-control tools from `acp-kit/relaytool` are now exposed on the
  self-hosted `poe` MCP server** (when `poe_mcp` is on), alongside `attach`:
  `status`, `list_models`, `set_model` and `new_session`. They run the same
  code as the corresponding `!commands` — one implementation, two front ends
  — so the two surfaces cannot drift.
- `router.Config.OnTurnEnd`: a per-turn end hook, called once the turn has
  left the queue's in-flight state. It is what makes the loopback's
  `new_session` work: `ResetSession` refuses a busy session, so the reset an
  agent asks for mid-turn is applied after that turn is over rather than
  destroying it.

### Notes

- `post` and the scheduling tools are deliberately **not** advertised here,
  and that is not an omission. poe-acp answers one HTTP request per turn and
  has no channel to speak on once it is over, so the Router implements neither
  `command.Poster` nor `command.Scheduler` and `relaytool` leaves out what the
  relay cannot do. `zulip-acp`, which streams into an editable message,
  implements both.
- Requires `acp-kit` v0.9.1.

## [0.66.0] - 2026-09-01

### Changed

- **`internal/command` moved to `acp-kit/command`.** The chat-command broker —
  the `!login` family and its two-call `_meta.auth.interactive` bridge,
  `!help` / `!status` / `!model` / `!new`, the back-compat aliases, and the
  agent-command passthrough allowlist — is now shared with `zulip-acp` so the
  two relays cannot drift. The user-facing surface is unchanged; the tests
  moved with the code. `router.SessionStatus` and `router.RelayInfo` are now
  aliases for the acp-kit types, so every call site compiles unchanged.
- Command names are matched case-insensitively (`!New` works), and
  `IsCommand` is a `*Broker` method rather than a package function. No
  behaviour change here: acp-kit's `!stop` is gated on a `TurnStopper`
  capability this relay deliberately does not implement, since poe-acp answers
  one HTTP request per turn and has no in-flight turn a later message could
  reach.

## [0.65.1] - 2026-08-31

### Changed

- Release: the Homebrew tap is now pushed over ssh with a write deploy key
  unique to poe-acp, instead of the shared `HOMEBREW_TAP_TOKEN` PAT. Deploy keys
  are repo-scoped and never expire; fine-grained PATs are account-wide and
  cap at a year, so they break silently mid-release. The tap push is now
  skipped, not failed, when `HOMEBREW_TAP_SSH_KEY` is unset.

## [0.65.0] - 2026-08-30

### Changed

- **The Options panel is now a consistent "Show X" family, and all four
  visibility toggles default to OFF.** `Hide thinking output` became
  `Show thinking` with parameter_name `show_thinking` (inverted
  polarity); `Plan` / `Tools` / `Tool details` became `Show plan` /
  `Show tools` / `Show tool details`; `Thinking` became `Thinking
  effort`. `show_plans` and `show_tools` previously defaulted ON —
  a clean chat is now the default and users opt into progress noise per
  chat when they start a longer task. The old `hide_thinking`
  parameter_name is still ACCEPTED on the wire forever (Poe stores
  per-chat parameter values keyed by parameter_name, so chats that
  predate the rename would otherwise silently lose an explicit "show
  thinking" choice) but is never declared and never emitted — and is
  therefore deliberately absent from the reserved-flag escaper, while
  `--show_thinking` is now escaped. An explicit `show_thinking` wins
  when both arrive.
- **Config: `defaults.show_thinking` replaces `defaults.hide_thinking`.**
  Existing configs keep working untouched: `hide_thinking` is still read
  and inverted, with a one-line deprecation warning at boot. Setting
  BOTH keys is now a hard config error rather than silent precedence.

### Fixed

- **`converge.sh` survives a swap that a second SIGHUP supersedes.** A unit
  with a duplicated `ExecReload` (a stale `graceful.conf` drop-in repeating
  what the canonical unit already says — found on bot-c, bot-d and
  bot-e) fires two SIGHUPs per `systemctl reload`, so the worker converge
  watched appear was retired seconds later and the run aborted with "new
  worker did not survive the swap" even though the swap had succeeded. A
  live replacement running the wanted version is now accepted as a
  supersession; only the absence of one is a failure. Converge also warns
  when the loaded unit defines more than one `ExecReload`.
- **`converge.sh` no longer calls a host converged while it still SERVES
  the old binary.** It short-circuited on zero *file* changes, so a bot
  sharing `~/.local/bin/poe-acp` with an already-converged bot on the same
  host never recycled and kept its old worker running indefinitely. The
  running worker's version is now probed before that short-circuit and a
  mismatch forces the recycle. An unreadable version (macOS: no `/proc`)
  is never treated as evidence of staleness; a supervisor left on the old
  image by a graceful swap is not stale — only the workers serve; and one
  worker on the wanted version is enough, since the worker it replaced
  keeps draining its in-flight streams for up to 30 minutes.

## [0.64.0] - 2026-08-30

### Added

- **The absorbed-turn path is now legible at default verbosity.** A
  pre-output client drop is absorbed (turn continues decoupled, answer
  buffered for Poe's redrive), but the whole path logged only at debug —
  off in production — so an incident could not be settled from logs.
  Three always-on lines now cover it: `WARN absorbed pre-output client
  drop` at the latch (with elapsed), `absorbed turn complete` when the
  answer is buffered (with duration), and `redrive served from buffer`
  (promoted from debug) when it is replayed.
- **`RECV` carries `umsg=`, the latest *user* message id.** That is the
  answer-buffer key and is stable across a redrive, unlike `msg=` (the
  per-HTTP-query id, unique on every request — counting duplicates of it
  can never reveal a redrive). `msg=` is unchanged. All redrive lines
  carry `umsg=` too.

## [0.63.0] - 2026-08-29

### Added

- **Reserved `"local"` host value — the agent's own host is selectable
  again.** With any `hosts` list configured, every entry had to be an ssh
  destination, so a bot offering remote hosts made "run right here"
  unreachable: every new conversation was forced onto a remote box. The
  exact, case-sensitive value `"local"` is now reserved and means
  "wherever the agent itself runs" — list it like any other entry
  (`{"value": "local", "name": "host-a (local)"}`), optionally as
  `defaults.host`. It is a relay-side sentinel: when it is the resolved
  host, `session/new` carries no `_meta.host` at all, byte-identical to
  an unconfigured bot, because the agent's own contract for "run here" is
  an absent hint and the literal `"local"` would fail its allowlist.
  Switching to or from it on a live conversation behaves like any other
  host change — the notice, never a torn-down pane. Empty `value` remains
  a config error.

## [0.62.1] - 2026-08-29

### Fixed

- **Absorbed answers now survive a worker swap — and a mid-flight redrive.**
  A pre-output transport drop is absorbed and its answer buffered for the
  Poe redrive, but the buffer was worker-process memory: a `SIGHUP` swap
  retired the worker holding it, so a redrive landing on the new
  generation found nothing and re-ran the whole turn. Completion-time
  persistence alone would not have helped — in the host-c 2026-08-28
  incident the redrive arrived 45s *before* the absorbed turn finished, so
  no answer existed in any worker to hand over. The store therefore
  publishes a *pending marker* at the absorb latch (`<state-dir>/absorbed/`)
  and a redrive that misses the answer waits for the in-flight turn —
  wherever it is running — instead of re-prompting. Take-once across
  generations is a `rename(2)` claim, and holds across the memory/disk
  pair; writes are tmp+rename; torn files are ignored; the directory is
  swept and bounded by total entries. No state dir configured keeps the
  old memory-only behaviour.
- **The pending marker is bounded by turn liveness, not `-answer-ttl`.**
  `-answer-ttl` is how long a *finished* answer waits to be redriven; a
  marker bounds how long a *waiter* should believe the owner is alive,
  which is `-idle-write-timeout` — the same "maximum tolerable silence"
  the owner uses to declare its own turn wedged. Turns legitimately run
  for tens of minutes (cf. `-swap-drain-deadline`), so the owner
  republishes its marker while the turn is demonstrably alive; a wedged or
  killed owner stops refreshing and its marker expires, never pinning a
  waiter.
- **A redrive whose own client disconnects mid-wait no longer duplicates a
  turn that is already running.** It used to fall through and re-prompt on
  the decoupled turn context, invoking the agent a second time — with real
  side effects — for work already in flight. The wait now reports *why* it
  stopped; an abort leaves the owner to finish and buffer its answer for
  the next redrive.
- A state dir that has become unwritable (disk full, quota, perms) now
  surfaces the first write failure once at `WARN` instead of degrading
  silently at debug level.

### Changed

- Supervisor coalesces redundant `SIGHUP` swap requests that arrive while a
  swap is already bringing up its replacement worker, logging
  `SIGHUP: coalesced N redundant swap request(s)`.

## [0.62.0] - 2026-08-29

### Added

- **Agent-process death is now self-healing.** The worker watches the ACP
  agent child (`acp-kit` `AgentProc.Done`/`Err`); an unexpected exit is logged
  as `agent exited unexpectedly: …` and the worker exits so the supervisor's
  existing respawn path rebuilds worker + agent. Previously a dropped agent
  (e.g. an ssh pipe to a flapping host) bricked the bot until a human ran
  `systemctl --user restart` — every turn failed with `write |1: broken pipe`.
- **`agent.restart` config knob** (`{"agent":{"restart":{"enabled":true,
  "max_backoff":"60s"}}}`). Enabled by default; `enabled:false` keeps the
  worker up with a dead agent for debugging, and `max_backoff` caps the
  supervisor's respawn delay.
- `test/agentdeath_integration.sh`: end-to-end proof of the three behaviours
  (respawn after an agent kill, honest user-facing turn, capped backoff
  against an unroutable agent host).

### Fixed

- **A turn that fails because the agent is gone now says so.** The relay used
  to emit only a Poe `error` event, which Poe does not render — the user saw
  an empty reply and the log said `WARN empty turn`. Both the session-create
  and the session/prompt failure paths now emit visible text
  ("the backing agent is not running…") when the agent process has exited.
- **The supervisor no longer dies when a respawn fails.** A worker that cannot
  come up (typically because the agent's remote host is down) used to be
  `log.Fatalf`, killing the whole bot. Respawns now retry on an exponential,
  jittered schedule (1s → `agent.restart.max_backoff`, default 60s) while the
  supervisor keeps the listening socket and stays responsive to signals.

## [0.61.1] - 2026-08-29

### Fixed

- **Agents that cannot release sessions are no longer silent.** A
  `session/release` answered with method-not-found (-32601) now logs a WARN
  once per agent explaining that idle sessions accumulate until the agent is
  restarted; session-not-found (-32001) and other errors stay at debug.

## [0.61.0] - 2026-08-28

### Added

- **`host` parameter control — pick which ssh host a NEW conversation's
  agent session runs on.** A curated `hosts` list in config.json (plus
  optional `defaults.host`) becomes a `Host (new chats)` dropdown; the
  resolved value is attached as `_meta.host` on the ACP `session/new`
  request, which is the entire wire contract with the agent (acp-tmux
  reads it to place the session's tmux pane over ssh). Nothing is
  auto-enumerated — no `~/.ssh/config` parsing — and a `host` parameter
  value outside the configured list is dropped (Poe parameters are
  untrusted, and the value becomes an ssh destination on the agent
  side). The relay still starts exactly ONE agent process; host
  selection is per session, not per process.
  **Create-time only:** changing the dropdown on a live conversation
  does NOT move or tear down the session — that would destroy the
  agent's pane and its context — the relay keeps the session and says
  `_(host takes effect on the next conversation: this one stays on
  `<host>`)_` once per change. With no `hosts` and no `defaults.host`
  configured, behaviour is unchanged: the dropdown is absent, no
  `_meta` is sent on session create, and `--host` in agent output is
  left verbatim (it becomes a reserved flag only for bots that declare
  the control).

### Changed

- acp-kit bumped to v0.6.0 for `client.AgentProc.NewSessionWithMeta`,
  the generic create-time `_meta` passthrough the `host` hint rides on.

## [0.60.1] - 2026-08-27

### Fixed

- **Spinner shows real tool progress.** `toolUpdateLabel` now falls back to the
  `tool_call_update`'s text content (first line, trimmed, whitespace-collapsed,
  ignored beyond 120 runes or for non-text blocks) when the update carries no
  title, so agents that report mid-run progress as content — fir does — no
  longer render a generic spinner label.

### Changed

- Spinner activity label widened from 12 to 36 runes
  (`acp-kit` `statusline.MaxTrailingFieldRunes`, bumped to v0.5.0). It is the
  LAST segment of the status line, so a wider cap cannot push the mood/plan
  header off a narrow screen; worst-case spinner line is 74 runes.

## [0.60.0] - 2026-08-23

### Added

- **Server-side observability for the arrival end of a turn.** A real
  user-visible failure on a Funnel-exposed bot left ZERO server-side
  trace, because the only per-turn line (`FRAMESTATS`) is written at the
  END of a turn — so "Poe never delivered the query" and "we accepted it
  and dropped it" were indistinguishable. Three log sites now close that
  blind spot, chosen for minimum steady-state noise:
  - `RECV conv=… msg=… bytes=…` — written in `httpsrv.ServeHTTP` the
    moment a query is accepted, BEFORE any session or ACP work. Arrival
    proof with conversation identity; always on, ~1 short line per turn.
  - `WARN empty turn: conv=… produced no visible frames …` — replaces
    the `FRAMESTATS` line when a turn produced zero text and zero
    replace frames. Anomaly-only; silent in steady state.
  - `WARN reject: <status> <reason> remote=…` — requests refused before
    the router (bad bearer auth, undecodable body, unknown type).
    Rate-limited to one line per 10s because the endpoint sits on a
    public Tailscale Funnel path; suppressed hits are counted and
    disclosed on the next line that gets through.

## [0.59.1] - 2026-08-23

### Changed

- **`deploy` / `custom-bots` skills: dev bin dirs no longer lead the
  service `PATH`.** The launchd plist template put `~/go/bin` first, so a
  stale dev build there shadowed the managed binary for every
  `poe-acp --version` check while converge — which compares the file it
  manages, not what `PATH` resolves — still reported the bot converged.
  Templates now list the managed install dir first and omit scratch bin
  dirs. `deploy` gains two pitfalls (shadowed binary / lying `--version`;
  shared binary path across co-located bots on one host) and its handoff
  checklist now verifies the absolute `ExecStart` binary plus the running
  worker's `/proc/<pid>/exe`. `bots/bot-f.json` `path_env` fixed to
  match.

## [0.59.0] - 2026-08-22

### Fixed

- **provider-only parameter resolved to the wrong model when
  `pinned_models` was set.** The schema (`paramctl.Build`) saw the
  pinned-ordered list while the runtime path (`httpsrv` →
  `router.ParseOptions`) saw raw agent probe order, so a user who
  touched only the Provider dropdown landed on that provider's first
  raw model instead of the pinned one the UI advertised — the drift
  class 8c7a7e8 fixed, reintroduced through a second list.
  `router.Config` gains a `ModelOrder` hook, wired once in main to
  `config.OrderPinned`, applied inside `Router.AvailableModels` so
  schema `default_value` and the runtime provider fallback resolve
  over the same list.

## [0.58.0] - 2026-08-22

### Added

- `pinned_models` config field: operator-listed model ids are hoisted
  (in the given order) to the top of Poe's parameter-control model
  dropdowns, preserving the agent's ordering for everything else.
  Applied before `paramctl.Build`/`Resolve`, so it flows into the
  serialized settings and schema hash.

## [0.57.0] - 2026-08-22

### Changed

- **BEHAVIOUR CHANGE: `show_tool_details` now defaults to `false`.** The
  built-in fallback `paramctl.DefaultShowToolDetails` flipped from `true` to
  `false`, so a deployment that never sets `defaults.show_tool_details` no
  longer renders each tool call's `content` blocks and terminal result group
  into the answer body. The per-tool_call line from `show_tools` (still on by
  default) remains the durable record of what the agent did; the verbose
  content/result rendering is now opt-in. Restore the old behaviour with
  `"show_tool_details": true` in `defaults`, or per-conversation from the Poe
  Options toggle "Tool details".

## [0.56.0] - 2026-08-19

### Changed

- The coverage gate is now a pinned Go tool dependency (`tool
  github.com/kfet/covgate/cmd/covgate`, v0.1.2) invoked as `go tool covgate`,
  instead of `go run github.com/kfet/covgate/cmd/covgate@v0.1.0` resolved from
  the network on every run. Build tooling only; no runtime change.

### Fixed

- **Selecting a Provider without opening the nested Model dropdown no longer
  silently keeps a model from a different provider.** Poe only sends the
  parameters a user has explicitly touched, so switching Provider arrives as
  `{"provider":"sakana"}` with no `model_sakana` key (the control's
  `default_value` is UI-only). `ParseOptions` now resolves a bare `provider`
  to that provider's advertised default model via the new
  `router.DefaultModelForProvider`, the same function `paramctl.Build` uses
  to fill the dropdown's `default_value`, so the UI promise and the runtime
  choice cannot drift. Unknown providers and an empty model catalog keep the
  previous fall-back-to-defaults behaviour, and a non-empty bare `model`
  still wins.
- An injected empty `"model": ""` parameter no longer blanks out the
  configured default model (nor shadows the provider fallback above) — an
  empty string is not a model. Poe's own UI never sends it, but
  `parameters` is untrusted input other bots can populate.

## [0.55.0] - 2026-08-13

### Changed

- **BEHAVIOUR CHANGE: mobile stream-shaping settings are now the built-in
  defaults.** `defaults.coalesce_ms` defaults to `3000` (was `0` = off),
  `defaults.spinner_animate` defaults to `false` (was `true`), and the
  `--heartbeat-interval` flag defaults to `3s` (was `1500ms`) so keepalives
  land inside the same wake window as text flushes. A deployment that never
  set these keys will now coalesce outbound SSE text on a 3s wall-clock grid
  and stop animating the spinner dots — measurably better on the Poe mobile
  app (frames/turn is the phone's radio-wake count), at the cost of up to 3s
  of extra mid-turn output latency. Restore the old behaviour with
  `"coalesce_ms": 0`, `"spinner_animate": true` and `--heartbeat-interval
  1500ms`. `defaults.coalesce_grid` stays `true`.
- `defaults.coalesce_ms` is now a tri-state `*int`: unset = built-in default
  (3000), explicit `0` = coalescing disabled. Previously a plain `int`, where
  `0` and "unset" were indistinguishable.

## [0.54.0] - 2026-08-09

### Fixed

- **`converge.sh` no longer hard-restarts a host for a binary- or config-only
  change.** It now probes the RUNNING supervisor (pid, `/proc/<pid>/exe
  --version`, worker children, `ExecReload`) and does a graceful drained
  worker swap (`systemctl --user reload` / `launchctl kill SIGHUP`), falling
  back to a hard restart only when the unit/plist changed, the supervisor is
  down, or it predates 0.36.0 — printing the chosen mechanism and the reason,
  in dry run too. After a swap it verifies the supervisor pid did NOT move and
  a NEW worker pid is running the target version, instead of trusting
  `is-active`. Child processes are matched against the poe-acp image
  (`/proc/<pid>/exe`, falling back to `ps -o comm=`) before being counted as
  workers: a pre-0.36.0 relay spawns its ACP agents as direct children, and an
  unfiltered child list would both select the graceful path against a
  supervisor that cannot swap and let a freshly spawned agent pass as "the new
  worker" — reporting success while the old binary kept serving. The new
  worker must also still be alive a moment after the swap.

### Added

- `make test-scripts` runs `test/converge_render.sh` (converge.sh's black-box
  assertions against fake target roots and stubbed supervisors), and `make all`
  now includes it, so the shell tooling is covered by CI too.

### Changed

- Docs that told operators to `restart`/`kickstart -k` for a binary- or
  config-only change (README `Updating`, `poe-acp update -restart-cmd` help,
  `update`/`deploy`/`custom-bots` skills) now recommend the graceful worker
  swap, with the hard path reserved for its actual preconditions.

## [0.53.0] - 2026-08-09

### Fixed

- **Mid-turn session eviction no longer wedges the conversation.** Editing or
  deleting an earlier Poe message while a reply was streaming (and the
  session-not-found recovery path) evicted the live session without checking
  for an in-flight turn: the drain goroutine died, the runner parked forever
  on its end-of-turn ack, and any queued follow-up was shed with its SSE
  stream finalised only by the handler's empty-answer backstop. Eviction is
  now safe mid-turn — queued turns are finalised with a real message, the
  in-flight turn gets `session/cancel` and teardown is deferred until it
  unwinds (bounded by a 60s grace, then forced), and every wait on that path
  is bounded and logged.

- **Cancel is now turn-scoped.** A client disconnect for turn N could issue
  `session/cancel` in the window where N had just ended and N+1 had started,
  killing the follow-up. The router hands each turn a token to its sink and
  the handler cancels via `Router.CancelTurn`, which no-ops unless the token
  is still the live turn. `Router.Cancel` (session-scoped) is unchanged for
  other callers.

- **Session teardown no longer races a just-submitted turn.** The idle check
  and the queue close in `gcOnce` / `ResetSession` were two separate lock
  acquisitions; a turn submitted in the gap (submitters push without holding
  the router lock) was torn down with the session and finalised only by the
  handler's empty-answer backstop. Both paths now use one atomic
  check-and-close and decline the teardown instead.

### Documentation

- Document the **Caddy-fronted SSE keep-alive reuse** failure and its fix. Bots fronted by Caddy (or any pooling TLS proxy) instead of `tailscale funnel` can fail a turn with aiohttp `TransferEncodingError: Not enough data to satisfy transfer length header` when Poe reuses a stale keep-alive socket; fix is `header Connection close` on the site block so Poe reconnects per turn (~10ms/turn TLS-resume cost, SSE streams unaffected). Added to the deploy skill Pitfalls and the design-doc Deployment section. Funnel-fronted bots are not affected.

## [0.52.0] - 2026-08-06

### Added

- **Bot-as-dist-spec + converge.** Each fleet bot is now fully described by
  one declarative spec, `bots/<name>.json` (host, supervisor, server flags,
  relay config, agent, fir extension repos, credential references — never
  secrets). `dist.lock` pins the fleet-wide targets: poe-acp version, fir
  version (released from `kfet/fir-dist`), and fir extension repos by git
  rev. `scripts/converge.sh <bot>` is **the only sanctioned way to touch a
  host**: dry-run by default with a full diff, `--apply` to act, idempotent,
  `.bak-<timestamp>` backups, correct supervisor recycle per platform
  (systemd restart; launchd `bootout` + `bootstrap` when the plist changed —
  never `kickstart -k`, which re-runs the cached job definition).
  `scripts/converge.sh --tot` makes "tot" a verb: resolve latest-of-
  everything ONCE (git ls-remote, no host involvement), rewrite `dist.lock`,
  show what moved, stop — commit and converge are separate, deliberate steps.
  Offline test suite in `test/converge_render.sh` (golden renders for all
  four bots, boolean-flag edge cases, fake-target apply/idempotence via
  `--target-root`). The `deploy`/`update`/`custom-bots` skills now route
  fleet changes through converge.

- **`!skills` passthrough.** `skills` joins the agent-command allowlist, so
  `!skills` now reaches fir's `/skills` (advertised by fir's ACP mode since
  v0.26.0) and shows up in `!help`'s "Agent commands" section. `resume` and
  `continue` remain deliberately denied — the relay owns the
  conversation→session mapping and letting the agent switch sessions
  underneath it would desync that state; the code says so, in place.

### Changed

- **Chat command surface consolidated to five commands.** `!help`,
  `!status`, `!model [filter|id]`, `!new`, `!login [provider|cancel]` is now
  the whole documented surface. `!model` with no argument lists models, an
  argument that exactly matches an available model id switches to it, and
  anything else narrows the list (a filter that matches exactly one model
  still just lists it — no surprise switches). `!login cancel` aborts a
  login in progress. `!status` now renders the relay block (version, uptime,
  agent, active conversations) alongside model/session state, in one compact
  phone-friendly list. Every older spelling — `!models`, `!relay`, `!bot`,
  `!cancel-login`, `!whoami`, `!reset` — still works as an undocumented
  alias, so nothing anyone has already learned breaks.

## [0.51.0] - 2026-08-05

### Changed

- **Tool detail rendering no longer repeats itself.** With `show_tools` +
  `show_tool_details` a single tool call used to render the same text up to
  three times. Three unconditional reductions: the terminal `✓`/`✗` marker
  drops its label when it is adjacent to its own start line (parallel calls or
  intervening text keep the full label); content blocks already shown at start
  time are not repeated in the result group; and a `completed` call with
  nothing left to say emits nothing at all. `failed` always renders. A
  synthetic tool-heavy turn shrank from 1694 to 915 body bytes (-46%), paid on
  every `replace_response` keepalive.

### Fixed

- A terminal `tool_call_update` for a call whose `tool_call` never arrived is
  now gated once-only, like any other call — an echoed update no longer
  renders a second result group.
- Session eviction no longer races a just-finished turn: `Prompt` returning
  now guarantees the queue reports idle, so `gcOnce` cannot skip an
  evictable session (`finishInFlight` moved ahead of the caller's release).

## [0.50.1] - 2026-08-05

### Changed

- **`delegate` skill: spend is now an explicit, deliberate decision.** New
  "Spending is a deliberate choice, never a default" section: pick the
  provider pool consciously (flat subscription first, metered pools only for
  what they uniquely offer), never hand an open-ended autonomous task to a
  top-tier `-pro`/`-max` model, and watch the blast radius of
  long-running + unattended + metered + top tier. Step 3 now says to launch
  spawned agents on **their own** provider/model/advisor config and, when the
  task needs a stronger mind, to instruct them in the brief to escalate to
  their advisor — instead of forcing an expensive model on the whole agent.
  Also: check in early on metered runs, never silently fall through to the
  priciest available key, and state provider/model/why in chat when spending.

## [0.50.0] - 2026-08-05

### Added

- **Battery-aware SSE flush coalescing** (config `defaults.coalesce_ms`,
  default **0 = off**, current behaviour byte-for-byte). Radio energy on the
  phone leg is dominated by how often the modem wakes, not by bytes, and a
  frame every 20–100ms is the worst case: too frequent for LTE/5G cDRX
  micro-sleep, too slow for efficient bulk transfer. When `coalesce_ms > 0`
  the relay buffers outbound `text` and emits at most one frame per period.
  Coalescing here is monotone (Poe cannot relay frames it was never given)
  and the relay→Poe hop is wired, so nothing is traded away. Synthetic
  2000-chunk / 60s answer: **2003 frames → 54 (37×)**. Valid range
  `0..60000`; the first chunk of every turn always goes straight to the
  wire, so Poe's cold-start drop window stays closed even with the
  heartbeat disabled.
- **`defaults.coalesce_grid`** (default **true**): flush on a shared
  wall-clock grid rather than per-stream timers, so several bots on several
  hosts land in the SAME wake window instead of interleaving into a wake
  every 750ms. No coordination protocol — the wall clock is the shared state.
- **`defaults.spinner_animate`** (default **true** = current behaviour):
  set `false` for a static spinner, which lets the new identical-frame
  keepalive dedupe collapse the 1.5s heartbeat down to genuine state changes
  plus a liveness floor (2× the stall threshold, min 10s).
- **`FRAMESTATS conv=… text_frames=… replace_frames=… bytes_out=… dur=…`**
  logged once per turn: frames-per-turn is the direct proxy for phone radio
  wakeups, so the before/after ratio is the radio-wake ratio.

### Changed

- Heartbeat keepalive frames byte-identical to the frame already on screen
  are now skipped (behaviourally invisible — the client would render exactly
  what it is rendering), unless the spinner has been stripped in between or
  the liveness floor has lapsed.

## [0.49.0] - 2026-08-04

### Added

- **`show_tool_details`** (config `defaults.show_tool_details`, Poe Options
  toggle "Tool details", default **true**, requires `show_tools`): tool calls
  now carry their payload into the answer body instead of a bare title. On
  `tool_call` the ACP `content` blocks are rendered as continuation lines of
  the tool line's blockquote — for a remote-exec tool that is the host and the
  full fenced command, which previously never reached the user. `tool_call_update`
  is now correlated by `toolCallId` and, on a TERMINAL status only, emits one
  more group: ``> `✓ <title>` `` / ``> `✗ <title>` `` plus the result text.
  Non-terminal updates stay spinner-only exactly as before.
  Every block is bounded (12 lines / 800 chars, per-line cap, head and tail
  kept, middle replaced by `… N lines elided …`) so a 4000-line test log cannot
  bury the answer on a phone, and framing is enforced: every line is quoted,
  code fences are normalised and balanced (an unbalanced fence gets a synthetic
  closer), stray backticks are neutralised, reserved `--flag` tokens defused.
  `show_tool_details=false` reproduces the previous output byte for byte.

## [0.48.2] - 2026-08-02

### Fixed

- **`make publish` can no longer half-land a release**: the push is now atomic
  (`git push --atomic origin main $(RELEASE_TAG)`) so the branch and tag land
  together or not at all, and a preflight runs first — `git fetch origin`, then
  a loud abort if `origin/main` has moved ahead of local `main`, if the tag
  already exists on origin, or if origin already carries a higher version tag.
  Previously a concurrent release could push the tag while `main` was rejected
  non-fast-forward, orphaning the tag on an unreachable commit. The preflight
  never auto-rebases: a release commit rebased onto a newer release carries a
  stale version number, so it aborts and tells you to re-cut instead.

## [0.48.1] - 2026-08-02

### Fixed

- **Graceful abandon on a force-cut drain**: a worker whose drain deadline
  expires now seals each still-in-flight SSE stream at the protocol level —
  an `error` event carrying `allow_retry` plus the terminal `done` — before
  `srv.Close()` truncates it. Poe sees a well-formed terminal error instead
  of a cut connection and may redrive the same `message_id` against the new
  worker, which resumes the same session by conversation cwd. The seal is
  idempotent with the handler's finalization backstop (never a double `done`)
  and bounded so a stalled reader cannot wedge the drain.

## [0.48.0] - 2026-08-02

### Added

- **`-swap-drain-deadline`** (default 30m): the drain bound for a worker
  retired by a SIGHUP swap, separate from `-drain-deadline` (45s, service
  stop). The supervisor tells each retiring worker which contract applies by
  writing a one-line drain order to that worker's private control pipe
  (`POE_ACP_CONTROL_FD`) immediately before the SIGTERM — the worker never
  infers it. No order means stop semantics, so a SIGTERM straight from systemd
  and a worker running outside a supervisor both keep the conservative bound.
  The force-close WARN line names the flag worth raising.

### Fixed

- **A `reload` (SIGHUP worker swap) no longer force-closes healthy
  long-running turns after 45s.** One constant, `-drain-deadline`, governed two
  different contracts: a service STOP (externally bounded by systemd's
  `TimeoutStopSec=90s`) and a worker SWAP (nothing external waiting — the
  supervisor survives and the new worker is already serving). A `systemctl
  --user reload` landing on a 42-minute agent turn therefore cut the in-flight
  SSE stream and Poe showed the user a red *"Internal error / peer disconnected
  before response"*. Swap drains now use `-swap-drain-deadline` (30m, a leak
  backstop rather than a working bound — `-idle-write-timeout` is what reaps a
  genuinely wedged turn), and the supervisor escalates a swapped-out worker at
  `swap-drain-deadline + RetireGrace`. The stop chain is unchanged at 45s.
- **The parent-liveness pipe no longer leaks into spawned agent processes.**
  `ExtraFiles` hands the worker its inherited fds with `O_CLOEXEC` cleared, so
  every agent the worker spawned inherited the death-pipe read end; it is now
  re-armed as close-on-exec (as is the new control pipe).
- **Eliminate a flaky data race on the `internal/httpsrv` test seams.** The
  disconnect-watch / watchIdle / heartbeat goroutines can outlive their test
  (the turn is decoupled from the request ctx), so package-global test seams
  (`fastCancelThreshold` and the `absorbDecidedHook` / `idleWriteCancelHook` /
  `heartbeatTickHook` hooks) were read by one test's leaked goroutine while a
  later test wrote them — a rare race that only surfaced under full parallel
  suite load. Made all four per-instance (`Handler` fields; the tick hook is
  threaded through `newSink`), removing the shared-state entirely so each test
  owns its own values.

## [0.47.0] - 2026-08-02

### Security

- **Scrub the relay's own inbound secrets from the spawned agent's
  environment.** The ACP agent is driven by text from arbitrary Poe users, not
  the operator; it must never inherit the Poe bearer secret (the resolved
  `--access-key-env` var, default `POEACP_ACCESS_KEY`) or `ADMIN_TOKEN`, which
  would let it impersonate the relay or trigger worker swaps. Declared on the
  acp-kit `client.Config` (bumped to v0.4.0) by name and by literal value, so a
  copy exported under a bespoke name is caught too. Provider credentials the
  agent legitimately needs (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `POE_API_KEY`)
  pass through untouched. The declaration lives in `internal/agentcfg` under the
  100% coverage gate so the wiring cannot silently regress.


## [0.46.1] - 2026-08-01

### Changed

- **`delegate-remote` skill reframed and renamed to `delegate`.** The value of
  handing work to an independent agent is not remote-specific — it holds on the
  relay host too. A fresh agent brings its own context and can run a different
  model; the relay brings judgement and steering, and that pairing beats the
  same model grinding the task out inline. The skill now leads with delegation
  plus active steering (check in, correct early, push back on premature
  victory), with host selection as one step among many rather than the premise.

## [0.46.0] - 2026-08-01

### Added

- **`delegate-remote` builtin skill.** Nontrivial work on another host —
  building a project, fixing a suite, implementing a change — should be
  handed to a coding agent running on that host, not hand-driven command
  by command over ssh from the relay session. The skill states the rule,
  where the line sits between hand-driving and delegating, and the launch
  detached / poll / verify loop the relay owns.

## [0.45.0] - 2026-07-29

### Added

- **Mid-turn progress: durable tool-call lines and a live plan
  checklist.** A long tool-heavy turn used to show nothing but an
  animated spinner and then a wall of text: `tool_call` updates only
  relabelled the transient spinner, and `plan` updates were dropped
  outright. Now each `tool_call` leaves a durable one-line blockquote in
  the answer (`` > `🔧 go test ./...` ``), and the agent's latest plan
  renders as a checklist inside the transient keepalive frame under the
  spinner — replaced on every revision, wiped when the answer lands, and
  capped at 8 entries so it can't bloat the frames it rides on.
  `tool_call_update` stays spinner-only (far too chatty otherwise).
- **`show_plans` / `show_tools` knobs** — new config defaults and Poe
  Options toggles ("Plan" / "Tools"), both `true`, wired end to end like
  `hide_thinking`: config default → Options panel → per-turn override →
  router. Turning either off restores the previous silent behaviour
  exactly.

### Changed

- **A tool line counts as user-visible output, which narrows the
  absorb-and-redrive window on tool-using turns.** The gated-cancel path
  treats a client disconnect after the first output as a real user Stop
  (forward `session/cancel`) and a disconnect before it as a transport
  drop (absorb the turn, buffer the answer for Poe's redrive). With
  `show_tools` on, the first `tool_call` now flips that discriminator
  seconds into a turn instead of whenever the agent's first prose lands.
  Deliberate: once the user has seen output, a drop is far more likely a
  Stop than a glitch. Set `show_tools: false` to restore the old window.

## [0.44.1] - 2026-07-28

### Fixed

- **A `SIGHUP` sent to a worker no longer kills it (and its in-flight
  streams).** `/healthz` reports the *worker* pid, so an operator
  reloading with `kill -HUP <that pid>` hit Go's default SIGHUP
  disposition — instant process death, every streaming turn dropped. The
  worker now forwards the request to its supervisor, which performs the
  normal drained swap; all worker→supervisor signalling goes through the
  single guarded `supervisor.SignalSupervisor` helper (also used by
  readiness and `/admin/reexec`), so the "never signal pid ≤ 1" guard
  exists once. Caught by `test/graceful_integration.sh` TEST A, which now
  passes for the first time.

- **Worker drain is no longer unbounded — stale worker generations can no
  longer pile up across reloads.** A worker that received SIGTERM waited
  forever for its in-flight SSE streams, on the assumption that the
  per-stream idle-write backstop always clears a wedge. It does not: a
  handler can wedge in a way the idle clock never observes, so
  `Server.Shutdown` never returned and every `systemctl reload` leaked a
  live worker (plus its agent children) — five generations were found
  alive after 17 days in production, until systemd's `TimeoutStopSec=90s`
  SIGKILLed the whole control group. Drain is now bounded by the new
  `-drain-deadline` flag (default 45s): at the deadline the worker
  force-closes what is left, logs each abandoned stream
  (conv/user/message/age) from a new in-flight registry, and exits — with
  a `ForceExitAfter` backstop so wedged post-drain cleanup cannot hang it
  either. The supervisor escalates in step: it retires a worker with
  SIGTERM, SIGKILLs it `drain-deadline + 15s` later if it still has not
  exited, tracks retiring generations so a pileup is visible in the log,
  and SIGKILLs any straggler at shutdown so no worker outlives its
  supervisor. Escalation kills the worker's whole process group (each
  worker gets its own via `Setpgid`), so its agent children are reclaimed
  instead of being reparented to init — they were part of the observed
  pileup. A worker that never signals readiness is now retired the same
  way rather than abandoned. Graceful semantics below the deadline are
  unchanged: zero-downtime swap, no refusal window, in-flight streams
  complete undisturbed, idle-write backstop untouched as the inner net.

## [0.44.0] - 2026-07-27

### Added

- **Transport contract clause 4, "Operating on yourself".** Clause 3 tells the
  agent to launch long-running work DETACHED "on the target host"; agents were
  over-generalising that to the relay itself and composing delayed, `setsid`-
  detached restart ceremonies (`setsid bash -c 'sleep 8; systemctl --user
  restart ...' &`) rather than just restarting. Nothing in the always-present
  contract covered self-directed operations, so the nearest-shaped rule got
  forced to fit. Clause 4 states the fact that dissolves the anxiety:
  conversations are on disk and resume, only the in-flight reply is lost, and
  Poe redrives it — so restart/reload/binary-swap are ordinary inline actions.

### Changed

- **Transport contract prose moved from a Go raw string literal into embedded
  markdown** (`internal/router/contract.md`, `internal/router/attach-contract.md`,
  via `go:embed`). Injection is unchanged: still compiled into the binary, still
  prepended UNCONDITIONALLY to every session's system prompt, still asserted by
  `system_prompt_test.go`, still not host-overridable — it is an invariant, not a
  trigger-gated skill. Only the authoring surface changed: the prose is now
  editable as markdown, so the attachment clause no longer has to splice
  backticks with `+ "`" +` concatenation.
- **`update` skill now triggers on plain restarts, not just version upgrades.**
  Its description gated on "update to the latest released version", so an agent
  asked merely to *restart a bot* never loaded it — and the correct guidance
  ("never schedule a delayed reloader", "Poe retries and the conversation
  redrives from transcript, so nothing is lost") sat unread. Description widened
  to cover restart/reload, with the inline-restart rule stated up front.

### Fixed

- **`update` skill: corrected the claim that a detached restart survives.** Under
  systemd the unit's default `KillMode=control-group` tears down the whole
  cgroup, and `setsid` escapes only the process *group*, not the cgroup — a
  detached restart command sits inside its own blast radius and is killed. It
  appears to work only because `systemctl` hands the job to systemd over D-Bus
  before being killed. Documented as an explicit pitfall.

## [0.43.0] - 2026-07-26

### Added

- **Reaction events are persisted to `<StateDir>/reactions.jsonl`.** Each
  👍/👎 append/remove writes one JSON line (`ts`, `conv_id`, `user_id`,
  `message_id`, `reaction`, `action`) before the reaction turn is queued,
  so the only human quality label the relay sees survives a failed
  session create or a shed queue. Best-effort: IO errors are logged, never
  surfaced to the caller.

## [0.42.0] - 2026-07-25

### Added

- **Transport contract now tells the agent to persist through failed
  tool results.** A new facet in the relay/transport clause prepended to
  every system prompt: an empty, errored, or timed-out tool result is a
  failed step, not a terminus — retry or fall back (poll manually if a
  blocking wait/poll helper fails), and at minimum report current state
  before yielding. Because the user reaches the agent only as the reply
  to their own turn, ending early strands them; long-running background
  work should run detached (tmux/setsid) so a turn failure kills only the
  reporting, not the work.

## [0.41.1] - 2026-07-16

### Fixed

- **Turns no longer hang open ("Stop" button never clears) after a
  mid-turn stall.** On long, tool-heavy turns the full response could
  render on the Poe client while the turn never ended: the terminal
  `done` event was never sent and the HTTP response never closed. Root
  cause: the mid-turn keepalive heartbeat performed its blocking SSE
  `replace_response` write *while holding* `orderedWriter.mu`. When the
  client stopped reading (TCP backpressure after a real Stop, or Poe's
  pre-`done` timeout), that write blocked with the lock held, so the
  terminal `userDone()` and every state read wedged on `mu` forever —
  `Router.Prompt` never returned and the stream never sealed. Two coupled
  fixes:
  - **Never hold the state lock across a wire write.** `orderedWriter`
    now uses a separate `writeMu` to serialize the actual SSE writes
    (preserving wire order) while `mu` guards mutable state only and is
    never held across a write. `userDone` seals the stream (`closed=true`)
    under `mu` *before* it touches `writeMu`, so finalization is
    instantaneous even when the heartbeat is mid-write.
  - **SSE write deadline.** Every SSE wire write now arms a per-write
    connection deadline (`http.ResponseController.SetWriteDeadline`, new
    `--sse-write-timeout`, default 30s) so a dead/stalled reader can no
    longer wedge a write — and therefore the terminal `done` — forever.
    A blocked write fails after the window; heartbeat frames swallow the
    error and `userDone` still seals the stream, so the turn always
    finalizes and the HTTP response always closes. `handleQuery` also
    seals via an idempotent `userDone` backstop after `Prompt` returns.

## [0.41.0] - 2026-07-15

### Fixed

- **Long, tool-heavy turns are no longer idle-dropped by Poe.** The SSE
  keepalive spinner previously self-disarmed at the first user-visible
  write, so during a subsequent long-blocking tool call (`wait`, slow
  `bash`/ssh) the stream went content-silent for minutes — Poe drops the
  bot connection on content-starvation, poe-acp read the drop as a user
  Stop and cancelled the turn, aborting the in-flight model request with
  `context canceled` and producing an empty error turn. Two coupled fixes:
  - **Mid-turn re-armable spinner (Solution A):** the keepalive now runs
    the whole turn. `orderedWriter` accumulates the emitted answer and,
    when the stream goes output-idle past a stall threshold, re-arms the
    spinner via `replace_response` (`acc + status line`), preserving the
    text so far and animating a transient status line below it; the next
    real chunk strips it back to `acc`. A hybrid keeps the cheap `text`
    fast-path on the normal streaming path — replace-mode is entered only
    during a detected stall. New `--stall-threshold` flag (default 8s).
  - **tool_call liveness (Solution B):** ACP `tool_call`/`tool_call_update`
    session/updates now reset the wedge idle clock (a legitimately long
    tool is progress, not a hang) and set the transient spinner label to
    the running tool. They never mark real output or emit body text, so
    Poe's content-starvation keepalive is still satisfied only by the
    spinner. A genuinely hung agent (no text AND no tool activity) still
    trips `--idle-write-timeout`.

  Note: with mid-turn keepalive preventing the content-starvation drop,
  the disconnect watcher's gated cancel (post-output client disconnect →
  `Router.Cancel`) fires far more rarely; it is left unchanged in this
  change (a genuine post-output disconnect is still a real Stop).

## [0.40.0] - 2026-07-06

### Removed

- **Removed the dead `suggest` tool.** Poe deprecated suggested replies platform-wide: per the official Poe protocol specification, the `suggested_reply` SSE event *"is ignored if emitted"* and the `meta.suggested_replies` field *"is ignored"*. The `suggest` MCP tool shipped in v0.38.0 (and the v0.38.1 defer-flush + v0.38.2 meta-gate follow-ups) therefore could never render chips — verified by capturing the byte-correct SSE on the wire and observing Poe discard it. Keeping the tool only misled the agent into offering phantom follow-ups. Removed the `suggest` tool registration, `router.SuggestActive`, `SSEWriter.SuggestedReply`, `ChunkSink.SuggestedReply`, the orderedWriter end-of-turn buffer, and reverted `SSEWriter.Meta()` to `{content_type:text/markdown}`. The `attach` tool, the client-cancel fix (v0.38.0), and the mcphost refactor (v0.39.0) are unaffected. Lesson recorded: for Poe wire behaviour the **protocol spec** is authoritative, not the fastapi-poe library (which still ships the deprecated `is_suggested_reply` API).

## [0.39.0] - 2026-07-06

### Changed

- Refactor: MCP backchannel (attach/suggest) now built on
  `acp-kit/mcphost` v0.3.0; `internal/mcpattach` removed, Poe glue in
  `internal/poemcp`. Wire/behavior unchanged.
- The self-hosted `poe` MCP backchannel (attach + suggest) now runs on the
  generic `acp-kit/mcphost` package instead of the in-tree `internal/mcpattach`.
  Wire behaviour is byte-identical: same `mcp-serve`/`mcp-attach` subcommands,
  same `mcp.sock` socket, same `POEACP_MCP_*` env vars, same token-preamble
  framing, same `poe_mcp`/`--enable-mcp-attach` gating. Poe-specific tool
  names, schemas, and router glue move to `internal/poemcp`; `internal/mcpattach`
  is deleted.

## [0.38.2] - 2026-07-06

### Fixed

- **Suggested-reply chips finally render — the `meta` event now enables them.** The real gate for Poe rendering `suggested_reply` chips is the turn-opening `meta` event's `suggested_replies` field (fastapi-poe `meta_event`, wire default `false`). poe-acp emitted `meta` as just `{"content_type":"text/markdown"}`, so Poe treated suggested replies as disabled and **silently discarded every chip event** — regardless of ordering or timing. `SSEWriter.Meta()` now emits the full fastapi-poe meta shape with `suggested_replies:true` (plus `linkify:true`, `refetch_settings:false`). Per the fastapi-poe source this flag is a pure *enable* (no auto-generation), so advertising it every turn is harmless — chips appear only when the agent actually posts them via the `suggest` tool. This is the true root cause behind v0.38.0/v0.38.1's non-rendering chips; the earlier deferred-flush ordering fix (v0.38.1) is retained as correct-but-insufficient on its own.

## [0.38.1] - 2026-07-03

### Fixed

- **Suggested-reply chips now actually render.** v0.38.0 emitted the Poe `suggested_reply` SSE event the instant the agent's `suggest` tool-call landed — i.e. mid-stream, often before the reply text. Poe only renders chips that arrive at the very end of the turn (after all content, immediately before `done`); emitted early they are **silently discarded** (no error, no chips). poe-acp now **buffers** suggested replies for the turn and **flushes them in `userDone`**, right before the `done` event, regardless of when `suggest` was called. This also makes them survive the cold-start redrive: buffered-and-deferred chips ride the resume replay buffer instead of being lost on a dropped connection. `internal/httpsrv` orderedWriter gains `pendingSuggested`; ordering (text < suggested_reply < done) is asserted even when `suggest` is called before any text.

### Changed

- **`refresh-models` skill now documents the seamless graceful `reload` as the preferred way to re-probe the agent's model catalog**, instead of a hard `restart`. Since 0.36.0 the catalog probe and the Poe settings-cache push live in every worker's startup path, so a drained worker swap (`systemctl --user reload` / `launchctl kill SIGHUP` / `POST /admin/reexec`) forks a fresh worker that re-loads `config.json`, re-probes the agent, and re-pushes settings — with the supervisor PID stable and live conversations never dropped. `restart` is retained only as the pre-0.36.0 fallback. Also adds a process-tree verification recipe for hosts with no persistent user journal (new worker PID under a stable supervisor, each worker parenting its own fresh agent) and corrects the unit name to `poe-acp-<bot>`. Doc-only; no code change (the seamless re-probe already worked — the skill was steering operators to the disruptive path).

## [0.38.0] - 2026-07-03

### Added

- **Suggested-reply chips — the agent can now post tappable follow-ups (e.g. Yes / No / Tell me more) under its reply.** The self-hosted MCP server (renamed `poe`, since it is now a generic path for pushing things into the live Poe reply) gains a second tool, `suggest(replies)`, alongside `attach`. On call it rides the same token-authenticated unix-socket → active-turn plumbing as attachments and emits Poe `suggested_reply` events on the in-flight turn; tapping a chip sends that exact text as the user's next message. `router.SuggestActive` trims/drops empty replies and caps them (≤5 chips, ≤64 runes each). Agent guidance lives in the tool description (2–4 short chips, once, right before finishing) — no skill needed. Buffered turns replay chips on redrive. The tool is exposed only when the MCP server is enabled.

### Changed

- **The self-hosted MCP feature is now enabled per-bot via config `poe_mcp: true`** (in `config.json`) instead of only the `--enable-mcp-attach` CLI flag, which is retained as a deprecated alias (effective = flag OR config). The MCP server advertised to the agent is renamed `poe-attach` → `poe` (tools `mcp__poe__attach`, `mcp__poe__suggest`); the spawned subcommand `mcp-attach` → `mcp-serve` (old name still accepted); `serverInfo.name` → `poe-acp`; socket file → `mcp.sock`. Existing flag-based deployments keep working unchanged.

### Fixed

- **No spurious "first response failed" when Poe drops the bot connection mid-turn.** On a cold-start turn Poe frequently opens the bot HTTP connection, then abandons it ~10–15ms in and redrives (an upstream race we cannot stop). On the abandoned attempt the request context is cancelled and `Agent.Prompt` returns `context.Canceled` — often wrapped by the agent as JSON-RPC `-32800` "Request cancelled". `router.runOneTurn` was translating that into a user-facing `event: error` (`user_caused_error`), which Poe rendered to the user as a failed first response before the redrive silently delivered the real answer ("fails then works"). The error emit is now guarded by `ctx.Err()!=nil`: on client-driven cancellation the turn is finalised quietly (`Done` only) and the redrive carries the answer cleanly. Explicit user cancellation is unaffected (it flows through `Agent.Cancel` → `StopReasonCancelled` → `_(cancelled)_`, a different path), and genuine agent-side errors — which occur without a cancelled request context — still surface as before. Adds `TestRouter_ClientCancelSuppressesErrorEvent` (verified to fail without the guard).

## [0.37.0] - 2026-06-22

### Changed

- **No absolute turn timeout by default — an actively-progressing turn is never cut.** `--turn-timeout` now defaults to `0` (off): a prompt turn has no wall-clock ceiling and is bounded *solely* by the progress-resetting `--idle-write-timeout` (2m) backstop. While the agent keeps producing user-visible output the turn runs as long as it needs; only a genuinely *wedged* turn (no output within the idle window) is cancelled. Previously a hard 5m ceiling (`context deadline exceeded`, JSON-RPC `-32603`) guillotined long-but-active turns — e.g. a multi-step investigation doing many slow tool calls — regardless of steady progress. The absolute cap is now opt-in (`--turn-timeout >0`) for operators who deliberately want a hard upper bound irrespective of progress; it is not a wedge guard (that is `--idle-write-timeout`'s job). `internal/httpsrv`: `Config.TurnTimeout<=0` skips the `context.WithTimeout` wrapper entirely (plain `WithCancel`), so the idle backstop's `cancelTurn` is the only cancellation path.

### Fixed

- **Pre-output content-starvation on new conversations.** On a fresh conversation Poe opened the bot HTTP connection, received only the SSE preamble + `meta` (a non-content event), and dropped the connection ~13ms in — sometimes surfacing an aiohttp `TransferEncodingError` and giving up instead of redriving. Root cause: the first real *content* SSE event (a heartbeat-driven `replace_response` spinner frame) was not emitted until the heartbeat ticker's first tick at `t = HeartbeatInterval` (default 1500ms), leaving a 0–1500ms window in which Poe saw no content event. The heartbeat now emits tick #0 **immediately** (the loop condition's first evaluation, at t≈0), so a real content frame lands within milliseconds of `meta` and closes the starvation window; subsequent frames keep the ticker cadence. The Tailscale-Funnel preamble is unchanged — it could not fix the Caddy path where all bytes already reach Poe instantly. Adds an e2e regression guard (`firstframe_test.go`) asserting the first content frame arrives far below one heartbeat interval.

## [0.36.0] - 2026-06-21

### Changed

- **Graceful restart is now a master/worker supervisor shim** (replaces the v0.34.0 two-process re-exec and the v0.35.0 systemd MAINPID handshake). The process the init system tracks is now a tiny **supervisor S** that binds the listen socket once and **never exits during an upgrade**; it forks **worker** processes (detected by `POE_ACP_WORKER_FD`) that recover the inherited listener and run all the relay logic. A `SIGHUP` to S (systemd `ExecReload`, `launchctl kill SIGHUP`, or `POST /admin/reexec`) forks a new worker on the new binary, lets it start accepting, then drains the old worker's in-flight Poe SSE streams to completion before it exits — full drain, zero refusal, **identical and safe on both systemd and launchd**. New `internal/supervisor/` package (transport-generic fd-owning master + worker fork/drain/reap/self-reexec, unix-only); Poe SSE drain semantics stay in `internal/httpsrv`. A rare supervisor self-upgrade (`SIGUSR2` / `?scope=supervisor`) re-execs S in place while quiescent. Each worker holds a parent-liveness pipe to S and exits if S dies, freeing the socket. Design: `docs/graceful-restart-design.md` (rewritten).

### Fixed

- **launchd graceful restart now works.** Under the pre-0.36.0 "server-is-PID" model, a `SIGHUP` re-exec self-exited; launchd's `KeepAlive` then relaunched the job, which cold-bound the port and hit `EADDRINUSE` because the surviving drainer still held the socket — a crash-loop. The skills shipped a **false claim** that "launchd has no such trap; SIGHUP re-exec is always safe there." With the stable supervisor S, `EADDRINUSE`-on-relaunch is structurally impossible on any OS. The false doc claim has been removed and the deploy/update skills corrected.

### Removed

- **Retired the v0.35.0 systemd `MAINPID` handshake and `NotifyAccess=all` requirement.** With a stable supervisor `MainPID`, systemd never needs to adopt a successor. S still sends `READY=1` once its first worker is serving (`Type=notify` ordering retained); `sdnotify.ReadyMainPID` and the `internal/graceful` package are removed. **First cutover onto 0.36.0 must be a plain restart** (`systemctl --user restart` / `launchctl kickstart -k`) because the running ≤ 0.35.0 binary cannot perform a shim swap; SIGHUP/reload are seamless worker swaps thereafter.

## [0.35.0] - 2026-06-20

### Fixed

- **Graceful restart bricked the service under systemd.** v0.34.0's zero-downtime restart was correct at the process level but caused a permanent outage under systemd (`bot-e` on host-e, 2026-06-20): systemd tracks the original parent as `MainPID`, so when the parent drained and exited 0 after a `systemctl reload`, systemd considered the service stopped, tore down the cgroup, killed the freshly-promoted child, and (clean exit) did not trigger `Restart=on-failure` — leaving the unit `inactive (dead)`. Fix: new `internal/sdnotify/` implements the `sd_notify(3)` `MAINPID` handshake (no new dependency — writes datagrams to `$NOTIFY_SOCKET` directly, abstract-`@` aware, no-op when unset). On a graceful re-exec the child now sends `MAINPID=<child>\nREADY=1` to systemd *before* signalling the parent to drain, so systemd re-targets `MainPID` onto the successor and never reaps it. A normal (cold) start sends `READY=1` once listening. Requires the unit to be `Type=notify` with `NotifyAccess=all` (deploy skill updated). The first cutover onto a fixed binary must still be a `restart` (the old running binary drives the handoff); subsequent `reload`s are seamless.

## [0.34.0] - 2026-06-20

### Added

- **Graceful zero-downtime restart.** A binary upgrade no longer drops in-flight Poe SSE replies or refuses new connections during the swap. On `SIGHUP` (systemd `ExecReload=/bin/kill -HUP $MAINPID`, or `launchctl kill SIGHUP …`) or `POST /admin/reexec` (gated by `ADMIN_TOKEN`), the relay re-execs in place: the parent hands its listening socket fd to the child, the child takes new connections, and the parent drains its already-accepted streams to natural completion (or caller-cancel) before exiting. Zero `ECONNREFUSED`, zero mid-stream truncation. New `internal/graceful/` package (generic fd-handoff/process-swap, unix-only); Poe-specific SSE drain stays in `internal/httpsrv`. Design: `docs/graceful-restart-design.md` (now implemented).
- **Per-stream idle-write backstop** (`--idle-write-timeout`, default 2m). The only force-kill path during a drain: a wedged turn (agent hung, no output, client still connected) is cancelled after the window so it cannot stall a restart forever; heartbeat keepalives do not reset it, and every other in-flight stream keeps draining.
- `POST /admin/reexec` admin trigger and `--idle-write-timeout` flag.

## [0.33.0] - 2026-06-20

### Fixed

- **"Fast client disconnect" at ~15ms killed nearly every turn.** Poe dropped the bot-facing HTTP connection ~11–18ms after it arrived — before any response bytes reached it — and showed the user a red error card. Root cause: the small initial SSE `meta` event was being held in an intermediary proxy's (Tailscale Funnel) response buffer and never forwarded to Poe during the ~400ms session resume, so Poe saw no first byte and abandoned the connection. Two changes:
  - **Padded SSE preamble + `X-Accel-Buffering: no`** (`poeproto`). The relay now flushes a ~2KB SSE comment frame (ignored by clients) the instant the request is accepted, before any session work, and sets `X-Accel-Buffering: no` on the response — forcing any buffering proxy to forward first bytes to Poe immediately.
  - **Verified graceful reseed backstop** (`httpsrv`). Confirmed (with a new test) that when a pre-output drop is absorbed and the user sends a brand-new message, the hot session is reused and the new turn answers cleanly with no user-visible error card.


## [0.32.1] - 2026-06-20

### Changed

- **`update` skill: corrected the restart-impact note.** Dropped the inaccurate "active conversations drop" / "kills in-flight SSE" wording; a restart briefly interrupts the open SSE response, but Poe retries and the conversation redrives from transcript losslessly (see the v0.32.0 warm-session resilience fix).

## [0.32.0] - 2026-06-19

### Fixed

- **Warm-session mid-conversation turns no longer drop on a pre-output Poe disconnect (~47% turn loss).** Poe tears down the bot-facing HTTP connection pre-output (~9–16ms) on a transport drop, which aborted the in-flight turn and made Poe redrive — which then *reseeded* the fir session from chat text only, losing all internal state (tool results, thinking, plan, pins). Two changes fix this:
  - **Gated turn-decouple + answer buffering** (`httpsrv`). The prompt turn now runs on a context decoupled from the request ctx (bounded by the new `--turn-timeout`, default 5m). A client disconnect is gated on the first-output flag: a cancel *after* first output is a real user Stop (forwarded as `session/cancel`); a cancel *before* any output is a transport drop — absorbed, the turn runs to completion, and the answer is buffered keyed by conv+message_id. Poe's redrive of the same query is served verbatim from the buffer without re-running the agent (buffer evicted on serve and after `--answer-ttl`, default 2m).
  - **Benign redrive → reuse/resume, not reseed** (`router.getOrCreate`). A pure benign redrive (latest id re-sent but the transcript has not genuinely diverged) now reuses the hot session losslessly instead of reseeding. Reseed is reserved for genuine `transcriptDiverged` (edit/delete/older-tail redrive).

### Added

- `--turn-timeout` flag bounding the decoupled prompt turn.
- `--answer-ttl` flag bounding buffered-answer retention for redrives.

## [0.31.1] - 2026-06-19

### Fixed

- **CI 100% coverage gate is now deterministic.** `TestListener_HangupBeforePreamble` (mcpattach) dialled then immediately full-closed the connection, racing the accept→`handle` spawn against listener teardown; when teardown won, the preamble-hangup branch (`listener.go:64`) went uncovered and the aggregate gate flipped to 99.9%, failing `ci` since v0.30.0. The test now half-closes the write side and reads until EOF, synchronising on `handle()` completion so the branch is always covered.

## [0.31.0] - 2026-06-19

### Fixed

- **First message on a new thread no longer wedges on a fast Poe disconnect.** Session acquisition (list/resume/new) in `router.getOrCreate` now runs on a context decoupled from the HTTP request ctx (`context.WithoutCancel`, bounded by the new `--session-create-timeout`, default 60s). If Poe drops the bot-facing connection during a cold start the session still warms in the background, so the user's retry lands on a hot session instead of cold-starting again. The request ctx still cancels token-burning work (attachment download, the turn/prompt) promptly.

### Added

- Permanent (always-on) `WARN fast client disconnect` log when the request context is canceled sooner than `fastCancelThreshold` (2s) — a debug-independent signal of the fast-cancel pathology for operators.
- `--session-create-timeout` flag bounding session acquisition.

## [0.30.0] - 2026-06-14

### Changed

- **MCP `attach` transport reworked into a dumb pipe + per-session token auth.** The spawned `poe-acp mcp-attach` subprocess is now a pure redirector: it dials the unix socket, writes one newline-terminated `{"token":...}` preamble, then `io.Copy`s stdin↔socket both directions. The full MCP state machine now runs **main-side**, once per accepted connection, after the preamble token is resolved to a conversation id — `tools/call` invokes the attach function in-process. The custom `SocketRequest`/`SocketResponse` relay round-trip is gone; the socket carries the MCP stream itself.

### Security

- **Per-session, server-bound conversation id.** Each ACP session is minted a fresh random token bound to its conversation in a registry; the previously process-wide token and the client-supplied `POEACP_MCP_CONV` env var are removed. The conversation is derived server-side from the token and can no longer be spoofed, so a same-uid process holding one session's token can only attach to that one conversation. The socket also lives in a private `0700` dir with a `0600` socket file.

## [0.29.1] - 2026-06-14

### Changed

- Reserved `--flag` names are now defined once in `internal/poeproto` (`ParamModel`, `ParamProvider`, `ParamThinking`, `ParamHideThinking`, `ProviderParamPrefix`) and consumed by **both** the `parameter_controls` schema builder (`internal/paramctl`) and the output escaper (`internal/router`). The escaper's matcher is assembled from these constants instead of a hardcoded duplicate, so it tracks the declared schema automatically and can never drift out of sync.

## [0.29.0] - 2026-06-14

### Fixed

- **Reserved `--flag` tokens in bot output no longer wedge Poe conversations.** Poe's chat client parses double-dash flag tokens in message text and binds them to this bot's declared `parameter_controls` (`model`, `provider`, `thinking`, `hide_thinking`, per-provider `model_<provider>`). Each is a strict-enum drop_down, so a freeform value fails validation and Poe rejects the *entire message before it reaches the bot* — wedging the conversation every time it is sent, quoted, or re-submitted. The relay now defuses any reserved token in assistant message output by inserting a zero-width space after the `--` (text reads identically; Poe no longer matches it). Streaming-safe via a `flagEscaper` that holds the trailing partial token across chunk boundaries.

## [0.28.0] - 2026-06-14

### Added

- **Self-hosted MCP `attach` tool (deterministic file delivery, any ACP agent).**
  With `--enable-mcp-attach`, the relay exposes a one-tool MCP server to the
  agent by passing a `Stdio` MCP server in `session/new` that re-execs poe-acp
  (`poe-acp mcp-attach`). The agent's model calls `attach(path, name?, inline?)`;
  the spawned subprocess relays the request to the main process over a `/tmp`
  unix socket (token-authenticated), which uploads the file and emits the Poe
  `file` event on the live turn. Stdlib-only (no MCP SDK), no agent-side change,
  works for any ACP agent that supports MCP. Reuses the existing
  `poeupload`/`SSEWriter.File` backend. When enabled, the text-sentinel
  system-prompt clause is suppressed (the tool is self-describing); the sentinel
  scanner remains as a silent fallback. New `internal/mcpattach`;
  `router.AttachActive` + per-conversation active-turn tracking. Requires
  acp-kit v0.2.5 (`Config.MCPServersForSession`).

## [0.27.0] - 2026-06-13

### Added

- **`poe-acp update` self-update subcommand.** Downloads the latest (or a
  pinned `-version`) release for the running OS/arch from GitHub Releases,
  verifies its sha256 against `checksums.txt`, and atomically replaces the
  running binary with an `os.Rename` of a sibling temp file. This is the
  **ETXTBSY-safe swap**: you cannot `cp`/truncate a running executable in
  place (it fails with "text file busy"), but renaming over it replaces the
  directory entry while the live process keeps its old inode mapped until it
  restarts — the root cause behind every prior "deploy reverts" failure.
  The sha256 is computed inline as the asset is streamed to disk (no
  read-back). Self-update is refused under package-manager-managed paths
  (Homebrew, linuxbrew, `/usr/bin`) with a hint to use the package manager.
  `-check` reports availability without installing; `-restart-cmd` runs a
  supervisor restart (e.g. `systemctl --user restart poe-acp-bot-e`) after
  a successful swap. New `internal/selfupdate` package (100% covered);
  supersedes the ad-hoc `poe-acp-deploy.sh` and `make deploy`-over-a-running
  -binary path.


## [0.26.0] - 2026-06-13

### Fixed

- **Output attachments now render as a real download chip.** `SSEWriter.File`
  was sending `inline_ref` as an empty string `""` for non-inline files; Poe
  treats a present-but-empty `inline_ref` as "inline with an empty reference
  key" and renders a degenerate `[]: <url>` markdown link-reference instead of
  an attachment chip. Now sent as JSON `null` when no inline ref is set
  (inline images still pass their generated ref). Verified end-to-end against
  the live Poe app.

## [0.25.0] - 2026-06-13

### Added

- **Edit / delete / bot-edit divergence detection.** The relay now diffs the
  full incoming Poe transcript against what each session has incorporated, via
  an ordered (message_id, content-hash) fingerprint of **every** id-bearing
  turn — user *and* bot. If a surviving turn's content changed (an edit of a
  user or a bot turn), a non-front turn was removed (a delete), or the tail was
  dropped (a redrive of an older turn), the session is reseeded fresh from the
  current transcript (resume tier skipped, as for the existing redrive path).
  Poe's benign front-truncation of long transcripts plus freshly appended turns
  is recognised as non-divergent and reuses the hot session. This extends the
  v0.23.0 redrive reseed (which only inspected the *latest* user turn) to catch
  edits and deletes of **any past turn**, including past **bot** turns — the one
  case no prior version could see. Empirically grounded against captured Poe
  wire payloads: edits are in-place under the same `conversation_id` (no fork),
  Poe re-sends the complete transcript (not a truncation to the edit point), and
  an edited turn is assigned a new `message_id` while untouched turns keep
  theirs.

## [0.24.0] - 2026-06-13

### Added

- **`!mcp` passthrough.** Added `mcp` to the command passthrough allowlist,
  so `!mcp` (show MCP servers) and `!mcp reload` (re-read `mcp.json` +
  `mcp.d/` and reload MCP servers without a full session reload) forward to
  the agent's `/mcp` command. Auto-surfaces in `!help` from the agent's
  advertised command list. Same shape as the `!logout` passthrough.

## [0.23.0] - 2026-06-11

### Added

- **Redrive / edit reseed.** When the latest user turn carries a Poe
  `message_id` the relay has already incorporated into the agent's memory — the
  user redrove an earlier turn, or edited one in a way that keeps its id — the
  conversation's stateful agent session is now stale. The relay detects this in
  `getOrCreate`, drops the session (best-effort `session/release` of the old
  agent session), and rebuilds a fresh one seeded from the current transcript.
  The resume tier is deliberately skipped on this rebuild so the stale on-disk
  session is not reloaded. A clean append always carries a brand-new latest id,
  so this never trips on Poe's front-truncation of long transcripts. Per-session
  `seenUserIDs` set tracks incorporated ids. (Edits or deletes of a *past* turn
  that do not become the latest turn — e.g. deleting a middle message and
  continuing — are not detected; the agent keeps its richer memory, matching
  prior behaviour, and self-heals on the next cold start.)

### Changed

- Default `--session-ttl` lowered from 2h to 10m (a chat relay does not need a
  long idle window; cuts peak resident sessions / forkserver memory).

## [0.22.0] - 2026-06-09

### Added

- **Output attachments (bot to user).** The relay can now attach a host file to
  its reply so it appears as a downloadable attachment (or inline image) in the
  Poe conversation. The agent emits an HTML-comment directive on its own line:
  `<!--poe-attach path="/abs/or/relative" name="Nice Name" inline-->`. The relay
  intercepts the line (it never reaches the user), uploads the file to Poe via
  the `file_upload_3RD_PARTY_POST` endpoint (authenticated with the bot access
  key), and emits a `file` SSE event. `path` is required (relative paths resolve
  against the conversation working dir); `name` is optional; a bare `inline`
  token renders images inline via `![name][ref]`. New `internal/poeupload`
  package; `poeproto.SSEWriter.File`; `ChunkSink.File`; a line-oriented scanner
  in the router that holds back text only when a line begins `<!--`, preserving
  token-level streaming otherwise. The capability is advertised to the agent in
  the transport-contract system clause only when the bot has an access key.

## [0.21.1] - 2026-06-08

### Changed

- Homebrew tap renamed `kfet/homebrew-fir` -> `kfet/homebrew-ai` (shared tap for
  fir, poe-acp, slack-acp). Install path is now `brew install kfet/ai/poe-acp`.
  The old tap name redirects on GitHub; re-tap with
  `brew untap kfet/fir && brew tap kfet/ai` recommended. GoReleaser brews target,
  docs, skills and the formula template were updated accordingly.

## [0.21.0] - 2026-06-07

### Added

- **`!logout` chat command (passthrough to fir's `/logout`).** Added `logout` to the relay's `passthroughAllow` allowlist, so `!logout [provider-id|all]` is forwarded to the agent's already-registered `/logout` ACP command instead of falling through to the LLM as plain text. Lets users clear OAuth credentials from chat, mirroring `!reload`. The allowlist comment now notes it also covers explicitly account-scoped, user-invoked operations (logout), not only read-only ones.

### Fixed

- **Release CI now refuses backwards/mismatched versions.** The `release`
  workflow gained a guard step asserting (1) the pushed tag equals the
  `VERSION` file and (2) the tag is the strictly-highest semver tag — so a
  release commit that overwrites a higher `VERSION` with a lower one (how
  v0.18.3 shipped on top of v0.19.0) is rejected before GoReleaser publishes.

## [0.20.0] - 2026-06-07

### Fixed

- **Release-version monotonicity.** v0.18.3 was cut from a stale base (branched off v0.18.2) and merged onto main *after* v0.19.0, so a later commit wrote a lower VERSION and semver "latest" resolved to v0.19.0 — hiding the v0.18.3 `!relay` command from update tooling. v0.20.0 supersedes both; HEAD already contains the session-lifecycle fix (v0.19.0) and the `!relay` command (v0.18.3). No functional change beyond this consolidation. Root cause: concurrent release cuts on the shared repo picking the next version from a stale view of the latest tag.

## [0.19.0] - 2026-06-07

### Added

- **Session lifecycle: release on GC + transparent recovery from forgotten sessions.** The relay now bounds the agent's memory: when a conversation is garbage-collected (idle past `SessionTTL`), the router calls `session/release` on the agent so it tears down that ACP session's extension/MCP subprocesses immediately instead of leaking them until full shutdown (`gcOnce` collects evicted sids under the lock and releases them after unlocking — never holding `r.mu` across the RPC). Conversely, when the agent has *already* forgotten a session the relay still maps (typed session-not-found, JSON-RPC `-32001`), `Prompt` recovers transparently: it evicts the stale session, recreates one via `getOrCreate`, and replays the turn exactly once (bounded — a second not-found surfaces to the user). New `Agent.ReleaseSession` interface method, backed by acp-kit v0.2.3's `AgentProc.ReleaseSession` + `IsSessionNotFound`. Fixes unbounded fir-session / python-sidecar growth that OOMed long-running relays.

### Changed

- `Router.RunGC`'s stop function is now synchronous — it waits for the GC goroutine to exit before returning, giving callers a clean shutdown (and removing a latent race on the test tick hook).

## [0.18.3] - 2026-06-07

### Added

- **`!relay` (alias `!bot`) chat command** — reports relay-process realtime info handled entirely in the relay (no LLM): poe-acp version, uptime, the ACP agent command, this conversation's effective model, models-available count, active-conversation count, and this conv's live agent session id. Fills the gap where `!status` (per-conversation) and `!session` (agent-side) exposed no relay-process state.

## [0.18.2] - 2026-06-07

### Fixed

- **`!cmd` passthrough commands (e.g. `!session`/`/session`) no longer fall through to the LLM.** The relay rewrites an allowlisted `!cmd` to its `/cmd` slash form, but the agent only dispatches a slash command when it is the *leading* prompt text. Two router paths buried that leading `/`: transcript flattening on a fresh-seeded session (`[Resuming…] User: /session`) and the fallback inline system-prompt/skills-catalog injection (which prepended the catalog onto `blocks[0]`). Both are now skipped for a slash-command turn, so the agent receives `/session` verbatim and executes it. The skipped inline injection does not consume the one-shot — the catalog still injects on the next genuine turn.

## [0.18.1] - 2026-06-05

### Changed

- **notes skill description** now names its trigger conditions ('Read first when you do not know where to find or how to access something') so the agent consults persistent notes before concluding it cannot locate or access a repo/host, instead of dead-ending on a local search.

## [0.18.0] - 2026-06-02

### Added

- **`!reload` (and an allowlisted agent-command passthrough).** Commands the agent advertises over ACP (`availableCommands`) can now be invoked from chat: `!reload` → the relay forwards `/reload` through the normal prompt path and the agent executes it and streams the result. Generic mechanism, gated by a curated allowlist (`reload`, `compact`, `session`, `changelog`) intersected with what the agent actually advertises — anything else stays literal user text. `!help` lists the available agent commands dynamically. Backed by acp-kit's new `AgentProc.AvailableCommands()` catalog (snapshotted from `availableCommandsUpdate`), surfaced via `router.AgentCommands()` and `command.Broker.Passthrough`.
- **Phase-1 session commands: `!status`, `!models`, `!model`, `!new`** (plus `!help`, now dynamic). These map to standard ACP primitives so they work for any ACP agent, and target mobile users for whom the Poe Options panel is awkward:
  - `!status` / `!whoami` — current (effective) model, thinking level, available-model count, live-session presence. Race-free: reads the configured default + sticky override + session presence, never the goroutine-confined per-turn applied options.
  - `!models [filter]` — list available models (from `session/new.models`), optional substring filter, current model marked, capped at 40 per message.
  - `!model <id>` — set a **sticky per-conversation model override** (validated against the agent's model list) that survives Poe's per-turn parameter; applies on the next prompt. `!model` with no arg shows the current model.
  - `!new` / `!reset` — drop the conversation's live ACP session so the next turn starts fresh (cleared context); model override kept. Returns a friendly message if a reply is mid-flight (`ErrSessionBusy`).
  - Wiring: `command.Controller` (implemented by `*router.Router`, injected via `SetController`) exposes `AvailableModels`/`StatusFor`/`SetModelOverride`/`ResetSession`/`AgentCommands`; the router gained a per-conv `overrides` map overlaid in `Prompt`, plus `router.SessionStatus` and `ErrSessionBusy`. `command.IsCommand` now also gates the session verbs.
- **`!help` command** lists the relay commands the bot understands. Handled under any accepted sigil (`!`/`.`/`/`); stateless, so it works even mid-login without disturbing a pending flow. The HTTP handler's command-intercept gate now keys on `command.IsCommand` instead of `IsLoginCommand`.

### Changed

- **Renamed `internal/authbroker` → `internal/command`** — the package now spans the whole relay chat-command surface (login + `!help`/`!status`/`!models`/`!model`/`!new` + agent passthrough), not just auth. The `httpsrv` config field `AuthBroker` → `Commands` and its interface `AuthBroker` → `CommandHandler` (gaining `Passthrough`). Behaviour unchanged.
- Bumped `github.com/kfet/acp-kit` v0.1.4 → **v0.2.2** for `AgentProc.AvailableCommands()`.

## [0.17.3] - 2026-06-02

### Changed

- **No-provider prompts now offer login instead of a cryptic error.** When the agent rejects a prompt with "Authentication required" (JSON-RPC `-32000` — e.g. a freshly deployed bot with no connected provider), the relay no longer surfaces the raw `acp prompt: ...` error. Instead it streams a friendly onboarding message listing the loginable providers as `!login <provider>` commands (via the new `authbroker.Broker.OfferLogin`, wired through `router.Config.AuthErrorHint`). Detection is structural (`errors.As` on `*acp.RequestError`, code `-32000` + message), not string-scraping. The hook lives on the *prompt* path rather than gating at session start on purpose: `session/new` does expose model availability (fir omits the `models` field when no provider is connected), but that list is cached at session creation and login is handled out-of-band, so it goes stale right after the user authenticates and would loop the offer. The prompt error reflects live auth state, self-heals the moment login succeeds, and (verified) costs no tokens — fir rejects before any model call, and the result renders as ordinary assistant text, not an error.
- **Login commands now accept the `!` and `.` sigils (and still `/`).** Poe's chat client intercepts `/`-prefixed messages as native slash commands and rejects unknown ones before they reach the bot, so `/login` usually never arrived (and was flaky/first-message-only when it did). The auth broker now recognises `!login`, `.login`, `!cancel-login`, etc., and **user-facing prose suggests the `!` form** (`DisplaySigil`) which passes straight through Poe untouched. `/login` remains accepted for anyone already in the habit. This unblocks the existing OAuth relay (`internal/authbroker`), whose only entry point was the swallowed slash command. No new auth machinery — just a reachable doorbell.
- Removed the `--permission` CLI flag and the per-conversation `permission` parameter path; poe-acp no longer exposes a relay-owned permission policy.

## [0.17.2] - 2026-05-27

### Changed

- **Bumped `github.com/kfet/acp-kit` to tagged `v0.1.4`.** Replaces the pseudo-version `v0.1.4-0.20260528015243-2525b4370ac5` that 0.17.1 pinned while the status-line wire-contract migration was still on an untagged commit. No behaviour change — `v0.1.4` is the released tag of that same tree.

## [0.17.1] - 2026-05-27

### Changed

- **Status-line extension id renamed to `dev.acp-kit.status-line/v1`** and the wire-contract pieces (id, length cap, `Status`, provider→emoji map, `ParseMeta`, `Segments`, `CapRunes`) now live in `github.com/kfet/acp-kit/statusline` so `slack-acp` and any future relay render the same agent identically. `internal/statusline` retains only the poe-acp-specific renderers (`Header`, `Spinner`) and re-exports the kit symbols under their existing names so call sites are unchanged. Requires acp-kit ≥ commit `2525b43` (pseudo-version `v0.1.4-0.20260528015243-2525b4370ac5`). The old `dev.poe-acp.status-line/v1` id is dead — agents emitting under the old key will no longer be picked up.

## [0.17.0] - 2026-05-26

### Added

- **Mobile-friendly status line: `dev.poe-acp.status-line/v1` ACP extension.** poe-acp now prepends a compact one-line header — `<provider-emoji> • <mood> • <plan>` — to assistant responses and the live "Thinking…" heartbeat spinner, so users on Poe's mobile / web chat surfaces see fir-style indicators they'd otherwise miss without a TUI. The provider emoji is **relay-owned**, resolved from the model id (`anthropic/...` → 🏛️, `openai/...` → 🌐, `google/...` → ✨, and 10 other slug families; case-insensitive; unknown → segment dropped). Mood and plan are **agent-owned**, opaque strings carried on `session/update._meta["dev.poe-acp.status-line/v1"]` and rendered with a 12-rune length cap each. Empty segments are dropped; if nothing would render, no header is emitted. Capability is exchanged in the `initialize` handshake (`clientCapabilities._meta` / `agentCapabilities._meta`), but rendering does not gate on negotiation — agents that never emit `_meta` still get the provider-emoji-only header for backwards compat. Wire spec lives in `docs/ext/status-line.md`; renderer + slug map in new `internal/statusline` package; router parses `_meta` in `drainProcessChunk`; SSE sink builds the spinner via `statusline.Spinner` and prepends the final header exactly once on the first `text` event of the turn (skipped on `replace_response` / `error` paths since those overwrite the body). Required acp-kit ≥ v0.1.2: adds `client.Config.ClientMeta` (extra `_meta` entries merged into outgoing `clientCapabilities._meta`) and `client.Caps.Extensions` (parsed non-kit entries from `agentCapabilities._meta`). Renderer covered by `internal/statusline/statusline_test.go` (provider mapping, empty-segment drops, rune-aware length cap, unknown providers, spinner frames, meta parsing); sink behaviour by `TestSink_StatusLine*` in `internal/httpsrv/branches_test.go`; router forwarding by `TestRouter_StatusLine*` in `internal/router/router_test.go`. The fir-side emitter that populates `_meta` is tracked separately.

## [0.16.1] - 2026-05-24

### Fixed

- **Debug logging no longer 400s on Poe requests >16 KiB.** `poeproto.Decode` previously fed a 16 KiB-`LimitReader`-truncated buffer to the JSON decoder when debug logging was enabled, so any real Poe `query` carrying a non-trivial `parsed_content` attachment failed to decode and returned 400 — Poe then surfaced this to operators as a `report_error` and the bot stopped responding. The decoder now streams from the full body via `io.TeeReader` into an internal `capWriter` that captures only the first 16 KiB for the log line (suffixed with `...[truncated]` when more bytes streamed past). No per-request cap on what the decoder sees, matching the non-debug path — image / video / large transcript attachments stream through unimpeded. Regression covered by `TestDecode_DebugPath` decoding a 64 KiB body under `kitlog.SetEnabled(true)`.

### Changed

- **Single-provider bots collapse to a flat `Model` dropdown.** `paramctl.Build` now adapts the `parameter_controls` schema to provider count: 0 providers → no model controls (unchanged), exactly 1 provider → a single flat `drop_down` with `parameter_name: "model"` (no Provider picker, no `condition` wrapper), ≥2 providers → cascading Provider → `model_<sanitised-provider>` shape (unchanged). A one-option Provider dropdown is pure noise on bots wired to a single provider (Sakana-only, Anthropic-only, etc.); they now get the minimum-surface UI their operators expect. `router.ParseOptions` already accepts both shapes (bare `model` wins over `provider` + `model_<provider>`), so no router change was needed. `TestBuild_SingleProvider_{CollapsesToBareModel,DefaultsFirstModelWhenUnpinned,DefaultModelOutsideGroupFallsToFirst}` and `TestBuildAndResolveAgree_SingleProvider` pin the collapsed shape; the existing single-provider fixtures in `TestBuild_ProviderParamSanitisation` and `TestBuild_DefaultModelProviderNotInList` were lifted to two providers so the cascading invariants they targeted stay covered.

## [0.16.0] - 2026-05-23

### Added

- **Operator-configurable durable system prompt via external file (`system_prompt_file` / `disable_system_prompt`).** Two new top-level keys in `~/.config/poe-acp/config.json` (or per-bot `<dir>/config.json`). `system_prompt_file` names a file whose trimmed contents are prepended to the skills catalog and injected into the authoritative system slot of every new ACP session — relative paths resolve against the config's directory, absolute paths are used as-is. `disable_system_prompt: true` suppresses the prompt file, the skills catalog, *and* the relay's transport-contract clause (full opt-out, wins over a configured file). The file is read per new conversation, so edits take effect on the next new chat without a relay restart; at startup a fail-fast read surfaces typos and missing files immediately (`log.Fatalf`), while per-session re-read errors are logged and treated as empty so live conversations stay up. The file-based shape (no inline alternative) keeps substantial Markdown prompts editable, diff-friendly, and free of JSON's no-multiline-strings escape tax. Composition uses `acp-kit/sysprompt.Compose`; matches `slack-acp`'s `disable_system_prompt` key for a shared operator mental model. `internal/config.Config` grows `SystemPromptFile` and `DisableSystemPrompt`; `cmd/poe-acp/helpers.go` swaps `skillsCatalogProvider` for `systemPromptProvider` + `readSystemPromptFile` (router-facing API unchanged). Existing conversations keep their snapshot — only new ones pick up edits.

### Changed

- **Migrated shared ACP relay primitives to `acp-kit`.** The relay now imports `github.com/kfet/acp-kit/{client,log,skills}` v0.1.0 in place of the old `internal/{acpclient,debuglog,policy}` packages, deleting ~2.7k lines of locally maintained code. The same primitives back `slack-acp`, so wire-level bugs and capability-parsing tweaks get fixed once. Behaviour preserved across the swap: same initialize handshake, same `_meta` parsing, same `POEACP_DEBUG=1` env activation, same `--debug` flag, same auth-method shape, same model-probe semantics. `internal/skills` is now a thin wrapper that owns the embedded `bundle` FS and the `"poe-acp"` tmp-dir prefix; everything else lives in `acp-kit/skills`.
- **`custom-bots` and `update` skills: prescribe `launchctl kickstart -k` for routine restarts.** Both bundled skill bodies now explicitly call out that config-only or binary-only changes should restart the existing launchd job via `launchctl kickstart -k gui/$UID/<label>` rather than scheduling a delayed reloader or running `bootout` + `bootstrap` (which has an async registration race that can leave the service stopped). `custom-bots` also grows an "Update an existing bot" section pointing operators at `~/.config/poe-acp/<bot>/config.json` as the relay source of truth for model/thinking/default changes.

### Fixed

- **Attachment-only Poe user turns no longer rejected as empty.** `router.Prompt` now accepts turns with usable attachments but no text, adds a concise placeholder text block before attachment blocks, preserves the existing truly-empty error, and avoids anonymous message-dir collisions for attachment-only turns.

## [0.15.0] - 2026-05-21

### Added

- **`refresh-models` builtin skill.** New ops skill explaining how to make a newly added agent model appear in the Poe model dropdown after editing the agent's model catalog: restart the supervisor, verify the relay's startup log shows the new probe count and a schema-hash change, optionally update `defaults.model` in the relay config. Auto-discovered by the bundle walker; no code wiring needed.
- **Cascading provider → model dropdowns.** `parameter_controls` now renders a top-level `provider` drop_down with options grouped from each model id's prefix-before-first-slash (first-seen provider order, slash-less ids bucketed under `other`), followed by one `condition`-gated `Model` drop_down per provider with parameter_name `model_<sanitised-provider>` so each provider keeps its own remembered selection. Default-value plumbing is consistent end-to-end: `paramctl.Resolve` still produces a single `defaults.Model`, `paramctl.Build` mirrors it into the provider default and the matching `model_<provider>` default, and `router.ParseOptions` resolves the effective model via `provider` + `model_<provider>` while still honouring a bare `model` key for back-compat. `internal/poeproto` grows `Condition`/`ConditionOperand` types and extends `Control` with `condition`/`controls` fields (gated by `omitempty` so the strict additionalProperties:false upstream schema still validates every shape).

### Changed

- **System-prompt transport contract rewritten as a single `[SYS_EXT]` block.** Router now prepends one compact `[SYS_EXT] Relay & Transport Contract` clause that covers both facets of the relay's I/O contract: (1) how `[poe-acp:out-of-band ...]` turns are marked and that replies to them are discarded, and (2) that the user reaches the agent only as the response to one of their turns and may not be co-located on this host (mobile, browser, no shell/tmux/local file access) — so the agent owns the observation loop, manages background work itself, and keeps output mobile-friendly. The `[SYS_EXT]` prefix marks the block as a durable, authoritative extension to fir's system prompt that should survive context compaction. Const name `transportContractClause` retained; tests updated to assert on the new heading.
- **Skills catalog rebuilt per session, not once at startup.** `cmd/poe-acp` now hands the router a `SystemPromptProvider` callback that re-merges built-in and host skills (`<dirname(config)>/skills/`) every time a new conversation/session is created or resumed. Host skills dropped into the directory are picked up by the next new conversation without restarting the relay; built-in extraction stays content-hashed and idempotent, host-overrides-builtin-by-name semantics are preserved. `internal/router.Config.SystemPrompt` (static text) is gone — replaced by `SystemPromptProvider func() string`; internal-only API, no operator-visible flag change.

### Fixed

- **`internal/skills` test isolation.** `TestLoadBuiltin_FSErrorPaths` now swaps `bundleHashFn` alongside `bundleSrc` so the extracted tmp dir is keyed off the fixture FS's content hash instead of the production binary's. Without this, test runs wrote fixture `SKILL.md` files into `$TMPDIR/poe-acp-<production-hash>/skills/`, polluting the same directory the real binary reads from. Added an assertion that every returned `Skill.Path` contains the fixture hash prefix, a `t.Cleanup` that removes the per-test extraction dir, and a `hashPrefixLen` constant in `skills.go` so the test and production code can't drift. Sibling tests `TestLoadBuiltin_WalkReadFileError` and `TestLoadBuiltin_WalkError` also swap `bundleHashFn` for defense-in-depth (they fail at walk before mkdir, so no actual file leak existed, but the swap keeps the policy consistent).

## [0.14.0] - 2026-05-13

### Added

- **`report_reaction` forwarded as out-of-band turn.** Poe reaction events (👍/👎 add or remove on an assistant message) now reach the agent as a synthetic prompt prefixed with `[poe-acp:out-of-band reaction]`, sharing the conversation's ACP session so memory/preference updates stick. Decoder handles two plausible wire shapes — single `reaction` field with optional `+`/`-` prefix, or split `reaction`+`action:added|removed` — and normalises them to `(kind, added|removed)`. Response is discarded (Poe has no SSE channel for the reaction reply); HTTP returns 200 OK as soon as the turn is queued. Raw payloads are logged via debuglog so the actual shape stays visible in prod.

### Changed

- **Per-session turn queue.** Replaced the per-conv `turnMu` + `inUse` counter in `internal/router` with a per-session FIFO queue (`sessionQueue`) consumed by a single `runTurns` goroutine that owns all `Agent.Prompt` calls for the session. Callers submit a `turnReq` and wait on `req.done`. Reactions and user prompts share the queue; on overflow the oldest reaction is shed, never a user prompt; reactions older than 60s at dequeue are dropped as a liveness safeguard. Preserves the existing `endTurn`-ack invariant — the runner only finalises the sink after the chunk drain has processed every chunk emitted before `Agent.Prompt` returned. GC eviction now checks `queue.idle()` instead of an in-use counter.

- **System-prompt out-of-band contract clause.** Router prepends a short clause to the operator's `SystemPrompt` explaining the `[poe-acp:out-of-band ...]` marker so the agent recognises synthetic turns, replies tersely, and doesn't address the user (the reply is discarded).

## [0.13.2] - 2026-05-11

### Changed

- Bumped `github.com/coder/acp-go-sdk` from v0.6.3 to v0.12.2. Upstream now serialises notification dispatch via a sequence-numbered `notificationQueue`, fixing out-of-order `session/update` delivery that previously caused garbled assistant text in Poe (chunk reordering across adjacent text deltas). API renames absorbed: `FileSystemCapability` → `FileSystemCapabilities`; `SetSessionModel{Request,Response}` / `ModelId` (for `session/set_model`) → `UnstableSetSessionModel{Request,Response}` / `UnstableModelId`; `RequestPermissionToolCall` → `ToolCallUpdate`.

## [0.13.1] - 2026-05-10

### Changed

- **Unified heartbeat / spinner.** The animated `> _Thinking._` spinner now runs in BOTH `hide_thinking` modes — there's no separate "invisible heartbeat" code path. Spinner doubles as keepalive, gives the user liveness during the gap between submit and first chunk, and `orderedWriter` clears it the moment the first real chunk lands. Removed `Config.SpinnerInterval` and the `--spinner-interval` flag (collapsed into `HeartbeatInterval` / `--heartbeat-interval`); the heartbeat default dropped from 10s to 1.5s so the spinner animates at a human-readable pace. `hide_thinking` remains a router-level filter on `agent_thought_chunk` content; it no longer affects the spinner.

### Fixed

- **Garbled / out-of-order output** — heartbeat goroutine could race router-side writes (`_(cancelled)_` on `StopReasonCancelled`, `_(response truncated)_` on `MaxTokens`/`MaxTurnRequests`, `_(option not applied)_` on applyOptions failure) when the agent emitted no chunks for `FirstChunk` to fire on. A late tick would clobber the just-written content with `Replace("")` (or a "Thinking…" spinner frame).

  Root cause was structural: the SSE stream had two concurrent writers (heartbeat goroutine + router-driven chunk path) and correctness depended on each call site remembering to stop the heartbeat first — a footgun. Fix introduces `orderedWriter`, which owns the SSEWriter, a `realWritten` flag, and a single mutex; user-visible writes (`userText` / `userReplace` / `userError` / `userDone`) and heartbeat frames (`hbReplace`) all serialise through it, with the gate-check-and-write atomic w.r.t. each other. `hbReplace` becomes a no-op once any user write has landed, and the heartbeat goroutine self-disarms (returns) the first time it observes the closed gate — no caller has to remember anything. Bonus: `userText` / `userError` / `userDone` now auto-clear a visible spinner so the user never sees a frozen "Thinking…" trailing their final content. Regression covered by `TestOrderedWriter_HeartbeatGatedByUserWrite` (structural property), `TestSink_HeartbeatNeverOverwritesUserContent` (end-to-end), and `TestSink_HeartbeatSelfDisarmsViaGate` (goroutine self-disarm).

## [0.13.0] - 2026-05-09

### Added

- `sibling-repos` skill (project-only, not built-in) — points the agent at notes for repo paths.
- `notes` built-in skill — documents `~/.local/state/poe-acp/notes/` as persistent scratch across conversations.
- `deploy` skill: seed `~/.local/state/poe-acp/notes/repos.md` when repo paths are known.
- `AGENTS.md`: documents the notes scratch dir for in-repo agents.

### Changed

- `.covignore`: replaced legacy `unreachable.go` exclusion pattern with `*_must.go` suffix rule. Renamed `cmd/poe-acp/unreachable.go` → `schema_hash_must.go`, `internal/acpclient/unreachable.go` → `spawn_must.go`, `internal/router/unreachable.go` → `attachment_io_must.go` so each file's name reflects what it covers rather than a meta-property ("hard to test").

## [0.12.0] - 2026-05-07

### Added

- **100% unit-test coverage gate** — new `make run-tests` target enforces 100% line coverage (with a small `.covignore` for genuinely unreachable defensive IO branches and the `main()` shim). Wired into `make all` via `test-race`. Mirrors the pattern used in `kfet/skipstone`.
- **Host-supplied skills** — relay now loads skills from `<dirname(config)>/skills/` (default `~/.config/poe-acp/skills/`) and merges them with the embedded built-in bundle. Last-wins by name, so a host SKILL.md with the same `name:` overrides the built-in (the disable mechanism). Required frontmatter fields: `name`, `description`. Missing dir is not an error.
- `--print-catalog` flag prints the merged skills catalog to stdout and exits, for debugging multi-bot deployments.
- `--state-dir` defaults to `<dirname(config)>/state` when `--config` is set explicitly, so multi-bot configs only need one path per bot.

### Changed

- `Makefile`: simplified — bare `make` now runs the full `all` pipeline (was a build-only default); 5 cross-build rules collapsed into one pattern rule with a `FORCE` prereq so every `make` re-runs all checks; `run-tests` helper inlined into `test-race-cover` (renamed from `test-race` to make the coverage gate explicit); `TIDY_DONE` cross-target hack removed (tidy runs once in `all`, standalone elsewhere).
- `.covignore`: migrated from line-number / per-function entries to two file-level patterns (`cmd/<binary>/main.go` and `**/unreachable.go`). Defensive paths previously listed by line number are now either tested directly or isolated in per-package `unreachable.go` helpers that panic instead of returning impossible errors. Coverage gate still enforces 100%.
- `cmd/poe-acp`: `main.go` split into `main.go` (entry-point shim) + `helpers.go` (testable helpers).
- `internal/httpsrv`: `Config.AuthBroker` is now an interface (`AuthBroker`) instead of `*authbroker.Broker` so tests can inject brokers.
- `internal/authbroker`: removed an unreachable `provider == ""` branch in `Handle` (input is trimmed at function entry, so the prior branch was dead code).
- `internal/skills`: `Extract` renamed to `LoadBuiltin`; new `LoadDir(path)` and `Merge(layers, disable)` helpers.

## [0.11.0] - 2026-05-05

### Fixed

- **Scrambled / missing response text** — the ACP SDK dispatches each
  `session/update` notification in its own goroutine (`go c.handleInbound`).
  With the old per-turn channel design, concurrent goroutines raced to call
  `sink.Text()`, which caused chunks to arrive at the SSE stream out of order;
  worse, when the first goroutine's `FirstChunk() → Replace("")` fired *after*
  a later goroutine's `Text()`, the Replace silently erased already-rendered
  content.

  The fix replaces the per-turn channel + `sync.Mutex` + `sync.WaitGroup` with
  a **session-lifetime channel** and a **single drain goroutine** per session.
  `OnUpdate` is now a lock-free two-line channel send; all per-turn state
  (`first`, `chunkMode`, `hideThinking`) lives as local variables in
  `drainChunks` and is only ever touched by that one goroutine — no
  synchronisation required. Begin- and end-of-turn control messages
  (`beginTurn` / `endTurn`) flow on the same FIFO channel so ordering is
  guaranteed by the channel itself. The drain goroutine is stopped via
  `drainStop` when the session is GC'd.

## [0.10.0] - 2026-05-04

### Changed

- Project renamed from `poe-acp-relay` to `poe-acp`. Module path is now `github.com/kfet/poe-acp`, binary is `poe-acp`, GoReleaser project and Homebrew formula are renamed accordingly. Existing installs must reinstall under the new name.

### Added

- Thinking dropdown now offers `xhigh` and `max` levels in addition to `off`/`minimal`/`low`/`medium`/`high`, matching fir's full `ai.ThinkingLevel` set. Config validation and `ParseOptions` accept the new values.

### Changed

- Attachment forwarding pivoted to a file-on-disk + inline hybrid. The relay now downloads every attachment to `<StateDir>/convs/<conv_id>/.poe-attachments/<message_id>/<name>` and emits a `file://` `ResourceLink` as the universal carrier; ACP agents (fir included) handle file:// natively, so HEIC/PDF/video/octet-stream/big images "just work" because the agent reaches for its own tools (`sips`, `pdftotext`, `Read`, …) on the file path. For supported inline formats (PNG/JPEG/GIF/WebP) under `MaxInlineImageBytes` (3 MiB raw default), an `ImageBlock` is *additionally* emitted after the `ResourceLink` so the LLM sees the pixels directly without a tool round-trip. Pre-parsed text from Poe (`parsed_content` + `embeddedContext`) keeps its existing zero-fetch fast path. New `Config.MaxAttachmentBytes` (100 MiB default), `Config.AttachmentTTL` (30 days default, clamped up to `SessionTTL` with a warn log) and `Turn.MessageID`. Hostile filenames (e.g. `../../etc/passwd`) are contained inside the per-message dir via `os.Root` (Go 1.24) plus a hash-derived fallback when the kernel/runtime rejects the supplied name. The GC ticker sweeps stale files past `AttachmentTTL` and removes empty per-message dirs. Fixes images being silently dropped by fir (and most ACP agents) when forwarded as bare `https://` `ResourceLink`.

### Fixed

- Non-reasoning models (e.g. `kimi-k2.6`) that reject `thinking_level` other than `"off"` no longer surface a user-visible "option not applied" notice on every prompt. The router logs the rejection at debug level, marks the level as applied to suppress per-turn retries, and proceeds with the prompt normally.

### Removed

- `Config.MaxInlineTextBytes` (subsumed by the universal file:// `ResourceLink` path; text attachments are now downloaded to disk like everything else).

## [0.9.1] - 2026-05-03

### Changed

- Skill bundling is now opt-in per-skill via a `builtin: true` frontmatter field, mirroring fir's own `pkg/resources/builtin_skills` loader. Every SKILL.md under `internal/skills/bundle/` is still embedded so `.fir/skills` (a symlink into the bundle) stays git-coherent and fir running in this repo picks them all up as project-local skills, but only those marked builtin are surfaced to ACP agents at runtime. The `release` skill is now project-only — it lives in the bundle tree but is no longer announced to deployed agents.

## [0.9.0] - 2026-05-03

### Added

- Skill catalog injection. The relay embeds a small bundle of relay-specific Markdown skills (`deploy`, `update`, `release`) and announces them to every ACP session as a fir-style `<available_skills>` catalog. Bodies are extracted to a per-version tmp dir and read on demand by the agent. When the agent advertises the new `_meta["session.systemPrompt"]` capability (RFD: `acp-spec/rfd-system-prompt.md`), the catalog rides on `session/new._meta` as durable system context; otherwise the relay inlines it as a "preserve verbatim" header on the first `session/prompt` (and re-injects on resume). Relay advertises the matching client capability in `initialize`. New `internal/skills` package; new `acpclient.Caps.SystemPrompt`; new `router.Config.SystemPrompt`.

### Fixed

- Heartbeat keepalive no longer pollutes the rendered response. When `hide_thinking=false` the relay previously sent a zero-width space via Poe's `text` SSE event each tick; those events *append*, so by the time the agent's first chunk arrived the response already began with N invisible characters and Poe's Markdown renderer would silently mis-parse leading headings, lists or fenced code blocks. The keepalive now uses `replace_response` with empty body (matching the `hide_thinking=true` spinner mechanism) so SSE bytes still flow but the rendered response stays empty until the agent emits.
- Debug-log content previews truncate on rune boundaries instead of byte boundaries, so multi-byte UTF-8 sequences are no longer split mid-codepoint in `--debug` output.

## [0.8.0] - 2026-05-03

### Added

- `--debug` CLI flag and `POEACP_DEBUG=1` env var enable verbose debug logging. When on, logs the raw inbound Poe request body (capped 16 KiB), per-turn `parameters` dicts, resolved `opts` vs `Defaults`, and the `getOrCreate`/`applyOptions` paths in the router. Useful for diagnosing options-handling issues on first message and branched conversations.

## [0.7.0] - 2026-05-02

### Changed

- `defaults.hide_thinking` is now `*bool` in config and defaults to `true` when omitted. Operators who want streamed thoughts must set `"hide_thinking": false` explicitly. Previous behaviour: omitted == `false`.

### Added

- Animated `> _Thinking._` spinner shown while the agent is in its thinking phase and `hide_thinking=true`, so the user sees liveness instead of a blank reply. Cycles 1→3 dots every 1.5s via `replace_response`, and is cleared the moment the first real message chunk arrives. When `hide_thinking=false` the heartbeat keeps its prior zero-width-space behaviour (thoughts are streamed as a blockquote already).
- Attachments support. Poe-supplied attachments on the latest user message are forwarded to the agent as ACP content blocks alongside the text prompt. When Poe has computed `parsed_content` (text-ish files) and the agent advertises `promptCapabilities.embeddedContext`, the relay emits `ContentBlock::Resource` with `TextResourceContents` so the agent has the text inline; otherwise the relay falls back to `ResourceLink` (the mandatory ACP baseline). The relay never downloads files itself. Only the latest user turn's attachments are forwarded — prior turns are part of the agent session history. Attachments with empty URLs are dropped. New `--allow-attachments` flag (default true) gates both `allow_attachments` and `expand_text_attachments` in the settings response.
- `acpclient.Caps.EmbeddedContext` parsed from `agentCapabilities.promptCapabilities.embeddedContext`.

## [0.6.0] - 2026-04-29

### Added

- Interactive OAuth login over Poe chat. Users send `/login` to list available providers and `/login <provider>` (e.g. `/login anthropic`) to start a flow. Relay surfaces fir's auth URL as a chat message; the user opens it, pastes the redirect URL back into the chat, and the relay completes the flow via fir. Backed by a new `authbroker` package and a new `_meta.auth.interactive` extension on the ACP `authenticate` RPC. Per-conversation isolation: concurrent logins from different conversations carry distinct opaque ids and never cross-contaminate. `/cancel-login` aborts an in-flight login. Requires fir with the matching `_meta.auth.interactive` support.
- `acpclient.AgentProc.AuthMethods()` and `Authenticate(ctx, methodID, id, redirect, cancel)` for ACP authentication plumbing.

## [0.5.0] - 2026-04-30

### Added

- JSON config file at `$XDG_CONFIG_HOME/poe-acp/config.json` (override with `--config /path`). Holds the bot's identity (`bot_name`), per-conversation defaults (`defaults.model`, `defaults.thinking`, `defaults.hide_thinking`), and reserved `agent.profile` field. Unknown keys fail loudly at boot (DisallowUnknownFields). See `docs/config.example.json`. Empty/missing file preserves zero-config behavior.
- Auto-invalidation of Poe's cached settings response when `parameter_controls` change between boots. Relay hashes the schema, persists to `<state-dir>/last_schema_hash`, and POSTs `https://api.poe.com/bot/fetch_settings/<bot_name>/<key>/1.1` on change. Skipped when `bot_name` is unset.

### Changed

- `paramctl.Build` and the new `paramctl.Resolve` decouple the operator-configured default from the agent's currently-running model. Resolution: `config.json` → probe's `CurrentModelId` (backward-compat) → built-in fallback. The configured `defaults.model` is validated against the probed list; an out-of-list value drops the schema's `default_value` rather than substituting a phantom one. This stops silent UI/agent drift when fir's own model changes between relay restarts.

## [0.4.3] - 2026-04-30

### Fixed

- New conversations now apply schema defaults on the first turn. Poe materialises `default_value`s into the UI display only — empty `parameters` on turn 1 used to leave the agent on its own internal default while the UI promised something else (silent drift). `paramctl.Defaults` is now the single source of truth for UI defaults, fed into `router.Config.Defaults` and overlaid by `ParseOptions(params, defaults)`. A sync test pins `Build()` and `Defaults()` together so they cannot diverge.

## [0.4.2] - 2026-04-29

### Fixed

- Always emit `response_version: 2` on the settings response. Per `fastapi_poe.types.SettingsResponse`: when omitted, Poe applies *response version 0* defaults, under which `parameter_controls` is not honoured. v0.4.1 fixed the schema literals but the missing `response_version` still made Poe ignore the controls. With this release the Options panel actually renders.

## [0.4.1] - 2026-04-29

### Fixed

- `parameter_controls` schema is now accepted by Poe. Two wire-format bugs were silently causing Poe to drop the entire `parameter_controls` object (Pydantic validates with `extra="forbid"` and rejects unknown literals):
  - control type was emitted as `"dropdown"`; Poe expects `"drop_down"`.
  - `parameter_controls.api_version` was missing; Poe requires `"2"`.
  Symptom: bots showed no Options panel even though the relay served a populated settings response.

### Added

- JSON-Schema validation of emitted `parameter_controls` / `SettingsResponse` against the upstream `fastapi_poe.types` Pydantic models. Schemas are vendored to `internal/poeproto/testdata/` and regenerated by `scripts/regen-poe-schema.sh` (pinned to a `fastapi-poe` release). Tests fail at build time on any drift from the official wire format.

## [0.4.0] - 2026-04-28

### Added

- Poe `parameter_controls`: `model` dropdown (sourced live from the agent's authed-model list, probed once at relay startup), `thinking` dropdown (`off/minimal/low/medium/high`), and `hide_thinking` toggle. User selections arrive on each `query` and are diff-applied to the agent via `session/set_model` and `session/set_config_option` (`thinking_level`) only when changed.
- Multi-chunk thinking is rendered as one Markdown blockquote (`> _Thinking…_`) with proper transitions to/from message chunks, instead of italicising each chunk independently.

### Removed

- `settings.commands` field. Poe's protocol does not define a `commands` field on the settings response, so it never reached the UI. The agent's `available_commands_update` is now ignored.

## [0.3.0] - 2026-04-25

### Added

- Conversation resume: on the cold path for a conv_id, the relay now calls `session/list` + `session/resume` (when the agent advertises those unstable capabilities) so subsequent prompts continue where a prior agent session left off — the equivalent of `fir -c` per Poe conversation.
- Cold-path history seeding: when resume is unavailable (caps absent, no prior session, or resume errors), the first prompt to a new agent session is seeded with the full Poe transcript (role-tagged) so the agent has context for the latest user turn.

### Fixed

- Concurrent cold-path requests for the same conv_id no longer double-seed the winning session's history (race loser now correctly takes the hot path).
- GC no longer evicts a session while a prompt is in flight; long generations exceeding `--session-ttl` are protected by an in-use guard.

## [0.2.0] - 2026-04-22

### Added

- M0 skeleton: design doc and compiling scaffold for `poe-acp`, an HTTP server that implements Poe's server-bot protocol and relays each conversation to a spawned ACP-speaking agent over stdio.
- Extracted to its own standalone Go module (`github.com/kfet/poe-acp`) so it can be vendored/deployed independently of fir.
- M1 build: per-conversation cwd, heartbeat keep-alive, cancellation, session GC, and unit tests for the HTTP handler and router.
- Capture of `available_commands_update` notifications from the agent; M1 complete.
- Review pass cleanups.
- `--poe-path` flag for deploy-specific path mapping (e.g. Funnel prefix stripping).
- Poe server-bot protocol reference doc.
- Deployment section in the design doc capturing the Funnel prefix-strip gotcha.
- README.
