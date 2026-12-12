package router

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kfet/acp-kit/client"
)

// titleAgent is a fakeAgent that implements session/set_title.
type titleAgent struct {
	*fakeAgent
	tmu   sync.Mutex
	calls []string
	err   error
}

func (a *titleAgent) SetTitle(_ context.Context, sid acp.SessionId, title string) (string, error) {
	a.tmu.Lock()
	defer a.tmu.Unlock()
	a.calls = append(a.calls, string(sid)+"="+title)
	return title, a.err
}

func (a *titleAgent) titleCalls() []string {
	a.tmu.Lock()
	defer a.tmu.Unlock()
	return slices.Clone(a.calls)
}

func newTitleAgent(caps client.Caps) *titleAgent {
	f := newFakeAgent(func(_ context.Context, a *fakeAgent, sid acp.SessionId, _ string) (acp.StopReason, error) {
		a.emit(sid, "ok")
		return acp.StopReasonEndTurn, nil
	})
	f.caps = caps
	return &titleAgent{fakeAgent: f}
}

func promptOnce(t *testing.T, a Agent, query []Turn) {
	t.Helper()
	r, _ := New(Config{Agent: a, StateDir: t.TempDir(), SessionTTL: time.Hour})
	if err := r.Prompt(context.Background(), "c1", "u", query, Options{}, &captureSink{}); err != nil {
		t.Fatal(err)
	}
	r.titles.Wait()
}

func TestConvTitle(t *testing.T) {
	long := strings.Repeat("é", 100)
	for _, tc := range []struct {
		q    []Turn
		want string
	}{
		{nil, ""},
		{[]Turn{{Role: "bot", Content: "hi"}, {Role: "user", Content: "  "}, {Role: "user", Content: " fix\n the  bug "}}, "fix the bug"},
		{[]Turn{{Role: "user", Content: long}}, strings.Repeat("é", titleMaxRunes-1) + "…"},
	} {
		if got := convTitle(tc.q); got != tc.want {
			t.Errorf("convTitle(%v) = %q, want %q", tc.q, got, tc.want)
		}
	}
}

// TestTitleSetOnNewSession: a fresh session is named after the first
// user message, once.
func TestTitleSetOnNewSession(t *testing.T) {
	a := newTitleAgent(client.Caps{SessionTitle: true})
	promptOnce(t, a, []Turn{{Role: "user", Content: "plan the trip"}, {Role: "bot", Content: "ok"}, {Role: "user", Content: "more"}})
	calls := a.titleCalls()
	if len(calls) != 1 || !strings.HasSuffix(calls[0], "=plan the trip") {
		t.Fatalf("SetTitle calls = %v", calls)
	}
}

// TestTitleSkippedWithoutCapability: no cap → never asked.
func TestTitleSkippedWithoutCapability(t *testing.T) {
	a := newTitleAgent(client.Caps{})
	promptOnce(t, a, []Turn{{Role: "user", Content: "hi"}})
	if calls := a.titleCalls(); len(calls) != 0 {
		t.Fatalf("SetTitle calls = %v, want none", calls)
	}
}

// TestTitleSkippedWhenAgentLacksMethod: cap advertised but the agent
// type has no SetTitle — skip quietly.
func TestTitleSkippedWhenAgentLacksMethod(t *testing.T) {
	a := newTitleAgent(client.Caps{SessionTitle: true})
	promptOnce(t, a.fakeAgent, []Turn{{Role: "user", Content: "hi"}})
}

// TestTitleFailureDoesNotFailTheTurn: the error is logged, the turn runs.
func TestTitleFailureDoesNotFailTheTurn(t *testing.T) {
	a := newTitleAgent(client.Caps{SessionTitle: true})
	a.err = errors.New("boom")
	promptOnce(t, a, []Turn{{Role: "user", Content: "hi"}})
	if len(a.titleCalls()) != 1 {
		t.Fatalf("SetTitle calls = %v", a.titleCalls())
	}
}
