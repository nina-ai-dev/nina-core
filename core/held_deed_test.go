package core

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
	"github.com/nina-ai-dev/nina-core/timers"
)

// B (choice-cards, the user: "wherever her rules hold a call for consent, the same confirm card opens at the hold"):
// a plugin's deed her rules doubt (a request with no words heard for it: R9's google_calendar_remove) is asked on
// her confirm card, its question what the deed is ("May I …?"), and the call goes on the person's yes, once. CONTROLs: a no carries
// nothing; a deed her rules admit opens no card; a deed they decline is not held.
func TestADoubtedDeedOpensTheConfirmCardAndGoesOnTheYes(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	const plugin, tool, deed, class = "google-services", "google_calendar_remove", "remove", "appointment"
	unheard := dialoguegate.Said{Force: "request", Quote: "none"}
	var carried int
	carry := func() metishome.Outcome {
		carried++
		return metishome.Outcome{Status: "done", Text: "Removed the invented rehearsal."}
	}
	args := map[string]any{"summary": "invented rehearsal"}
	ctx := dialoguegate.WithQuote(dialoguegate.WithForce(context.Background(), "request"), "none") // her voice's turn

	hold := func() (string, string) { // → the card's id, the words for the task
		t.Helper()
		if done, refusal := r.k.JudgeDeedAs(plugin, tool, deed, class, unheard); done != nil || refusal == "" {
			t.Fatalf("not doubted: %q", refusal)
		}
		text, asked := r.k.HoldDoubted(ctx, plugin, tool, deed, class, args, carry)
		cards := r.k.ConfirmCards()
		if !asked || len(cards) != 1 {
			t.Fatalf("held: asked %v, %q, cards %v", asked, text, cards)
		}
		// ONE QUESTION, what the deed is, the same on the card and for her voice; her rules' own sentence (why it is
		// held) is on no card, and her model has it after the mark that it is never said
		const question, rule = "May I remove the appointment: summary “invented rehearsal”?", "You did not ask me in your own words"
		if p := cards[0].Premises; len(p) != 2 || p[1] != question || !strings.Contains(text, "exactly this and nothing else: \""+question+"\"") {
			t.Fatalf("the card's question and her voice's are not the one question: %q (said %q)", p, text)
		}
		if said, why := strings.Index(text, "never said"), strings.Index(text, rule); said < 0 || why < said || strings.Count(text, rule) != 1 {
			t.Fatalf("her rules' sentence is not marked as not for saying: %q", text)
		}
		if strings.Contains(text, "Not done yet") || strings.Contains(text, "Her rules: \"") {
			t.Fatalf("the held answer begins with words she said to the person: %q", text)
		}
		if v := r.k.OpenCards(); !slices.ContainsFunc(v, func(c CardView) bool { return c.Card == cards[0].ID && c.Question == cards[0].Premises[1] }) {
			t.Fatalf("her screens' card: %v", v)
		}
		return cards[0].ID, text
	}

	id, _ := hold()
	if carried != 0 {
		t.Fatal("carried before the yes")
	}
	if err := r.k.ConfirmTap(id, ConfirmYes); err != nil {
		t.Fatal(err)
	}
	if carried != 1 || len(r.k.ConfirmCards()) != 0 {
		t.Fatalf("the yes: carried %d, cards %v", carried, r.k.ConfirmCards())
	}

	id, _ = hold()
	if err := r.k.ConfirmTap(id, ConfirmNo); err != nil {
		t.Fatal(err)
	}
	if carried != 1 {
		t.Fatalf("CONTROL: a no carried it (%d)", carried)
	}

	// F7: a yes in words says what became of it, for her voice to say (the gate's spent turn carries it)
	hold()
	if answered, became := r.k.ConfirmSays(ViaRoom, "Yes."); !answered || carried != 2 || !strings.Contains(became, "Done on the yes") {
		t.Fatalf("a yes in words: %v %q, carried %d", answered, became, carried)
	}
	hold()
	if answered, became := r.k.ConfirmSays(ViaRoom, "No."); !answered || carried != 2 || !strings.Contains(became, "nothing was done") {
		t.Fatalf("CONTROL: a no in words: %v %q, carried %d", answered, became, carried)
	}

	if done, refusal := r.k.JudgeDeed(plugin, tool, deed, class); done == nil || refusal != "" {
		t.Fatalf("CONTROL: the owner's own request refused: %q", refusal)
	} else {
		done(true)
	}
	if _, asked := r.k.HoldDoubted(ctx, plugin, tool, deed, class, args, carry); asked || len(r.k.ConfirmCards()) != 0 {
		t.Fatal("CONTROL: an admitted deed opened a card")
	}
	if _, refusal := r.k.JudgeDeedAs(plugin, tool, deed, class, dialoguegate.Said{Force: "question"}); refusal == "" {
		t.Fatal("CONTROL: a question's task removed it")
	}
	if _, asked := r.k.HoldDoubted(ctx, plugin, tool, deed, class, args, carry); asked || slices.ContainsFunc(r.k.Asking(), func(a string) bool { return strings.HasPrefix(a, "d-") }) {
		t.Fatal("CONTROL: a declined deed was held")
	}
}

// ONE CARD FOR ONE DEED (ivx-image in a guest, 2026-12-24: "the same question twice stands open twice": a second
// identical ask within the first one's two minutes opened a second card, a yes answered the newer, and the older
// stayed, open, to be pressed again). The same deed held again while its question is open is the same question: the
// same card, whose time begins anew; one answer is both holds', and the deed is made ONCE. CONTROLS: another deed
// (other words) is a second card; a no makes nothing; nobody answering, both lapse together, at the later time.
func TestTheSameDeedHeldTwiceIsOneQuestion(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	const plugin, tool, deed, class = "google-services", "google_calendar_remove", "remove", "appointment"
	unheard := dialoguegate.Said{Force: "request", Quote: "none"}
	carried := map[string]int{}
	ctx := dialoguegate.WithQuote(dialoguegate.WithForce(context.Background(), "request"), "none")
	hold := func(summary string) string {
		t.Helper()
		if done, refusal := r.k.JudgeDeedAs(plugin, tool, deed, class, unheard); done != nil || refusal == "" {
			t.Fatalf("not doubted: %q", refusal)
		}
		text, asked := r.k.HoldDoubted(ctx, plugin, tool, deed, class, map[string]any{"summary": summary}, func() metishome.Outcome {
			carried[summary]++
			return metishome.Outcome{Status: "done", Text: "Removed."}
		})
		if !asked || !strings.Contains(text, "May I remove the appointment: summary “"+summary+"”?") {
			t.Fatalf("held %s: asked %v, %q", summary, asked, text)
		}
		return text
	}
	rowsOf := func(kind string) int {
		n := 0
		r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			if e.Kind == kind {
				n++
			}
			return nil
		}, "confirm")
		return n
	}
	first := hold("rehearsal")
	card := r.k.ConfirmCards()[0].ID
	r.k.confirm.open[0].at -= 100 // asked 100 s ago
	if second := hold("rehearsal"); second != first {
		t.Errorf("the second ask of the same deed is told another question:\n%q\n%q", first, second)
	}
	if c := r.k.ConfirmCards(); len(c) != 1 || c[0].ID != card || len(r.k.Asking()) != 2 || rowsOf("same") != 1 {
		t.Fatalf("the same deed held twice: cards %v, asking %v, same rows %d", c, r.k.Asking(), rowsOf("same"))
	}
	r.k.confirm.open[0].at -= 100 // 100 s after the second ask: 200 after the first, which alone would have lapsed
	r.k.confirmLapse()
	if len(r.k.ConfirmCards()) != 1 {
		t.Fatal("the question's time did not begin anew with the second ask")
	}
	hold("dentist") // CONTROL: another deed is another card
	if c := r.k.ConfirmCards(); len(c) != 2 {
		t.Fatalf("CONTROL: another deed: cards %v", c)
	}
	if err := r.k.ConfirmTap(card, ConfirmYes); err != nil {
		t.Fatal(err)
	}
	if c := r.k.ConfirmCards(); carried["rehearsal"] != 1 || len(c) != 1 || c[0].ID == card || len(r.k.Asking()) != 1 || rowsOf("same_closed") != 1 {
		t.Fatalf("one yes: made %d times, cards %v, asking %v, same_closed rows %d", carried["rehearsal"], c, r.k.Asking(), rowsOf("same_closed"))
	}
	if err := r.k.ConfirmTap(card, ConfirmYes); err == nil {
		t.Error("the answered card can be pressed again")
	}
	if err := r.k.ConfirmTap(r.k.ConfirmCards()[0].ID, ConfirmNo); err != nil || carried["dentist"] != 0 {
		t.Fatalf("CONTROL: a no: %v, made %d", err, carried["dentist"])
	}

	hold("rehearsal") // and nobody answering: both lapse together
	hold("rehearsal")
	r.k.confirm.open[0].at -= confirmOpen
	r.k.confirmLapse()
	if len(r.k.ConfirmCards()) != 0 || len(r.k.Asking()) != 0 || carried["rehearsal"] != 1 || rowsOf("same_closed") != 2 {
		t.Fatalf("a lapse: cards %v, asking %v, made %d, same_closed rows %d", r.k.ConfirmCards(), r.k.Asking(), carried["rehearsal"], rowsOf("same_closed"))
	}
}

// F4b (nina-controller's design: "one question per hold"): a hold a person's turn is behind asks its question once,
// in the call's own result; no note asks it again (the office harness, 2026-12-19: the remove of "water the plants"
// asked twice). CONTROL: a hold from a plugin's own task (no person's turn, no result anyone hears) is asked by the note.
func TestAHeldDeedAsksItsQuestionOnce(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	const plugin, tool, deed, class = "google-services", "google_calendar_remove", "remove", "appointment"
	args := map[string]any{"summary": "invented rehearsal"}
	carry := func() metishome.Outcome { return metishome.Outcome{Status: "done", Text: "Removed."} }
	notes := func() (n int) {
		r.v.mu.Lock()
		defer r.v.mu.Unlock()
		for _, s := range r.v.notes {
			if strings.HasPrefix(s, "important+ask: ") && strings.Contains(s, tool) {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		who   string
		ctx   context.Context
		notes int
	}{
		{"her voice's turn", dialoguegate.WithQuote(dialoguegate.WithForce(context.Background(), "request"), "none"), 0},
		{"a plugin's own task (CONTROL)", context.Background(), 1},
	} {
		before := notes()
		if done, refusal := r.k.JudgeDeedAs(plugin, tool, deed, class, dialoguegate.Said{Force: "request", Quote: "none"}); done != nil || refusal == "" {
			t.Fatalf("%s: not doubted: %q", c.who, refusal)
		}
		text, asked := r.k.HoldDoubted(c.ctx, plugin, tool, deed, class, args, carry)
		if !asked || !strings.Contains(text, "shall I?") || len(r.k.ConfirmCards()) != 1 {
			t.Fatalf("%s: held %v %q, cards %v", c.who, asked, text, r.k.ConfirmCards())
		}
		if got := notes() - before; got != c.notes {
			t.Fatalf("%s: %d notes asked it, want %d (%v)", c.who, got, c.notes, r.v.notes)
		}
		if err := r.k.ConfirmTap(r.k.ConfirmCards()[0].ID, ConfirmNo); err != nil {
			t.Fatal(err)
		}
	}
	// her home domain's doubted request: the same (its quote rides in its arguments, from her home tool's call)
	for i, c := range []struct {
		who   string
		args  map[string]any
		notes int
	}{
		{"her voice's turn", map[string]any{"summary": "invented rehearsal", "force": "request", "quote": "none"}, 0},
		{"a step with no turn behind it (CONTROL)", map[string]any{"summary": "invented rehearsal"}, 1},
	} {
		before := notes()
		q := metishome.Request{ID: fmt.Sprintf("q%d", i), Domain: "agenda", Verb: "home_agenda", Args: c.args}
		r.k.askRules(q, ontolink.Ticket{Deed: deed, Class: class}, "")
		if !slices.Contains(r.k.Asking(), "r-"+q.ID) {
			t.Fatalf("%s: no card (%v)", c.who, r.k.Asking())
		}
		n := 0
		r.v.mu.Lock()
		for _, s := range r.v.notes[before:] {
			if strings.HasPrefix(s, "important+ask: ") {
				n++
			}
		}
		r.v.mu.Unlock()
		if n != c.notes {
			t.Fatalf("%s: %d notes asked it, want %d", c.who, n, c.notes)
		}
		if err := r.k.ConfirmTap(ConfirmCard+"r-"+q.ID, ConfirmNo); err != nil {
			t.Fatal(err)
		}
	}
}

// The person speaking is the authority (the maintainer, 2026-12-19: "authoritative answer is always the person who's
// speaking"): while a hold's question is open her words go to it first, and a yes of whoever is here counts: the deed
// goes once and the question closes. No standing is asked of them and no part ("I am the administrator") said first.
// CONTROL: with no question open, the same words answer nothing (a new request, the voice's as any turn); and a no
// leaves the deed undone.
func TestThePersonSpeakingAnswersTheOpenQuestion(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	var yeses int
	hold := func(id string) {
		h := Held{ID: id, Demander: "rules", Plugin: "google-services", Tool: "google_calendar_remove", Deed: "remove",
			Class: "appointment", What: "remove the appointment: summary “invented rehearsal”",
			Answer: func(choice string) (string, error) {
				if choice == ConfirmNo {
					return "", nil
				}
				yeses++
				return "removed", nil
			}}
		if got := r.k.HoldForConfirmation(h); got != "asked" {
			t.Fatalf("held: %s", got)
		}
	}
	hold("x-1")
	if answered, became := r.k.ConfirmSays(ViaRoom, "Yes, remove it."); !answered || strings.Contains(became, "does not count") || yeses != 1 || len(r.k.Asking()) != 0 {
		t.Fatalf("the yes of the person here: answered %v %q, yeses %d, open %v", answered, became, yeses, r.k.Asking())
	}
	if answered, became := r.k.ConfirmSays(ViaRoom, "Yes."); answered || became != "" || yeses != 1 {
		t.Fatalf("CONTROL: no question open, and \"Yes.\" answered one: %v %q", answered, became)
	}
	hold("x-2")
	if answered, _ := r.k.ConfirmSays(ViaRoom, "No."); !answered || len(r.k.Asking()) != 0 || yeses != 1 {
		t.Fatalf("CONTROL: the no: %v, open %v, yeses %d", answered, r.k.Asking(), yeses)
	}
}

// A timer asked for a while (claudia's harness, 2026-12-18: "do you want it for a while?", then "Yes, set it and
// leave it." got nothing): her rules ask whether to set it and leave it so, and that hold goes through her one confirm
// card like every other (nina-controller, 2026-12-19), so it is an open question by itself (QuestionOpen), asked once
// (her voice's turn: in the call's result, no note), and the yes sets it. CONTROL: a refusal that asks nothing (the
// same timer, only asked about) opens no card.
func TestATimerForAWhileIsAskedOnTheConfirmCard(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil || r.k.Timers == nil {
		t.Skip("no ontology or no timers")
	}
	var home *tasks.Tool
	for _, h := range r.k.HomeTools() {
		if h.Name == "home_timers" {
			home = &h
		}
	}
	if home == nil {
		t.Skip("no timers card")
	}
	said := func(force string) context.Context {
		return dialoguegate.WithQuote(dialoguegate.WithForce(context.Background(), force), "heard")
	}
	// asked for a while beyond its own length (for_minutes equal to its minutes is its own length, no while: claudia,
	// Pocket 185, S7; TestATimersOwnLengthIsNoWhile)
	timer := map[string]any{"intent": "SET", "minutes": 20, "subject": "invented pasta", "for_minutes": 45}

	status, text := home.Call(said("question"), timer) // CONTROL first: only asked about
	if status == "done" || len(r.k.Asking()) != 0 {
		t.Fatalf("CONTROL: a refusal that asks nothing: %s %q, open %v", status, text, r.k.Asking())
	}
	notes := len(r.v.notes)
	status, text = home.Call(said("request"), timer)
	if status == "done" || !strings.Contains(text, "leave it so") {
		t.Fatalf("a timer for a while: %s %q", status, text)
	}
	var open []string
	for i := 0; i < 50 && len(open) == 0; i++ { // asked on its own goroutine, out of the service's lock
		time.Sleep(20 * time.Millisecond)
		open = r.k.Asking()
	}
	if len(open) != 1 || !strings.HasPrefix(open[0], "i-") || !r.k.QuestionOpen() {
		t.Fatalf("no card for it: open %v, question open %v", open, r.k.QuestionOpen())
	}
	if q := r.k.ConfirmCards()[0].Premises; !strings.Contains(strings.Join(q, " "), "leave it so") {
		t.Fatalf("the card's question: %q", q)
	}
	r.v.mu.Lock()
	for _, n := range r.v.notes[notes:] {
		if strings.HasPrefix(n, "important+ask: ") {
			t.Errorf("asked twice: %q", n)
		}
	}
	r.v.mu.Unlock()
	if err := r.k.ConfirmTap(ConfirmCard+open[0], ConfirmYes); err != nil {
		t.Fatal(err)
	}
	if len(r.k.Asking()) != 0 || !slices.ContainsFunc(r.k.Timers.Items(), func(it timers.Item) bool { return strings.Contains(it.Text, "pasta") }) {
		t.Fatalf("the yes: open %v, timers %v", r.k.Asking(), r.k.Timers.Items())
	}
}

// A test build's hold (Config.HoldClasses): a request for a deed of a named class is put to her director as one that
// came with no words of the person's own, so it is held for their yes; her log says that it was the bench. Nothing
// else is touched: another class, and a call that names no reading.
func TestATestBuildsHoldAsksFirst(t *testing.T) {
	k, n := noHome(t, true), &soundNode{}
	if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
		t.Fatal(err)
	}
	bench := func() (out []map[string]any) {
		_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			if e.Kind == "bench_hold" {
				row := map[string]any{}
				_ = json.Unmarshal(e.Data, &row)
				out = append(out, row)
			}
			return nil
		}, "sys")
		return out
	}
	if st, text := playOn(k, "front"); st != "done" || n.made() != 1 || len(k.Asking()) != 0 { // CONTROL: their own words
		t.Fatalf("CONTROL: %s %q, %d calls", st, text, n.made())
	}
	k.Cfg.HoldClasses = []string{"music"}
	st, text := playOn(k, "front")
	if st != "refused" || !strings.Contains(text, "Ask them now, once, exactly this") || n.made() != 1 || len(k.Asking()) != 1 {
		t.Fatalf("held by the bench: %s %q, %d calls, asking %v", st, text, n.made(), k.Asking())
	}
	if rows := bench(); len(rows) != 1 || rows[0]["class"] != "music" || rows[0]["plugin"] != "web_radio" {
		t.Errorf("her log says of the bench: %v", rows)
	}
	if answered, became := k.ConfirmSays(ViaRoom, "yes"); !answered || n.made() != 2 {
		t.Fatalf("the yes: answered %v %q, %d calls", answered, became, n.made())
	}
	// a request that names no reading (a task of hers, a routine's step: no model quoted anybody) is as it was
	if st, text = playAs(k, FromVoice, "front", dialoguegate.Request, ""); st != "done" || n.made() != 3 || len(bench()) != 1 {
		t.Errorf("a request with no reading: %s %q, %d calls, the bench's rows %v", st, text, n.made(), bench())
	}
	made := n.made()
	k.Cfg.HoldClasses = []string{"cooking"} // another class: not this deed
	if st, text = playOn(k, "front"); st != "done" || n.made() != made+1 || len(bench()) != 1 {
		t.Fatalf("another class held: %s %q, %d calls, rows %v", st, text, n.made(), bench())
	}
}
