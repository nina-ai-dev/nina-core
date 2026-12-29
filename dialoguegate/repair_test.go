package dialoguegate

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// A call sent back for its act is marked as the caller's to put right (CallAgain), leads with request and names the
// value that came (the car's SITL, 2026-12-29: "Open the trunk." on a local model, ten of ten never called again).
// CONTROL: the gate's other refusals carry no mark.
func TestACallWithNoActIsSentBackToBePutRight(t *testing.T) {
	g, _, calls := setup(true)
	f := g.Wrap("home_trunk", tool(calls))
	turn(g, "1", "Open the trunk.", false)
	r := call(g, f, map[string]any{"intent": "OPEN", "act": "Command"})
	text := fmt.Sprint(r["text"])
	if r["status"] != "refused" || r["gate"] != Clarify || !ToRepair(text) || !strings.HasPrefix(text, "act is request ") ||
		!strings.Contains(text, `"command", is none of them`) {
		t.Fatalf("an act of its own making: %v", r)
	}
	if text = fmt.Sprint(call(g, f, map[string]any{"intent": "OPEN"})["text"]); !ToRepair(text) || !strings.Contains(text, "named no act") {
		t.Fatalf("no act at all: %q", text)
	}
	if r = call(g, f, map[string]any{"intent": "OPEN", "act": "request"}); r["status"] != "done" || *calls != 1 {
		t.Fatalf("the call put right: %v calls=%d", r, *calls)
	}
	for _, reason := range []string{"no person's turn", "not what was said", "their answer", SaidToOther, "stale", "which step: x", twoDeeds + "a and b"} {
		for _, outcome := range []string{Clarify, Rejected} {
			if r := refusal(Verdict{outcome, reason}, Proposal{Act: "command"}); ToRepair(fmt.Sprint(r["text"])) {
				t.Errorf("CONTROL: %s, %s is marked: %v", outcome, reason, r["text"])
			}
		}
	}
}

// The same wrong call again and again ends: past maxRepairs in one turn it is a refusal as any other, for the person
// to hear, whether the gate or the tool sent it back. The next turn begins anew.
func TestCallsSentBackAreCountedInTheirTurn(t *testing.T) {
	g, _, _ := setup(true)
	back := func(context.Context, map[string]any) map[string]any {
		return map[string]any{"status": "error", "text": Repair("quality: one of humidity, noise")}
	}
	n := 0
	for name, once := range map[string]func() map[string]any{
		"the gate's": func() map[string]any {
			return call(g, g.Wrap("home_trunk", back), map[string]any{"intent": "OPEN", "act": "command"})
		},
		"a tool's": func() map[string]any {
			n++
			return call(g, g.Wrap("consider", back), map[string]any{"act": "statement", "quality": n})
		},
		"a read's": func() map[string]any { return call(g, g.Addressed("recall", back), nil) },
	} {
		for _, id := range []string{"1", "2"} {
			turn(g, name+id, "Open the trunk.", false)
			for i := 1; i <= maxRepairs+2; i++ {
				if text := fmt.Sprint(once()["text"]); ToRepair(text) != (i <= maxRepairs) || (text == notPutRight) != (i > maxRepairs) {
					t.Errorf("%s, turn %s, call %d: %q", name, id, i, text)
				}
			}
		}
	}
}

// A tool's call sent back did nothing, so its words are free for the call put right, of another intent too. CONTROL:
// an error of another kind keeps them, as before.
func TestACallSentBackFreesItsWords(t *testing.T) {
	for text, want := range map[string]string{Repair("the call needs an intent"): Committed, "It could not be reached.": Clarify} {
		g, s, _ := setup(true)
		f := g.Wrap("kitchen", func(context.Context, map[string]any) map[string]any {
			return map[string]any{"status": "error", "text": text}
		})
		turn(g, "1", "Warm the griddle.", false)
		call(g, f, map[string]any{"act": "request", "evidence": "warm the griddle"})
		call(g, f, map[string]any{"act": "request", "evidence": "warm the griddle", "intent": "WARM"})
		if last(s) != want {
			t.Errorf("after %q: %v, want %s", text, s.verdicts, want)
		}
	}
}
