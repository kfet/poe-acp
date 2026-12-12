package router

import (
	"context"
	"log"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kfet/acp-kit/client"
)

// titleTimeout bounds one session/set_title call. A title is cosmetic:
// a hung agent must not leak a goroutine forever.
const titleTimeout = 10 * time.Second

// titleMaxRunes caps a derived session title.
const titleMaxRunes = 80

// titler is the optional agent surface for ACP session/set_title
// (acp-kit client.AgentProc implements it).
type titler interface {
	SetTitle(ctx context.Context, sid acp.SessionId, title string) (string, error)
}

// convTitle derives a human-readable session name from a Poe query:
// Poe sends no conversation title, so use the first user message with
// whitespace collapsed, truncated to titleMaxRunes.
func convTitle(query []Turn) string {
	for _, t := range query {
		if t.Role != "user" {
			continue
		}
		s := strings.Join(strings.Fields(t.Content), " ")
		if s == "" {
			continue
		}
		if r := []rune(s); len(r) > titleMaxRunes {
			s = strings.TrimSpace(string(r[:titleMaxRunes-1])) + "…"
		}
		return s
	}
	return ""
}

// syncTitle names a freshly opened session after its conversation. It
// skips quietly when the agent lacks sessionCapabilities.title. The call
// runs in the background — a slow agent must not delay the turn — and a
// failure is logged, never returned: a title must not fail a turn.
func (r *Router) syncTitle(a Agent, caps client.Caps, convID string, sid acp.SessionId, query []Turn) {
	title := convTitle(query)
	t, ok := a.(titler)
	if title == "" || !ok || !caps.SessionTitle {
		return
	}
	r.titles.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), titleTimeout)
		defer cancel()
		if _, err := t.SetTitle(ctx, sid, title); err != nil {
			log.Printf("WARN conv=%s: setting session %s title failed: %v", convID, sid, err)
		}
	})
}
