package dialoguegate

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// photoGate: a gate whose tool "photo" is called once for one wish, each call answering what answer says.
func photoGate(once bool, answer func(n int) map[string]any) (*Gate, ToolFunc, *int) {
	g, _, calls := setup(true)
	g.Once = func(tool string) bool { return once && tool == "photo" }
	var mu sync.Mutex
	return g, g.Wrap("photo", func(context.Context, map[string]any) map[string]any {
		mu.Lock()
		*calls++
		n := *calls
		mu.Unlock()
		return answer(n)
	}), calls
}

func taken(int) map[string]any { return map[string]any{"status": "done", "text": "a photo is taken."} }

func asks(evidence string) map[string]any {
	return map[string]any{"act": "request", "evidence": evidence}
}

// One wish, one call (a tablet, 2027-01-01: one "take my photo" made three calls; two photos, the third refused, and she
// said none was taken): the further calls, in whatever words, are given the first one's answer, never a refusal.
// CONTROL: a tool that says nothing of it is called again and refused as ever.
func TestOneWishIsOneCallOfAToolThatSaysSo(t *testing.T) {
	g, photo, calls := photoGate(true, taken)
	turn(g, "u1", "Nina, take my photo.", false)
	for i, e := range []string{"take my photo", "my photo", "one more with a smile", "take my photo"} {
		r := call(g, photo, asks(e))
		if text := r["text"].(string); *calls != 1 || r["status"] != "done" || !strings.HasPrefix(text, "a photo is taken.") ||
			(i > 0) != strings.Contains(text, "not again") {
			t.Fatalf("call %d: calls=%d %v", i, *calls, r)
		}
	}

	g, photo, calls = photoGate(false, taken)
	turn(g, "u1", "Nina, take my photo.", false)
	call(g, photo, asks("take my photo"))
	call(g, photo, map[string]any{"act": "request", "evidence": "my photo", "album": "visitors"})
	if r := call(g, photo, asks("one more with a smile")); *calls != 2 || r["status"] != "refused" {
		t.Fatalf("CONTROL: calls=%d %v", *calls, r)
	}
}

// A late call, made when the next turn has begun, its words the turn's before: the same wish. CONTROL: words of the new
// turn are a new wish, and so is a late call long after.
func TestALateCallOfTheSameWishIsNotAnother(t *testing.T) {
	g, photo, calls := photoGate(true, taken)
	now := 100.0
	g.Now = func() float64 { return now }
	turn(g, "u1", "Nina, take my photo.", false)
	call(g, photo, asks("take my photo"))
	turn(g, "u2", "And another one, please.", false)
	if r := call(g, photo, asks("take my photo")); *calls != 1 || r["status"] != "done" {
		t.Fatalf("the late call: calls=%d %v", *calls, r)
	}
	if r := call(g, photo, asks("another one")); *calls != 2 || r["status"] != "done" || strings.Contains(r["text"].(string), "not again") {
		t.Fatalf("CONTROL: another one: calls=%d %v", *calls, r)
	}
	turn(g, "u3", "How do I look?", false)
	now += wordsLate
	if r := call(g, photo, asks("take my photo")); *calls != 2 || r["status"] != "refused" {
		t.Fatalf("CONTROL: long after: calls=%d %v", *calls, r)
	}
}

// Calls made while the first is still out wait for it. CONTROL: it waits no longer than it may, and says it is running.
func TestCallsAtOnceAreOne(t *testing.T) {
	release := make(chan struct{})
	g, photo, calls := photoGate(true, func(int) map[string]any { <-release; return taken(0) })
	g.Record = nil
	turn(g, "u1", "Nina, take my photo.", false)
	res := make(chan map[string]any, 3)
	for range 3 {
		go func() { res <- call(g, photo, asks("take my photo")) }()
	}
	time.Sleep(50 * time.Millisecond)
	short, stop := context.WithTimeout(context.Background(), time.Millisecond)
	defer stop()
	if r := photo(short, asks("my photo")); r["status"] != "pending" {
		t.Fatalf("CONTROL: still out: %v", r)
	}
	close(release)
	for range 3 {
		if r := <-res; r["status"] != "done" {
			t.Fatalf("at once: %v", r)
		}
	}
	if *calls != 1 {
		t.Fatalf("calls=%d", *calls)
	}
}

// A first call that did nothing leaves the wish open: refused by the gate, by its rules, an error, or to be put right.
func TestACallThatDidNothingLeavesTheWishOpen(t *testing.T) {
	for _, first := range []map[string]any{
		{"status": "refused", "text": "Not done."}, {"status": "error", "text": "The camera did not answer."},
		{"status": "done", "text": Repair("Which album")}} {
		g, photo, calls := photoGate(true, func(n int) map[string]any {
			if n == 1 {
				return first
			}
			return taken(0)
		})
		turn(g, "u1", "Nina, take my photo.", false)
		call(g, photo, asks("take my photo"))
		if r := call(g, photo, map[string]any{"act": "request", "evidence": "take my photo", "album": "visitors"}); *calls != 2 || r["text"] != "a photo is taken." {
			t.Fatalf("after %v: calls=%d %v", first, *calls, r)
		}
	}
	g, photo, calls := photoGate(true, taken)
	turn(g, "u1", "Nina, take my photo.", false)
	call(g, photo, map[string]any{"act": "request", "evidence": "open the roof"})
	if r := call(g, photo, asks("take my photo")); *calls != 1 || r["status"] != "done" {
		t.Fatalf("after the gate's refusal: calls=%d %v", *calls, r)
	}
}
