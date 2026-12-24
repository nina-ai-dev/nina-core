package core

// Her wait for what became of a deed that its plugin only took (carry.go, soon; Config.SentWait).
//
// ivx-image, 25 December 2026, in a guest with her real model: "Make it warmer": said as done in 3 of 4 ("I've set",
// "I've increased") while her tool's answer said "asked for, not yet seen to have happened ... Do not say that it is
// done"; the car did set it each time, a moment after she had spoken.

import (
	"context"
	"strings"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// carryRows: how many rows of this kind her log has (stream ontology).
func carryRows(k *Core, kind string) (n int) {
	k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == kind {
			n++
		}
		return nil
	}, "ontology")
	return n
}

// WHAT BECAME OF A SENT DEED WITHIN HER WAIT IS HER ANSWER. It came about: "done", noted at once, and nothing is told
// later a second time. It failed: "failed", with the plugin's words. Not within the wait (the car is slow), never
// known, or no outcome given: "sent" as before, with the later telling as before. And she does not wait the whole
// time when the end comes early. CONTROL: with no wait (as a Nina ships) an end that is already there changes
// nothing: "sent".
func TestWhatBecameOfASentDeedWithinHerWaitIsHerAnswer(t *testing.T) {
	const wait = 600 * time.Millisecond
	for _, c := range []struct {
		name   string
		wait   time.Duration
		after  time.Duration // when its plugin knows the end
		end    func(chan Carried)
		status string // her answer's
		text   string // in her answer
		soon   bool   // the end was her answer: a row carry-soon, and no later telling
		going  int    // music going in the end
	}{
		{"it came about within her wait", wait, 40 * time.Millisecond, func(l chan Carried) { l <- Carried{Status: "confirmed"} }, "done", "Done: ", true, 1},
		{"it failed within her wait", wait, 40 * time.Millisecond, func(l chan Carried) { l <- Carried{Status: "failed", Text: "no sound"} }, "failed", "no sound", true, 0},
		{"it came about after her wait", wait, wait + 500*time.Millisecond, func(l chan Carried) { l <- Carried{Status: "confirmed"} }, "sent", "Asked for, not yet seen to have happened", false, 1},
		{"never known, said within her wait", wait, 40 * time.Millisecond, func(l chan Carried) { close(l) }, "sent", "Asked for, not yet seen to have happened", false, 0},
		{"no outcome, said within her wait", wait, 40 * time.Millisecond, func(l chan Carried) { l <- Carried{Status: "fine"} }, "sent", "Asked for, not yet seen to have happened", false, 0},
		{"CONTROL: no wait, the end already there", 0, -1, func(l chan Carried) { l <- Carried{Status: "confirmed"} }, "sent", "Asked for, not yet seen to have happened", false, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := noHome(t, true)
			k.Cfg.SentWait = c.wait
			later := make(chan Carried, 1)
			n := &radioNode{reads: "sounding", say: func(context.Context) (Carried, error) { return Carried{Status: "sent", Later: later}, nil }}
			radio(t, k, n)
			if c.after < 0 {
				c.end(later)
			} else {
				time.AfterFunc(c.after, func() { c.end(later) })
			}
			began := time.Now()
			st, text := askRadio(k, "RADIO_PLAY")
			took := time.Since(began)
			if st != c.status || !strings.Contains(text, c.text) {
				t.Fatalf("her answer: %s %q, want %s with %q", st, text, c.status, c.text)
			}
			switch {
			case c.soon && took > wait-150*time.Millisecond:
				t.Errorf("the end came after %v and she answered after %v: she waited on", c.after, took)
			case !c.soon && c.wait > 0 && c.after > c.wait && took < c.wait:
				t.Errorf("she answered after %v, before her wait of %v was over", took, c.wait)
			case c.wait == 0 && took > 300*time.Millisecond:
				t.Errorf("with no wait she answered after %v", took)
			}
			if c.soon {
				if g := goingNow(t, k, "music"); g != c.going {
					t.Errorf("going %d at her answer, want %d", g, c.going)
				}
				time.Sleep(200 * time.Millisecond) // nothing more is told of it
				if soon, again := carryRows(k, "package-carry-soon"), carryRows(k, "package-carry-later"); soon != 1 || again != 0 {
					t.Errorf("her log: %d rows carry-soon and %d carry-later, want 1 and 0 (told once)", soon, again)
				}
				if g := goingNow(t, k, "music"); g != c.going {
					t.Errorf("going %d a moment later, want %d", g, c.going)
				}
				return
			}
			if g := goingNow(t, k, "music"); g != 0 && c.after >= 0 {
				t.Errorf("noted before the end was known")
			}
			said := waitLog(t, k, "package-carry-later")
			if g := goingNow(t, k, "music"); g != c.going {
				t.Errorf("going %d in the end, want %d: %s", g, c.going, said)
			}
			if soon := carryRows(k, "package-carry-soon"); soon != 0 {
				t.Errorf("her log has %d rows carry-soon for an end that was not her answer", soon)
			}
		})
	}
}
