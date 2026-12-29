package dialoguegate

import (
	"context"
	"testing"
	"time"
)

// THE SAME DEED AGAIN FOR A THING THAT WAS NOT SAID (4c). "Open the window." came with a call for the window and, on
// the same words, one for the trunk: in the car one tool opens every opening, so both were "the same deed" and both
// went. The window's call took its opening from the words; the trunk's opening is in none of them.
// CONTROLS, all passing as before: both things said; a retry after the first failed; none of the values said (one call
// for each of several things the words leave open); a value that is partly the words'; calls that differ in more than
// one argument (a statement and a wish told to consider, both named a request); the first call refused by its tool.
func TestTheSameDeedAgainForAThingNotSaid(t *testing.T) {
	window := [2]any{"cabin_open", kv{"opening": "driver's window"}}
	trunk := [2]any{"cabin_open", kv{"opening": "trunk"}}
	got, why, ran := saidAndCalled(t, "Open the window.", "Open the window.", window, trunk)
	if got[0] != Committed || got[1] != Clarify || ran != 1 {
		t.Fatalf("the window, then the trunk, on \"Open the window.\": %v %q, %d carried out", got, why, ran)
	}
	for name, c := range map[string]struct {
		words string
		calls [][2]any
	}{
		"both said":                {"Open the window and the trunk.", [][2]any{window, trunk}},
		"neither said":             {"Open everything.", [][2]any{window, trunk}},
		"partly the words'":        {"Open the window.", [][2]any{window, {"cabin_open", kv{"opening": "passenger's window"}}}},
		"a number said, then said": {"Set it to 21, no, 23 degrees.", [][2]any{{"climate_set", kv{"degrees": 21}}, {"climate_set", kv{"degrees": 23}}}},
		"a statement and a wish": {"It is damp in here and I'd like it drier.", [][2]any{
			{"consider", kv{"what": "is", "quality": "humidity", "level": "high", "words": "damp in here"}},
			{"consider", kv{"what": "wanted", "quality": "humidity", "level": "low"}}}},
	} {
		if got, why, ran := saidAndCalled(t, c.words, c.words, c.calls...); got[0] != Committed || got[1] != Committed || ran != 2 {
			t.Errorf("CONTROL %s: %v %q, %d carried out", name, got, why, ran)
		}
	}
	// a number: 21 was said, 25 was not
	if got, _, _ := saidAndCalled(t, "Set it to 21 degrees.", "Set it to 21 degrees.",
		[2]any{"climate_set", kv{"degrees": 21}}, [2]any{"climate_set", kv{"degrees": 25}}); got[1] != Clarify {
		t.Errorf("21 degrees, then 25 on the same words: %v", got)
	}
	// CONTROL: the first failed (the boot is no opening it knows): the same deed put otherwise is its retry; and
	// refused by its own rules, its words are free
	for _, first := range []map[string]any{
		{"status": "error", "text": "There is no such opening: boot. There are: trunk, hood."},
		{"status": "refused", "text": "Not done: say which opening."},
	} {
		g, s, n := setup(true)
		turn(g, "u1", "Open the boot.", false)
		call(g, g.Wrap("cabin_open", func(context.Context, map[string]any) map[string]any { return first }),
			kv{"act": "request", "evidence": "Open the boot.", "opening": "boot"})
		call(g, g.Wrap("cabin_open", tool(n)), kv{"act": "request", "evidence": "Open the boot.", "opening": "trunk"})
		if last(s) != Committed || *n != 1 {
			t.Errorf("CONTROL: after %v the same deed put otherwise: %v", first["status"], s.verdicts)
		}
	}
}

// The second call made while the first still runs waits for it, as a second deed does (HoldWait): the first done, it
// is asked which; the first failed, it is the retry.
func TestTheSameDeedAgainWaitsForTheFirst(t *testing.T) {
	for _, status := range []string{"done", "failed"} {
		g, _, n := setup(true)
		g.HoldWait = 2 * time.Second
		started, finish := make(chan struct{}), make(chan struct{})
		window := g.Wrap("cabin_open", func(context.Context, map[string]any) map[string]any {
			close(started)
			<-finish
			return map[string]any{"status": status, "text": "the window"}
		})
		turn(g, "u1", "Open the window.", false)
		go call(g, window, kv{"act": "request", "evidence": "Open the window.", "opening": "driver's window"})
		<-started
		got := make(chan map[string]any, 1)
		go func() {
			got <- call(g, g.Wrap("cabin_open", tool(n)), kv{"act": "request", "evidence": "Open the window.", "opening": "trunk"})
		}()
		time.Sleep(50 * time.Millisecond)
		if len(got) != 0 {
			t.Fatalf("the trunk did not wait for the window (%s)", status)
		}
		close(finish)
		select {
		case r := <-got:
			if status == "done" && (r["gate"] != Clarify || *n != 0) {
				t.Errorf("the window done, the trunk on its words: %v", r)
			}
			if status == "failed" && (r["status"] != "done" || *n != 1) {
				t.Errorf("CONTROL: the window failed, the same deed put otherwise: %v", r)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("the trunk never came back (%s)", status)
		}
	}
}
