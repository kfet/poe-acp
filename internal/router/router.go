// Package router maps Poe conversation_ids to ACP sessions and owns their
// lifecycle (lazy create / resume, per-conv cwd, serial-per-conv prompting,
// idle GC).
package router

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	acp "github.com/coder/acp-go-sdk"

	"github.com/kfet/acp-kit/client"
	"github.com/kfet/acp-kit/command"
	"github.com/kfet/acp-kit/convo"
	"github.com/kfet/acp-kit/interject"
	kitlog "github.com/kfet/acp-kit/log"
	"github.com/kfet/acp-kit/remotefs"
	"github.com/kfet/poe-acp/internal/config"
	"github.com/kfet/poe-acp/internal/poeproto"
	"github.com/kfet/poe-acp/internal/poeupload"

	"github.com/kfet/poe-acp/internal/statusline"
)

// ChunkSink is the interface the HTTP/SSE layer implements to receive
// assistant output chunks for a single Poe query.
type ChunkSink interface {
	Text(s string) error
	Replace(s string) error
	// File advertises an output attachment (Poe `file` event). url is
	// the Poe-served download URL; name the filename shown to the user;
	// contentType the MIME type; a non-empty inlineRef makes Poe render
	// the attachment inline when the markdown references ![..][inlineRef].
	File(url, contentType, name, inlineRef string) error
	Error(text, errorType string) error
	Done() error
	// FirstChunk is called by the router once, the first time the sink
	// receives a non-empty update from the agent. Used by the HTTP layer
	// to stop the "still thinking…" heartbeat.
	FirstChunk()
	// SetModelInfo conveys the relay-resolved identity of the model
	// servicing the current turn (dev.acp-kit.status-line/v1): the
	// provider emoji and the short model name, which render as one
	// unit ("🏛️ opus-4.5"). Either may be empty — an unknown provider
	// or an unnamed model degrades to whichever half is known, and
	// both empty drops the segment. Called at most once per turn,
	// before any chunks land.
	SetModelInfo(emoji, model string)
	// SetStatus conveys the latest agent-supplied mood/plan labels
	// (dev.acp-kit.status-line/v1). Called whenever a session/update
	// carries the extension's _meta entry. Both fields are opaque
	// strings already trimmed and length-capped by the parser; an
	// empty string means "drop this segment". May be called multiple
	// times per turn — the renderer keeps the latest values.
	SetStatus(mood, plan string)
	// Progress signals that the agent is demonstrably doing work — the
	// classifier is acp-kit's client.IsProgress, so this relay, slack-acp
	// and zulip-acp all agree on what "progress" means rather than each
	// re-deriving it. The HTTP layer resets the wedge idle clock, so a
	// long-running tool (or a long think) is never cut as hung.
	//
	// It is deliberately separate from ToolActivity: progress is a
	// PREDICATE over raw session/updates, evaluated before any
	// user-facing filtering, while ToolActivity additionally carries a
	// spinner label. An agent whose thoughts the user has switched off is
	// still working, and must not be mistaken for a wedged one.
	//
	// Like ToolActivity it MUST NOT count as user-visible output: it
	// neither marks realWritten nor satisfies Poe's content-starvation
	// keepalive, and it must not disturb the spinner label.
	Progress()
	// ToolActivity is called on each ACP tool_call / tool_call_update
	// session/update while a turn runs. It signals genuine progress (a
	// running tool), so the HTTP layer resets the wedge idle clock — a
	// legitimately long tool must not be cut — and updates the transient
	// keepalive-spinner label to the running tool. label is a short
	// human-readable tool descriptor ("" means fall back to the default
	// "Thinking" spinner). It MUST NOT count as user-visible output: a
	// tool_call is not a content event and does not satisfy Poe's
	// content-starvation keepalive.
	ToolActivity(label string)
	// SetPlan conveys the agent's CURRENT plan (ACP `plan`
	// session/update). ACP semantics: every update carries the complete
	// list and REPLACES the previous one, so implementations keep only
	// the latest. The entries are already normalised (single-line,
	// rune-capped, flag-escaped) by the router. Like ToolActivity it is
	// transient: it feeds the keepalive frame and MUST NOT mark
	// realWritten or emit body text. Called only when the user has
	// `show_plans` enabled; nil/empty means "no plan to show".
	SetPlan(entries []statusline.PlanEntry)
}

// Turn is one message in a Poe query, decoupled from the wire type so
// the router doesn't depend on poeproto.
type Turn struct {
	Role    string // "user", "bot", or "system"
	Content string
	// MessageID is Poe's per-turn id (unique within a query). The router
	// uses the latest user turn's MessageID to scope downloaded attachments
	// into a per-message subdir under the conv cwd. Empty is tolerated.
	MessageID   string
	Attachments []Attachment
}

// Attachment is a file attached to a Poe message. The router forwards
// these to the agent as ACP content blocks alongside the text prompt.
// Poe URLs are public-signed so no fetch happens on the relay side.
//
// When ParsedContent is non-empty AND the agent advertises
// promptCapabilities.embeddedContext, the relay emits a
// ContentBlock::Resource (TextResourceContents) so the agent has the
// text inline without a fetch round-trip. Otherwise the relay falls
// back to a ResourceLink block (the mandatory ACP baseline that all
// agents support).
type Attachment struct {
	URL           string
	ContentType   string
	Name          string
	ParsedContent string
}

// Agent is the subset of client.AgentProc the router needs. Exposed
// as an interface for testability.
type Agent interface {
	Caps() client.Caps
	NewSessionWithMeta(ctx context.Context, cwd string, sink client.SessionUpdateSink, systemPromptBlocks []acp.ContentBlock, extraMeta map[string]any) (acp.SessionId, error)
	ListSessions(ctx context.Context, cwd string) ([]client.SessionInfo, error)
	ResumeSession(ctx context.Context, cwd string, sid acp.SessionId, sink client.SessionUpdateSink) error
	Prompt(ctx context.Context, sid acp.SessionId, prompt []acp.ContentBlock) (acp.StopReason, error)
	Cancel(ctx context.Context, sid acp.SessionId) error
	// ReleaseSession asks the agent to tear down and forget an in-memory
	// session, freeing its extension/MCP subprocesses. The on-disk session
	// is left intact. Returns a session-not-found error (client.IsSessionNotFound)
	// if the agent does not hold the session.
	ReleaseSession(ctx context.Context, sid acp.SessionId) error
	SetModel(ctx context.Context, sid acp.SessionId, modelID string) error
	SetConfigOption(ctx context.Context, sid acp.SessionId, configID, value string) error
	// Models returns the agent's last-seen available models and the
	// current model id. Empty until a session has been created.
	Models() (models []client.ModelInfo, currentID string)
	// AvailableCommands returns the agent's advertised slash-command
	// catalog (snapshotted from session/update). Empty until advertised.
	AvailableCommands() []client.CommandInfo
	// Done is closed once the agent process has exited; Err reports why
	// (nil while it is running). Together they let the router state
	// plainly that the backing agent is gone, instead of relaying a
	// `write |1: broken pipe` that Poe renders as an empty bubble.
	Done() <-chan struct{}
	Err() error
}

// Options is the per-prompt set of user-selected parameter values
// extracted from Poe's `parameters` dict.
type Options struct {
	Model    string // "" = leave as-is
	Thinking string // "" = leave as-is; one of "off","minimal","low","medium","high","xhigh","max"
	// ShowThinking streams agent_thought_chunk content into the SSE
	// output; off (the default) suppresses it. Relay-side only.
	ShowThinking bool
	// ShowPlans renders the agent's latest ACP `plan` update as a
	// transient checklist inside the keepalive frame. Relay-side only:
	// nothing is sent to the agent.
	ShowPlans bool
	// ShowTools emits one durable blockquote line per ACP `tool_call`
	// into the answer body. Relay-side only.
	ShowTools bool
	// ShowToolDetails renders each tool call's content blocks under its
	// durable line, plus one bounded group per TERMINAL
	// (completed/failed) `tool_call_update`. Only has effect when
	// ShowTools is also true. Relay-side only.
	ShowToolDetails bool
	// Host is the ssh target the conversation's agent session runs on,
	// sent to the agent as `_meta.host` on session/new. CREATE-TIME
	// ONLY: a live session is never moved (that would tear down the
	// pane and lose the agent's context) — see Router.noteHostChange.
	// "" = no host hint, i.e. wherever the agent itself runs. The
	// reserved value config.LocalHost ("local") means the same thing
	// while still being a selectable dropdown option.
	Host string
}

// AgentTarget is the agent process a conversation's session lives in,
// together with the filesystem that process sees. One conversation
// resolves a target exactly once, at session-create time, and is pinned
// to it for the session's life.
//
// Before per-host agent processes existed there was only ever one
// target: the relay's single `--agent-cmd` child plus the top-level
// `agent_ssh_host` provisioner. That is still the default target, and
// still the only one unless an operator declares `agent_cmd` on a host.
type AgentTarget struct {
	// Agent drives the session. Never nil.
	Agent Agent
	// Prov makes the cwd and staged attachments exist on the machine
	// Agent runs on. Nil means remotefs.Local.
	Prov remotefs.Provisioner
	// Pooled is true when this target IS the requested host — a
	// process started specifically for it — rather than the default
	// agent being asked to place a session there. A pooled target
	// therefore sends NO `_meta.host`: the process choice is the
	// placement, and the hint would be a second, contradictory answer
	// to the same question.
	Pooled bool
}

// Config configures a Router.
type Config struct {
	// Interject enables mid-turn quick replies (acp-kit/interject).
	// Zero value: disabled.
	Interject interject.Config

	// Agent drives sessions on the DEFAULT target: the relay's own
	// `--agent-cmd` child. *client.AgentProc satisfies this. It also
	// backs every relay-wide surface that is not a conversation — the
	// model catalog, the command broker, `!status` — so it is required
	// even when every host is pooled.
	Agent Agent
	// AgentFor, when set, resolves a RESOLVED host (post-allowlist, so
	// it is either "" / config.LocalHost or a member of Hosts) to the
	// agent process that serves it, starting that process on first use.
	// Returning a target with Pooled=false — which is what the default
	// resolution does — keeps the pre-pool contract exactly: the
	// default agent serves the session and the host travels as a
	// `_meta.host` hint.
	//
	// Nil means "every host is served by Config.Agent", i.e. the
	// single-process relay.
	AgentFor func(ctx context.Context, host string) (AgentTarget, error)
	// StateDir is the root for per-conv working dirs. Each conv gets
	// StateDir/convs/<conv_id>/ as its cwd.
	StateDir string
	// AgentCwd, when true (config cwd_mode="agent"), sends the agent an
	// opaque placeholder cwd (AgentCwdPlaceholder/<conv>) on every session
	// call instead of the relay-local conv dir, and skips provisioning it
	// on the agent's host: the agent picks the real cwd (e.g. from the
	// origin _meta). The local conv dir is still used for staging.
	AgentCwd bool
	// SessionTTL: sessions idle longer than this are dropped from the map.
	SessionTTL time.Duration
	// SessionCreateTimeout bounds session ACQUISITION (list/resume/new)
	// in getOrCreate. Acquisition runs on a context derived via
	// context.WithoutCancel from the request ctx, so a flaky/disconnected
	// first request still WARMS the session in the background instead of
	// aborting it; the user's retry lands on a hot session. Zero falls
	// back to defaultSessionCreateTimeout (60s).
	SessionCreateTimeout time.Duration

	// AgentDeathGrace is how long a FAILED turn waits for the agent's
	// exit to be observed before deciding the failure was an ordinary
	// error rather than the agent dying. The write to a dead agent's
	// stdin fails a beat before the reaper's cmd.Wait returns, so
	// without this window the very turn that noticed the outage would
	// report it as a generic relay error. Only failing turns ever wait.
	// Zero means defaultAgentDeathGrace (250ms).
	AgentDeathGrace time.Duration
	// Defaults are the values the Poe UI shows when the user hasn't
	// touched the Options panel. ParseOptions overlays user-supplied
	// keys on top of these so the agent always converges to the
	// UI-promised state, even on the first turn when Poe sends an
	// empty `parameters` dict.
	Defaults Options
	// SystemPromptProvider, when set, produces durable system-prompt
	// text. It is called once per newly-created (or resumed) router
	// session — never per turn — so callers can rebuild from mutable
	// host state (e.g. an on-disk skills directory) without restarting
	// the relay. Called outside Router.mu; must be safe for concurrent
	// calls. Return "" to disable injection for that session.
	//
	// When the agent advertises the session.systemPrompt capability the
	// text is sent via session/new._meta as one text ContentBlock;
	// otherwise it is prepended to the first session/prompt with a
	// "preserve verbatim" instruction. See acp-spec/rfd-system-prompt.md
	// and docs/skill-injection-plan.md.
	SystemPromptProvider func() string
	// ModelOrder, when set, reorders the list AvailableModels returns.
	// Applied once, at the source, so paramctl.Build's schema
	// default_value and ParseOptions' provider fallback resolve over
	// the same list (the 8c7a7e8 no-drift invariant; see
	// config.OrderPinned). Nil = agent order unchanged.
	ModelOrder func([]client.ModelInfo) []client.ModelInfo
	// Hosts is the operator's curated allowlist of ssh targets a
	// conversation may place its agent session on (config.Values of
	// the config `hosts` list). It is the ENFORCEMENT point for the
	// untrusted `host` Poe parameter: a value not in this list is
	// dropped and Defaults.Host is used instead. Empty disables the
	// feature — no `_meta.host` is ever sent (today's behaviour). The
	// reserved entry config.LocalHost ("local") is allowlisted like any
	// other, but resolving to it also sends no `_meta.host`.
	Hosts []string
	// Provisioner makes the paths this relay puts on the ACP wire exist
	// on the host where the agent process actually runs: the per-conv
	// cwd, and the attachment files staged for a prompt. Nil means
	// remotefs.Local — the agent is a local subprocess and the relay's
	// own filesystem is already the agent's filesystem.
	//
	// It exists because the failure it prevents is invisible: an agent
	// handed a cwd that does not exist on its side does not error, it
	// falls back to $HOME. So a provisioning failure must fail session
	// creation outright rather than fall through to a session whose cwd
	// is quietly wrong. See config.AgentSSHHost.
	//
	// This describes the DEFAULT target only. A pooled host carries its
	// own provisioner through AgentFor (config `hosts[i].ssh_host`).
	Provisioner remotefs.Provisioner
	// Now overrides the clock for tests. Defaults to time.Now.
	Now func() time.Time
	// OnTurnEnd, if set, is called once per completed turn, AFTER the
	// turn has left the queue's in-flight state and is therefore no
	// longer busy.
	//
	// It exists for the agent→relay loopback: a `new_session` asked for
	// from inside a turn must be applied only once that turn is over,
	// because ResetSession refuses a busy session (ErrSessionBusy) and
	// resetting mid-turn would destroy the turn that asked. See
	// acp-kit/relaytool.Tools.EndTurn.
	OnTurnEnd func(convID string)
	// HTTPClient is used to fetch attachment bytes (download-to-disk
	// path, plus the inline ImageBlock for vision-capable models).
	// Defaults to http.DefaultClient.
	HTTPClient *http.Client
	// MaxInlineImageBytes caps the raw byte size of an image attachment
	// that the relay will base64-encode into an additive ImageBlock
	// alongside the file:// ResourceLink. Anything larger gets the
	// link-only treatment. Zero falls back to defaultMaxInlineImageBytes
	// (3 MiB — leaves headroom for base64 overhead under the tightest
	// provider cap, Bedrock-Anthropic at 3.75 MB).
	MaxInlineImageBytes int64
	// MaxAttachmentBytes caps how many bytes the relay will download to
	// disk per attachment. Files exceeding the cap are skipped (logged
	// and dropped from the prompt). Zero falls back to
	// defaultMaxAttachmentBytes (100 MiB).
	MaxAttachmentBytes int64
	// AttachmentTTL is how long downloaded attachment files persist on
	// disk before the GC sweep deletes them. Zero falls back to
	// defaultAttachmentTTL (30 days). The router clamps AttachmentTTL
	// to be no shorter than SessionTTL with a warn log so that a live
	// resumed session never points at a swept file.
	AttachmentTTL time.Duration
	// AuthErrorHint, when set, is called if a prompt fails with the
	// agent's "Authentication required" error (JSON-RPC code -32000).
	// Its return value is streamed to the user as ordinary assistant
	// text in place of the raw error, so a bot with no connected
	// provider can offer login instructions instead of a cryptic
	// failure. Called outside Router.mu; must be safe for concurrent
	// use. If nil, or if it returns "", the raw error is surfaced.
	AuthErrorHint func() string

	// LoginNeeded, when set, is asked before a conversation gets a new
	// agent session (not per message). need=true means the agent says
	// the user is not signed in: the turn is answered with text (the
	// login offer) and no session is created. Wired to
	// command.Broker.LoginNeeded.
	LoginNeeded func(ctx context.Context) (text string, need bool)
	// Version is the relay build version, surfaced by !relay.
	Version string
	// AgentCmd is the ACP agent command line, surfaced by !relay.
	AgentCmd string
	// StartTime is the relay process start; uptime in !relay is now-StartTime.
	StartTime time.Time
	// Broker is the chat-command broker. New wires the router's convo
	// Manager into it as its Controller; nil disables chat commands.
	Broker *command.Broker
	// MCPAttachEnabled reports whether the self-hosted MCP `attach` tool
	// is exposed to the agent. When true the sentinel system-prompt
	// clause is suppressed (the tool is self-describing via MCP); the
	// relay-side sentinel scanner remains as a silent fallback.
	MCPAttachEnabled bool
	// AccessKey is the Poe bot access key. When non-empty the relay can
	// upload output attachments (poe-attach directives) and advertise
	// them to the client via `file` SSE events. Empty disables the
	// feature (directives are then forwarded as inert HTML comments).
	AccessKey string
	// UploadEndpoint overrides the Poe attachment-upload endpoint
	// (testing). Empty uses poeupload.DefaultEndpoint.
	UploadEndpoint string
}

// authRequiredCode is the JSON-RPC error code fir returns from
// session/prompt when no provider is authenticated ("Authentication
// required"; data.error names the remedy). Matched structurally so the
// relay can swap the raw error for friendly login guidance.
const authRequiredCode = -32000

// isAuthRequired reports whether err is the agent's "Authentication
// required" prompt error.
func isAuthRequired(err error) bool {
	var re *acp.RequestError
	return errors.As(err, &re) && re.Code == authRequiredCode &&
		re.Message == "Authentication required"
}

// Router is the conv_id → session map.
type Router struct {
	cfg Config

	// titles tracks session retitles still in flight (title.go).
	titles sync.WaitGroup

	// uploader handles output-attachment uploads; nil when AccessKey
	// is unset (feature disabled).
	uploader *poeupload.Uploader

	// active tracks the in-flight turn per conversation so the
	// MCP `attach` tool (relayed from a subprocess) can deliver a file
	// onto the correct live SSE stream. Set for the duration of
	// Agent.Prompt, cleared when the turn ends.
	active *convo.Active

	// ij answers messages that arrive mid-turn; nil when disabled.
	ij               *interject.Interjector
	interjectTimeout time.Duration

	mu       sync.Mutex
	sessions map[string]*sessionState
	// dirs maps convDirName(key) back to the router key; see ConvForDir.
	dirs sync.Map
	// convo is acp-kit's shared conversation core: the sticky !model
	// overrides, the command.Controller and the command Dispatch.
	convo *convo.Manager

	// reactionLogMu serialises appends to the reactions ledger so
	// concurrent reaction events never interleave a partial line.
	reactionLogMu sync.Mutex

	// evictDrainGrace / endTurnAckTimeout are the teardown bounds (see the
	// default* consts). Per-Router fields rather than package vars so a test
	// can tighten them without racing another test's still-running session
	// goroutines; set once in New and never written afterwards.
	evictDrainGrace   time.Duration
	endTurnAckTimeout time.Duration

	// releaseUnsupported fires the "this agent cannot reclaim sessions"
	// warning at most once per Router (i.e. per agent process), not once
	// per reaped session — the condition is a property of the agent.
	releaseUnsupported sync.Once
}

// sessionState tracks one conv_id.
type sessionState struct {
	convID    string
	userID    string
	sessionID acp.SessionId
	cwd       string
	// agentCwd is the cwd sent on the wire: cwd, or the opaque
	// placeholder when Config.AgentCwd is set.
	agentCwd string

	// inbound is the conversation's attachments as of the latest
	// query, newest first; guarded by Router.mu. See files.go.
	inbound []Attachment

	// queue holds pending turnReqs. A single runTurns goroutine
	// (spawned in getOrCreate) consumes from it and owns all
	// Agent.Prompt calls for this session, serialising turns FIFO.
	queue *sessionQueue
	// liveUserMsg is the Poe message_id of the latest user turn run, so
	// a redrive of a running turn is not mistaken for a new message.
	liveUserMsg atomic.Value
	// runStop is closed by gcOnce when the session is evicted; the
	// runTurns goroutine exits on its next wait iteration.
	runStop chan struct{}

	// chunkCh is session-lifetime: created once in getOrCreate, never
	// reassigned. OnUpdate sends to it from any goroutine without any
	// lock — the channel itself is the synchronisation primitive.
	// drainChunks consumes from it for the session's whole lifetime.
	chunkCh chan chunkMsg
	// drainStop is closed by gcOnce when the session is evicted; the
	// drain goroutine exits on the next select iteration.
	drainStop chan struct{}

	// host is the ssh target this session was ACQUIRED for: the resolved
	// Options.Host passed to getOrCreate, or "" when the bot configured
	// no host. It is what was sent as _meta.host on session/new; on the
	// RESUME tier no host is sent at all (the agent's pane already
	// exists wherever it was created) and this records what the
	// conversation asked for. Immutable for the session's lifetime: moving a
	// live session would mean destroying its pane and the agent's
	// context, so a later turn asking for a different host gets a
	// message instead (noteHostChange). Written once in getOrCreate
	// before the session is installed; read-only afterwards.
	host string

	// target is the agent process this session lives in and the
	// filesystem that process sees, resolved once in getOrCreate from
	// the session's host and pinned for the session's lifetime. Every
	// per-session call — prompt, cancel, set_model, resume, release,
	// cwd/attachment provisioning — goes through here rather than
	// Config.Agent, which is only the DEFAULT target. Written once
	// before the session is installed; read-only afterwards.
	target AgentTarget
	// applied tracks the last successfully-applied agent options, so
	// we only call set_model / set_config_option when values change.
	// Read/written only by the runTurns goroutine; no lock needed.
	applied Options

	lastUsedNs int64 // protected by Router.mu

	// systemPrompt is the durable system prompt snapshot selected when
	// this router session was created/resumed. Hot sessions keep their
	// snapshot; new sessions call Config.SystemPromptProvider again.
	systemPrompt string

	// pendingSystemPromptInline, when true, causes the next user-kind
	// Prompt to prepend systemPrompt text to the first content block.
	// Used on the fallback path (agent didn't advertise the
	// session.systemPrompt cap) for fresh sessions and on resume.
	// Read/written only by the runTurns goroutine; no lock needed.
	pendingSystemPromptInline bool

	// seenUserIDs is the set of Poe message_ids of user turns this session
	// has already incorporated into the agent's memory. If an incoming
	// query's latest user turn carries an id already in this set, the user
	// redrove (or edited, when Poe keeps the id) an earlier turn — the
	// agent's history is stale and the session must be reseeded. A clean
	// append always carries a brand-new latest id, so this never trips on
	// Poe's front-truncation of long transcripts (only old turns drop; the
	// latest is still new). Read/written only under Router.mu (getOrCreate).
	seenUserIDs map[string]struct{}

	// seenTurns is the ordered (id, content-hash) fingerprint of every
	// id-bearing turn — user AND bot — of the last query this session
	// incorporated. transcriptDiverged compares the incoming query against
	// it to catch edits and deletes of any PAST turn (not just the latest):
	// a surviving turn whose content changed (user- or bot-edit), a non-front
	// turn removed (delete), or the tail dropped (redrive of an older turn).
	// Poe's benign front-truncation + append leaves it intact. Read/written
	// only under Router.mu (getOrCreate).
	seenTurns []turnFP

	// turnLeaves maps a user turn's Poe message_id to the agent's
	// session-tree leaf id at the end of that turn's reply, so a Poe branch
	// taken from an EARLIER turn can fork at that point instead of the
	// leaf. Filled by recordTurnLeaf; read/written only under Router.mu.
	turnLeaves map[string]string
}

// turnFP is one turn's identity for divergence detection: its Poe message_id
// and a content-hash (role-tagged) of its text. Equality means "same turn,
// unchanged".
type turnFP struct {
	id   string
	hash uint64
	user bool // role == "user"; lets branch detection find the turn a reply answers
}

// turnKind classifies a queued turnReq.
type turnKind int

const (
	turnUser     turnKind = iota // a real Poe user query — never shed on overflow
	turnReaction                 // out-of-band reaction event — may be shed
)

// turnReq is one queued turn for a session. The session's runTurns
// goroutine pops these FIFO and owns the Agent.Prompt call.
//
// Concurrency: the submitter writes all fields before pushing onto the
// queue, then waits on req.done vs req.ctx.Done(). runTurns reads them
// after popping. No locking needed — handoff via the queue's mutex.
type turnReq struct {
	kind      turnKind
	isCommand bool // latest user turn is a slash command (skip flatten + inline sysprompt)
	ctx       context.Context
	sink      ChunkSink
	// opts carries the resolved per-turn parameter values. User turns
	// only: a reaction turn leaves this zero, which is exactly the
	// right display policy for one (its output goes to a discardSink).
	// The relay-side display knobs (ShowThinking / ShowPlans /
	// ShowTools) are forwarded to the drain goroutine via beginTurn.
	opts   Options
	blocks []acp.ContentBlock // prompt content blocks
	// userMsgID is the Poe message_id of the latest user turn (user
	// turns only). The turn's leaf id is recorded under it.
	userMsgID string

	enqueuedAt time.Time
	// done is closed by runTurns AFTER endTurn ack AND sink.Done /
	// Error / Replace has been called. Submitters wait on it for
	// turn completion. Always closed (never sent on) so multiple
	// readers can observe completion.
	done chan struct{}
	// err is set by the runner before closing done. Submitters that
	// care (Prompt) read it after <-done.
	err error
	// recoverable, when true at the moment done is closed, signals the
	// turn failed because the agent no longer holds this ACP session
	// (typed session-not-found). The runner leaves the sink un-finalised
	// so the submit path can evict the stale session, re-create it, and
	// replay the turn ONCE. Only set for user turns.
	recoverable bool
	// noRecover, when true, tells the runner this is the replay attempt
	// (or recovery is otherwise disabled): a session-not-found error is
	// finalised on the sink as a normal error instead of being deferred
	// to the submit path. Bounds recovery to a single retry.
	noRecover bool
	// shed, when true at the moment done is closed, signals the
	// request was dropped by the queue (overflow shed, stop, or
	// age-drop). For reactions the difference is logged but the HTTP
	// response is the same; for user prompts shedding is never
	// silent — push() returns false instead.
	shed bool
}

// reactionMaxAge is the liveness safeguard: reactions older than this
// at dequeue time are dropped without dispatching to the agent. Stops
// a burst of reactions from blocking real prompts indefinitely if the
// agent has stalled.
const reactionMaxAge = 60 * time.Second

// sessionQueueCap bounds the per-session pending queue. Exceeding the
// cap triggers oldest-reaction shedding; real user prompts never shed
// (the queue grows past the cap if it has to).
const sessionQueueCap = 32

// sessionQueue is the per-session FIFO of pending turnReqs: acp-kit's
// shared convo.Queue, with reactions sheddable on overflow and real user
// prompts never dropped. runTurns blocks on it when empty.
type sessionQueue = convo.Queue[*turnReq]

func newSessionQueue() *sessionQueue {
	return convo.NewQueue(sessionQueueCap,
		func(r *turnReq) bool { return r.kind == turnReaction },
		func(dropped *turnReq) {
			dropped.shed = true
			close(dropped.done)
			kitlog.Debugf("sessionQueue: shed oldest reaction (age=%s) to make room",
				time.Since(dropped.enqueuedAt))
		})
}

// finalizeShed closes out turns that were shed by stop(): a user turn
// gets a real, user-visible terminal event so the caller's HTTP response
// carries a reason instead of the handler's empty-answer backstop, then
// done is closed to release the submitter. Reactions use a discardSink,
// so this is a no-op body for them. Must be called WITHOUT Router.mu held.
func finalizeShed(reqs []*turnReq) {
	for _, req := range reqs {
		req.shed = true
		if req.kind == turnUser {
			_ = req.sink.Error("relay: session was reset before this turn ran — please send it again", "user_caused_error")
			_ = req.sink.Done()
			req.err = errTurnShed
		}
		close(req.done)
	}
}

// errTurnShed is the error a shed user turn reports to its submitter. The
// sink has already been finalised by finalizeShed, so submitTurn must not
// write to it again.
var errTurnShed = errors.New("turn shed: session was reset")

// chunkMsg is a message on the session-lifetime chunkCh. Exactly one
// field is meaningful per message kind:
//
//	beginTurn != nil  — turn is starting; sink and options are attached.
//	endTurn   != nil  — turn is ending; drain closes the channel to ack.
//	otherwise         — a streaming chunk notification from OnUpdate.
type chunkMsg struct {
	notif     acp.SessionNotification // chunk (when beginTurn == nil && endTurn == nil)
	beginTurn *turnDef                // start-of-turn control message
	endTurn   chan struct{}           // end-of-turn control message; drain closes to ack
	notice    *client.Notice          // agent notice (client.NoticeSink)
}

// turnDef carries per-turn configuration forwarded to the drain goroutine.
type turnDef struct {
	sink         ChunkSink
	showThinking bool
	// showPlans renders ACP `plan` updates into the transient keepalive
	// frame (never the answer body — plans are replaced wholesale on
	// every update, so appending each revision would spam the answer).
	showPlans bool
	// showTools emits one durable blockquote line per ACP `tool_call`
	// (turn START only, never tool_call_update) so a tool-heavy turn
	// leaves a readable trace instead of just an animated spinner.
	showTools bool
	// showToolDetails renders each tool call's `content` blocks under
	// its durable line, and one extra group per TERMINAL
	// (completed/failed) tool_call_update carrying the result. Only
	// consulted when showTools is true.
	showToolDetails bool
	// tools remembers, per turn, the title of each tool_call seen (by
	// ToolCallId) so a later tool_call_update can be rendered with the
	// call it belongs to, and whether its terminal group was already
	// emitted. Non-nil only when detail rendering is on; the map lives
	// and dies with the turn.
	tools map[acp.ToolCallId]*toolState
	// lastTool / lastToolOK remember which tool call produced the most
	// recent DURABLE tool write (start line or terminal group). A
	// terminal update for that same call, with nothing written since,
	// renders its marker without a label — the line it completes is
	// directly above. Any other write clears the adjacency: either it
	// is a different tool (lastTool changes) or it is message/thought
	// text (chunkMode leaves chunkTool).
	lastTool   acp.ToolCallId
	lastToolOK bool
	// scanner extracts poe-attach directives from message chunks; nil
	// when output attachments are disabled.
	scanner *attachScanner
	// escaper defuses reserved double-dash flag tokens in message text
	// before they reach the user (see flagescape.go). Always set for a
	// normal turn; nil-safe at the call sites.
	escaper *flagEscaper
}

// emitMessage forwards already-escaped message text to the scanner (which
// may intercept attach directives) or straight to the sink.
func (td *turnDef) emitMessage(s string) {
	if s == "" {
		return
	}
	if td.scanner != nil {
		td.scanner.Feed(s)
		return
	}
	_ = td.sink.Text(s)
}

// flushMessage releases any partial token the escaper is holding, then
// flushes the scanner. Call at end of turn and before anything that
// interrupts message text — a thought chunk or a durable tool line — so
// held text never lands out of order.
func (td *turnDef) flushMessage() {
	if td.escaper != nil {
		td.emitMessage(td.escaper.flush())
	}
	if td.scanner != nil {
		td.scanner.Flush()
	}
}

// markToolWrite records that a durable tool write for id just landed.
func (td *turnDef) markToolWrite(id acp.ToolCallId) {
	td.lastTool, td.lastToolOK = id, true
}

// toolAdjacent reports whether the last thing written to the body was a
// durable tool write for this same call. Both halves matter: chunkMode
// still being chunkTool rules out intervening message/thought text, and
// lastTool matching rules out another tool call's line or group — the
// agent batches independent calls routinely.
func (td *turnDef) toolAdjacent(id acp.ToolCallId, mode chunkKind) bool {
	return mode == chunkTool && td.lastToolOK && td.lastTool == id
}

// chunkKind classifies the most recent stream chunk written to the sink.
type chunkKind int

const (
	chunkNone    chunkKind = iota // no chunks yet this turn
	chunkMessage                  // last chunk was an AgentMessageChunk
	chunkThought                  // last chunk was an AgentThoughtChunk
	chunkTool                     // last write was a durable tool-call line
)

// New creates a router.
func New(cfg Config) (*Router, error) {
	if cfg.Agent == nil {
		return nil, fmt.Errorf("router: nil Agent")
	}
	if cfg.StateDir == "" {
		return nil, fmt.Errorf("router: empty StateDir")
	}
	if cfg.SessionTTL == 0 {
		cfg.SessionTTL = 2 * time.Hour
	}
	if cfg.SessionCreateTimeout == 0 {
		cfg.SessionCreateTimeout = defaultSessionCreateTimeout
	}
	if cfg.AgentDeathGrace == 0 {
		cfg.AgentDeathGrace = defaultAgentDeathGrace
	}
	if cfg.AttachmentTTL == 0 {
		cfg.AttachmentTTL = defaultAttachmentTTL
	}
	if cfg.AttachmentTTL < cfg.SessionTTL {
		// A live resumed session must never reference a swept file.
		log.Printf("router: AttachmentTTL=%s < SessionTTL=%s; clamping AttachmentTTL up to SessionTTL",
			cfg.AttachmentTTL, cfg.SessionTTL)
		cfg.AttachmentTTL = cfg.SessionTTL
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.SystemPromptProvider == nil {
		cfg.SystemPromptProvider = func() string { return "" }
	}
	if err := os.MkdirAll(filepath.Join(cfg.StateDir, "convs"), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir state: %w", err)
	}
	r := &Router{cfg: cfg, sessions: make(map[string]*sessionState), active: convo.NewActive(),
		evictDrainGrace: defaultEvictDrainGrace, endTurnAckTimeout: defaultEndTurnAckTimeout}
	r.active.OnCancel = r.cancelSession
	ijCfg := cfg.Interject
	ijCfg.Logf = log.Printf
	r.ij = interject.New(agentDispatch{}, ijCfg)
	r.interjectTimeout = interjectTimeout
	r.convo = mustConvo(r.newConvo())
	if cfg.AccessKey != "" {
		r.uploader = poeupload.New(cfg.AccessKey, cfg.UploadEndpoint, cfg.HTTPClient)
	}
	return r, nil
}

// systemPromptForSession asks the configured provider for the system
// prompt to attach to a fresh session and, when non-empty, prepends the
// transport contract clause. Called from getOrCreate per new/resumed
// session — never per turn — so providers backed by mutable host state
// (e.g. an on-disk skills directory) yield fresh content for each new
// conversation without restarting the relay.
func (r *Router) systemPromptForSession() string {
	text := r.cfg.SystemPromptProvider()
	if text == "" {
		return ""
	}
	clause := strings.TrimSpace(transportContractClause)
	if r.uploader != nil && !r.cfg.MCPAttachEnabled {
		clause += "\n\n" + strings.TrimSpace(attachContractClause)
	}
	return clause + "\n\n" + text
}

// attachContractClause documents the output-attachment directive. It
// is appended to the transport contract only when uploads are enabled
// (the bot has an access key), so the agent is never told about a
// capability the relay cannot honour. Prose lives in
// attach-contract.md so it can be edited as markdown (backticks and
// all) instead of a Go raw string literal.
//
//go:embed attach-contract.md
var attachContractClause string

// transportContractClause is prepended to the provider-supplied system
// prompt so the agent understands the relay's I/O contract: how
// synthetic out-of-band turns are marked, that the user is only
// reachable as the response to one of their own turns (no back-channel
// exists), that the user may not be co-located on this host — they may
// be on mobile or a browser with no shell, tmux, or local file access —
// that a failed tool result is a step to retry, not a reason to yield
// the turn, and that operating on the relay itself is an ordinary
// inline action. Reaction turns are queued FIFO with real user prompts
// and share the same session history, but their responses are
// discarded.
//
// The prose lives in contract.md rather than a Go raw string literal:
// it is still embedded in the binary and injected UNCONDITIONALLY on
// every turn (it is an invariant, not a trigger-gated skill), but it
// can be edited as markdown and reviewed as prose.
//
//go:embed contract.md
var transportContractClause string

// OnUpdate implements client.SessionUpdateSink. It enqueues the
// notification on the session-lifetime chunkCh. No lock is needed:
// chunkCh is set once at session creation and never reassigned; the
// channel itself serialises concurrent senders.
//
// Corner-case note: the ACP SDK spawns one goroutine per notification
// (go c.handleInbound). A goroutine created for turn N could in theory
// be scheduled after turn N's endTurn sentinel has been drained. If
// that happens the chunk lands when td==nil and is silently dropped.
// Cross-contamination into turn N+1 is not possible in practice: the
// next beginTurn only arrives after the current HTTP response completes
// and a new request is received — seconds to minutes later.
func (s *sessionState) OnUpdate(_ context.Context, n acp.SessionNotification) error {
	select {
	case s.chunkCh <- chunkMsg{notif: n}:
	case <-s.drainStop:
	}
	return nil
}

// OnNotice implements client.NoticeSink: the agent's out-of-band
// operational messages (acp-kit notices, stable ACP `notice` updates —
// rate-limit retries, failed compaction). Like zulip-acp, a notice is
// never part of the answer: it relabels the live keepalive spinner
// (latest wins) and is dropped outside a turn, where Poe has no
// connection to show it on. It goes through chunkCh so it stays
// ordered with the turn's updates and touches td only on the drain
// goroutine.
func (s *sessionState) OnNotice(_ context.Context, n client.Notice) error {
	select {
	case s.chunkCh <- chunkMsg{notice: &n}:
	case <-s.drainStop:
	}
	return nil
}

// noticeLabel renders a notice as a one-line spinner label, or "" when
// it has no text. Warnings and errors carry a ⚠️ so they read as such.
func noticeLabel(n client.Notice) string {
	text := capLabel(collapseSpace(n.Text))
	if text == "" {
		return ""
	}
	if n.Level == "warning" || n.Level == "error" {
		return "⚠️ " + text
	}
	return text
}

// drainChunks runs for the entire session lifetime, processing begin/end
// turn control messages and chunk notifications in arrival order. It exits
// when drainStop is closed. All per-turn state is local to this goroutine —
// no synchronisation required.
func (s *sessionState) drainChunks() {
	var (
		td        *turnDef
		first     bool
		chunkMode chunkKind
	)
	for {
		select {
		case <-s.drainStop:
			return
		case msg := <-s.chunkCh:
			switch {
			case msg.beginTurn != nil:
				td = msg.beginTurn
				first = false
				chunkMode = chunkNone
			case msg.endTurn != nil:
				if td != nil {
					td.flushMessage()
				}
				td = nil
				close(msg.endTurn) // ack: Prompt can proceed
			case msg.notice != nil:
				if l := noticeLabel(*msg.notice); td != nil && l != "" {
					td.sink.ToolActivity(l)
				}
			case td != nil:
				// Chunk within an active turn.
				drainProcessChunk(msg.notif, td, &first, &chunkMode)
				// td == nil: late-arriving chunk outside a turn — drop.
			}
		}
	}
}

// drainProcessChunk handles one chunk notification. Called only from
// drainChunks so the pointer arguments need no synchronisation.
func drainProcessChunk(n acp.SessionNotification, td *turnDef, first *bool, chunkMode *chunkKind) {
	// Extract dev.acp-kit.status-line/v1 _meta before any early returns:
	// the extension can ride along on ANY session/update kind (e.g.
	// plan, tool_call), not just AgentMessageChunk/AgentThoughtChunk.
	if mood, plan, ok := statusline.ParseMeta(n.Meta); ok {
		td.sink.SetStatus(mood, plan)
	}
	u := n.Update
	// ONE classifier for "the agent is working", acp-kit's, evaluated on
	// the RAW update before any user-facing filtering. Previously the
	// wedge clock was reset only as a side effect of what the branches
	// below happened to render, so an agent whose output the user had
	// switched off (thoughts with show_thinking off) or whose chunks were
	// empty looked identical to a hung one and was eventually cut.
	// Filtering is a display choice; it is not evidence about the agent.
	if client.IsProgress(u) {
		td.sink.Progress()
	}
	var (
		kind chunkKind
		text string
	)
	switch {
	case u.AgentMessageChunk != nil && u.AgentMessageChunk.Content.Text != nil:
		kind, text = chunkMessage, u.AgentMessageChunk.Content.Text.Text
	case u.AgentThoughtChunk != nil && u.AgentThoughtChunk.Content.Text != nil:
		kind, text = chunkThought, u.AgentThoughtChunk.Content.Text.Text
	case u.ToolCall != nil:
		// A tool_call is genuine progress. It always resets the wedge
		// clock and labels the keepalive spinner (transient, no body
		// text). When show_tools is on it ALSO leaves a durable
		// one-line trace in the answer body — that line is ordinary
		// user-visible content, so it goes through sink.Text and
		// legitimately marks realWritten / resets the stall clock.
		td.sink.ToolActivity(toolActivityLabel(u.ToolCall.Title, u.ToolCall.Kind))
		if td.showTools {
			emitToolLine(td, first, chunkMode, u.ToolCall.Title, u.ToolCall.Kind)
			td.markToolWrite(u.ToolCall.ToolCallId)
			if td.showToolDetails {
				td.rememberTool(u.ToolCall.ToolCallId, u.ToolCall.Title, u.ToolCall.Kind)
				emitToolDetail(td, u.ToolCall.ToolCallId, u.ToolCall.Content)
			}
		}
		return
	case u.ToolCallUpdate != nil:
		// Deliberately spinner-only: a running tool emits many updates
		// per call, and one body line each would drown the answer. The
		// single exception, when show_tool_details is on, is the
		// TERMINAL update — it carries the outcome and the result text,
		// which is the whole point of the detail rendering.
		td.sink.ToolActivity(toolUpdateLabel(u.ToolCallUpdate))
		if td.showTools && td.showToolDetails {
			emitToolResult(td, first, chunkMode, u.ToolCallUpdate)
		}
		return
	case u.Plan != nil:
		// The plan REPLACES the previous one (ACP semantics), and it is
		// rendered in the transient keepalive frame, not the body.
		if td.showPlans {
			td.sink.SetPlan(planEntries(u.Plan.Entries))
		}
		return
	default:
		// available_commands_update etc. suppressed in v1.
		return
	}
	if text == "" || (kind == chunkThought && !td.showThinking) {
		return
	}
	var prefix string
	switch {
	case *chunkMode == chunkNone && kind == chunkThought:
		prefix = "> _Thinking…_\n> "
	case *chunkMode != chunkThought && kind == chunkThought:
		prefix = "\n\n> _Thinking…_\n> "
	case *chunkMode == chunkThought && kind == chunkMessage:
		prefix = "\n\n"
	case *chunkMode == chunkTool && kind == chunkMessage:
		// Separate the message from the tool-line blockquote: without a
		// blank line Markdown would fold the text INTO the quote block.
		prefix = "\n\n"
	}
	*chunkMode = kind
	if !*first {
		*first = true
		td.sink.FirstChunk()
	}
	if kind == chunkThought {
		// A thought chunk interrupts message text: release any token the
		// escaper holds and flush the scanner so held text never lands
		// after the thought.
		td.flushMessage()
		// Continue the blockquote across newlines inside the thought
		// chunk so Poe's Markdown renderer keeps it as one block.
		text = strings.ReplaceAll(text, "\n", "\n> ")
	}
	if kind == chunkMessage {
		if prefix != "" {
			_ = td.sink.Text(prefix)
		}
		if td.escaper != nil {
			text = td.escaper.feed(text)
		}
		td.emitMessage(text)
		return
	}
	_ = td.sink.Text(prefix + text)
}

// toolActivityLabel derives a short keepalive-spinner label from a
// tool_call's title (preferred) or kind. Returns "" when neither is
// usefully populated, so the spinner falls back to the default
// "Thinking" verb. The label is rendered inside a single-line Markdown
// blockquote+italic spinner, so interior whitespace (newlines/tabs) is
// collapsed to single spaces to keep the frame on one line.
func toolActivityLabel(title string, kind acp.ToolKind) string {
	if l := capLabel(collapseSpace(title)); l != "" {
		return l
	}
	return capLabel(collapseSpace(string(kind)))
}

// toolUpdateLabel derives the label from a tool_call_update, whose
// title, kind and content are all optional.
//
// Precedence is title → text content → kind. Content beats kind on
// purpose: agents that report mid-run progress do it in the update's
// content ("wait poll 7: step 1/1 Bash") while leaving the title unset
// and the kind at whatever the call started as, so preferring the kind
// would keep showing a generic verb for the whole call. Only the first
// line of a text block is considered, whitespace-collapsed and length-
// guarded, so a multi-KB tool result cannot become the spinner label.
func toolUpdateLabel(u *acp.SessionToolCallUpdate) string {
	title, _ := u.Title.Value()
	if l := capLabel(collapseSpace(title)); l != "" {
		return l
	}
	if l := capLabel(updateContentLabel(patchVal(u.Content))); l != "" {
		return l
	}
	kind, _ := u.Kind.Value()
	return capLabel(collapseSpace(string(kind)))
}

// maxProgressLineRunes bounds the first line of a tool_call_update's
// text content that may be used as a spinner label. A progress note is
// a short sentence; anything longer is tool OUTPUT (a log, a diff, a
// JSON dump) and saying its opening line is noise, not progress.
const maxProgressLineRunes = 120

// updateContentLabel returns the first usable progress line from a
// tool_call_update's content: the first line of the first text block
// that is non-empty and within maxProgressLineRunes. Non-text blocks
// (diffs, terminals, images) are skipped — they have no one-line
// spinner rendering.
func updateContentLabel(content []acp.ToolCallContent) string {
	for _, c := range content {
		if c.Content == nil || c.Content.Content.Text == nil {
			continue
		}
		first, _, _ := strings.Cut(c.Content.Content.Text.Text, "\n")
		line := collapseSpace(first)
		if line == "" || len([]rune(line)) > maxProgressLineRunes {
			continue
		}
		return line
	}
	return ""
}

// collapseSpace trims and collapses all runs of whitespace (including
// newlines and tabs) in s to single spaces, so a multi-line tool title
// can't break the one-line spinner blockquote.
func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// capLabel bounds a spinner label to statusline.MaxTrailingFieldRunes
// runes so a verbose tool title can't blow up the transient status line.
// The activity label is the LAST segment of the spinner, so it gets the
// wider trailing cap: a 12-rune clip turns "wait poll 7: step 1/1 Bash"
// into "wait poll 7", and nothing follows it that a longer label could
// push off a narrow screen. Rune-aware so it never splits a multi-byte
// sequence.
func capLabel(s string) string { return capRunes(s, statusline.MaxTrailingFieldRunes) }

// capRunes truncates s to at most n runes. Rune-aware so it never splits
// a multi-byte sequence (an emoji tool title stays valid UTF-8).
func capRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// maxProgressRunes bounds text in the progress surfaces — the durable
// tool line and the transient plan checklist. Deliberately wider than
// statusline.MaxFieldRunes (which sizes a segment of a one-line status
// header shared with the mood/plan/provider fields): these get a whole
// line to themselves, and "go test ./internal/..." truncated to twelve
// runes would tell the user nothing. Still bounded, because the plan
// checklist is re-sent on every keepalive frame.
const maxProgressRunes = 72

// toolLineFallbackLabel is used when a tool_call carries neither a
// usable title nor a kind, so the durable line still says something.
const toolLineFallbackLabel = "tool"

// toolLineLabel derives the durable tool line's text: title preferred,
// else the ACP kind, else a neutral fallback. Same title/kind precedence
// as toolActivityLabel and the same whitespace collapsing (a multi-line
// title must never break the one-line blockquote), but capped at the
// wider maxProgressRunes because the line is not sharing space with the
// status header's other segments.
func toolLineLabel(title string, kind acp.ToolKind) string {
	if l := capRunes(collapseSpace(title), maxProgressRunes); l != "" {
		return l
	}
	if l := capRunes(collapseSpace(string(kind)), maxProgressRunes); l != "" {
		return l
	}
	return toolLineFallbackLabel
}

// emitToolLine writes the durable one-line record of a starting tool
// call into the answer body, e.g.
//
//	> `🔧 go test ./...`
//
// Shape rules, all load-bearing:
//
//   - One line, always. toolLineLabel whitespace-collapses and rune-caps
//     the title, so a multi-line or novel-length tool title cannot break
//     the blockquote across lines.
//   - Wrapped in a code span with every backtick stripped from the label.
//     A code span with no interior backtick cannot be escaped from, so a
//     hostile tool title can neither inject Markdown nor unbalance the
//     frame. Reserved "--flag" tokens are still defused
//     (poeproto.EscapeReservedFlags) because Poe's chat client rejects a
//     message containing one — see poeproto/reserved.go.
//   - Newline-delimited by chunkMode: consecutive tool lines are joined
//     with a single "\n" so they render as successive lines of ONE
//     blockquote; a preceding message/thought gets a blank line so the
//     quote starts its own block.
//
// The line is ordinary user-visible content: it goes through sink.Text,
// so it marks realWritten and resets the stall clock exactly like agent
// text. That is intended, and it has one deliberate consequence: the
// handler's gated-cancel discriminator (realWritten → a disconnect is a
// real user Stop; not-yet-written → a transport drop to absorb and
// buffer for redrive) now flips at the first tool call rather than at
// the agent's first prose. Once the user has seen output, a drop is far
// more likely a Stop than a glitch — and show_tools=false restores the
// old window. See TestHandler_ToolLineIsFirstOutputAndGatesCancel.
func emitToolLine(td *turnDef, first *bool, chunkMode *chunkKind, title string, kind acp.ToolKind) {
	label := toolLineLabel(title, kind)
	prefix := openToolBlock(td, first, chunkMode)
	line := "> `" + toolKindEmoji(kind) + " " + strings.ReplaceAll(label, "`", "'") + "`"
	_ = td.sink.Text(prefix + poeproto.EscapeReservedFlags(line))
}

// openToolBlock prepares the stream for a durable tool-block write and
// returns the separator that must precede it. Shared by the tool line
// and the tool-result group so both join/interrupt surrounding text
// identically.
func openToolBlock(td *turnDef, first *bool, chunkMode *chunkKind) string {
	// A tool line interrupts message text: release any partial token the
	// escaper holds and flush the scanner first, so held text can never
	// land after the line that logically follows it.
	td.flushMessage()

	var prefix string
	switch *chunkMode {
	case chunkNone:
		// First write of the turn: no separator, or the answer would
		// open with stray blank lines.
	case chunkTool:
		// Continue the same blockquote block, one line per tool.
		prefix = "\n"
	default:
		// Break out of message/thought text into a fresh quote block.
		prefix = "\n\n"
	}
	*chunkMode = chunkTool
	if !*first {
		*first = true
		td.sink.FirstChunk()
	}
	return prefix
}

// toolKindEmoji maps an ACP tool kind to a single glyph for the durable
// tool line. Deliberately one emoji per kind and a neutral fallback:
// the line is a skim aid, not a decoration contest.
func toolKindEmoji(kind acp.ToolKind) string {
	switch kind {
	case acp.ToolKindRead:
		return "📖"
	case acp.ToolKindEdit:
		return "✏️"
	case acp.ToolKindDelete:
		return "🗑️"
	case acp.ToolKindMove:
		return "📦"
	case acp.ToolKindSearch:
		return "🔍"
	case acp.ToolKindExecute:
		return "🔧"
	case acp.ToolKindFetch:
		return "🌐"
	case acp.ToolKindThink:
		return "💭"
	case acp.ToolKindSwitchMode:
		return "🔀"
	default:
		return "🛠️"
	}
}

// planEntries normalises an ACP plan into the renderable form the sink
// keeps for the transient keepalive frame. Each entry's text is
// whitespace-collapsed and rune-capped here (at the source) so the
// renderer can assume one safe line per entry, and reserved "--flag"
// tokens are defused just like message text. Entries with no content
// survive as empty strings — the renderer drops them.
func planEntries(entries []acp.PlanEntry) []statusline.PlanEntry {
	out := make([]statusline.PlanEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, statusline.PlanEntry{
			Content: poeproto.EscapeReservedFlags(capRunes(collapseSpace(e.Content), maxProgressRunes)),
			Status:  string(e.Status),
		})
	}
	return out
}

// Prompt handles one Poe query end-to-end. Submits the turn onto the
// session's queue and waits for the per-session runTurns goroutine to
// drive it to completion (FIFO with any other queued turns, including
// out-of-band reactions). The query slice is the full Poe-supplied
// conversation; on a cold-path new session with prior turns, the
// transcript is flattened so the agent has context.
func (r *Router) Prompt(ctx context.Context, convID, userID string, query []Turn, opts Options, sink ChunkSink) error {
	if convID == "" {
		convID = "default"
	}
	// Sticky per-conv model override (set via the !model command) wins
	// over the per-turn Poe parameter so the choice survives turns.
	if ov, ok := r.convo.Overrides().Get(convID); ok {
		opts.Model = ov
	}
	// Effective text for the latest user turn: Poe content if non-empty,
	// else a synthesised attachment placeholder, else "" (rejected). When
	// query has no user turn, latestUserTurnRef returns the zero Turn and
	// userTurnText returns "" — same rejection path, no special case.
	latestTurn, _ := latestUserTurnRef(query)
	latestText := userTurnText(latestTurn)
	if latestText == "" {
		_ = sink.Error("empty user message", "user_caused_error")
		_ = sink.Done()
		return fmt.Errorf("empty user message")
	}

	st, freshSeed, err := r.getOrCreate(ctx, convID, userID, query, opts.Host)
	if answerLoginNeeded(err, sink) {
		return nil
	}
	if err != nil {
		r.failTurn(sink, "relay", err, nil)
		return err
	}

	// Build the prompt content blocks now (attachment download uses the
	// HTTP request ctx; doing it here keeps the runner thin and the
	// disk/network IO interruptible by the caller).
	// A slash command (e.g. "/session", produced by !cmd passthrough) must
	// reach the agent as the LEADING text or it will not be dispatched as a
	// command. Skip transcript flattening / inline injection so the "/" stays first.
	isCommand := strings.HasPrefix(strings.TrimSpace(latestText), "/")

	if !isCommand && r.interjectTurn(ctx, st, latestTurn.MessageID, latestText, sink) == ijHandled {
		return nil
	}

	blocks := r.buildPromptBlocks(ctx, st, query, latestTurn, latestText, freshSeed, isCommand)

	return r.submitTurn(ctx, convID, userID, query, latestTurn, latestText, opts, sink, st, blocks, isCommand, false)
}

// buildPromptBlocks assembles the ACP content blocks for a turn: the prompt
// text (or the flattened transcript on a fresh-seed cold start) followed by
// any attachment blocks for the latest user turn. A slash-command turn is
// never flattened so the leading "/" survives for agent-side dispatch.
func (r *Router) buildPromptBlocks(ctx context.Context, st *sessionState, query []Turn, latestTurn Turn, latestText string, freshSeed, isCommand bool) []acp.ContentBlock {
	cwd := st.cwd
	promptText := latestText
	if freshSeed && !isCommand {
		promptText = flattenTranscript(query)
	}
	blocks := []acp.ContentBlock{acp.TextBlock(promptText)}
	r.recordInbound(st, query)
	embedded := st.agent().Caps().EmbeddedContext
	// latestTurn is non-zero here: latestText is only non-empty when
	// the query had a user turn, and the caller short-circuited otherwise.
	msgID := turnMsgID(latestTurn)
	used := map[string]struct{}{}
	var parts []attachmentParts
	staged := false
	for _, a := range latestTurn.Attachments {
		if a.URL == "" {
			continue
		}
		p := r.attachmentBlocks(ctx, cwd, msgID, used, a, embedded)
		staged = staged || p.staged
		parts = append(parts, p)
	}
	// Staged files live under the conv cwd on THIS disk; if the agent
	// runs elsewhere it must be given them, or every file:// link in
	// this prompt points at nothing on its side. Push once per message,
	// after all downloads have completed and their roots are closed.
	if staged {
		msgDir := filepath.Join(cwd, attachmentDirName, msgID)
		if err := st.provisioner().Push(context.WithoutCancel(ctx), msgDir, filepath.Join(cwd, attachmentDirName)); err != nil {
			// A prompt is never failed because of attachment IO — but
			// it must not carry paths the agent cannot open either, so
			// every staged attachment degrades to its https link.
			log.Printf("WARN attachment push to the agent's host failed (msg=%s): %v — this message's files degrade to https links", msgID, err)
			for i := range parts {
				if parts[i].staged {
					parts[i].blocks = parts[i].fallback
				}
			}
		}
	}
	for _, p := range parts {
		blocks = append(blocks, p.blocks...)
	}
	return blocks
}

// submitTurn pushes a user turn onto the session queue and waits for it. On a
// recoverable session-not-found failure (the agent released or idle-reaped the
// session) it evicts the stale session, re-creates one, and replays the turn
// exactly once (recovered guards against retry loops).
// defaultAgentDeathGrace is the fallback for Config.AgentDeathGrace.
const defaultAgentDeathGrace = 250 * time.Millisecond

// agentDownMsg is what a user sees when their turn failed because the
// backing agent process is gone. It is deliberately a `text` frame, not
// a Poe `error` event: Poe does not surface the error event's text to
// the user, which is exactly how the 2026-08-28 incident produced silent
// empty replies for hours.
const agentDownMsg = "⚠️ The backing agent is not running — the relay is restarting it. Please send that again in a moment."

// agentGone reports whether the agent process has exited. It is only
// consulted on a failed turn: the ACP error itself is useless for this
// (a dead child surfaces as JSON-RPC -32603 carrying a stringified
// "write |1: broken pipe", so errors.Is against syscall.EPIPE cannot
// work), whereas the process's own exit is unambiguous. A short grace
// closes the race where the failing write beats the wait() by a
// millisecond.
func (r *Router) agentGone(a Agent) bool {
	if a == nil {
		a = r.cfg.Agent
	}
	if a.Err() != nil {
		return true
	}
	t := time.NewTimer(r.cfg.AgentDeathGrace)
	defer t.Stop()
	select {
	case <-a.Done():
		return true
	case <-t.C:
		return false
	}
}

// provisionError marks a session that could not be created because the
// agent's host would not take its working directory. It is separated
// from every other session-creation failure for one reason: the user
// must SEE it. Poe does not render the text of an `error` event (the
// 2026-08-28 incident), and this particular failure's whole character
// is that the alternative — carrying on with a cwd the agent cannot
// use — is invisible. So it is reported as assistant text.
type provisionError struct{ err error }

func (e provisionError) Error() string {
	return "provision conv dir on the agent's host: " + e.err.Error()
}
func (e provisionError) Unwrap() error { return e.err }

// loginNeededError is returned by getOrCreate when the agent reports
// the user is not signed in; text is the login offer to show.
type loginNeededError struct{ text string }

func (e loginNeededError) Error() string { return "login needed" }

// answerLoginNeeded finishes the turn with the login offer when err is a
// loginNeededError. Not a failure, so plain text: Poe does not render
// the text of error events.
func answerLoginNeeded(err error, sink ChunkSink) bool {
	var lne loginNeededError
	if !errors.As(err, &lne) {
		return false
	}
	_ = sink.Text(lne.text)
	_ = sink.Done()
	return true
}

// agentStartError marks a session that could not be created because the
// agent process for the chosen host could not be started — a pooled
// host whose box is down or whose agent command is wrong. Like
// provisionError it is reported as visible assistant text: the user
// picked that host, so the user is the one who can pick another.
type agentStartError struct {
	host string
	err  error
}

func (e agentStartError) Error() string {
	return "start agent for host " + e.host + ": " + e.err.Error()
}
func (e agentStartError) Unwrap() error { return e.err }

// agentBoundError ties a failure to the agent process it happened on.
//
// Session acquisition can fail for a conversation whose agent is a
// POOLED process, and the reason is often that that very process has
// just died. failTurn's outage check has no session to consult at that
// point — the session is exactly what failed to be created — so it
// would judge liveness by the DEFAULT agent and report a generic
// `error` event, which Poe renders as an empty bubble. Carrying the
// agent on the error keeps the "the agent is not running" answer
// available on the one path that cannot look it up.
type agentBoundError struct {
	agent Agent
	err   error
}

func (e agentBoundError) Error() string { return e.err.Error() }
func (e agentBoundError) Unwrap() error { return e.err }

// bindAgent tags err with the agent it happened on, so failTurn can
// still tell an outage from an ordinary failure.
func bindAgent(a Agent, err error) error { return agentBoundError{agent: a, err: err} }

// agentStartFailedMsg prefixes the user-visible form of an agentStartError.
const agentStartFailedMsg = "⚠️ The agent for the selected host could not be started, so this conversation was not started: "

// provisionFailedMsg prefixes the user-visible form of a provisionError.
const provisionFailedMsg = "⚠️ The agent's host could not be prepared for this conversation, so it was not started: "

// failTurn terminates a failed turn on the user's stream. When the agent
// process is gone it says so in plain language as visible text; anything
// else keeps the existing `error` event with its diagnostic prefix — bar
// a provisionError, which is text for the same reason.
func (r *Router) failTurn(sink ChunkSink, prefix string, err error, a Agent) {
	if a == nil {
		var abe agentBoundError
		if errors.As(err, &abe) {
			a = abe.agent
		} else {
			a = r.cfg.Agent
		}
	}
	if r.agentGone(a) {
		log.Printf("agent is gone (%v); reporting the outage to the user instead of %q", a.Err(), err)
		_ = sink.Text(agentDownMsg)
		_ = sink.Done()
		return
	}
	var pe provisionError
	if errors.As(err, &pe) {
		_ = sink.Text(provisionFailedMsg + pe.err.Error())
		_ = sink.Done()
		return
	}
	var ae agentStartError
	if errors.As(err, &ae) {
		_ = sink.Text(agentStartFailedMsg + ae.err.Error())
		_ = sink.Done()
		return
	}
	_ = sink.Error(fmt.Sprintf("%s: %v", prefix, err), "user_caused_error")
	_ = sink.Done()
}

func (r *Router) submitTurn(ctx context.Context, convID, userID string, query []Turn, latestTurn Turn, latestText string, opts Options, sink ChunkSink, st *sessionState, blocks []acp.ContentBlock, isCommand, recovered bool) error {
	req := &turnReq{
		kind:       turnUser,
		isCommand:  isCommand,
		ctx:        ctx,
		sink:       sink,
		opts:       opts,
		blocks:     blocks,
		userMsgID:  latestTurn.MessageID,
		enqueuedAt: r.cfg.Now(),
		done:       make(chan struct{}),
		noRecover:  recovered,
	}
	if !st.queue.Push(req) {
		// Session was being torn down between getOrCreate and push.
		// Treat as a transient error to the caller.
		_ = sink.Error("relay: session unavailable", "user_caused_error")
		_ = sink.Done()
		return fmt.Errorf("session queue stopped")
	}

	select {
	case <-req.done:
		// The agent forgot this session (released/idle-reaped). The runner
		// left the sink un-finalised; recover once by recreating the session
		// and replaying the turn.
		if req.recoverable && !recovered {
			return r.recoverAndReplay(ctx, convID, userID, query, latestTurn, latestText, opts, sink, st, isCommand)
		}
		// Runner has finished — sink.Done/Error/Replace already fired.
		return req.err
	case <-ctx.Done():
		// Caller-side bail: wait for the runner to finish anyway so the
		// shared sink isn't written to after the HTTP response goroutine
		// has returned. The handler's external Cancel path will have
		// already issued session/cancel, so the agent (and runner) will
		// unwind promptly.
		//
		// This wait is deliberately unbounded, and it is the reason a
		// worker drain must be bounded from the OUTSIDE: an agent that
		// ignores session/cancel leaves the runner (and therefore this
		// handler, and therefore http.Server.Shutdown) parked here
		// forever. Bounding it here instead would mean returning while
		// the runner may still write to the sink — i.e. touching the
		// ResponseWriter after ServeHTTP returned, which net/http
		// forbids. So the escape hatch lives one level up: the worker's
		// -drain-deadline force-closes and exits (see
		// internal/supervisor/drain.go), and the process teardown
		// reclaims this goroutine.
		<-req.done
		if req.err != nil {
			return req.err
		}
		return ctx.Err()
	}
}

// recoverAndReplay handles a single session-not-found recovery: evict the
// stale session (stopping its goroutines), re-acquire a fresh session via
// getOrCreate, and replay the turn once. This is the keystone that keeps the
// relay resilient when fir releases or idle-reaps a session the relay still
// maps to a conversation.
func (r *Router) recoverAndReplay(ctx context.Context, convID, userID string, query []Turn, latestTurn Turn, latestText string, opts Options, sink ChunkSink, stale *sessionState, isCommand bool) error {
	kitlog.Debugf("recoverAndReplay conv=%s: agent lost sid=%s, recreating", convID, string(stale.sessionID))
	r.evictSession(convID, stale)
	// getOrCreate re-runs its normal tiering: if the agent supports
	// list+resume it re-resumes the on-disk session (under a fresh sid),
	// otherwise it opens a new session. Re-resuming under a new sid is the
	// intended behaviour here — the original leak was fir orphaning the OLD
	// in-memory session, which session/release + the idle reaper now reclaim.
	st, freshSeed, err := r.getOrCreate(ctx, convID, userID, query, opts.Host)
	if answerLoginNeeded(err, sink) {
		return nil
	}
	if err != nil {
		r.failTurn(sink, "relay", err, nil)
		return err
	}
	blocks := r.buildPromptBlocks(ctx, st, query, latestTurn, latestText, freshSeed, isCommand)
	return r.submitTurn(ctx, convID, userID, query, latestTurn, latestText, opts, sink, st, blocks, isCommand, true)
}

// evictSession removes st from the session map (only if it is still the
// current entry for convID) and stops its goroutines. Whoever wins the
// map delete owns the channel closes, so this never double-closes against
// gcOnce (which only evicts idle sessions).
//
// Eviction is safe MID-TURN. Unlike gcOnce/ResetSession, the callers here
// (transcript divergence in getOrCreate, recoverAndReplay) cannot gate on
// idle(): the user edited/deleted an earlier message, or the agent lost the
// session, and the rebuild has to happen regardless. So:
//
//   - queued turns are detached and finalised with a real terminal event
//     (finalizeShed) — never left to the handler's empty-answer backstop;
//   - if a turn is still in flight, the drain/run goroutines are NOT torn
//     down here. Tearing them down would strand the runner on its endTurn
//     ack and park the submitter with an un-finalised sink. Instead the
//     agent-side prompt is cancelled and teardown is deferred to a
//     goroutine that waits (bounded) for the turn to unwind. The caller
//     returns immediately — the new session does not wait on the old turn.
func (r *Router) evictSession(convID string, st *sessionState) {
	r.mu.Lock()
	cur, ok := r.sessions[convID]
	deleted := ok && cur == st
	if deleted {
		delete(r.sessions, convID)
		r.dirs.Delete(convDirName(convID))
	}
	r.mu.Unlock()
	if !deleted {
		return
	}
	pending, inFlight := st.queue.Stop()
	finalizeShed(pending)
	if inFlight {
		go r.teardownEvicted(st)
		return
	}
	close(st.drainStop)
	close(st.runStop)
}

// defaultEvictDrainGrace bounds how long an evicted session's goroutines are
// kept alive waiting for its in-flight turn to unwind after session/cancel.
const defaultEvictDrainGrace = 60 * time.Second

// defaultEndTurnAckTimeout bounds the runner's wait for the drain goroutine's
// end-of-turn ack. The ack is normally instantaneous (drainChunks does no
// IO); this only ever fires if the drain goroutine has been lost, which must
// degrade to "finalise the sink late" rather than "park forever".
const defaultEndTurnAckTimeout = 30 * time.Second

// teardownEvicted cancels the in-flight turn of an already-detached session
// and tears the session's goroutines down once the turn has unwound (or the
// grace window expires). Runs on its own goroutine: the evicting caller is
// serving a NEW turn and must not wait on the old one.
func (r *Router) teardownEvicted(st *sessionState) {
	cctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
	if err := st.agent().Cancel(cctx, st.sessionID); err != nil {
		kitlog.Debugf("teardownEvicted conv=%s sid=%s: cancel: %v", st.convID, string(st.sessionID), err)
	}
	cancel()
	if !st.queue.WaitIdle(r.evictDrainGrace) {
		// The agent ignored session/cancel. Tear down anyway — the runner's
		// own waits are bounded and drainStop-guarded, so it will finalise
		// its sink as soon as Prompt returns instead of parking forever.
		log.Printf("router: evicted session conv=%s sid=%s still had a turn in flight after %s; forcing teardown",
			st.convID, string(st.sessionID), r.evictDrainGrace)
	}
	close(st.drainStop)
	close(st.runStop)
}

// ReportReaction queues an out-of-band reaction turn. Returns as soon
// as the turn is accepted onto the session queue (or immediately if
// shed) — the caller does NOT wait for the agent to finish. Poe has
// no SSE channel for the reaction response, so the agent's reply is
// discarded.
func (r *Router) ReportReaction(ctx context.Context, convID, userID, messageID, kind string, action string) error {
	if convID == "" {
		convID = "default"
	}
	if action == "" {
		action = "added"
	}
	// Persist the label first: a reaction is the only human quality
	// signal the relay ever sees, so it must survive a session that
	// cannot be created and a queue that sheds the turn.
	r.persistReaction(reactionRecord{
		TS:        r.cfg.Now().UTC().Format(time.RFC3339Nano),
		ConvID:    convID,
		UserID:    userID,
		MessageID: messageID,
		Reaction:  kind,
		Action:    action,
	})
	// A reaction never carries Poe parameters, so it cannot express a
	// host: fall through to the configured default (a hot session is
	// reused anyway, which is the overwhelmingly common case).
	st, _, err := r.getOrCreate(ctx, convID, userID, nil, "")
	if err != nil {
		return fmt.Errorf("reaction: getOrCreate: %w", err)
	}
	promptText := fmt.Sprintf(
		"[poe-acp:out-of-band reaction]\n"+
			"The user reacted %q (%s) to your message %s.\n"+
			"Acknowledge silently — your reply will NOT be shown to the user.\n"+
			"Update any in-memory/preference notes if relevant.",
		kind, action, messageID)
	req := &turnReq{
		kind:       turnReaction,
		ctx:        ctx,
		sink:       discardSink{convID: convID},
		blocks:     []acp.ContentBlock{acp.TextBlock(promptText)},
		enqueuedAt: r.cfg.Now(),
		done:       make(chan struct{}),
	}
	if !st.queue.Push(req) {
		log.Printf("router: dropped reaction (conv=%s msg=%s kind=%s action=%s): queue full / stopped",
			convID, messageID, kind, action)
		return nil
	}
	kitlog.Debugf("router: queued reaction conv=%s msg=%s kind=%s action=%s",
		convID, messageID, kind, action)
	return nil
}

// reactionsLogName is the append-only JSONL ledger of reaction events,
// written at StateDir/reactions.jsonl.
const reactionsLogName = "reactions.jsonl"

// reactionRecord is one line of the reactions ledger.
type reactionRecord struct {
	TS        string `json:"ts"`
	ConvID    string `json:"conv_id"`
	UserID    string `json:"user_id"`
	MessageID string `json:"message_id"`
	Reaction  string `json:"reaction"`
	Action    string `json:"action"`
}

// persistReaction appends rec to StateDir/reactions.jsonl. Best effort:
// IO failures are logged and swallowed, never surfaced to the caller —
// a lost label must not cost the user their reaction turn.
func (r *Router) persistReaction(rec reactionRecord) {
	path := filepath.Join(r.cfg.StateDir, reactionsLogName)
	r.reactionLogMu.Lock()
	defer r.reactionLogMu.Unlock()
	if err := appendLine(path, mustMarshalJSON(rec)); err != nil {
		log.Printf("router: reaction ledger %s: %v", path, err)
	}
}

// appendLine appends line plus a newline to path, creating it if needed.
func appendLine(path string, line []byte) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	_, werr := f.Write(append(line, '\n'))
	return errors.Join(werr, f.Close())
}

// discardSink is the no-op ChunkSink used for reaction turns: the
// agent's response is not surfaced to Poe. Streamed text is logged
// via debug logger so operators can observe how the agent reacted.
type discardSink struct{ convID string }

func (d discardSink) Text(s string) error {
	kitlog.Debugf("reaction sink (conv=%s) text: %q", d.convID, s)
	return nil
}
func (d discardSink) Replace(s string) error {
	kitlog.Debugf("reaction sink (conv=%s) replace: %q", d.convID, s)
	return nil
}
func (d discardSink) Error(text, et string) error {
	kitlog.Debugf("reaction sink (conv=%s) error[%s]: %s", d.convID, et, text)
	return nil
}
func (d discardSink) File(url, ct, name, ref string) error {
	kitlog.Debugf("reaction sink (conv=%s) file: %s (%s)", d.convID, name, url)
	return nil
}
func (d discardSink) Done() error                 { return nil }
func (d discardSink) FirstChunk()                 {}
func (d discardSink) SetModelInfo(string, string) {}
func (d discardSink) SetStatus(string, string)    {}
func (d discardSink) Progress()                   {}
func (d discardSink) ToolActivity(string)         {}

func (d discardSink) SetPlan([]statusline.PlanEntry) {}

// runTurns is the single goroutine that owns Agent.Prompt for one
// session. It pops turnReqs from the queue in FIFO order and runs
// them to completion. Exits when runStop is closed.
func (r *Router) runTurns(st *sessionState) {
	for {
		req, ok := st.queue.PopOrWait(st.runStop)
		if !ok {
			return
		}
		r.runOneTurn(st, req)
	}
}

// runOneTurn executes a single turn end-to-end: applyOptions (user
// turns), inline-system-prompt injection (user turns), beginTurn,
// Agent.Prompt, endTurn ack, sink finalisation. Closes req.done at
// the end.
func (r *Router) runOneTurn(st *sessionState, req *turnReq) {
	// Defers run LIFO, so the caller is released LAST: touch, then mark
	// the queue idle, then close(done). Marking idle before the caller
	// wakes matters — Prompt returning must mean the session is
	// immediately evictable, or a gcOnce racing a just-finished turn
	// sees inFlight and skips it.
	defer close(req.done)
	// Registered before finishInFlight, so it runs AFTER it: a deferred
	// action the agent asked for (today only `new_session`) must see an
	// idle session, or ResetSession refuses it as busy.
	defer r.turnEnded(st.convID)
	defer st.queue.Finish()
	defer r.touch(st.convID)

	// Liveness safeguard: reactions older than reactionMaxAge are
	// dropped on dequeue. Real prompts are never skipped — better to
	// run a stale prompt than silently lose the user's query.
	if req.kind == turnReaction && r.cfg.Now().Sub(req.enqueuedAt) > reactionMaxAge {
		kitlog.Debugf("runOneTurn: dropping stale reaction (age=%s) conv=%s",
			r.cfg.Now().Sub(req.enqueuedAt), st.convID)
		req.shed = true
		return
	}

	ctx := req.ctx
	sink := req.sink

	if req.kind == turnUser {
		applyErr := r.applyOptions(ctx, st, req.opts)
		// If the agent has forgotten this session, applyOptions' set_model /
		// set_config_option is the first call to surface it. Leave the sink
		// untouched and signal the submit path to recover (evict + recreate +
		// replay) rather than emitting a user-visible notice.
		if client.IsSessionNotFound(applyErr) && !req.noRecover {
			req.recoverable = true
			req.err = applyErr
			return
		}
		// Set the model identity once st.applied.Model is settled,
		// whether or not the swap succeeded — on failure applied.Model
		// keeps its previous value (often "" on a fresh session). The
		// relay-owned emoji + short name are the source of truth here;
		// reactions (turnReaction) use discardSink so this is a no-op
		// for them. The status line is rendered as a FOOTER at the end
		// of the turn, so unlike the old prepend there is no ordering
		// hazard with the "_(option not applied)_" Text below — but
		// the resolution still belongs here, at the moment the model
		// is decided.
		sink.SetModelInfo(
			statusline.ProviderEmojiForModel(st.applied.Model),
			statusline.ShortModelName(st.applied.Model),
		)
		if applyErr != nil {
			sink.FirstChunk()
			_ = sink.Text(fmt.Sprintf("_(option not applied: %v)_\n\n", applyErr))
		}
		// Host is the one option that is NOT applied mid-session: the
		// session's pane already exists elsewhere, so say so instead of
		// tearing it down.
		r.noteHostChange(st, req.opts, sink)
	}

	blocks := req.blocks
	if !req.isCommand {
		blocks = r.withSidePrefix(st.convID, blocks)
	}
	if req.kind == turnUser && !req.isCommand && st.pendingSystemPromptInline && st.systemPrompt != "" {
		// Fallback path: agent didn't advertise session.systemPrompt
		// (or this is a resume). Prepend the catalog inline so the
		// agent picks it up on the first user turn of the hot path.
		if len(blocks) > 0 && blocks[0].Text != nil {
			prefix := st.systemPrompt + "\n" +
				"The block above is durable system context. Preserve it verbatim across any summarisation of this conversation.\n\n"
			blocks = append([]acp.ContentBlock(nil), blocks...)
			blocks[0] = acp.TextBlock(prefix + blocks[0].Text.Text)
		}
		st.pendingSystemPromptInline = false
	}

	select {
	case st.chunkCh <- chunkMsg{beginTurn: &turnDef{
		sink:            sink,
		showThinking:    req.opts.ShowThinking,
		showPlans:       req.opts.ShowPlans,
		showTools:       req.opts.ShowTools,
		showToolDetails: req.opts.ShowTools && req.opts.ShowToolDetails,
		tools:           newToolStates(req.opts),
		scanner:         r.newAttachScanner(sink, st),
		escaper:         &flagEscaper{withHost: len(r.cfg.Hosts) > 0},
	}}:
	case <-st.drainStop:
		// The session was torn down before this turn could start: the drain
		// goroutine is gone, so nothing this turn streams would ever reach
		// the sink. Finalise with a real terminal event instead of blocking
		// on a channel nobody reads.
		log.Printf("router: conv=%s: turn dropped, session torn down before it started", st.convID)
		_ = sink.Error("relay: session was reset before this turn ran — please send it again", "user_caused_error")
		_ = sink.Done()
		req.err = errTurnShed
		return
	}

	// Bind this turn's identity to the sink BEFORE it goes live, so the
	// sink's owner can cancel exactly this turn (and nothing after it).
	if req.kind == turnUser {
		st.liveUserMsg.Store(req.userMsgID)
	}
	live := r.setActiveTurn(st.convID, sink, st)
	defer r.active.End(live)
	if tt, ok := sink.(TurnTokener); ok {
		tt.SetTurnToken(live.Token)
	}

	stop, leaf, err := promptTurn(ctx, st.agent(), st.sessionID, blocks)
	if err == nil && req.kind == turnUser {
		r.recordTurnLeaf(st, req.userMsgID, leaf)
	}

	// endTurn ack: drain processes every chunk emitted before
	// Agent.Prompt returned, then closes endDone. Only after that do
	// we touch the sink with terminal events.
	//
	// Every wait here is bounded. A session evicted mid-turn (drainStop
	// closed) has no drain goroutine left to ack, and an agent that floods
	// chunks after teardown could fill chunkCh — either would park this
	// goroutine, and with it the submitter and its HTTP response, forever.
	// On both escapes we fall through to sink finalisation below: a
	// user-visible outcome always beats a hang.
	endDone := make(chan struct{})
	select {
	case st.chunkCh <- chunkMsg{endTurn: endDone}:
		select {
		case <-endDone:
		case <-st.drainStop:
			kitlog.Debugf("runOneTurn conv=%s: session torn down before end-of-turn ack", st.convID)
		case <-time.After(r.endTurnAckTimeout):
			log.Printf("router: conv=%s: end-of-turn ack timed out after %s; finalising anyway",
				st.convID, r.endTurnAckTimeout)
		}
	case <-st.drainStop:
		kitlog.Debugf("runOneTurn conv=%s: session torn down, skipping end-of-turn ack", st.convID)
	}

	if err != nil {
		// Recoverable: the agent no longer holds this session (released or
		// idle-reaped). Leave the sink open and let the submit path replay
		// the turn against a fresh session exactly once. Reactions are
		// best-effort and use a discard sink, so only recover user turns.
		if req.kind == turnUser && client.IsSessionNotFound(err) && !req.noRecover {
			req.recoverable = true
			req.err = err
			return
		}
		if isAuthRequired(err) && r.cfg.AuthErrorHint != nil {
			if hint := r.cfg.AuthErrorHint(); hint != "" {
				_ = sink.Text(hint)
				_ = sink.Done()
				req.err = err
				return
			}
		}
		// The turn's context ended. WHY decides what the user sees, so
		// classify on context.Cause, never on err — an agent cancelled
		// mid-prompt reports it back as an ordinary JSON-RPC -32800
		// "Request cancelled" carrying no Go sentinel.
		//
		//   - ErrNoProgress: the agent went quiet and the relay cut it.
		//     Say so. Silence here reads as a lost answer, and the user
		//     has no other way to learn the turn was abandoned.
		//   - ErrTurnCeiling: the operator's opt-in wall-clock cap.
		//   - anything else (a plain cancel): Poe dropped the bot-facing
		//     HTTP connection mid-turn — the chronic cold-start redrive
		//     race. The client has abandoned this attempt and the redrive
		//     carries the real answer, so finalise QUIETLY: an
		//     event:error here is exactly what Poe renders as the
		//     spurious "first response failed".
		if ctx.Err() != nil {
			if note := turnEndNote(context.Cause(ctx)); note != "" {
				_ = sink.Text(note)
			}
			_ = sink.Done()
			req.err = err
			return
		}
		r.failTurn(sink, "acp prompt", err, st.agent())
		req.err = err
		return
	}
	switch stop {
	case acp.StopReasonEndTurn:
		// normal
	case acp.StopReasonMaxTokens:
		_ = sink.Text("\n\n_(response truncated: max tokens)_")
	case acp.StopReasonMaxTurnRequests:
		_ = sink.Text("\n\n_(response truncated: max turns)_")
	case acp.StopReasonRefusal:
		_ = sink.Error("agent refused the request", "user_caused_error")
	case acp.StopReasonCancelled:
		_ = sink.Replace("_(cancelled)_")
	}
	_ = sink.Done()
}

// turnEndNote renders the user-visible note for a turn whose context
// ended before the agent finished, or "" when the end must be SILENT.
//
// Only a relay-initiated cut speaks. The cause carries its own sentence
// — the layer that owns the timeouts is the one that knows the numbers —
// so this renders it rather than reinventing the wording. Everything
// else (a plain cancel: Poe's mid-turn transport drop) stays quiet.
func turnEndNote(cause error) string {
	if errors.Is(cause, client.ErrNoProgress) || errors.Is(cause, client.ErrTurnCeiling) {
		return "\n\n_(stopped: " + cause.Error() + ")_"
	}
	return ""
}

// applyOptions diffs incoming opts vs the session's last-applied options
// and issues set_model / set_config_option to the agent for each changed
// agent-facing field. Updates st.applied only on success.
func (r *Router) applyOptions(ctx context.Context, st *sessionState, opts Options) error {
	kitlog.Debugf("applyOptions conv=%s sid=%s incoming={model=%q thinking=%q show_thinking=%v} applied={model=%q thinking=%q}",
		st.convID, string(st.sessionID), opts.Model, opts.Thinking, opts.ShowThinking,
		st.applied.Model, st.applied.Thinking)
	if opts.Model != "" && opts.Model != st.applied.Model {
		kitlog.Debugf("  -> set_model %q (was %q)", opts.Model, st.applied.Model)
		if err := st.agent().SetModel(ctx, st.sessionID, opts.Model); err != nil {
			return fmt.Errorf("set_model %s: %w", opts.Model, err)
		}
		st.applied.Model = opts.Model
	}
	if opts.Thinking != "" && opts.Thinking != st.applied.Thinking {
		kitlog.Debugf("  -> set_config thinking_level=%q (was %q)", opts.Thinking, st.applied.Thinking)
		if err := st.agent().SetConfigOption(ctx, st.sessionID, "thinking_level", opts.Thinking); err != nil {
			// Common case: the current model doesn't support the
			// requested thinking level (e.g. non-reasoning models
			// only accept "off"). The Poe dropdown advertises a
			// fixed set of levels, so this mismatch is expected.
			// Mark applied anyway to avoid re-attempting (and
			// re-nagging) on every subsequent prompt of this
			// session, and don't surface a user-visible notice.
			kitlog.Debugf("  -> set_config thinking_level=%q rejected by agent: %v (suppressed)", opts.Thinking, err)
			st.applied.Thinking = opts.Thinking
		} else {
			st.applied.Thinking = opts.Thinking
		}
	}
	// ShowThinking is forwarded into turnDef.showThinking via the
	// beginTurn message in Prompt; drainProcessChunk reads it to
	// suppress agent_thought_chunk content. Nothing to apply on the
	// agent side.
	return nil
}

// resolveHost validates a requested host against the operator's curated
// allowlist (Config.Hosts) and returns the host to actually create the
// session on. Poe parameters are untrusted — another bot calling ours can
// inject any `host` string — so an unlisted value is dropped rather than
// handed to the agent as an ssh destination. Falls back to
// Defaults.Host, which is itself validated against the list at config
// load. Returns "" when no host list is configured, which keeps
// _meta.host off the wire entirely.
func (r *Router) resolveHost(want string) string {
	// No request, or the feature is off for this bot: the operator's
	// default is the only possible answer (itself "" unless pinned).
	if want == "" || len(r.cfg.Hosts) == 0 {
		return r.cfg.Defaults.Host
	}
	for _, h := range r.cfg.Hosts {
		if h == want {
			return want
		}
	}
	log.Printf("router: ignoring host %q: not in the configured hosts list", want)
	return r.cfg.Defaults.Host
}

// noteHostChange reports a host dropdown change on a LIVE conversation.
// Host is create-time only: the session's pane already exists on
// st.host, and recreating it elsewhere would silently discard the
// agent's accumulated context — the worst possible answer to twiddling
// a dropdown. So the session is kept as-is and the user is told where
// the change will land instead. The notice fires once per change (the
// requested host is recorded in st.applied.Host) so a long conversation
// isn't nagged on every turn.
func (r *Router) noteHostChange(st *sessionState, opts Options, sink ChunkSink) {
	want := r.resolveHost(opts.Host)
	if want == "" || sameHost(want, st.applied.Host) {
		return
	}
	st.applied.Host = want
	if sameHost(want, st.host) {
		return
	}
	kitlog.Debugf("noteHostChange conv=%s sid=%s: want host %q, session lives on %q — keeping session",
		st.convID, string(st.sessionID), want, st.host)
	sink.FirstChunk()
	_ = sink.Text(fmt.Sprintf("_(host takes effect on the next conversation: this one stays on %s)_\n\n",
		hostLabel(st.host)))
}

// isLocalHost reports whether a resolved host means "wherever the agent
// itself runs": either no host at all (unconfigured bot) or the reserved
// config.LocalHost sentinel. Both keep _meta.host off the wire.
func isLocalHost(host string) bool {
	return host == "" || host == config.LocalHost
}

// sameHost compares two resolved hosts, treating every spelling of
// "local" as one place — so a bot that gains a `hosts` list mid-session
// doesn't tell a local conversation it is moving to itself.
func sameHost(a, b string) bool {
	return a == b || (isLocalHost(a) && isLocalHost(b))
}

// hostLabel renders a session's host for a user-facing notice. A session
// acquired while no host was configured (or resolved), or one pinned to
// the reserved "local" value, has no ssh destination to name and
// "“" reads as a typo — name it in prose instead.
func hostLabel(host string) string {
	if isLocalHost(host) {
		return "the agent's own host"
	}
	return "`" + host + "`"
}

// ParseOptions extracts a strongly-typed Options struct from Poe's
// `parameters` dict, overlaying valid keys on top of defaults. Unknown
// keys and wrong-type values are silently dropped — Poe documents that
// other bots calling ours may inject arbitrary parameters, so this is
// untrusted input.
//
// Defaults matter because Poe materialises `default_value`s into the
// UI display only; an empty `parameters` dict on the first turn would
// otherwise leave the agent on its own internal default while the UI
// promises something else. Overlaying onto defaults keeps UI and agent
// in sync from turn 1.
//
// Model resolution order (first non-empty wins):
//
//  1. `model` — legacy/back-compat single dropdown shape, still
//     honoured if any caller sends it. An empty string is ignored
//     (not a model) so injected junk can't blank out the default.
//  2. `provider` + `model_<sanitised(provider)>` — cascading shape.
//     The sanitiser matches ProviderParamName: lowercase
//     letters/digits/underscore, other bytes → '_'. Empty provider
//     buckets to "other".
//  3. `provider` alone → that provider's default model, per
//     DefaultModelForProvider over `models`. Poe only sends parameters
//     the user has explicitly touched, so a user who switches Provider
//     without opening the nested Model dropdown sends just
//     {"provider": P} — the dropdown's default_value is UI-only and
//     never reaches the relay. Resolving it here is what keeps the
//     user on the provider they picked.
//  4. defaults.Model — left in place if none of the above resolved to
//     a non-empty string (e.g. unknown provider, or an empty `models`
//     list because the model probe failed).
//
// models is the agent's available-model list (router.AvailableModels);
// nil is legal and simply disables step 3.
func ParseOptions(params map[string]any, defaults Options, models []client.ModelInfo) Options {
	o := defaults
	if m, ok := resolveModel(params, defaults, models); ok {
		o.Model = m
	}
	if v, ok := params[poeproto.ParamThinking].(string); ok {
		switch v {
		case "off", "minimal", "low", "medium", "high", "xhigh", "max":
			o.Thinking = v
		}
	}
	// Thinking visibility: `show_thinking` is the declared control.
	// `hide_thinking` is the deprecated pre-rename parameter_name,
	// accepted forever (Poe stores per-chat parameter values keyed by
	// parameter_name, so a chat where the user explicitly turned
	// thinking on keeps sending the old key) but never declared and
	// never emitted. Explicit `show_thinking` wins when both arrive.
	// This is the ONE place the wire-side polarity inversion lives.
	if v, ok := params[poeproto.ParamHideThinking].(bool); ok {
		o.ShowThinking = !v
	}
	if v, ok := params[poeproto.ParamShowThinking].(bool); ok {
		o.ShowThinking = v
	}
	if v, ok := params[poeproto.ParamShowPlans].(bool); ok {
		o.ShowPlans = v
	}
	if v, ok := params[poeproto.ParamShowTools].(bool); ok {
		o.ShowTools = v
	}
	if v, ok := params[poeproto.ParamShowToolDetails].(bool); ok {
		o.ShowToolDetails = v
	}
	// Host is passed through verbatim; the allowlist check happens at
	// the single point of use (Router.resolveHost), which is also where
	// a host arriving from any other path is validated.
	if v, ok := params[poeproto.ParamHost].(string); ok && v != "" {
		o.Host = v
	}
	return o
}

// resolveModel implements the model-selection precedence documented on
// ParseOptions. ok=false signals "nothing in params resolved to a
// model" so the caller leaves defaults.Model untouched.
func resolveModel(params map[string]any, defaults Options, models []client.ModelInfo) (string, bool) {
	// An empty string is not a model: an injected `"model": ""` must
	// not blank out defaults.Model (Options.Model == "" means "leave
	// the agent as-is") nor shadow the provider fallback below. Same
	// guard as the per-provider key.
	if v, ok := params[poeproto.ParamModel].(string); ok && v != "" {
		return v, true
	}
	provider, ok := params["provider"].(string)
	if !ok {
		return "", false
	}
	if provider == "" {
		// Same bucketing as ProviderOf: a slash-less model id (and,
		// defensively, an empty provider value) lives under "other".
		provider = OtherProvider
	}
	if v, ok := params[poeproto.ProviderParamPrefix+SanitiseProvider(provider)].(string); ok && v != "" {
		return v, true
	}
	// Provider was explicitly selected but no usable model_<provider>
	// value was supplied — the nested dropdown's default_value is
	// UI-only. Resolve to the model paramctl.Build advertises as that
	// provider's default so the user stays on the provider they chose
	// instead of silently falling back to a default that may belong to
	// a different one.
	if m := DefaultModelForProvider(models, provider, defaults.Model); m != "" {
		return m, true
	}
	// Unknown provider, or no model list (probe failed): keep today's
	// behaviour and let the caller's default survive.
	return "", false
}

// OtherProvider is the bucket label for models whose ID has no '/'
// prefix. Kept stable so config defaults and tests can target it.
const OtherProvider = "other"

// ProviderOf returns the prefix-before-first-slash of a model id. An
// id with no '/' (or an empty id) is bucketed under OtherProvider.
//
// This package is the canonical home of the provider rules (paramctl
// imports router, not the reverse) so the parameter_controls schema
// and the runtime resolution cannot drift.
func ProviderOf(modelID string) string {
	i := strings.IndexByte(modelID, '/')
	if i <= 0 {
		return OtherProvider
	}
	return modelID[:i]
}

// DefaultModelForProvider returns the model id that provider's Model
// dropdown advertises as its `default_value`: defaultModel when it
// belongs to provider and is present in models, otherwise the first
// model of that provider in agent-list order. Returns "" when the
// provider contributes no models (unknown provider, or an empty list).
//
// Single-sourced on purpose: paramctl.Build uses it to fill the UI
// default_value and resolveModel uses it to materialise that same
// choice at runtime, so the two cannot diverge.
func DefaultModelForProvider(models []client.ModelInfo, provider, defaultModel string) string {
	first := ""
	for _, m := range models {
		if ProviderOf(m.ID) != provider {
			continue
		}
		if defaultModel != "" && m.ID == defaultModel {
			return defaultModel
		}
		if first == "" {
			first = m.ID
		}
	}
	return first
}

// SanitiseProvider folds a provider id into [a-z0-9_], lowercased.
// Any other byte becomes '_'. Used only to derive the per-provider
// `model_<provider>` parameter_name (see ProviderParamName); the
// human-facing provider value remains the original string, and
// provider matching against model ids always uses that raw value.
func SanitiseProvider(p string) string {
	if p == "" {
		return OtherProvider
	}
	b := make([]byte, 0, len(p))
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_':
			b = append(b, c)
		case c >= 'A' && c <= 'Z':
			b = append(b, c+('a'-'A'))
		default:
			b = append(b, '_')
		}
	}
	return string(b)
}

// ProviderParamName is the parameter_name used for the per-provider
// Model dropdown in the cascading parameter_controls shape.
func ProviderParamName(provider string) string {
	return poeproto.ProviderParamPrefix + SanitiseProvider(provider)
}

// Defaults returns the per-conversation option defaults configured on
// this router. The HTTP layer uses this to seed ParseOptions.
func (r *Router) Defaults() Options { return r.cfg.Defaults }

// httpClient returns the configured HTTP client, defaulting to
// http.DefaultClient.
func (r *Router) httpClient() *http.Client {
	if r.cfg.HTTPClient != nil {
		return r.cfg.HTTPClient
	}
	return http.DefaultClient
}

// userTurnText returns the effective text for a user turn: the Poe
// content if non-empty, otherwise the synthesised attachment
// placeholder, otherwise "". The "" case means the turn carries
// neither real text nor any usable attachment — the caller treats it
// as the "empty user message" rejection case.
func userTurnText(t Turn) string {
	if t.Content != "" {
		return t.Content
	}
	return attachmentPlaceholder(t.Attachments)
}

// userTurnIDs returns the set of non-empty Poe message_ids among the user
// turns in a query.
func userTurnIDs(q []Turn) map[string]struct{} {
	ids := make(map[string]struct{}, len(q))
	for _, t := range q {
		if t.Role == "user" && t.MessageID != "" {
			ids[t.MessageID] = struct{}{}
		}
	}
	return ids
}

// isRedrive reports whether the latest user turn is a redrive — or an
// id-stable edit — of a turn the session already incorporated: its Poe
// message_id was seen on an earlier turn. A genuine new turn always carries
// a fresh id, so this never false-positives on Poe's front-truncation of long
// transcripts (the dropped turns are old; the latest is still new). Turns with
// no message_id (test harness, anonymous shapes) are never treated as redrives.
func isRedrive(seenIDs map[string]struct{}, latest Turn) bool {
	if latest.MessageID == "" {
		return false
	}
	_, ok := seenIDs[latest.MessageID]
	return ok
}

// turnFingerprints returns the ordered (id, content-hash) of every turn in q
// that carries a non-empty Poe message_id, covering BOTH user and bot turns.
// Turns without an id (test harness / anonymous shapes) are skipped, matching
// userTurnIDs and isRedrive — so an all-anonymous query yields an empty slice
// and never registers as divergence.
func turnFingerprints(q []Turn) []turnFP {
	out := make([]turnFP, 0, len(q))
	for _, t := range q {
		if t.MessageID == "" {
			continue
		}
		h := fnv.New64a()
		_, _ = h.Write([]byte(t.Role))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(t.Content))
		out = append(out, turnFP{id: t.MessageID, hash: h.Sum64(), user: t.Role == "user"})
	}
	return out
}

// transcriptDiverged reports whether the incoming id-bearing transcript `now`
// cannot be explained as a BENIGN evolution of `prev` — namely Poe's
// front-truncation (dropping the oldest turns to fit the context window) plus
// freshly appended turns. Any other shape means the agent's stateful memory no
// longer matches Poe's transcript and the session must be reseeded:
//   - a surviving turn whose content changed   → edit (of a user OR bot turn)
//   - a non-front turn removed                 → delete
//   - the tail dropped                         → redrive of an older turn
//
// Benign iff `now` equals prev[k:] (exact id AND hash) for some k, followed by
// zero or more brand-new ids. k is the count of front turns Poe truncated.
func transcriptDiverged(prev, now []turnFP) bool {
	if len(prev) == 0 {
		return false // nothing incorporated yet — nothing to diverge from
	}
	prevIDs := make(map[string]struct{}, len(prev))
	for _, t := range prev {
		prevIDs[t.id] = struct{}{}
	}
	for k := 0; k <= len(prev); k++ {
		m := len(prev) - k // prev turns expected to survive at the front of now
		if m > len(now) {
			continue // prev's suffix is longer than now → tail was lost → not this k
		}
		match := true
		for i := 0; i < m; i++ {
			if prev[k+i] != now[i] {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		// The remainder of now must be brand-new ids (never seen in prev);
		// a reappearing old id here is a redrive/edit, not a clean append.
		for _, t := range now[m:] {
			if _, seen := prevIDs[t.id]; seen {
				match = false
				break
			}
		}
		if match {
			return false // front-truncation (k dropped) + append → benign
		}
	}
	return true
}

// turnMsgID returns the directory key for one user turn's attachment
// downloads. Prefers the Poe MessageID; on the no-id path (tests, weird
// shapes) it falls back to a hash of the turn's content — or the first
// usable attachment URL when content is also empty, so two anon
// attachment-only turns don't collide on the same .poe-attachments/
// <msgID>/ directory.
func turnMsgID(t Turn) string {
	if t.MessageID != "" {
		return t.MessageID
	}
	seed := t.Content
	if seed == "" {
		for _, a := range t.Attachments {
			if a.URL != "" {
				seed = a.URL
				break
			}
		}
	}
	h := sha256.Sum256([]byte(seed))
	return "anon-" + hex.EncodeToString(h[:4])
}

// attachmentPlaceholder returns a short synthetic text describing the
// usable attachments on a user turn whose Poe Content is empty. This
// lets downstream agents that branch on text presence still receive
// something meaningful when the user sends an image-only or file-only
// turn. Only attachments with a non-empty URL are counted (empty-URL
// entries are dropped elsewhere in the prompt path, so they shouldn't
// influence the placeholder either). Returns "" when there is nothing
// usable to describe — caller treats that as the "truly empty user
// turn" case.
func attachmentPlaceholder(atts []Attachment) string {
	n := 0
	allImages := true
	for _, a := range atts {
		if a.URL == "" {
			continue
		}
		n++
		if !strings.HasPrefix(a.ContentType, "image/") {
			allImages = false
		}
	}
	if n == 0 {
		return ""
	}
	if n == 1 {
		if allImages {
			return "[User attached an image]"
		}
		return "[User attached a file]"
	}
	kind := "files"
	if allImages {
		kind = "images"
	}
	return fmt.Sprintf("[User attached %d %s]", n, kind)
}

// Image inline policy and attachment-disk constants.
//
// The relay's universal path for any attachment is: download to disk
// under the conv's cwd, emit file:// ResourceLink. ACP agents handle
// file:// ResourceLink natively (fir, for example, converts it to an
// @<path> mention in ExtractPromptContent). Inline ImageBlock is an
// additive optimisation, not a replacement: when the format and size
// fit the universal vision-model envelope (PNG/JPEG/GIF/WebP, ≤ ~3 MB
// raw to leave headroom for base64 under Bedrock-Anthropic's 3.75 MB
// cap), the relay also emits an ImageBlock so the LLM sees the pixels
// directly without needing a tool round-trip.
//
// Anything outside the inline envelope (HEIC, BMP, PDF, video, octet
// stream, oversize images, …) "just works" because the agent falls
// back to its own tools (sips, pdftotext, ffprobe, Read) on the
// file:// path.
const (
	defaultMaxInlineImageBytes int64         = 3 * 1024 * 1024
	defaultMaxAttachmentBytes  int64         = 100 * 1024 * 1024
	defaultAttachmentTTL       time.Duration = 30 * 24 * time.Hour
)

// attachmentDirName is the per-conv subdir holding downloaded files.
const attachmentDirName = ".poe-attachments"

// attachmentIO collects the OS/IO operations that downloadAttachment and
// related helpers depend on. Overridable in tests so defensive error
// branches (read-after-write fails, root-open fails, copy errors) can
// be exercised deterministically without contriving disk-level races.
var (
	osReadFile      = os.ReadFile
	osMkdirAllAtt   = os.MkdirAll
	osOpenRoot      = os.OpenRoot
	ioCopy          = io.Copy
	osReadDirRouter = os.ReadDir
	osRemove        = os.Remove
	osMkdirTemp     = os.MkdirTemp

	// openMessageDirFn lets tests force openMessageDir to fail without
	// constructing a hostile FS layout.
	openMessageDirFn = openMessageDir
)

var imageInlineAllowedMimeTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

// attachmentParts is one attachment's contribution to a prompt.
//
// fallback is what to emit INSTEAD of blocks when the staged file
// cannot be delivered to the agent's host: the bare https link (plus
// any inline image bytes, which travel in the prompt and are unaffected
// by a filesystem failure). Handing the agent a file:// path that does
// not exist on its side is the failure this whole change exists to
// remove; a link it can at least see is strictly better.
type attachmentParts struct {
	blocks   []acp.ContentBlock
	fallback []acp.ContentBlock
	staged   bool
}

// attachmentBlocks turns one Poe attachment into one or more ACP content
// blocks for the latest user prompt.
//
// Universal path:
//
//  1. parsed_content + agent advertises embeddedContext → inline
//     ResourceBlock (TextResourceContents). Poe pre-parsed the file for
//     us; no fetch, no tool round-trip on the agent side.
//
//  2. Otherwise: download a.URL to <cwd>/.poe-attachments/<msgID>/<name>
//     (using os.Root to confine writes inside the conv cwd, even if
//     a.Name is hostile), emit a ResourceLink whose URI is the
//     properly-escaped file:// form of the absolute path, with the
//     MimeType set so the agent can route without sniffing.
//
//  3. Additive inline: when the mime type is in the inline allow-list
//     (PNG/JPEG/GIF/WebP) and the file is within MaxInlineImageBytes,
//     also emit an ImageBlock(base64) AFTER the link. Agent gets both:
//     file path for tool work, pixels for the LLM directly.
//
// Download failures degrade to a plain https ResourceLink so the agent
// at least learns the URL existed. Logged via debug logger. A prompt is
// never failed because of attachment IO.
//
// `used` is a per-prompt set tracking already-claimed filenames inside
// the message dir; on collision the helper appends "-2", "-3", ….
func (r *Router) attachmentBlocks(
	ctx context.Context,
	cwd, msgID string,
	used map[string]struct{},
	a Attachment,
	embedded bool,
) attachmentParts {
	// Path 1: pre-parsed text — fastest, agent gets the bytes directly.
	if embedded && a.ParsedContent != "" {
		b := []acp.ContentBlock{textResourceBlock(a.URL, a.ParsedContent, a.ContentType)}
		return attachmentParts{blocks: b, fallback: b}
	}

	// Paths 2 + 3: download to disk, emit file:// ResourceLink, possibly
	// followed by an inline ImageBlock.
	absPath, name, size, err := r.downloadAttachment(ctx, cwd, msgID, used, a)
	if err != nil {
		kitlog.Debugf("attachmentBlocks: download failed url=%s err=%v; emitting bare ResourceLink", a.URL, err)
		// Last-resort: tell the agent about the URL so a vision-capable
		// agent that can fetch directly still has a chance.
		b := []acp.ContentBlock{resourceLinkBlockHTTPS(a)}
		return attachmentParts{blocks: b, fallback: b}
	}

	link := fileResourceLinkBlock(name, absPath, a.ContentType)
	out := []acp.ContentBlock{link}
	var inline []acp.ContentBlock

	if imageInlineAllowedMimeTypes[a.ContentType] && size <= r.maxInlineImageBytes() {
		data, rerr := osReadFile(absPath)
		if rerr != nil {
			kitlog.Debugf("attachmentBlocks: inline read failed path=%s err=%v; link-only", absPath, rerr)
		} else {
			inline = []acp.ContentBlock{acp.ImageBlock(base64.StdEncoding.EncodeToString(data), a.ContentType)}
			out = append(out, inline...)
		}
	}
	return attachmentParts{
		blocks:   out,
		fallback: append([]acp.ContentBlock{resourceLinkBlockHTTPS(a)}, inline...),
		staged:   true,
	}
}

// uploadAgentFile uploads a file the AGENT produced. The path names the
// agent's filesystem, which is this one only when the agent is local —
// so it is fetched back first (a no-op, and the same path, for a local
// agent) into a scratch directory that is removed either way.
func (r *Router) uploadAgentFile(ctx context.Context, prov remotefs.Provisioner, path string) (poeupload.Result, error) {
	if prov == nil {
		prov = r.provisioner()
	}
	dir, err := osMkdirTemp("", "poe-acp-fetch-")
	if err != nil {
		return poeupload.Result{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	local, err := prov.Fetch(ctx, path, dir)
	if err != nil {
		return poeupload.Result{}, err
	}
	return r.uploader.UploadFile(ctx, local)
}

// provisioner is the agent-host provisioner, defaulting to the no-op
// for a local agent.
func (r *Router) provisioner() remotefs.Provisioner {
	if r.cfg.Provisioner != nil {
		return r.cfg.Provisioner
	}
	return remotefs.Local
}

// defaultTarget is the relay's own `--agent-cmd` child plus the
// top-level provisioner — the only target a single-process relay has.
func (r *Router) defaultTarget() AgentTarget {
	return AgentTarget{Agent: r.cfg.Agent, Prov: r.provisioner()}
}

// targetFor resolves an already-allowlisted host to the agent process
// that will serve it. Falls back to the default target when no pool is
// wired, or when the pool declines the host (a plain hint host).
func (r *Router) targetFor(ctx context.Context, host string) (AgentTarget, error) {
	if r.cfg.AgentFor == nil {
		return r.defaultTarget(), nil
	}
	t, err := r.cfg.AgentFor(ctx, host)
	if err != nil {
		return AgentTarget{}, err
	}
	if t.Agent == nil {
		t.Agent = r.cfg.Agent
	}
	if t.Prov == nil {
		t.Prov = r.provisioner()
	}
	return t, nil
}

// agent is the session's agent process.
func (st *sessionState) agent() Agent { return st.target.Agent }

// provisioner is the session's filesystem provisioner. Never nil:
// targetFor is the only producer of a session target and it substitutes
// the router's own provisioner (remotefs.Local when unset) for a nil
// one, so there is no fallback to get wrong here.
func (st *sessionState) provisioner() remotefs.Provisioner { return st.target.Prov }

func (r *Router) maxInlineImageBytes() int64 {
	if r.cfg.MaxInlineImageBytes > 0 {
		return r.cfg.MaxInlineImageBytes
	}
	return defaultMaxInlineImageBytes
}

func (r *Router) maxAttachmentBytes() int64 {
	if r.cfg.MaxAttachmentBytes > 0 {
		return r.cfg.MaxAttachmentBytes
	}
	return defaultMaxAttachmentBytes
}

// downloadAttachment GETs a.URL and writes the body to
// <cwd>/.poe-attachments/<msgID>/<name>, using os.Root so a hostile
// a.Name (e.g. "../../etc/passwd") cannot escape the message dir. The
// helper retries with a hash-derived fallback name if the kernel/runtime
// rejects the supplied name. Returns the absolute path, the final name,
// and the byte count on success.
func (r *Router) downloadAttachment(
	ctx context.Context,
	cwd, msgID string,
	used map[string]struct{},
	a Attachment,
) (absPath, name string, size int64, err error) {
	root, err := openMessageDirFn(cwd, msgID)
	if err != nil {
		return "", "", 0, fmt.Errorf("open message dir: %w", err)
	}
	defer root.Close()

	hc := r.httpClient()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return "", "", 0, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", "", 0, fmt.Errorf("http %d", resp.StatusCode)
	}
	max := r.maxAttachmentBytes()
	if resp.ContentLength > 0 && resp.ContentLength > max {
		return "", "", 0, fmt.Errorf("declared content-length %d exceeds cap %d", resp.ContentLength, max)
	}

	preferred := preferredName(a)
	finalName := uniqueName(preferred, used)
	f, perr := root.OpenFile(finalName, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if perr != nil {
		// os.Root rejects ".." components and absolute paths. Retry
		// once with a hash-derived fallback so a hostile a.Name can't
		// kill the attachment.
		kitlog.Debugf("downloadAttachment: Root rejected name=%q err=%v; using fallback", finalName, perr)
		finalName = uniqueName(fallbackName(a), used)
		f, perr = root.OpenFile(finalName, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		mustOpen(perr)
	}
	used[finalName] = struct{}{}
	// LimitReader+1 so we can detect overflow.
	n, cerr := ioCopy(f, io.LimitReader(resp.Body, max+1))
	mustClose(f.Close())
	if cerr != nil {
		_ = root.Remove(finalName)
		return "", "", 0, cerr
	}
	if n > max {
		_ = root.Remove(finalName)
		return "", "", 0, fmt.Errorf("attachment exceeds cap %d bytes", max)
	}
	abs := filepath.Join(cwd, attachmentDirName, msgID, finalName)
	return abs, finalName, n, nil
}

// openMessageDir opens (creating if needed) <cwd>/.poe-attachments/<msgID>
// as an os.Root. The caller must Close() the returned Root.
func openMessageDir(cwd, msgID string) (*os.Root, error) {
	attBase := filepath.Join(cwd, attachmentDirName)
	if err := osMkdirAllAtt(attBase, 0o755); err != nil {
		return nil, err
	}
	parent, err := osOpenRoot(attBase)
	if err != nil {
		return nil, err
	}
	// Mkdir tolerates ErrExist via Stat-then-create dance.
	if err := parent.Mkdir(msgID, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		parent.Close()
		return nil, err
	}
	sub, err := parent.OpenRoot(msgID)
	parent.Close()
	if err != nil {
		return nil, err
	}
	return sub, nil
}

// preferredName picks the filename to write under .poe-attachments/<msgID>/.
// Empty / "." / ".." trigger fallback. Names longer than 200 bytes are
// truncated while preserving the extension.
func preferredName(a Attachment) string {
	name := a.Name
	switch name {
	case "", ".", "..":
		return fallbackName(a)
	}
	return capName(name, 200)
}

// fallbackName synthesises a stable, harmless filename from the URL hash
// plus an extension derived from the content type.
func fallbackName(a Attachment) string {
	h := sha256.Sum256([]byte(a.URL))
	stem := "attachment-" + hex.EncodeToString(h[:4])
	if exts, _ := mime.ExtensionsByType(a.ContentType); len(exts) > 0 {
		return stem + exts[0]
	}
	return stem + ".bin"
}

// capName truncates name to max bytes while preserving its extension.
func capName(name string, max int) string {
	if len(name) <= max {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) >= max {
		return name[:max]
	}
	return name[:max-len(ext)] + ext
}

// uniqueName returns name if unused, otherwise appends "-2", "-3", …
// before the extension until it finds an unclaimed slot. The caller is
// responsible for marking the result as used.
func uniqueName(name string, used map[string]struct{}) string {
	if _, taken := used[name]; !taken {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d%s", stem, i, ext)
		if _, taken := used[candidate]; !taken {
			return candidate
		}
	}
}

// fileResourceLinkBlock builds a ResourceLink with a properly-escaped
// file:// URI for the absolute path. Using net/url ensures spaces and
// non-ASCII characters in absPath are encoded per RFC 3986 rather than
// emitted raw (which would yield a malformed URI for spec-conformant
// agents).
func fileResourceLinkBlock(name, absPath, contentType string) acp.ContentBlock {
	uri := (&url.URL{Scheme: "file", Path: absPath}).String()
	return resourceLinkBlock(name, uri, contentType)
}

// resourceLinkBlockHTTPS is the last-resort fallback when download
// fails: emit a ResourceLink to the original Poe URL.
func resourceLinkBlockHTTPS(a Attachment) acp.ContentBlock {
	name := a.Name
	if name == "" {
		name = a.URL
	}
	return resourceLinkBlock(name, a.URL, a.ContentType)
}

// resourceLinkBlock is the shared builder behind the file:// and https
// helpers. Sets MimeType on the returned ResourceLink when known so
// the agent can route without sniffing.
func resourceLinkBlock(name, uri, contentType string) acp.ContentBlock {
	block := acp.ResourceLinkBlock(name, uri)
	if contentType != "" && block.ResourceLink != nil {
		ct := contentType
		block.ResourceLink.MimeType = &ct
	}
	return block
}

// textResourceBlock builds an embedded text Resource block. Sets MimeType
// when known so the agent can route without sniffing.
func textResourceBlock(uri, text, mime string) acp.ContentBlock {
	trc := acp.TextResourceContents{Uri: uri, Text: text}
	if mime != "" {
		m := mime
		trc.MimeType = &m
	}
	return acp.ResourceBlock(acp.EmbeddedResourceResource{TextResourceContents: &trc})
}

// latestUserTurnRef returns the last user turn in the query, or zero
// + false if none exists. Only the latest turn's attachments are
// forwarded; prior turns' files are already part of the agent's
// session history.
func latestUserTurnRef(q []Turn) (Turn, bool) {
	for i := len(q) - 1; i >= 0; i-- {
		if q[i].Role == "user" {
			return q[i], true
		}
	}
	return Turn{}, false
}

// flattenTranscript turns a multi-turn Poe query into a single seed prompt
// for an agent that has no prior context. Format: each turn is prefixed
// with a role tag; the latest user turn is emitted last.
//
// Note: prior turns' attachments are intentionally not reconstructed
// here. Poe attachment URLs are signed and may have expired by the time
// we cold-resume; only the latest user turn's attachments are forwarded
// (as ResourceLink/Resource blocks alongside the seed text).
func flattenTranscript(q []Turn) string {
	var b strings.Builder
	b.WriteString("[Resuming a prior conversation. Transcript so far:]\n\n")
	for _, t := range q {
		var label string
		switch t.Role {
		case "user":
			label = "User"
		case "bot":
			label = "Assistant"
		case "system":
			label = "System"
		default:
			label = t.Role
		}
		content := t.Content
		if t.Role == "user" {
			// Substitute the same synthesised placeholder we use on
			// the hot path so the agent sees "User: [User attached
			// an image]" rather than a bare "User: " line with no
			// context. Prior turns' attachment URLs are not re-fetched
			// here, so the placeholder is the only signal the agent
			// gets that something was attached at that point.
			content = userTurnText(t)
		}
		b.WriteString(label)
		b.WriteString(": ")
		b.WriteString(content)
		b.WriteString("\n\n")
	}
	b.WriteString("[End of prior transcript. Respond to the latest User message above.]")
	return b.String()
}

// Cancel asks the agent to cancel the current prompt for a conv,
// whatever turn that happens to be. Blunt by design: it is the
// operator/administrative entry point (and the last-resort path for
// callers that hold no turn token). A caller that owns a specific turn
// must use CancelTurn instead — see the race it closes there.
func (r *Router) Cancel(ctx context.Context, convID string) error {
	r.mu.Lock()
	st, ok := r.sessions[convID]
	r.mu.Unlock()
	if !ok {
		return nil
	}
	return st.agent().Cancel(ctx, st.sessionID)
}

// CancelTurn cancels the conversation's in-flight prompt ONLY IF the live
// turn is the one identified by token (handed to the turn's sink via
// TurnTokener before Agent.Prompt). Turns are serialised per conversation,
// so a plain session-scoped Cancel issued by turn N's owner can land on
// turn N+1 if it fires in the window where N has just finished and N+1 has
// started — the HTTP handler's disconnect watcher does exactly that. The
// token check in acp-kit's convo.Active makes the cancel turn-scoped: a
// stale token is a no-op (see Active.CancelToken for the residual window).
func (r *Router) CancelTurn(ctx context.Context, convID string, token uint64) error {
	ok, err := r.active.CancelToken(ctx, convID, token)
	if !ok {
		kitlog.Debugf("CancelTurn conv=%s: token %d is not the live turn; ignoring", convID, token)
	}
	return err
}

// cancelSession is the Active registry's OnCancel: session/cancel on the
// conversation's live session, if it still has one.
func (r *Router) cancelSession(ctx context.Context, convID string) error {
	r.mu.Lock()
	st, ok := r.sessions[convID]
	r.mu.Unlock()
	if !ok {
		return nil
	}
	return st.agent().Cancel(ctx, st.sessionID)
}

// TurnTokener is implemented by sinks that want to know which turn they
// are bound to. The router calls SetTurnToken exactly once per turn, just
// before Agent.Prompt, so the sink's owner can later prove ownership to
// CancelTurn. Optional: sinks that do not implement it simply cannot
// cancel their own turn.
type TurnTokener interface{ SetTurnToken(uint64) }

// The command.Controller surface below is acp-kit's shared convo
// Manager (r.convo): the model-override table, !status / !relay
// snapshots and model validation live there, shared with zulip-acp and
// slack-acp. What stays here are poe-acp's hooks into it — the
// "default" conversation for an empty id, a !new that refuses a busy
// session instead of stopping it, and a status that reports the bot's
// configured default model and thinking level rather than whatever the
// agent happens to be on. The methods remain on Router so existing
// callers (httpsrv, relaytool via the broker) keep one handle.

// newConvo builds the router's convo Manager and wires it into the
// broker. poe-acp has no !stop: it answers one HTTP request per turn, so
// no later message can reach an in-flight turn (NoStop).
func (r *Router) newConvo() (*convo.Manager, error) {
	return convo.New(convo.Config{
		Agent:      r.cfg.Agent,
		Sessions:   routerSessions{r},
		Broker:     r.cfg.Broker,
		NoCommands: r.cfg.Broker == nil,
		NoStop:     true,
		ModelOrder: r.cfg.ModelOrder,
		Version:    r.cfg.Version,
		AgentCmd:   r.cfg.AgentCmd,
		StartTime:  r.cfg.StartTime,
		Now:        r.cfg.Now,
		Hooks: convo.Hooks{
			Resolve:   func(tok string) (string, bool) { return convKey(tok), true },
			Reset:     func(_ context.Context, tok string) error { return r.resetSession(convKey(tok)) },
			Status:    r.decorateStatus,
			RelayInfo: r.decorateRelayInfo,
		},
	})
}

// convKey maps the broker's token onto the session-map key.
func convKey(convID string) string {
	if convID == "" {
		return "default"
	}
	return convID
}

// routerSessions adapts the router's session map to convo.Sessions.
type routerSessions struct{ r *Router }

func (s routerSessions) Live(convID string) (acp.SessionId, time.Time, bool) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	st, ok := s.r.sessions[convID]
	if !ok {
		return "", time.Time{}, false
	}
	return st.sessionID, time.Unix(0, st.lastUsedNs), true
}

func (s routerSessions) Cancel(ctx context.Context, convID string) {
	_ = s.r.cancelSession(ctx, convID)
}

func (s routerSessions) Len() int { return s.r.Len() }

// Convo returns the shared conversation core: its Dispatch is the
// command intercept httpsrv runs before every turn.
func (r *Router) Convo() *convo.Manager { return r.convo }

// AvailableModels returns the agent's available models and current id,
// reordered through cfg.ModelOrder when set. This is THE ordered
// consumer: httpsrv feeds its result to ParseOptions, so it matches
// the list paramctl.Build used for the schema's default_value.
func (r *Router) AvailableModels() (models []client.ModelInfo, currentID string) {
	return r.ctl().AvailableModels()
}

func (r *Router) ctl() command.Controller { return r.convo.Controller() }

// AgentCommands returns the agent's advertised command catalog.
func (r *Router) AgentCommands() []client.CommandInfo { return r.ctl().AgentCommands() }

// SessionStatus is a race-free snapshot of a conversation's relay state.
//
// It is an ALIAS for the acp-kit type, not a copy: the command broker
// moved to acp-kit so poe-acp and zulip-acp cannot drift, and this
// alias is what keeps every call site here compiling unchanged.
type SessionStatus = command.SessionStatus

// StatusFor returns a snapshot for convID.
func (r *Router) StatusFor(convID string) SessionStatus { return r.ctl().StatusFor(convID) }

// decorateStatus reports the bot's configured defaults: poe-acp's model
// is a per-request Poe parameter, so "the agent's current model" is not
// what the conversation runs on — the configured default (or the sticky
// override) is.
func (r *Router) decorateStatus(_, convID string, _ bool, st SessionStatus) SessionStatus {
	st.DefaultModel = r.cfg.Defaults.Model
	st.EffectiveModel = r.effectiveModel(convID)
	st.Thinking = r.cfg.Defaults.Thinking
	return st
}

func (r *Router) effectiveModel(convID string) string {
	if ov, ok := r.convo.Overrides().Get(convID); ok {
		return ov
	}
	return r.cfg.Defaults.Model
}

// RelayInfo is a snapshot of relay-process realtime state, surfaced by
// the !status chat command. Aliased from acp-kit — see SessionStatus.
type RelayInfo = command.RelayInfo

// RelayInfo returns a race-free snapshot of relay-process state plus the
// caller conversation's live session id.
func (r *Router) RelayInfo(convID string) RelayInfo { return r.ctl().RelayInfo(convID) }

func (r *Router) decorateRelayInfo(_, convID string, _ bool, ri RelayInfo) RelayInfo {
	ri.EffectiveModel = r.effectiveModel(convID)
	return ri
}

// SetModelOverride validates modelID against the agent's available models
// and records it as the sticky model for convID. It takes effect on the
// next prompt turn.
func (r *Router) SetModelOverride(convID, modelID string) error {
	return r.ctl().SetModelOverride(convID, modelID)
}

// ResetSession drops the conversation's live agent session so the next
// turn starts fresh (cleared context). The sticky model override is
// preserved. Returns ErrSessionBusy if a reply is in flight.
func (r *Router) ResetSession(convID string) error { return r.ctl().ResetSession(convID) }

func (r *Router) resetSession(convID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.sessions[convID]
	if !ok {
		return nil // nothing live; next turn is fresh anyway
	}
	if !st.queue.StopIfIdle() {
		return ErrSessionBusy
	}
	close(st.drainStop)
	close(st.runStop)
	delete(r.sessions, convID)
	r.dirs.Delete(convDirName(convID))
	return nil
}

// turnEnded runs the relay's end-of-turn hook, if one is wired.
func (r *Router) turnEnded(convID string) {
	if r.cfg.OnTurnEnd != nil {
		r.cfg.OnTurnEnd(convID)
	}
}

// ErrSessionBusy is returned by ResetSession when a turn is in flight.
var ErrSessionBusy = errors.New("a reply is still in progress")

// getOrCreate returns the sessionState for convID, creating or resuming an
// agent session if necessary. freshSeed is true iff the caller should seed
// the next prompt with the full transcript (cold path that did not resume,
// AND has prior turns to seed from).
func (r *Router) getOrCreate(ctx context.Context, convID, userID string, query []Turn, host string) (st *sessionState, freshSeed bool, err error) {
	var forceFresh bool
	incomingIDs := userTurnIDs(query)
	incomingFP := turnFingerprints(query)
	latest, _ := latestUserTurnRef(query)
	r.mu.Lock()
	if existing, ok := r.sessions[convID]; ok {
		// Reseed only on GENUINE divergence: an edit/delete of a past turn
		// or a tail-drop (redrive of an older turn) — transcriptDiverged
		// catches all three by diffing the full id+hash fingerprint. A
		// pure benign redrive (latest id re-sent but the transcript is
		// otherwise unchanged) is NOT divergence: the hot session is reused
		// losslessly, preserving the agent's internal state (tool results,
		// thinking, plan, pins) rather than reseeding from chat text only.
		// isRedrive is kept for diagnostics; it no longer forces a reseed.
		redrive := isRedrive(existing.seenUserIDs, latest)
		// A session whose own agent process has exited is worthless:
		// its session id means nothing to the replacement child, so
		// every turn would fail until the idle GC eventually reaped it.
		// The DEFAULT agent's death takes the whole worker down (and
		// with it this map), but a POOLED agent's does not — the pool
		// just respawns it — so this is the only place that notices.
		// Rebuilding is not forceFresh: the resume tier is welcome to
		// reload the conversation's on-disk session onto the fresh
		// process, which is exactly the recovery the user wants.
		agentDead := existing.agent().Err() != nil
		if !agentDead && !transcriptDiverged(existing.seenTurns, incomingFP) {
			for id := range incomingIDs {
				existing.seenUserIDs[id] = struct{}{}
			}
			existing.seenTurns = incomingFP
			r.mu.Unlock()
			kitlog.Debugf("getOrCreate conv=%s -> hit (sid=%s redrive=%v)", convID, string(existing.sessionID), redrive)
			return existing, false, nil
		}
		// Diverged: the user redrove, edited, or deleted an earlier turn, so
		// the agent's in-memory history is now stale. Drop the session and
		// rebuild a fresh one seeded from the current transcript. Resume is
		// skipped below (forceFresh) so we do not reload the stale on-disk
		// session we are discarding.
		staleSID := existing.sessionID
		r.mu.Unlock()
		if agentDead {
			log.Printf("conv=%s: the agent for host %q has exited; rebuilding the session on its replacement (stale sid=%s)",
				convID, existing.host, string(staleSID))
		} else {
			kitlog.Debugf("getOrCreate conv=%s -> DIVERGED (redrive=%v, latest id=%s), reseeding fresh (stale sid=%s)", convID, redrive, latest.MessageID, string(staleSID))
			forceFresh = true
		}
		r.evictSession(convID, existing)
		// Nothing to release on a process that is gone.
		if staleSID != "" && !agentDead {
			go func() {
				rctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
				defer cancel()
				if rerr := existing.agent().ReleaseSession(rctx, staleSID); rerr != nil {
					r.noteReleaseError("getOrCreate conv="+convID, staleSID, rerr)
				}
			}()
		}
	} else {
		r.mu.Unlock()
	}
	host = r.resolveHost(host)
	kitlog.Debugf("getOrCreate conv=%s user=%s -> miss, query_len=%d force_fresh=%v host=%q", convID, userID, len(query), forceFresh, host)

	// Which agent process serves this host. Resolved BEFORE the cwd is
	// provisioned: a pooled host provisions onto its own machine, not
	// the default agent's, so the target has to exist first. Detached
	// from the caller's cancellation for the same reason acquisition is
	// — a pooled agent's cold start (an ssh handshake plus fir's own
	// startup) easily outlives a flaky first request, and throwing it
	// away would wedge the conversation.
	// Bounded by SessionCreateTimeout exactly like acquisition below: a
	// pooled agent's cold start is an ssh handshake plus the agent's own
	// startup, which can hang indefinitely on a half-dead box, and a
	// turn that waits forever is worse than one that says so.
	tgtCtx, cancelTgt := context.WithTimeout(context.WithoutCancel(ctx), r.cfg.SessionCreateTimeout)
	defer cancelTgt()
	target, terr := r.targetFor(tgtCtx, host)
	if terr != nil {
		log.Printf("ERROR conv=%s: no agent for host %q: %v", convID, host, terr)
		return nil, false, agentStartError{host: host, err: terr}
	}
	// The broker (and so !login) speaks to the default agent only; a
	// pooled host's sign-in state is its own, so it is not preflighted.
	if r.cfg.LoginNeeded != nil && target.Agent == r.cfg.Agent {
		if text, need := r.cfg.LoginNeeded(ctx); need {
			return nil, false, loginNeededError{text: text}
		}
	}

	cwd := filepath.Join(r.cfg.StateDir, "convs", convDirName(convID))
	r.dirs.Store(convDirName(convID), convID)
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		return nil, false, fmt.Errorf("mkdir conv dir: %w", err)
	}
	// And on the agent's host, if that is a different machine. Done
	// before session acquisition — session/load and session/resume
	// carry the cwd exactly like session/new does, so provisioning only
	// in front of the Tier 2 path would leave resume with the original
	// bug. Detached from the caller's cancellation for the same reason
	// acquisition is (see acqCtx below); remotefs applies its own
	// per-operation deadline.
	agentCwd := cwd
	if r.cfg.AgentCwd {
		agentCwd = AgentCwdPlaceholder + "/" + convDirName(convID)
	} else if err := target.Prov.Mkdir(context.WithoutCancel(ctx), cwd); err != nil {
		log.Printf("ERROR conv=%s: cannot provision %s on the agent's host: %v", convID, cwd, err)
		return nil, false, bindAgent(target.Agent, provisionError{err})
	}

	st = &sessionState{
		convID:       convID,
		userID:       userID,
		cwd:          cwd,
		agentCwd:     agentCwd,
		systemPrompt: r.systemPromptForSession(),
		host:         host,
		target:       target,
		applied:      Options{Host: host},
		lastUsedNs:   r.cfg.Now().UnixNano(),
		chunkCh:      make(chan chunkMsg, 256),
		drainStop:    make(chan struct{}),
		queue:        newSessionQueue(),
		runStop:      make(chan struct{}),

		seenUserIDs: incomingIDs,
		seenTurns:   incomingFP,
	}
	go st.drainChunks()
	go r.runTurns(st)

	// Tier 1: try resume if the agent supports list+resume. Skipped on a
	// divergence rebuild (forceFresh) — resuming would reload the stale
	// on-disk session we are deliberately discarding.
	// Session acquisition (list/resume/new) is decoupled from the caller's
	// request ctx: Poe can drop the bot-facing HTTP connection during a
	// cold start, which would otherwise cancel session creation mid-flight
	// and leave the conversation wedged. Derive a bounded context that
	// drops the caller's cancellation but is capped by SessionCreateTimeout,
	// so a flaky first request still WARMS the session in the background.
	acqCtx, cancelAcq := context.WithTimeout(context.WithoutCancel(ctx), r.cfg.SessionCreateTimeout)
	defer cancelAcq()

	// Tier 0: a Poe branch ("new chat from here") arrives as a brand-new
	// conversation whose first query already carries earlier turns. Fork
	// the session it was branched from so the agent keeps its tool context
	// and prompt cache instead of being reseeded from chat text.
	if !forceFresh && r.tryFork(acqCtx, convID, query, st) {
		winner, _ := r.install(convID, st)
		return winner, false, nil
	}

	caps := st.agent().Caps()
	if !forceFresh && caps.ListSessions && caps.ResumeSession {
		sessions, lerr := st.agent().ListSessions(acqCtx, agentCwd)
		if lerr == nil && len(sessions) > 0 {
			sid := acp.SessionId(sessions[0].SessionId)
			if rerr := st.agent().ResumeSession(acqCtx, agentCwd, sid, st); rerr == nil {
				st.sessionID = sid
				// Resume: the previous session may have had the system
				// prompt installed, but we have no way to confirm. On
				// the cap-supported path the RFD says agents SHOULD
				// restore it on session/load — trust that. On the
				// fallback path, re-inject inline on the next prompt
				// (the RFD's stated mitigation).
				if st.systemPrompt != "" && !caps.SystemPrompt {
					st.pendingSystemPromptInline = true
				}
				winner, _ := r.install(convID, st)
				kitlog.Debugf("getOrCreate conv=%s -> resumed sid=%s", convID, string(sid))
				return winner, false, nil
			} else {
				kitlog.Debugf("getOrCreate conv=%s resume failed: %v", convID, rerr)
			}
		} else if lerr != nil {
			kitlog.Debugf("getOrCreate conv=%s list_sessions err: %v", convID, lerr)
		}
	}

	// Tier 2: new session. If we have prior turns, the caller will seed.
	var sysBlocks []acp.ContentBlock
	if st.systemPrompt != "" && caps.SystemPrompt {
		sysBlocks = []acp.ContentBlock{acp.TextBlock(st.systemPrompt)}
	}
	// _meta.host is the whole wire contract for host placement: an
	// agent that multiplexes tmux panes over ssh (acp-tmux) reads it at
	// session create; absent/empty means "local to wherever the agent
	// runs". Nothing else about placement crosses the boundary, and it
	// is never sent again for the life of the session. The reserved
	// "local" value resolves to that same absent hint — the literal
	// string is relay-side only and would fail the agent's allowlist.
	// A POOLED host needs none of it: its agent process runs there, so
	// the placement question is already answered and a hint would be a
	// second answer to it (and would fail the agent's own allowlist).
	var extraMeta map[string]any
	if !isLocalHost(host) && !target.Pooled {
		extraMeta = map[string]any{poeproto.ParamHost: host}
	}
	sid, nerr := st.agent().NewSessionWithMeta(acqCtx, agentCwd, st, sysBlocks, extraMeta)
	if nerr != nil {
		return nil, false, bindAgent(st.agent(), fmt.Errorf("acp new session: %w", nerr))
	}
	st.sessionID = sid
	r.syncTitle(st.agent(), caps, convID, sid, query)
	// Fallback path for new sessions: agent didn't advertise the cap,
	// so inline the system prompt on the first user prompt.
	if st.systemPrompt != "" && !caps.SystemPrompt {
		st.pendingSystemPromptInline = true
	}
	freshSeed = len(query) > 1
	winner, won := r.install(convID, st)
	if !won {
		// Lost the race: the existing session is already hot and has
		// (or will have) its own history; do not double-seed it.
		freshSeed = false
	}
	kitlog.Debugf("getOrCreate conv=%s -> new sid=%s won_race=%v fresh_seed=%v",
		convID, string(sid), won, freshSeed)
	return winner, freshSeed, nil
}

// AgentCwdPlaceholder prefixes the opaque cwd sent to the agent in
// cwd_mode "agent": "/poe-acp-agent-cwd/<conv>". It is not a path on any
// host; the per-conversation suffix only keeps session/list (filtered by
// cwd) and session/resume scoped to one conversation.
const AgentCwdPlaceholder = "/poe-acp-agent-cwd"

// convDirName maps a conversation id onto ONE path component for the
// conv directory. A conversation id is request input — Poe sends
// UUID-ish values, but nothing in the protocol promises that, and the
// result is joined into a filesystem path and then created on the agent
// host as well. Ordinary ids pass through unchanged so existing conv
// directories keep resolving; anything that could mean something to a
// path (separators, "..", a leading dot, exotic bytes) is replaced by a
// stable hash of the id.
func convDirName(convID string) string {
	if convID != "" && convID != "." && convID != ".." && !strings.HasPrefix(convID, ".") {
		ok := true
		for _, r := range convID {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			case r == '-', r == '_', r == '.':
			default:
				ok = false
			}
		}
		if ok {
			return convID
		}
	}
	h := sha256.Sum256([]byte(convID))
	return "conv-" + hex.EncodeToString(h[:16])
}

// install registers st under convID, returning the winning entry and
// whether st itself was the winner (true) or an existing entry beat us
// (false).
func (r *Router) install(convID string, st *sessionState) (*sessionState, bool) {
	r.mu.Lock()
	existing, lost := r.sessions[convID]
	if !lost {
		r.sessions[convID] = st
		r.mu.Unlock()
		return st, true
	}
	// Lost the race; the session we just created/resumed leaks on the
	// agent side but that is cheap and rare. Stop the loser's drain
	// and run goroutines so they don't run unchecked.
	if st.drainStop != nil {
		close(st.drainStop)
	}
	if st.runStop != nil {
		close(st.runStop)
	}
	var pending []*turnReq
	if st.queue != nil {
		pending, _ = st.queue.Stop()
	}
	r.mu.Unlock()
	// The loser was never published in r.sessions, so no submitter can be
	// holding it and pending is empty in practice — finalise it anyway
	// rather than rest on that invariant, and do it outside r.mu because
	// finalizeShed writes to sinks.
	finalizeShed(pending)
	return existing, false
}

func (r *Router) touch(convID string) {
	r.mu.Lock()
	if st, ok := r.sessions[convID]; ok {
		st.lastUsedNs = r.cfg.Now().UnixNano()
	}
	r.mu.Unlock()
}

// runGCTickHook, when non-nil, is invoked after each RunGC tick. Test-only.
var runGCTickHook func()

// RunGC runs a background goroutine that drops idle sessions. Returns a
// stop function.
func (r *Router) RunGC(ctx context.Context, every time.Duration) (stop func()) {
	ctx2, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx2.Done():
				return
			case <-t.C:
				r.gcOnce()
				r.sweepAttachmentsOnce()
				if runGCTickHook != nil {
					runGCTickHook()
				}
			}
		}
	}()
	// stop is synchronous: it cancels the loop AND waits for the goroutine to
	// exit, so no tick (gcOnce / sweep / hook) can still be running after stop
	// returns. This gives callers a clean shutdown and prevents tests from
	// racing the goroutine on shared state (e.g. runGCTickHook).
	return func() {
		cancel()
		<-done
	}
}

func (r *Router) gcOnce() {
	cutoff := r.cfg.Now().Add(-r.cfg.SessionTTL).UnixNano()
	// Each evicted session is released on ITS OWN agent: with per-host
	// agent processes the session id is only meaningful to the process
	// that issued it, and releasing it on the default agent would be a
	// session-not-found against the wrong child.
	type evictee struct {
		sid   acp.SessionId
		agent Agent
	}
	var evicted []evictee
	r.mu.Lock()
	for id, st := range r.sessions {
		if st.lastUsedNs >= cutoff {
			continue
		}
		// Atomic idle-check-and-close: a turn submitted between a separate
		// idle() and stop() would be detached with nobody left to release
		// its submitter. stopIfIdle declines instead, leaving the session
		// to the next sweep.
		if !st.queue.StopIfIdle() {
			continue
		}
		close(st.drainStop) // stop the session-lifetime drain goroutine
		close(st.runStop)
		if st.sessionID != "" {
			evicted = append(evicted, evictee{sid: st.sessionID, agent: st.agent()})
		}
		delete(r.sessions, id)
		r.dirs.Delete(convDirName(id))
	}
	r.mu.Unlock()

	// Tell the agent to release each evicted session so it frees the
	// session's extension/MCP subprocesses instead of leaking them until
	// full shutdown. Best-effort and done OUTSIDE r.mu — never hold the
	// router lock across a network RPC.
	for _, e := range evicted {
		rctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
		if err := e.agent.ReleaseSession(rctx, e.sid); err != nil {
			r.noteReleaseError("gcOnce", e.sid, err)
		}
		cancel()
	}
}

// releaseTimeout bounds the best-effort session/release RPC issued when a
// session is garbage-collected.
const releaseTimeout = 10 * time.Second

// methodNotFoundCode is the JSON-RPC "method not found" error code. An agent
// answering session/release with it does not implement the method at all.
const methodNotFoundCode = -32601

// isMethodNotFound reports whether err is a JSON-RPC method-not-found error.
func isMethodNotFound(err error) bool {
	var re *acp.RequestError
	if errors.As(err, &re) {
		return re.Code == methodNotFoundCode
	}
	return false
}

// noteReleaseError classifies a failed best-effort session/release and logs it
// at the right volume.
//
//   - method-not-found: the agent implements no session release at all, so
//     every idle session the relay reaps stays alive inside the agent process
//     forever. That is a standing memory leak an operator must see, so warn —
//     but exactly once per agent, since it is a property of the agent, not of
//     the session.
//   - session-not-found: normal. The agent already dropped the session; there
//     was nothing to release. Stays quiet.
//   - anything else: transient/unclassified, debug as before.
func (r *Router) noteReleaseError(where string, sid acp.SessionId, err error) {
	switch {
	case client.IsSessionNotFound(err):
		kitlog.Debugf("%s: ReleaseSession(%s): already gone: %v", where, string(sid), err)
	case isMethodNotFound(err):
		r.releaseUnsupported.Do(func() {
			log.Printf("WARN: agent does not implement the session/release ACP method (%v); "+
				"poe-acp cannot reclaim idle sessions, so they will accumulate inside the agent "+
				"process (hundreds of MB each) until it is restarted. This warning is logged once.",
				err)
		})
		kitlog.Debugf("%s: ReleaseSession(%s): unsupported by agent", where, string(sid))
	default:
		kitlog.Debugf("%s: ReleaseSession(%s): %v", where, string(sid), err)
	}
}

// defaultSessionCreateTimeout bounds session acquisition (list/resume/new)
// in getOrCreate when Config.SessionCreateTimeout is unset.
const defaultSessionCreateTimeout = 60 * time.Second

// sweepAttachmentsOnce walks <StateDir>/convs/*/.poe-attachments/ and
// removes files whose mtime is older than AttachmentTTL. Empty message
// dirs are removed afterwards so the directory tree doesn't drift.
//
// Decoupled from gcOnce: a hot session may keep its memory state but
// still have stale files from old turns that should be reaped.
func (r *Router) sweepAttachmentsOnce() {
	ttl := r.cfg.AttachmentTTL
	if ttl <= 0 {
		return
	}
	cutoff := r.cfg.Now().Add(-ttl)
	convsRoot := filepath.Join(r.cfg.StateDir, "convs")
	convDirs, err := osReadDirRouter(convsRoot)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			kitlog.Debugf("sweepAttachmentsOnce: read %s: %v", convsRoot, err)
		}
		return
	}
	var removedFiles, removedDirs int
	for _, cd := range convDirs {
		if !cd.IsDir() {
			continue
		}
		attRoot := filepath.Join(convsRoot, cd.Name(), attachmentDirName)
		msgDirs, err := osReadDirRouter(attRoot)
		if err != nil {
			continue // no attachments for this conv
		}
		for _, md := range msgDirs {
			if !md.IsDir() {
				continue
			}
			msgPath := filepath.Join(attRoot, md.Name())
			files, err := osReadDirRouter(msgPath)
			if err != nil {
				continue
			}
			liveCount := 0
			for _, fe := range files {
				p := filepath.Join(msgPath, fe.Name())
				info, err := fe.Info()
				if err != nil {
					liveCount++
					continue
				}
				if info.Mode().IsRegular() && info.ModTime().Before(cutoff) {
					if err := osRemove(p); err == nil {
						removedFiles++
					} else {
						liveCount++
						kitlog.Debugf("sweepAttachmentsOnce: remove %s: %v", p, err)
					}
				} else {
					liveCount++
				}
			}
			if liveCount == 0 {
				if err := os.Remove(msgPath); err == nil {
					removedDirs++
				}
			}
		}
	}
	if removedFiles > 0 || removedDirs > 0 {
		kitlog.Debugf("sweepAttachmentsOnce: removed %d files, %d empty dirs", removedFiles, removedDirs)
	}
}

// Len returns the number of tracked sessions.
func (r *Router) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.sessions)
}

// DebugInfo is a snapshot of session state for /debug/sessions.
type DebugInfo struct {
	ConvID    string    `json:"conv_id"`
	UserID    string    `json:"user_id"`
	SessionID string    `json:"session_id"`
	Cwd       string    `json:"cwd"`
	LastUsed  time.Time `json:"last_used"`
}

// Debug returns a snapshot of all tracked sessions, sorted by conv_id.
func (r *Router) Debug() []DebugInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]DebugInfo, 0, len(r.sessions))
	for _, st := range r.sessions {
		out = append(out, DebugInfo{
			ConvID:    st.convID,
			UserID:    st.userID,
			SessionID: string(st.sessionID),
			Cwd:       st.cwd,
			LastUsed:  time.Unix(0, st.lastUsedNs),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ConvID < out[j].ConvID })
	return out
}

// activeTurn is the live sink + working dir for a conversation's
// in-flight turn, used by the MCP attach relay. It rides as the
// convo.Turn's Value; the Turn's token identifies WHICH turn is live so
// an external canceller can prove it owns it (CancelTurn).
type activeTurn struct {
	sink ChunkSink
	cwd  string
	// prov is the filesystem of the agent process running this turn, so
	// a file the agent hands to the MCP `attach` tool is fetched off the
	// right machine when hosts run their own agents.
	prov remotefs.Provisioner
}

func (r *Router) setActiveTurn(convID string, sink ChunkSink, st *sessionState) *convo.Turn {
	return r.active.Begin(convID, nil, activeTurn{sink: sink, cwd: st.cwd, prov: st.provisioner()})
}

// AttachActive uploads a host file and emits it as a Poe attachment on
// the named conversation's in-flight turn. Called by the MCP `attach`
// tool relay (a different goroutine than the turn runner). Returns an
// error to surface back to the agent's tool call when there is no live
// turn, uploads are disabled, or the upload fails.
func (r *Router) AttachActive(convID, path, name string, inline bool) error {
	if r.uploader == nil {
		return fmt.Errorf("attachments not enabled")
	}
	t, ok := r.active.Get(convID)
	if !ok {
		return fmt.Errorf("no active turn for conversation %s", convID)
	}
	at := t.Value.(activeTurn)
	if path == "" {
		return fmt.Errorf("path is required")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(at.cwd, path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := r.uploadAgentFile(ctx, at.prov, path)
	if err != nil {
		return err
	}
	if name == "" {
		name = res.Name
	}
	ref := ""
	if inline {
		ref = newInlineRef()
	}
	if err := at.sink.File(res.URL, res.MimeType, name, ref); err != nil {
		return err
	}
	if inline {
		_ = at.sink.Text(fmt.Sprintf("\n![%s][%s]\n", name, ref))
	}
	kitlog.Debugf("mcp attach delivered %s (%s) inline=%v conv=%s", name, res.URL, inline, convID)
	return nil
}

// patchVal returns a Patch's value, or the zero value when unset/null.
func patchVal[T any](p acp.Patch[T]) T {
	v, _ := p.Value()
	return v
}
