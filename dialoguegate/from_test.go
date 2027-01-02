package dialoguegate

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// placedCall: a gate whose one tool says where the turn behind its call came from, as her director would be told it.
func placedCall() (*Gate, *strings.Builder, func(quote string) string) {
	var log strings.Builder
	g := New(true, func(kind, key string, data any) {
		b, _ := json.Marshal(data)
		log.WriteString(kind + " " + key + " " + string(b) + "\n")
	})
	now := 0.0
	g.Now = func() float64 { now++; return now }
	got := "not called"
	f := g.Wrap("way", func(ctx context.Context, args map[string]any) map[string]any {
		if _, has := args["from"]; has {
			got = "told in its arguments"
		} else {
			got = From(ctx)
		}
		return map[string]any{"status": "refused", "text": "no"} // nothing done: the wish stays open
	})
	return g, &log, func(quote string) string {
		got = "not called"
		f(context.Background(), map[string]any{"act": "request", "evidence": quote})
		return got
	}
}

// A turn's calls carry where its voice came from, as her host said it with the turn; what it did not say, or said in
// another word, is unknown, and so is a call with no turn of a person's behind it. Her log has none of it.
func TestACallCarriesWhereItsTurnCameFrom(t *testing.T) {
	for _, c := range []struct {
		from any
		want string
	}{{"wheel", FromWheel}, {"elsewhere", FromElsewhere}, {"unknown", FromUnknown}, {nil, FromUnknown}, {"the driver", FromUnknown}, {12.0, FromUnknown}} {
		g, log, call := placedCall()
		e := map[string]any{"ev": "turn", "turn": 1, "text": "Go slower."}
		if c.from != nil {
			e["from"] = c.from
		}
		g.Observe(e)
		if got := call("Go slower"); got != c.want {
			t.Errorf("from %v: the call came from %q, want %q", c.from, got, c.want)
		}
		if strings.Contains(log.String(), "wheel") || strings.Contains(log.String(), "elsewhere") {
			t.Errorf("her log says where a voice came from: %s", log)
		}
	}
	if got := From(context.Background()); got != FromUnknown {
		t.Errorf("no turn: %q", got)
	}
	g, _, _ := placedCall()
	if got := g.fromOf(&Turn{Words: "News.", Note: true, From: FromWheel}, "", ""); got != FromUnknown {
		t.Errorf("a note is nobody's voice: %q", got)
	}
	// the dialogue says that the call is of other words than the turn the gate knows: that turn's place is not its
	now := &Turn{Words: "Go slower.", From: FromWheel}
	if got := g.fromOf(now, "", "Pass that one."); got != FromUnknown {
		t.Errorf("a call of a turn not heard of yet: %q", got)
	}
	if got := g.fromOf(now, "", "Go slower."); got != FromWheel {
		t.Errorf("CONTROL: of this turn: %q", got)
	}
}

// Her question may be answered by somebody else than who wished: what was quoted from the wish of one place is not
// made the other's by their yes. CONTROLS: wish and answer from one place; the answer's own words quoted.
func TestAnotherPlacesAnswerDoesNotMakeTheWishTheirs(t *testing.T) {
	for _, c := range []struct{ wish, answer, quote, want string }{
		{FromElsewhere, FromWheel, "Pass that one", FromUnknown},
		{FromWheel, FromElsewhere, "Pass that one", FromUnknown},
		{FromUnknown, FromWheel, "Pass that one", FromUnknown},
		{FromElsewhere, FromWheel, "", FromUnknown}, // nothing quoted while another's wish is open
		{FromWheel, FromWheel, "Pass that one", FromWheel},
		{FromElsewhere, FromWheel, "the red one", FromWheel},
	} {
		g, _, call := placedCall()
		g.Observe(map[string]any{"ev": "turn", "turn": 1, "text": "Pass that one.", "from": c.wish})
		g.Observe(map[string]any{"ev": "reply_done", "said": "Which one?"})
		g.Observe(map[string]any{"ev": "turn", "turn": 2, "text": "Yes, the red one.", "from": c.answer})
		if got := call(c.quote); got != c.want {
			t.Errorf("wish from %s, answer from %s, quoted %q: %q, want %q", c.wish, c.answer, c.quote, got, c.want)
		}
	}
}
