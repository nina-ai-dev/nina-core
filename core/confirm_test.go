package core

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"

	"github.com/nina-ai-dev/nina-core/tasks"
)

// A call held for a person's yes (her trust model: nina-narratives ontology/security) goes only when her rules release
// it on a person's answer: a yes from her model, from words inside content or from a group's message is not a
// person's to give, and she still waits; a yes in the room releases it once, an "always" by direct message takes the
// provider's always, a tap of "no" drops it, and two minutes without an answer drop it and she says so. A changed call
// is a new question (no earlier yes carries over). No words of theirs are a yes: a trash their task makes is asked too
// (step 6 slice 2: A1's deed words went). Every question is a card on her screens (yes, no, always) and a question
// she says.
func TestAHeldCallGoesOnlyOnAPersonsAnswer(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	var answered []string
	var cards int
	r.k.Cfg.OnConfirmCards = func(c []metishome.ChoiceCard) { cards = len(c) }
	held := func(id, deed, class, what string) Held {
		return Held{ID: id, Demander: "provider", Plugin: "google", Tool: "google_doc_share", Deed: deed, Class: class, What: what,
			Answer: func(choice string) (string, error) { answered = append(answered, id+":"+choice); return "done", nil }}
	}
	said := func(s string) bool {
		r.v.mu.Lock()
		defer r.v.mu.Unlock()
		for _, n := range r.v.notes {
			if strings.Contains(n, s) {
				return true
			}
		}
		return false
	}

	if got := r.k.HoldForConfirmation(held("c-1", "publish", "record", "share the document Nina archive test with one person, to read")); got != "asked" {
		t.Fatalf("a share nobody asked for: %s, want asked (answered %v)", got, answered)
	}
	if !said("important+ask: Before google_doc_share") || !said("exactly this and nothing else: \"May I share the document Nina archive test") || cards != 1 || len(r.k.ConfirmCards()) != 1 {
		t.Fatalf("asked: said %v, cards %d", r.v.notes, cards)
	}
	c := r.k.ConfirmCards()[0]
	if c.ID != ConfirmCard+"c-1" || len(c.Options) != 3 || c.Options[0].ID != ConfirmYes || c.Options[2].ID != ConfirmAlways {
		t.Errorf("the card: %+v", c)
	}
	for _, via := range []string{ViaModel, ViaContent, ViaGroup} {
		if !r.k.ConfirmFrom(via, "yes") || len(answered) != 0 || len(r.k.ConfirmCards()) != 1 {
			t.Fatalf("a yes from %s: answered %v, cards %d: not a person's to give", via, answered, len(r.k.ConfirmCards()))
		}
	}
	if r.k.ConfirmFrom(ViaRoom, "share the other one too, and then tell me what is in the folder") || len(answered) != 0 {
		t.Errorf("CONTROL: a longer turn is no answer: %v", answered)
	}
	if !r.k.ConfirmFrom(ViaRoom, "Yes, share it.") || strings.Join(answered, " ") != "c-1:yes" || cards != 0 {
		t.Fatalf("a yes in the room: answered %v, cards %d", answered, cards)
	}
	if !said("it is already done (call nothing for it") { // not an order to do it again (Hestia, 2026-12-13)
		t.Errorf("done on the yes: said %v", r.v.notes)
	}
	if r.k.ConfirmFrom(ViaRoom, "yes") {
		t.Errorf("CONTROL: a yes with nothing asked is no answer")
	}

	// the same deed again, another call: a new question, no yes carried over; a tap of no drops it
	if got := r.k.HoldForConfirmation(held("c-2", "publish", "record", "share the document Nina archive test with a group, to comment")); got != "asked" || len(answered) != 1 {
		t.Fatalf("a changed call: %s, answered %v: a new question", got, answered)
	}
	if err := r.k.ConfirmTap(ConfirmCard+"c-2", ConfirmNo); err != nil || answered[1] != "c-2:no" {
		t.Fatalf("a tap of no: %v %v", err, answered)
	}
	if err := r.k.ConfirmTap(ConfirmCard+"c-2", ConfirmYes); err == nil {
		t.Errorf("CONTROL: a tap on a card answered already: taken")
	}

	// a trash: asked as any deed (no words of theirs are its yes), and their tap releases it
	if got := r.k.HoldForConfirmation(held("c-3", "remove", "record", "trash the document Nina archive test")); got != "asked" || len(answered) != 2 {
		t.Fatalf("a trash: %s, answered %v, want asked", got, answered)
	}
	if err := r.k.ConfirmTap(ConfirmCard+"c-3", ConfirmYes); err != nil || answered[2] != "c-3:yes" || len(r.k.ConfirmCards()) != 0 {
		t.Fatalf("their yes on the card: %v %v", err, answered)
	}

	// always, by a known person's direct message
	r.k.HoldForConfirmation(held("c-4", "publish", "record", "share the document Nina archive test with one person, to read"))
	if !r.k.ConfirmFrom(ViaDirect, "always") || answered[3] != "c-4:always" {
		t.Fatalf("an always by direct message: %v", answered)
	}

	// nobody answers: two minutes, then dropped and said
	r.k.HoldForConfirmation(held("c-5", "remove", "record", "trash the document Nina test: a public link"))
	r.k.confirm.mu.Lock()
	r.k.confirm.open[0].at -= confirmOpen
	r.k.confirm.mu.Unlock()
	r.k.confirmLapse()
	if len(answered) != 5 || answered[4] != "c-5:no" || !said("Nobody answered") || len(r.k.ConfirmCards()) != 0 {
		t.Fatalf("lapsed: %v, said %v", answered, r.v.notes)
	}
}

// A deployment without the standing yes (Cfg.NoStandingYes: a car, where every screen and every turn is the owner's
// today): a question of hers is answered yes or no, for this deed and this moment. "Always" is not on her card, not
// in the words her model is given, not taken from a tap, and no word of an answer when a person says it: said alone
// she still waits; with a yes it is a yes for this once.
func TestWithNoStandingYesAQuestionIsYesOrNo(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	r.k.Cfg.NoStandingYes = true
	var answered []string
	held := func(id string) Held {
		return Held{ID: id, Demander: "provider", Plugin: "google", Tool: "google_doc_share", Deed: "publish", Class: "record",
			What:   "share the document Nina archive test with one person, to read",
			Answer: func(choice string) (string, error) { answered = append(answered, id+":"+choice); return "done", nil }}
	}
	notes := func() string {
		r.v.mu.Lock()
		defer r.v.mu.Unlock()
		return strings.Join(r.v.notes, "\n")
	}
	if got := r.k.HoldForConfirmation(held("c-1")); got != "asked" {
		t.Fatal(got)
	}
	if n := notes(); !strings.Contains(n, "They answer yes or no, in their own words") || strings.Contains(strings.ToLower(n), "always") {
		t.Errorf("what her model is given: %s", n)
	}
	c := r.k.ConfirmCards()
	if len(c) != 1 || len(c[0].Options) != 2 || c[0].Options[0].ID != ConfirmYes || c[0].Options[1].ID != ConfirmNo {
		t.Fatalf("her plans' card: %+v", c)
	}
	var view *CardView
	for _, v := range r.k.openViews() {
		if v.Kind == "confirm" {
			view = &v
		}
	}
	if view == nil || len(view.Options) != 2 || view.Options[0].Label != "Yes, this once" || view.Options[1].Label != "No" {
		t.Fatalf("her card's view: %+v", view)
	}
	// a tap of an option the card does not have, by either door
	if _, err := r.k.CardAnswer(view.Card, view.Generation, ConfirmAlways); err == nil {
		t.Error("a tap of always was taken by her card")
	}
	if err := r.k.ConfirmTap(view.Card, ConfirmAlways); err == nil || !strings.Contains(err.Error(), "an answer is yes or no") {
		t.Errorf("a tap of always at her confirm's own door: %v", err)
	}
	// the word said: alone it answers nothing, by the room or by a direct message
	for _, via := range []string{ViaRoom, ViaDirect} {
		for _, words := range []string{"always", "Always.", "mereu"} {
			if r.k.ConfirmFrom(via, words) {
				t.Errorf("%q by %s was taken as an answer", words, via)
			}
		}
	}
	if len(answered) != 0 || len(r.k.ConfirmCards()) != 1 {
		t.Fatalf("she still waits: answered %v, cards %d", answered, len(r.k.ConfirmCards()))
	}
	// with a yes: a yes for this once, and the next deed like it is asked again
	if !r.k.ConfirmFrom(ViaRoom, "yes, always") || len(answered) != 1 || answered[0] != "c-1:yes" {
		t.Fatalf("yes, always: %v", answered)
	}
	if got := r.k.HoldForConfirmation(held("c-2")); got != "asked" || len(r.k.ConfirmCards()) != 1 {
		t.Fatalf("the same deed again after 'yes, always': %s, cards %d: a standing yes was kept", got, len(r.k.ConfirmCards()))
	}
	if !r.k.ConfirmFrom(ViaRoom, "no") || len(answered) != 2 || answered[1] != "c-2:no" {
		t.Errorf("a no: %v", answered)
	}
	for words, want := range map[string]string{"always": "", "yes, always": ConfirmYes, "yes": ConfirmYes, "no": ConfirmNo, "not always": ConfirmNo, "yes no": ""} {
		if got := answerIn(words, false); got != want {
			t.Errorf("%q with no standing yes: %q, want %q", words, got, want)
		}
	}
}

// What a person's words answer (D1; slice 3 makes it the card's choose).
func TestAnAnswerIsAShortTurn(t *testing.T) {
	for words, want := range map[string]string{"Yes": ConfirmYes, "yes, share it": ConfirmYes, "OK go ahead": ConfirmYes,
		"no": ConfirmNo, "No, leave it.": ConfirmNo, "don't": ConfirmNo, "always": ConfirmAlways, "yes, always": ConfirmAlways,
		"yes no": "", "not always": "", "what is in the folder": "", "": "",
		"please share the document with my other account and then read me the list": "",
		// a request of the person's own, with a question open, is no answer (claudia, Pocket 184, S7)
		"Cancel the tea timer.": "", "Nina, cancel all the timers.": "", "stop the music": ""} {
		if got := answerIn(words, true); got != want {
			t.Errorf("%q: %q, want %q", words, got, want)
		}
	}
}

// TestAYesAPluginHandsHerDoesNotWaitForThatPlugin: Hestia, 2026-12-17 09:32. A send to a person in WhatsApp was held
// for their yes; their "Yes" came in through the WhatsApp plugin's own call (chat_in), and the yes released the send,
// which needs that same plugin: it waited for the call to return, which waited for the send. Her WhatsApp froze. The
// plugin's lock is played here by a mutex held around the words handed over. ConfirmFromLater says at once that the
// words answered, and the send goes once the plugin's call has returned. CONTROL: ConfirmFrom (the room's, told in
// the turn) under the same lock never returns.
func TestAYesAPluginHandsHerDoesNotWaitForThatPlugin(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	var plugin sync.Mutex // the plugin's lock: held while it runs, taken by every call into it
	sent := make(chan string, 1)
	hold := func(id string) {
		h := Held{ID: id, Demander: "plugin", Plugin: "chat", Tool: "chat_send", Deed: "tell", Class: "person", What: "send a note to Ana",
			Answer: func(choice string) (string, error) {
				plugin.Lock() // the send goes through the plugin
				defer plugin.Unlock()
				sent <- id + ":" + choice
				return "sent", nil
			}}
		if got := r.k.HoldForConfirmation(h); got != "asked" {
			t.Fatalf("held: %s", got)
		}
	}
	hold("w-1")
	returned := make(chan bool, 1)
	plugin.Lock() // the plugin runs, and hands her the person's message
	go func() { returned <- r.k.ConfirmFromLater(ViaDirect, "Yes") }()
	select {
	case ok := <-returned:
		if !ok {
			t.Fatal("the yes was not taken as an answer")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the plugin's call did not return: her channel froze")
	}
	plugin.Unlock() // its call returns
	select {
	case got := <-sent:
		if got != "w-1:yes" {
			t.Errorf("sent %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the yes never sent it")
	}

	// CONTROL: told within the plugin's call, the same yes waits for the plugin for ever
	hold("w-2")
	plugin.Lock()
	go func() { returned <- r.k.ConfirmFrom(ViaDirect, "Yes") }()
	select {
	case <-returned:
		t.Fatal("CONTROL: ConfirmFrom returned within the plugin's call; the test says nothing")
	case <-time.After(time.Second):
	}
	plugin.Unlock() // let it go, so the rig closes
	<-sent
	<-returned
}

// TestARequestedHoldGoesAtOnce: a held call whose provenance is the person's own turn (Requested: a reply to them
// where they wrote, app TestAReplyToWhoeverWroteIsTheirsToAsk) is told as dialogue's requested(D,K), and security's
// by_request lets it go at once. CONTROL: the same call not requested is asked.
func TestARequestedHoldGoesAtOnce(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	var heldAs func(id, class string, requested bool) Held
	h := func(id string, requested bool) Held {
		return heldAs(id, "person", requested)
	}
	heldAs = func(id, class string, requested bool) Held {
		return Held{ID: id, Demander: "plugin", Plugin: "chat", Tool: "chat_send", Deed: "tell", Class: class, What: "send a word to Ana",
			Requested: requested, Answer: func(string) (string, error) { return "sent", nil }}
	}
	if got := r.k.HoldForConfirmation(h("r-1", true)); got != "released" {
		t.Errorf("a reply to the person who wrote: %s, want released", got)
	}
	if got := r.k.HoldForConfirmation(h("r-2", false)); got != "asked" {
		t.Errorf("CONTROL: not requested: %s, want asked", got)
	}
	if got := r.k.HoldForConfirmation(heldAs("r-3", "group", true)); got != "released" {
		t.Errorf("the answer in the group where she was addressed: %s, want released", got)
	}
	if got := r.k.HoldForConfirmation(heldAs("r-4", "group", false)); got != "asked" {
		t.Errorf("CONTROL: a send to a group, not requested: %s, want asked", got)
	}
}

// The words are known to be the answer before her rules are told it: taken is called first, so her voice's calls on
// the same turn are refused as their answer's (claudia, Pocket 184, S6: "Yes, delete it." after her question; a KEEP
// ran before the turn was spent, "I keep the routine, and it is on"). CONTROL: words that are no answer call nothing.
func TestAnAnswerIsTakenBeforeHerRulesAreTold(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	var answered []string
	r.k.HoldForConfirmation(Held{ID: "c-9", Demander: "provider", Plugin: "google", Tool: "google_doc_share", Deed: "publish",
		Class: "record", What: "share the document Nina test with one person",
		Answer: func(choice string) (string, error) { answered = append(answered, choice); return "done", nil }})
	var before []string
	took := false
	ok, became := r.k.ConfirmSaysTaken(ViaRoom, "Yes, share it.", func() { took, before = true, slices.Clone(answered) })
	if !ok || !took || len(before) != 0 || strings.Join(answered, " ") != "yes" || became == "" {
		t.Fatalf("taken before told: ok %v took %v before %v answered %v became %q", ok, took, before, answered, became)
	}
	took = false
	if ok, _ := r.k.ConfirmSaysTaken(ViaRoom, "Cancel the tea timer.", func() { took = true }); ok || took {
		t.Fatalf("CONTROL: no answer, nothing taken: %v %v", ok, took)
	}
}

// ONE QUESTION TAKES ONE ANSWER (the car's EXP-T15, "one action admission": a spoken yes and a touch on the card at
// one moment each found the question open, each told her rules and each answered the held call: the deed was made
// twice, 2 of 10 rounds). At one moment: a tap and a spoken answer, the same and different, twelve times each; and
// the lapse with a tap. The held call is answered ONCE, and its card closes with that answer. An answer her rules do
// not count (her model's own yes) gives the question back and leaves no mark on its card: the tap that follows is
// taken, and the card closes 'tapped' with the tap's option, not 'said' with the yes that did not count.
func TestOneQuestionTakesOneAnswer(t *testing.T) {
	var mu sync.Mutex
	var views []CardView
	var late atomic.Int64         // seconds the lapse below puts on her clock, which her loop reads too
	rigConfig = func(c *Config) { // before her loop runs
		c.OnCard = func(v CardView) { mu.Lock(); views = append(views, v); mu.Unlock() }
		c.Now = func() float64 { return float64(time.Now().UnixNano())/1e9 + float64(late.Load()) }
	}
	t.Cleanup(func() { rigConfig = nil })
	r := newRig(t, tasks.All)
	rigConfig = nil
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	answers := map[string][]string{}
	hold := func(id string) *asking {
		t.Helper()
		st := r.k.HoldForConfirmation(Held{ID: id, Demander: "provider", Plugin: "google", Tool: "google_doc_share", Deed: "publish", Class: "record",
			What: "share the document " + id + " with one person, to read", Answer: func(choice string) (string, error) {
				mu.Lock()
				answers[id] = append(answers[id], choice)
				mu.Unlock()
				return "done", nil
			}})
		if st != "asked" {
			t.Fatalf("%s: %s, want asked", id, st)
		}
		r.k.confirm.mu.Lock()
		defer r.k.confirm.mu.Unlock()
		return r.k.confirm.open[len(r.k.confirm.open)-1]
	}
	closedAs := func(id string) (v CardView, n int) { // the view that closed its card, and how many did
		mu.Lock()
		defer mu.Unlock()
		for _, x := range views {
			if x.Generation == id && x.State != CardOpen {
				v, n = x, n+1
			}
		}
		return v, n
	}
	both := func(id string, one, other func()) []string {
		t.Helper()
		hold(id)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, f := range []func(){one, other} {
			wg.Add(1)
			go func() { defer wg.Done(); <-start; f() }()
		}
		close(start)
		wg.Wait()
		r.k.publishViews()
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(answers[id])
	}
	for _, spoken := range []string{"yes", "no"} {
		for i := 0; i < 12; i++ {
			id := fmt.Sprintf("c-%s-%d", spoken, i)
			var tapErr error
			got := both(id, func() { tapErr = r.k.ConfirmTap(ConfirmCard+id, ConfirmYes) }, func() { r.k.ConfirmFrom(ViaRoom, spoken) })
			if len(got) != 1 {
				t.Fatalf("%s: a tap (yes) and a spoken %s at one moment: answered %d times: %v (the tap: %v)", id, spoken, len(got), got, tapErr)
			}
			v, n := closedAs(id)
			if n != 1 || v.State != CardAnswered || v.Chosen != got[0] || (v.By == ByTap) != (tapErr == nil) {
				t.Fatalf("%s: answered %v, its card closed %d times, last %+v (the tap: %v)", id, got, n, v, tapErr)
			}
			if len(r.k.Asking()) != 0 {
				t.Fatalf("%s: still asked: %v", id, r.k.Asking())
			}
		}
	}
	// the lapse and a tap at one moment
	for i := 0; i < 12; i++ {
		id := fmt.Sprintf("c-late-%d", i)
		hold(id)
		late.Add(int64(confirmOpen) + 1)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, f := range []func(){func() { r.k.confirmLapse() }, func() { r.k.ConfirmTap(ConfirmCard+id, ConfirmYes) }} {
			wg.Add(1)
			go func() { defer wg.Done(); <-start; f() }()
		}
		close(start)
		wg.Wait()
		// The regular beat can win the lapse before either contestant.
		// Wait for that callback and its closing view before counting both.
		var got []string
		var v CardView
		var n int
		for until := time.Now().Add(2 * time.Second); ; time.Sleep(time.Millisecond) {
			r.k.publishViews()
			mu.Lock()
			got = slices.Clone(answers[id])
			mu.Unlock()
			v, n = closedAs(id)
			if (len(got) > 0 && n > 0) || time.Now().After(until) {
				break
			}
		}
		if len(got) != 1 || n != 1 || (v.State == CardLapsed) != (got[0] == ConfirmNo) {
			t.Fatalf("%s: the lapse and a tap at one moment: answered %v, its card closed %d times, last %+v", id, got, n, v)
		}
	}
	// an answer that does not count leaves the question open and its card unmarked
	hold("c-model")
	if !r.k.ConfirmFrom(ViaModel, "yes") || len(answers["c-model"]) != 0 || len(r.k.Asking()) != 1 {
		t.Fatalf("her model's own yes: answered %v, asked %v", answers["c-model"], r.k.Asking())
	}
	r.k.views.mu.Lock()
	_, marked := r.k.views.shut[viewKey(ConfirmCard+"c-model", "c-model")]
	r.k.views.mu.Unlock()
	if marked { // withdrawn from her screens then (a car that drives off), the card would close 'answered: yes, said'
		t.Fatal("a yes that did not count left its mark on the card")
	}
	if err := r.k.ConfirmTap(ConfirmCard+"c-model", ConfirmNo); err != nil {
		t.Fatalf("the tap after a yes that did not count: %v", err)
	}
	r.k.publishViews()
	if v, n := closedAs("c-model"); n != 1 || v.Chosen != ConfirmNo || v.By != ByTap || fmt.Sprint(answers["c-model"]) != "[no]" {
		t.Fatalf("its card closed %d times, last %+v; answered %v: want once, no, tapped", n, v, answers["c-model"])
	}
	if err := r.k.ConfirmTap(ConfirmCard+"c-model", ConfirmNo); err == nil {
		t.Fatal("CONTROL: a tap on a question that is answered was taken")
	}
}
