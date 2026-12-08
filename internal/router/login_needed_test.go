package router

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

func okAgent() *fakeAgent {
	return newFakeAgent(func(_ context.Context, a *fakeAgent, sid acp.SessionId, _ string) (acp.StopReason, error) {
		a.emit(sid, "ok")
		return acp.StopReasonEndTurn, nil
	})
}

func TestRouter_LoginNeeded_AnswersWithoutSession(t *testing.T) {
	agent := okAgent()
	r, err := New(Config{Agent: agent, StateDir: t.TempDir(), SessionTTL: time.Hour,
		LoginNeeded: func(context.Context) (string, bool) { return "please !login", true }})
	if err != nil {
		t.Fatal(err)
	}
	sink := &captureSink{}
	if err := r.Prompt(context.Background(), "c1", "u", []Turn{{Role: "user", Content: "hi"}}, Options{}, sink); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if got := sink.text.String(); got != "please !login" {
		t.Fatalf("text = %q", got)
	}
	if sink.errText != "" || !sink.done {
		t.Fatalf("errText=%q done=%v", sink.errText, sink.done)
	}
	if n := atomic.LoadInt32(&agent.newSessCalls); n != 0 {
		t.Fatalf("NewSession calls = %d, want 0", n)
	}
	if r.Len() != 0 {
		t.Fatalf("sessions = %d, want 0", r.Len())
	}
}

func TestRouter_LoginNeeded_AskedAtCreationOnly(t *testing.T) {
	var calls int32
	r, err := New(Config{Agent: okAgent(), StateDir: t.TempDir(), SessionTTL: time.Hour,
		LoginNeeded: func(context.Context) (string, bool) { atomic.AddInt32(&calls, 1); return "", false }})
	if err != nil {
		t.Fatal(err)
	}
	q := []Turn{{Role: "user", Content: "hi", MessageID: "m1"}}
	for i := 0; i < 2; i++ {
		sink := &captureSink{}
		if err := r.Prompt(context.Background(), "c1", "u", q, Options{}, sink); err != nil {
			t.Fatal(err)
		}
		if sink.text.String() != "ok" {
			t.Fatalf("turn %d text = %q", i, sink.text.String())
		}
		q = append(q, Turn{Role: "bot", Content: "ok"}, Turn{Role: "user", Content: "again", MessageID: "m2"})
	}
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Fatalf("LoginNeeded calls = %d, want 1", n)
	}
}

func TestRouter_LoginNeeded_OnRecovery(t *testing.T) {
	agent := newFakeAgent(func(context.Context, *fakeAgent, acp.SessionId, string) (acp.StopReason, error) {
		return "", notFoundErr()
	})
	var calls int32
	r, err := New(Config{Agent: agent, StateDir: t.TempDir(), SessionTTL: time.Hour,
		LoginNeeded: func(context.Context) (string, bool) {
			// Signed in at first; signed out by the time the session is rebuilt.
			return "sign in again", atomic.AddInt32(&calls, 1) > 1
		}})
	if err != nil {
		t.Fatal(err)
	}
	sink := &captureSink{}
	if err := r.Prompt(context.Background(), "c1", "u", []Turn{{Role: "user", Content: "hi"}}, Options{}, sink); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if got := sink.text.String(); got != "sign in again" || !sink.done || sink.errText != "" {
		t.Fatalf("text=%q done=%v err=%q", got, sink.done, sink.errText)
	}
}

func TestRouter_LoginNeeded_ReactionReportsError(t *testing.T) {
	r, err := New(Config{Agent: okAgent(), StateDir: t.TempDir(), SessionTTL: time.Hour,
		LoginNeeded: func(context.Context) (string, bool) { return "x", true }})
	if err != nil {
		t.Fatal(err)
	}
	err = r.ReportReaction(context.Background(), "c1", "u", "m1", "like", "added")
	if err == nil || !strings.Contains(err.Error(), "login needed") {
		t.Fatalf("err = %v", err)
	}
}

// A pooled host has its own agent and sign-in state; the broker only
// knows the default agent's, so the preflight is skipped there.
func TestRouter_LoginNeeded_SkippedForPooledHost(t *testing.T) {
	pooledAgent := okAgent()
	def := okAgent()
	r, err := New(Config{Agent: def, StateDir: t.TempDir(), SessionTTL: time.Hour,
		Hosts: []string{"a", "b"}, Defaults: Options{Host: "a"},
		AgentFor: func(_ context.Context, host string) (AgentTarget, error) {
			if host == "b" {
				return AgentTarget{Agent: pooledAgent}, nil
			}
			return AgentTarget{}, nil
		},
		LoginNeeded: func(context.Context) (string, bool) { return "login", true }})
	if err != nil {
		t.Fatal(err)
	}
	if got := promptOn(t, r, "c1", "b").text.String(); got != "ok" {
		t.Fatalf("pooled host text = %q, want ok", got)
	}
	if got := promptOn(t, r, "c2", "a").text.String(); got != "login" {
		t.Fatalf("default host text = %q, want login", got)
	}
}
