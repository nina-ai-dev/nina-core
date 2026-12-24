package core

// What she had to tell and her voice did not say is kept in words for the person (unsaid.go; view's words on it).

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/view"
)

// panelVoice: a voice with her panel behind it (her dialogue's Log is an event of her panel).
type panelVoice struct {
	lateVoice
	events []string
}

func (v *panelVoice) Log(kind string, f map[string]any) {
	v.events = append(v.events, fmt.Sprintf("%s %v | %v | %v", kind, f["domain"], f["why"], f["words"]))
}

// unsaidCore: her core with a voice (nil: none) whose mind is not reached, every note's time over at once.
func unsaidCore(t *testing.T, v Voice) *Core {
	L, err := nlog.Open(filepath.Join(t.TempDir(), "nina.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { L.Close() })
	k := &Core{Log: L, Cfg: Config{Now: func() float64 { return 100 }}, voice: v}
	k.View = &view.Port{Levels: map[string]string{"result": "context"},
		Voice: func() view.Voice {
			if v := k.Voice(); v != nil {
				return v
			}
			return nil
		},
		Reached: func() bool { return false },
		After:   func(_ time.Duration, f func()) func() { f(); return func() {} },
		Unsaid:  func(l view.Line, why string) { k.noteUnsaid(l, why) }}
	return k
}

func unsaidRows(t *testing.T, k *Core) []string {
	t.Helper()
	var out []string
	if err := k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "unsaid" {
			out = append(out, string(e.Data))
		}
		return nil
	}, "view"); err != nil {
		t.Fatal(err)
	}
	return out
}

// A LATE OUTCOME HER MIND DID NOT GET (no key in a car, no network): what became of the person's request is kept in
// words they can read: with what they asked and what her rules answered; it is a row of her log and an event of
// her panel. The same when the outcome came before the call knew it was pending.
func TestALateOutcomeHerMindDoesNotGetIsKeptInWordsForThePerson(t *testing.T) {
	const asked = "Make a quiet working scene."
	const want = "What you asked earlier (“" + asked + "”) is answered now: done: The home turns the focus."
	v := &panelVoice{}
	k := unsaidCore(t, v)
	_, id := k.lateExpect(context.Background(), asked)
	k.lateCalled(id, notDecided)
	k.reasoning(result(id, "done", "The home turns the focus."))
	if len(v.notes) != 1 || strings.Contains(v.notes[0], "What you asked earlier") {
		t.Fatalf("her voice's note (the text for her model): %q", v.notes)
	}
	got := k.Unsaid()
	if len(got) != 1 || got[0] != (UnsaidNote{Domain: "scenes", Level: lateLevel, Words: want, Why: view.Unreached, At: 100}) {
		t.Fatalf("kept for the person: %+v", got)
	}
	if rows := unsaidRows(t, k); len(rows) != 1 || !strings.Contains(rows[0], `"why":"unreached"`) || !strings.Contains(rows[0], "The home turns the focus.") {
		t.Errorf("her log's row: %q", rows)
	}
	if want := []string{"unsaid scenes | unreached | " + want}; fmt.Sprint(v.events) != fmt.Sprint(want) {
		t.Errorf("her panel's event: %q, want %q", v.events, want)
	}

	// the outcome came as the call gave up: its words are kept with it
	v = &panelVoice{}
	k = unsaidCore(t, v)
	_, id = k.lateExpect(context.Background(), asked)
	k.reasoning(result(id, "refused", "Nothing was done: no ventilation here."))
	if len(k.Unsaid()) != 0 {
		t.Fatalf("kept before the call answered: %+v", k.Unsaid())
	}
	k.lateCalled(id, notDecided)
	if got := k.Unsaid(); len(got) != 1 || !strings.HasSuffix(got[0].Words, "is answered now: refused: Nothing was done: no ventilation here.") ||
		!strings.Contains(got[0].Words, asked) {
		t.Errorf("the outcome that came first, for the person: %+v", got)
	}
}

// WITH NO VOICE AT ALL what she had to tell is kept at once (her log's row; no panel to tell). Of many, the last
// few stay, oldest first. A note with no words for the person is not kept.
func TestWithNoVoiceWhatSheHadToTellIsKeptAndOnlyTheLastFew(t *testing.T) {
	k := unsaidCore(t, nil)
	k.View.Say("presence", "important", "Greet them.", nothingLost)
	if len(k.Unsaid()) != 0 {
		t.Fatalf("a note with no words kept: %+v", k.Unsaid())
	}
	for i := range unsaidMax + 3 {
		k.View.Say("machine", "urgent", "text for her model", fmt.Sprintf("Sentence %d.", i))
	}
	got := k.Unsaid()
	if len(got) != unsaidMax || got[0].Words != "Sentence 3." || got[unsaidMax-1].Words != fmt.Sprintf("Sentence %d.", unsaidMax+2) ||
		got[0].Why != view.NoVoice {
		t.Errorf("kept: %+v", got)
	}
	if rows := unsaidRows(t, k); len(rows) != unsaidMax+3 {
		t.Errorf("her log has %d rows, want every one (%d)", len(rows), unsaidMax+3)
	}
	got[0].Words = "changed by a reader"
	if k.Unsaid()[0].Words != "Sentence 3." {
		t.Error("a reader changed what is kept")
	}
}

// CONTROL: her mind is reached: the note is hers to say, and nothing is kept.
func TestWhatHerMindGetsIsNotKept(t *testing.T) {
	v := &panelVoice{}
	k := unsaidCore(t, v)
	k.View.Reached = func() bool { return true }
	k.View.Say("machine", "urgent", "text for her model", "A sentence.")
	if len(k.Unsaid()) != 0 || len(v.events) != 0 || len(unsaidRows(t, k)) != 0 {
		t.Errorf("kept though her mind is reached: %+v %q", k.Unsaid(), v.events)
	}
}
