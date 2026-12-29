package dialoguegate

import (
	"context"
	"strings"
	"testing"
)

// The same call twice in one turn: the second is told the first one's answer, never only "already submitted"
// (Hestia, 2026-12-13: her escalation refused, "nobody asked for it"; the same call again heard "already submitted in
// this turn", and she promised the person a note that no task would bring). CONTROL: a first call is not touched,
// and a repeat of a call that gave no words is told as before.
func TestARepeatedCallIsToldTheFirstAnswer(t *testing.T) {
	g, _, _ := setup(true)
	calls := 0
	f := g.Wrap("home_escalate", func(context.Context, map[string]any) map[string]any {
		calls++
		return map[string]any{"status": "refused", "text": "Not done: nobody asked for it."}
	})
	turn(g, "u1", "Nina, what is the news today?", false)
	a := map[string]any{"goal": "read the news", "intent": "ESCALATE", "act": "request"}
	if r := call(g, f, a); r["text"] != "Not done: nobody asked for it." {
		t.Fatalf("CONTROL: the first call's own answer: %v", r)
	}
	r := call(g, f, a)
	if calls != 1 || r["status"] != "refused" {
		t.Fatalf("a repeat is not called again: calls=%d %v", calls, r)
	}
	if text := r["text"].(string); !strings.Contains(text, "refused: Not done: nobody asked for it.") ||
		!strings.Contains(text, "started nothing more") || strings.Contains(text, "already submitted") {
		t.Fatalf("a repeat told the first answer: %q", text)
	}

	silent := g.Wrap("home_air", func(context.Context, map[string]any) map[string]any { return map[string]any{} })
	b := map[string]any{"intent": "BOOST", "act": "request"}
	call(g, silent, b)
	if r := call(g, silent, b); r["text"] != "already submitted in this turn" {
		t.Fatalf("CONTROL: no answer kept, told as before: %v", r)
	}
}

// A REPEAT OF A REFUSED CALL (the car's SITL, round 7, 2026-12-29, linear-logic/02 r7-every-weekday): REMIND was sent
// back to be put right ("In the car a reminder that comes back is intent REPEAT, with its at and every. Call it again
// now with that put right."). She called the very same REMIND again, was told "Already called in this turn with the
// same words, and already answered: refused: …", and said "I already have a reminder set" with nothing set. A repeat
// of a call that did not happen is told first that nothing was done, then its refusal again as it was: still to be
// put right, so it is counted, and past maxRepairs she is told to say that she could not. No word of it reads as
// done. CONTROL: a repeat of a call that was done is told as before.
func TestARepeatOfARefusedCallIsRefusedAgain(t *testing.T) {
	const words = "Remind me every weekday at eight to call the office."
	const put = "In the car a reminder that comes back is intent REPEAT, with its at and every. Call it again now with that put right."
	a := kv{"act": "request", "evidence": words, "intent": "REMIND", "at": "08:00", "every": "weekdays", "subject": "call the office", "said_to": "you"}
	answering := func(status, text string) (ToolFunc, *int) {
		g, _, _ := setup(true)
		calls := new(int)
		turn(g, "u1", words, false)
		return g.Wrap("home_timers", func(context.Context, map[string]any) map[string]any {
			*calls++
			return map[string]any{"status": status, "text": text}
		}), calls
	}
	notAsDone := func(name, text string) {
		t.Helper()
		for _, w := range []string{"lready", "answered"} {
			if strings.Contains(text, w) {
				t.Errorf("%s: %q in what the repeat is told: %q", name, w, text)
			}
		}
	}

	f, calls := answering("refused", put)
	if r := call(nil, f, a); r["text"] != put {
		t.Fatalf("CONTROL: the first call's own answer: %v", r)
	}
	r := call(nil, f, a)
	text := str(r["text"])
	if *calls != 1 || r["status"] != "refused" || !strings.HasPrefix(text, "Nothing was done") || !strings.Contains(text, put) || !ToRepair(text) {
		t.Errorf("the repeat of a call sent back: carried out %d times, %v", *calls, r)
	}
	notAsDone("sent back", text)
	call(nil, f, a)
	if r := call(nil, f, a); r["text"] != notPutRight || *calls != 1 {
		t.Errorf("the same call a fourth time: %v", r)
	}

	f, calls = answering("failed", "The timers did not answer.")
	call(nil, f, a)
	r = call(nil, f, a)
	text = str(r["text"])
	if *calls != 1 || r["status"] != "refused" || !strings.HasPrefix(text, "Nothing was done") || !strings.Contains(text, "failed: The timers did not answer.") || ToRepair(text) {
		t.Errorf("the repeat of a call that failed: carried out %d times, %v", *calls, r)
	}
	notAsDone("failed", text)

	f, calls = answering("done", "Set for eight on weekdays.")
	call(nil, f, a)
	if r := call(nil, f, a); *calls != 1 || !strings.HasPrefix(str(r["text"]), "Already called in this turn") || !strings.Contains(str(r["text"]), "done: Set for eight on weekdays.") {
		t.Errorf("CONTROL: the repeat of a call that was done: carried out %d times, %v", *calls, r)
	}
}
