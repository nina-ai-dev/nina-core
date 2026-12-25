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
		Reached:   func() bool { return false },
		After:     func(_ time.Duration, f func()) func() { f(); return func() {} },
		Unsaid:    func(l view.Line, why string) { k.noteUnsaid(l, why) },
		Withdrawn: func(key string) { k.unsaidGone(key) }}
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
	if len(got) != 1 || !strings.HasPrefix(got[0].ID, "scenes/") || got[0] != (UnsaidNote{ID: got[0].ID, Domain: "scenes", Level: lateLevel, Words: want, Why: view.Unreached, At: 100, LastsMs: NoteLife.Milliseconds(), Private: true}) {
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

// AN UNSAID NOTE CAN BE SHOWN ELSEWHERE AND TAKEN BACK (a car's notices; the shape agreed with claudia, 25 December
// 2026: an id, a key that a newer one replaces and a take-back names, a life that is never 0, private unless it is
// surely not). A question of hers: its id is its maker and key, it lasts as long as the question is open, it is
// private. A note of the machine she runs on: public, half an hour, and an id of its own each time. Her host is told
// each once. A newer note under a key replaces the older in what is kept. The key taken back: her host is told once
// which note is gone, it is kept no longer, and her log has the row. CONTROL: a key no unsaid note was under, and the
// same key a second time: nobody is told anything.
func TestAnUnsaidNoteCanBeShownElsewhereAndTakenBack(t *testing.T) {
	k := unsaidCore(t, nil)
	var told, gone []UnsaidNote
	k.Cfg.Unsaid = func(n UnsaidNote) { told = append(told, n) }
	k.Cfg.UnsaidGone = func(n UnsaidNote) { gone = append(gone, n) }

	k.View.SayKey("security", "important+ask", "ask:7", "ask the person", "May I send the note to Ana?")
	k.View.Say("machine", "urgent", "the machine is hot", "The machine I run on is too hot.")
	k.View.Say("machine", "urgent", "the machine is hot", "The machine I run on is too hot.")
	if len(told) != 3 {
		t.Fatalf("her host was told %d notes, want 3: %+v", len(told), told)
	}
	ask, hot, again := told[0], told[1], told[2]
	if ask.ID != "security/ask:7" || ask.Key != "ask:7" || ask.LastsMs != 120000 || !ask.Private || ask.Words != "May I send the note to Ana?" {
		t.Errorf("her question unsaid: %+v; want id security/ask:7, its key, 120000 ms, private", ask)
	}
	if hot.Private || hot.LastsMs != 1800000 || hot.Key != "" || !strings.HasPrefix(hot.ID, "machine/") || hot.ID == "machine/" {
		t.Errorf("the machine's note unsaid: %+v; want public, 1800000 ms, no key, an id of its own", hot)
	}
	if again.ID == hot.ID {
		t.Errorf("two notes without a key share the id %q", hot.ID)
	}
	rows := unsaidRows(t, k)
	if len(rows) != 3 || !strings.Contains(rows[0], `"id":"security/ask:7"`) || !strings.Contains(rows[0], `"lasts_ms":120000`) || !strings.Contains(rows[0], `"private":true`) ||
		!strings.Contains(rows[1], `"private":false`) || !strings.Contains(rows[1], `"lasts_ms":1800000`) {
		t.Errorf("her log's rows: %v", rows)
	}

	// a newer note under the key replaces the older
	k.View.SayKey("security", "important+ask", "ask:7", "ask the person", "May I send it now?")
	kept := k.Unsaid()
	if len(kept) != 3 || kept[2].ID != "security/ask:7" || kept[2].Words != "May I send it now?" {
		t.Errorf("kept after a newer note under the key: %+v; want three, the question once and in its newer words", kept)
	}

	// CONTROL: a key no unsaid note was under
	k.View.Withdraw("ask:99")
	if len(gone) != 0 || len(k.Unsaid()) != 3 {
		t.Errorf("CONTROL: a key nothing was under: her host was told %+v, %d kept", gone, len(k.Unsaid()))
	}
	k.View.Withdraw("ask:7")
	k.View.Withdraw("ask:7") // CONTROL: a second time
	if len(gone) != 1 || gone[0].ID != "security/ask:7" {
		t.Errorf("the key taken back: her host was told %+v; want the question, once", gone)
	}
	for _, n := range k.Unsaid() {
		if n.Key == "ask:7" {
			t.Errorf("the question is kept still: %+v", n)
		}
	}
	var gones []string
	k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "unsaid_gone" {
			gones = append(gones, string(e.Data))
		}
		return nil
	}, "view")
	if len(gones) != 1 || !strings.Contains(gones[0], `"id":"security/ask:7"`) {
		t.Errorf("her log's rows unsaid_gone: %v", gones)
	}
}

// WHAT IS PRIVATE IS THE RULE, PUBLIC THE EXCEPTION NAMED: a maker nobody named (one that comes later) is private.
func TestAnUnsaidNoteOfAMakerNobodyNamedIsPrivate(t *testing.T) {
	for domain, private := range map[string]bool{"machine": false, "plugin": false, "packages": false, "home": true, "security": true, "cognition": true, "held": true, "a-new-one": true} {
		if _, got := unsaidLife(view.Line{Domain: domain}); got != private {
			t.Errorf("a note of %q: private %v, want %v", domain, got, private)
		}
	}
	// a late outcome's level has "+ask" too (past the narration knob): it is no question, and lasts as a note does
	if lasts, _ := unsaidLife(view.Line{Domain: "home", Level: lateLevel}); lasts != NoteLife {
		t.Errorf("a late outcome lasts %v, want %v", lasts, NoteLife)
	}
	if lasts, _ := unsaidLife(view.Line{Domain: "security", Level: "important+ask", Key: askKey("7")}); lasts != AskLife || AskLife != 2*time.Minute {
		t.Errorf("a question lasts %v, want two minutes (as long as it is open)", lasts)
	}
}
