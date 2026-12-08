package router

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kfet/acp-kit/client"
)

func (f *fakeAgent) emitNotice(sid acp.SessionId, n client.Notice) {
	f.mu.Lock()
	sink := f.sinks[sid]
	f.mu.Unlock()
	if ns, ok := sink.(client.NoticeSink); ok {
		_ = ns.OnNotice(context.Background(), n)
	}
}

func TestRouter_SessionNoticeRelabelsSpinner(t *testing.T) {
	var turns int32
	agent := newFakeAgent(func(_ context.Context, a *fakeAgent, sid acp.SessionId, _ string) (acp.StopReason, error) {
		if atomic.AddInt32(&turns, 1) > 1 {
			a.emit(sid, "two")
			return acp.StopReasonEndTurn, nil
		}
		a.emitNotice(sid, client.Notice{Kind: client.NoticeKindSession, Level: "warning", Text: "Rate limited — retrying in 5s"})
		a.emitNotice(sid, client.Notice{Kind: client.NoticeKindSession, Level: "info", Text: "Compacting\n  context"})
		a.emitNotice(sid, client.Notice{Kind: client.NoticeKindSession, Level: "info", Text: "  "})
		a.emit(sid, "answer")
		return acp.StopReasonEndTurn, nil
	})
	r, err := New(Config{Agent: agent, StateDir: t.TempDir(), SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	sink := &captureSink{}
	if err := r.Prompt(context.Background(), "c1", "u", []Turn{{Role: "user", Content: "hi"}}, Options{}, sink); err != nil {
		t.Fatal(err)
	}
	if got := sink.text.String(); got != "answer" {
		t.Fatalf("notice leaked into answer: %q", got)
	}
	want := []string{"⚠️ Rate limited — retrying in 5s", "Compacting context"}
	if len(sink.toolLabels) != len(want) {
		t.Fatalf("labels = %q, want %q", sink.toolLabels, want)
	}
	for i := range want {
		if sink.toolLabels[i] != want[i] {
			t.Fatalf("labels = %q, want %q", sink.toolLabels, want)
		}
	}

	// Outside a turn a notice is dropped, not queued into the next one.
	r.mu.Lock()
	st := r.sessions["c1"]
	r.mu.Unlock()
	_ = st.OnNotice(context.Background(), client.Notice{Level: "error", Text: "late"})
	sink2 := &captureSink{}
	q := []Turn{{Role: "user", Content: "hi"}, {Role: "bot", Content: "answer"}, {Role: "user", Content: "more"}}
	if err := r.Prompt(context.Background(), "c1", "u", q, Options{}, sink2); err != nil {
		t.Fatal(err)
	}
	if len(sink2.toolLabels) != 0 {
		t.Fatalf("stale notice shown: %q", sink2.toolLabels)
	}

	// After teardown OnNotice returns instead of blocking on chunkCh.
	r.evictSession("c1", st)
	if err := st.OnNotice(context.Background(), client.Notice{Text: "gone"}); err != nil {
		t.Fatal(err)
	}
}

// A sink wrapped by acp-kit's turn clock (TurnLiveness.Wrap, which
// convo's ProgressClock uses) must still hand notices to the session's
// NoticeSink mid-turn. acp-kit < v0.54.1 hid NoticeSink behind the
// wrapper, so every notice during a turn was dropped.
func TestRouter_NoticeThroughLivenessWrap(t *testing.T) {
	live, _, stop := client.StartTurnLiveness(context.Background(), client.TurnLivenessConfig{})
	defer stop()
	agent := newFakeAgent(func(_ context.Context, a *fakeAgent, sid acp.SessionId, _ string) (acp.StopReason, error) {
		a.mu.Lock()
		a.sinks[sid] = live.Wrap(a.sinks[sid])
		a.mu.Unlock()
		a.emitNotice(sid, client.Notice{Kind: client.NoticeKindSession, Level: "warning", Text: "Rate limited"})
		a.emit(sid, "answer")
		return acp.StopReasonEndTurn, nil
	})
	r, err := New(Config{Agent: agent, StateDir: t.TempDir(), SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	sink := &captureSink{}
	if err := r.Prompt(context.Background(), "c1", "u", []Turn{{Role: "user", Content: "hi"}}, Options{}, sink); err != nil {
		t.Fatal(err)
	}
	if len(sink.toolLabels) != 1 || sink.toolLabels[0] != "⚠️ Rate limited" {
		t.Fatalf("labels = %q, want the wrapped notice", sink.toolLabels)
	}
	if got := sink.text.String(); got != "answer" {
		t.Fatalf("answer = %q", got)
	}
}
