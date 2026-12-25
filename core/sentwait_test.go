package core

// Her wait for what became of a deed that its plugin only took (carry.go, soon; Config.SentWait).
//
// ivx-image, 25 December 2026, in a guest with her real model: "Make it warmer": said as done in 3 of 4 ("I've set",
// "I've increased") while her tool's answer said "asked for, not yet seen to have happened ... Do not say that it is
// done"; the car did set it each time, a moment after she had spoken.

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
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
// known, or said not to be known: "sent" as before, with the later telling as before and the end handed on as it
// came. And she does not wait the whole time when the end comes early. WHAT ITS DELEGATE HAS TO TELL THE PERSON OF A
// LATE END (Carried.Late) is told once when the end comes after her answer, and never when the end was her answer. CONTROL: with no wait (as a Nina ships) an end that is already there changes
// nothing: "sent".
func TestWhatBecameOfASentDeedWithinHerWaitIsHerAnswer(t *testing.T) {
	const wait = 600 * time.Millisecond
	for _, c := range []struct {
		name   string
		wait   time.Duration
		after  time.Duration // when its plugin knows the end
		end    func(chan Carried, func())
		status string // her answer's
		text   string // in her answer
		soon   bool   // the end was her answer: a row carry-soon, and no later telling
		going  int    // music going in the end
		text2  string // in her log's row of the later telling ("" not looked at)
		late   int32  // how often the end's Late was called: once when it came after her answer, never when it was her answer
	}{
		{"it came about within her wait", wait, 40 * time.Millisecond, func(l chan Carried, late func()) { l <- Carried{Status: "confirmed", Late: late} }, "done", "Done: ", true, 1, "", 0},
		{"it failed within her wait", wait, 40 * time.Millisecond, func(l chan Carried, late func()) { l <- Carried{Status: "failed", Text: "no sound", Late: late} }, "failed", "no sound", true, 0, "", 0},
		{"it came about after her wait", wait, wait + 500*time.Millisecond, func(l chan Carried, late func()) { l <- Carried{Status: "confirmed"} }, "sent", "Asked for, not yet seen to have happened", false, 1, "", 0},
		{"it failed after her wait", wait, wait + 500*time.Millisecond, func(l chan Carried, late func()) { l <- Carried{Status: "failed", Text: "no sound", Late: late} }, "sent", "Asked for, not yet seen to have happened", false, 0, "", 1},
		{"never known, said within her wait", wait, 40 * time.Millisecond, func(l chan Carried, late func()) { close(l) }, "sent", "Asked for, not yet seen to have happened", false, 0, "", 0},
		{"not known, said within her wait", wait, 40 * time.Millisecond, func(l chan Carried, late func()) {
			l <- Carried{Status: "unknown", Text: "it cannot be seen", Late: late}
		}, "sent", "Asked for, not yet seen to have happened", false, 0, "it cannot be seen", 1},
		{"CONTROL: no wait, the end already there", 0, -1, func(l chan Carried, late func()) { l <- Carried{Status: "confirmed"} }, "sent", "Asked for, not yet seen to have happened", false, 1, "", 0},
		{"CONTROL: no wait, a failure already there", 0, -1, func(l chan Carried, late func()) { l <- Carried{Status: "failed", Text: "no sound", Late: late} }, "sent", "Asked for, not yet seen to have happened", false, 0, "", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := noHome(t, true)
			k.Cfg.SentWait = c.wait
			later := make(chan Carried, 1)
			n := &radioNode{reads: "sounding", say: func(context.Context) (Carried, error) { return Carried{Status: "sent", Later: later}, nil }}
			radio(t, k, n)
			var late atomic.Int32
			tell := func() { late.Add(1) }
			if c.after < 0 {
				c.end(later, tell)
			} else {
				time.AfterFunc(c.after, func() { c.end(later, tell) })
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
				if n := late.Load(); n != 0 {
					t.Errorf("the end was her answer, and its delegate told the person %d times more", n)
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
			if c.text2 != "" && !strings.Contains(said, c.text2) {
				t.Errorf("the later telling: %s, want the end as it came (%q)", said, c.text2)
			}
			time.Sleep(50 * time.Millisecond)
			if n := late.Load(); n != c.late {
				t.Errorf("its delegate told the person %d times, want %d", n, c.late)
			}
		})
	}
}

// A DEED THAT IS ONLY ASKED FOR IS WORDED BY WHAT TO SAY, BEFORE WHAT NOT TO (onlyAsked): told only "Do not say that
// it is done", her model said it as done in 3 of 4. The same sentence at both places such a deed is answered: a
// plugin's deed (packageWords), and a held deed released by the person's yes (confirm.go, settle). CONTROL: a deed
// that is done, failed, or not known has no such sentence.
func TestADeedOnlyAskedForSaysWhatToSay(t *testing.T) {
	const say, not = "Tell the person that you have asked for it.", "Do not say that it is done."
	asked := func(where, text string) {
		t.Helper()
		if a, b := strings.Index(text, say), strings.Index(text, not); a < 0 || b < a {
			t.Errorf("%s: %q; want %q, and before %q", where, text, say, not)
		}
	}
	o := ontolink.Outcome{Status: "sent", Deed: "raise", Class: "temperature"}
	st, text := packageWords("hvac", "HVAC_WARMER", o, "the plugin's own words", nil)
	if st != "sent" || !strings.HasPrefix(text, "Asked for, not yet seen to have happened: raise temperature (hvac). ") || !strings.HasSuffix(text, " the plugin's own words") {
		t.Errorf("a plugin's deed only asked for: %s %q", st, text)
	}
	asked("a plugin's deed", text)
	for _, c := range []ontolink.Outcome{{Status: "confirmed"}, {Status: "failed"}, {Status: "sent", Reason: "unknown"}} {
		for _, said := range []string{"", "words"} { // with the plugin's own words and without: each its own sentence
			if _, text := packageWords("hvac", "HVAC_WARMER", c, said, nil); strings.Contains(text, "asked for it") || strings.Contains(text, not) {
				t.Errorf("CONTROL: %s %s %q: %q", c.Status, c.Reason, said, text)
			}
		}
	}

	// a held deed, released by the person's yes, and then only asked for
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	hold := func(id string, answer func(string) (string, error)) {
		t.Helper()
		h := Held{ID: id, Demander: "plugin", Plugin: "chat", Tool: "chat_send", Deed: "tell", Class: "person", What: "send a note to Ana", Answer: answer}
		if got := r.k.HoldForConfirmation(h); got != "asked" {
			t.Fatalf("held: %s", got)
		}
	}
	hold("a-1", func(string) (string, error) { return "", Pending("handed to the phone") })
	answered, became := r.k.ConfirmSays(ViaDirect, "Yes")
	if !answered || !strings.Contains(became, "send a note to Ana") {
		t.Fatalf("the yes: %v %q", answered, became)
	}
	asked("a held deed's yes", became)
	hold("a-2", func(string) (string, error) { return "sent to Ana", nil }) // CONTROL: the yes made it, and it is done
	if answered, became := r.k.ConfirmSays(ViaDirect, "Yes"); !answered || strings.Contains(became, "asked for it") || strings.Contains(became, not) {
		t.Errorf("CONTROL: a yes that made it: %v %q", answered, became)
	}
}
