package dialoguegate

import (
	"context"
	"testing"
	"time"
)

// A call that came back refused did nothing: the call its refusal points to may take the same words (nina-controller,
// Pocket 185, K7: keep_in_mind refused, naming memory; memory with the same words was refused "the same words for two
// deeds"). And the same call with another act is no repeat (claudia, Pocket 185, S8c: "Remind me next time…" labelled
// a statement, refused; the request then is a call of its own). CONTROL: a call done keeps its quote; the same call
// with the same act is a repeat.
func TestARefusedCallsWordsAreFreeForTheCallItPointsTo(t *testing.T) {
	g, _, _ := setup(true)
	keep := g.Wrap("keep_in_mind", func(_ context.Context, a map[string]any) map[string]any {
		return map[string]any{"status": "refused", "text": "Not done: call memory with ask KEEP."}
	})
	memCalls := 0
	memory := g.Wrap("memory", func(context.Context, map[string]any) map[string]any {
		memCalls++
		return map[string]any{"status": "done", "text": "kept"}
	})
	turn(g, "u1", "Keep in mind that Ana prefers tea.", false)
	ev := "Keep in mind that Ana prefers tea."
	call(g, keep, map[string]any{"verb": "KEEP", "words": "Ana prefers tea", "act": "statement", "evidence": ev})
	if r := call(g, memory, map[string]any{"ask": "KEEP", "fact": "Ana prefers tea", "act": "statement", "evidence": ev}); r["status"] != "done" || memCalls != 1 {
		t.Fatalf("memory after keep_in_mind's refusal: %v", r)
	}
	done := g.Wrap("home_timers", func(context.Context, map[string]any) map[string]any { return map[string]any{"status": "done"} })
	if r := call(g, done, map[string]any{"intent": "SET", "act": "request", "evidence": ev}); r["gate"] != Clarify {
		t.Fatalf("CONTROL: memory was done, its words carry its deed: %v", r)
	}

	asked := 0
	remind := g.Wrap("keep_in_mind", func(_ context.Context, a map[string]any) map[string]any {
		asked++
		if a["verb"] == "KEEP" && asked == 1 {
			return map[string]any{"status": "refused", "text": "Not done: if their words did ask you for it, it was a request."}
		}
		return map[string]any{"status": "done", "text": "kept in mind"}
	})
	turn(g, "u2", "Remind me next time to call the plumber.", false)
	r2 := "Remind me next time to call the plumber."
	call(g, remind, map[string]any{"verb": "KEEP", "words": "call the plumber", "act": "statement", "evidence": r2})
	if r := call(g, remind, map[string]any{"verb": "KEEP", "words": "call the plumber", "act": "request", "evidence": r2}); r["status"] != "done" || asked != 2 {
		t.Fatalf("the request after the statement's refusal: %v (asked %d)", r, asked)
	}
	if r := call(g, remind, map[string]any{"verb": "KEEP", "words": "call the plumber", "act": "request", "evidence": r2}); r["gate"] != Duplicate || asked != 2 {
		t.Fatalf("CONTROL: the same call with the same act is a repeat: %v (asked %d)", r, asked)
	}
}

// Two keeping calls on one quote at once (Pocket 213, Q5 K7, 2026-12-23): keep_in_mind took the words and memory,
// judged while keep_in_mind still ran, was refused "the same words for two deeds"; then keep_in_mind refused at its
// own rules, and nothing was kept. The second call waits for the one holding its words: refused, the words are free and
// memory keeps it. CONTROL: a first call that is done keeps its words, and the second, at once, is still asked which.
func TestASecondCallOnOneQuoteWaitsForTheFirstToComeBack(t *testing.T) {
	for _, firstDone := range []bool{false, true} {
		g, _, _ := setup(true)
		g.HoldWait = 2 * time.Second
		started, finish := make(chan struct{}), make(chan struct{})
		keep := g.Wrap("keep_in_mind", func(context.Context, map[string]any) map[string]any {
			close(started)
			<-finish // still running when memory comes
			if firstDone {
				return map[string]any{"status": "done", "text": "kept in mind"}
			}
			return map[string]any{"status": "refused", "text": "Not done, and nothing was noted here: call memory with ask KEEP."}
		})
		memCalls := 0
		memory := g.Wrap("memory", func(context.Context, map[string]any) map[string]any {
			memCalls++
			return map[string]any{"status": "done", "text": "kept"}
		})
		turn(g, "u1", "Keep in mind that Ana904 prefers barley coffee.", false)
		ev := "Keep in mind that Ana904 prefers barley coffee."
		go call(g, keep, map[string]any{"verb": "KEEP", "words": "Ana904 prefers barley coffee.", "act": "statement", "evidence": ev})
		<-started
		got := make(chan map[string]any, 1)
		go func() {
			got <- call(g, memory, map[string]any{"ask": "KEEP", "fact": "Ana904 prefers barley coffee.", "act": "statement", "evidence": ev})
		}()
		time.Sleep(50 * time.Millisecond) // memory is judged while keep_in_mind runs
		close(finish)
		var r map[string]any
		select {
		case r = <-got:
		case <-time.After(3 * time.Second):
			t.Fatalf("memory never came back (first done: %v)", firstDone)
		}
		if !firstDone && (r["status"] != "done" || memCalls != 1) {
			t.Fatalf("memory beside keep_in_mind, which came back refused: %v (memory ran %d)", r, memCalls)
		}
		if firstDone && (r["gate"] != Clarify || memCalls != 0) {
			t.Fatalf("CONTROL: keep_in_mind was done, its words carry its deed: %v (memory ran %d)", r, memCalls)
		}
	}
}

// A call whose words' holder never comes back is not held for ever: after HoldWait it is asked which, as before.
func TestASecondCallIsHeldNoLongerThanHoldWait(t *testing.T) {
	g, _, _ := setup(true)
	g.HoldWait = 100 * time.Millisecond
	started, finish := make(chan struct{}), make(chan struct{})
	defer close(finish)
	keep := g.Wrap("keep_in_mind", func(context.Context, map[string]any) map[string]any {
		close(started)
		<-finish
		return map[string]any{"status": "refused"}
	})
	memory := g.Wrap("memory", func(context.Context, map[string]any) map[string]any { return map[string]any{"status": "done"} })
	turn(g, "u1", "Keep in mind that Ana prefers tea.", false)
	ev := "Keep in mind that Ana prefers tea."
	go call(g, keep, map[string]any{"verb": "KEEP", "act": "statement", "evidence": ev})
	<-started
	t0 := time.Now()
	r := call(g, memory, map[string]any{"ask": "KEEP", "act": "statement", "evidence": ev})
	if r["gate"] != Clarify || time.Since(t0) > time.Second {
		t.Fatalf("held past HoldWait or not asked which: %v after %v", r, time.Since(t0))
	}
}
