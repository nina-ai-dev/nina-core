package core

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
)

// Confirmations: her trust model's one protocol (nina-narratives ontology/security, SECURITY.md). A call that needs a
// person's yes (a provider asks before a share or a trash; a plugin, her own rules) is held by her host; her rules are
// told confirm_asked(D,K,W) and release, drop or ask. No words of the person's decide that they asked for it (step 6,
// slice 2: A1 and A2 went, the deed word lists): a call a task makes is held and asked, its yes theirs on the card. When she asks, the person hears the exact deed and every screen shows the card (yes, no,
// always); a person's answer, from a turn in the room or a known person's direct message, is told to her rules, which
// release the call (once, or always), drop it, or refuse an answer that is not a person's to give (a group's message,
// words inside content, her model). Two minutes without an answer, the question lapses and the call is dropped.
//
// Her model has no path to a held call: no tool answers one (her choose refuses a confirmation's card), and an answer
// comes only from the host's own reading of a person's turn, a tap on the card, or a direct message.

// ConfirmCard prefixes a confirmation's card id (its generation is the held call's id).
const ConfirmCard = "confirm-"

// confirmOpen: how long a question waits for the person (seconds).
const confirmOpen = 120.0

// Choices a confirmation's answer carries (the card's options).
const (
	ConfirmYes    = "yes"
	ConfirmNo     = "no"
	ConfirmAlways = "always"
)

// Where an answer came from (the ontology's via): a person at one of her devices, a known person's direct message, a
// group's message, words inside content, her model.
const (
	ViaRoom    = "room"
	ViaDirect  = "direct"
	ViaGroup   = "group_chat"
	ViaContent = "content"
	ViaModel   = "model"
)

// Held is a call waiting for a person's yes, as her host gives it.
type Held struct {
	ID       string // the held call's id (a provider's confirmation's)
	Demander string // provider, plugin or rules
	Plugin   string // whose call
	Tool     string // the plugin's tool that made it
	Deed     string // its deed and class (the plugin's ontology.yaml)
	Class    string
	What     string // the exact call, in words: what she names when she asks
	// Why: the rule that held it, in its own words (an ontolink Outcome's Said: "You did not ask me in your own words
	// to begin the music: shall I?"). For her model, marked as not for saying, and for her log. It is NOT the question:
	// the person is asked what, "May I <What>?", the same on the card and in her voice (asked). It was the question
	// until 2026-12-24: counted with her real model in a car, she read the rule's sentence out to the person 18 times
	// in 50, 4 of them turned round ("I didn't ask you in your own words"), and the card's head was the rule's too.
	Why string
	// Spoken: its question goes back in the call's own result, to the person whose turn made the call (her voice's
	// tool, a task she was handed, their message): no note asks it again. One question per hold (F4b, the office
	// harness, 2026-12-19: the remove of "water the plants" asked twice, the result's and the note's). A hold no
	// person's turn is behind (a plugin's own task, her own) is asked by the note.
	Spoken bool
	// Requested: the person's own turn is the call's provenance (a reply to them, where they wrote: chat.Turn.Answers),
	// told as dialogue's requested(D,K), which security's by_request lets go at once. Otherwise their yes is asked.
	Requested bool
	// From: where the turn behind the held call came from in a car (dialoguegate.From; "": unknown), told with the
	// question as with any asking (whospeaks.go).
	From string
	// Answer carries out what her rules concluded: yes (once), always, or no. Its text is the call's result.
	Answer func(choice string) (string, error)
}

type asking struct {
	Held
	at float64
	// same: the same deed held again while this question was open. One question and one card for one deed: its time
	// began anew with each, and its answer is theirs too (settle: the deed is made once).
	same []Held
	// taken: an answer has the question now (claim), from the moment it is known to be one until her rules have
	// concluded on it: another that comes meanwhile (a touch with the spoken yes, the lapse with a touch) is not
	// taken, so the held call is answered once.
	taken bool
}

// claim: the question is this answer's alone. True for the first that asks while it is open and not taken.
func (k *Core) claim(a *asking) bool {
	k.confirm.mu.Lock()
	defer k.confirm.mu.Unlock()
	if a.taken || !slices.Contains(k.confirm.open, a) {
		return false
	}
	a.taken = true
	return true
}

// unclaim: the answer that had the question settled nothing (her rules did not count it): it waits for another.
func (k *Core) unclaim(a *asking) {
	k.confirm.mu.Lock()
	a.taken = false
	k.confirm.mu.Unlock()
}

// answeredElsewhere: what an answer is told that came while another had the question.
const answeredElsewhere = "That question was being answered at the same moment from elsewhere: nothing more was taken from this answer."

// asked: the question the person is asked, on the card and in her voice.
func (a *asking) asked() string { return heldQuestion(a.What) }

// heldQuestion: the one question a person is asked of a held deed, in what it is and nothing of why.
func heldQuestion(what string) string { return sentence("may I " + what) }

// sameDeed: h is the deed this question is open for: the same call in words, of the same tool.
func (a *asking) sameDeed(h Held) bool {
	return a.Plugin == h.Plugin && a.Tool == h.Tool && a.Deed == h.Deed && a.Class == h.Class && a.What == h.What && a.Demander == h.Demander
}

// heldAsks: what the maker of a held call is told when its question goes back in the call's own result (Held.Spoken:
// her voice's tool, a task of hers): the question to put, and what is not for saying. card: her screens show it too.
// Nothing here begins "Not done yet" or names a start: she said those to the person (5 and 4 times in 50).
func (k *Core) heldAsks(what, why string, card bool) string {
	s := "Held for the person's yes, and nothing has happened. Ask them now, once, exactly this and nothing else: \"" + heldQuestion(what) +
		"\" Do not say that it began or will begin. Their answer is theirs: "
	if card {
		s += "in their own words or on the card your screens show (" + k.answersInWords(", or ") + "); "
	}
	s += "you cannot give it, and you call nothing for it."
	if why != "" {
		s += " For you alone, never said: why it is held, in her rules' words: \"" + why + "\""
	}
	return s
}

// question: her rules' ask_person for it.
func (a *asking) question() string {
	return fmt.Sprintf("ask_person(%s,%s,%s)", a.Deed, a.Class, a.Demander)
}

type confirmBook struct {
	mu   sync.Mutex
	open []*asking
	// unshown: in a car, her rules did not say the open questions may be shown now (car.go): they are said only
	unshown bool
	// again: her rules were busy when asked how the questions are put, and are being asked again (car.go)
	again bool
}

// Pending: what a held call's Answer gives, as its error, for a yes that was taken and whose deed is asked for and not
// yet seen to have happened (a package's deed that its plugin only took: carry.go): neither done nor failed. Its text:
// her words for it.
type Pending string

func (p Pending) Error() string { return string(p) }

// HoldForConfirmation tells her rules a held call. → what they conclude now, for her host to carry out at once:
// released (her rules let it go at once: security's by_request, on Requested), dropped (locked), refused (no rules to ask: nothing held goes
// without them); or asked: the question is open, and a person's answer (ConfirmFrom, ConfirmTap) or its lapse settles
// the call through its Answer.
func (k *Core) HoldForConfirmation(h Held) string {
	if h.Deed == "" || h.Class == "" || h.Answer == nil {
		k.confirmLog("refused", h, map[string]any{"why": "no deed, class or answer"})
		return "refused"
	}
	if h.Demander == "" {
		h.Demander = "provider"
	}
	atoms := []string{fmt.Sprintf("confirm_asked(%s,%s,%s)", h.Deed, h.Class, h.Demander)}
	if h.Requested {
		atoms = append(atoms, fmt.Sprintf("requested(%s,%s)", h.Deed, h.Class))
		if k.Cfg.Seats != nil { // where she tells people apart a request is its own yes only from who may ask it
			atoms = append(atoms, fmt.Sprintf("asker(%s)", k.asksAs()))
		}
	}
	atoms = append(atoms, k.carAtoms(h.From)...) // in a car: and how may the question be put now
	out, err := k.tellSecurity(atoms...)
	asked := map[string]any{"told": atoms, "concluded": out, "error": errText(err)}
	if k.Cfg.Car != nil {
		asked["car_source"] = k.carSource()
	}
	k.confirmLog("asked", h, asked)
	k.putAs(out)
	switch {
	case err != nil || out == nil && k.gate == nil:
		k.confirmLog("refused", h, map[string]any{"why": "nothing held goes without her rules"})
		return "refused"
	case has(out, "release", h.Deed, h.Class):
		k.confirmLog("released", h, map[string]any{"why": "her rules let it go at once"})
		return "released"
	case has(out, "drop", h.Deed, h.Class):
		k.confirmLog("dropped", h, map[string]any{"why": "locked"})
		return "dropped"
	}
	k.confirm.mu.Lock()
	var first *asking
	for _, a := range k.confirm.open {
		if a.sameDeed(h) {
			first = a
		}
	}
	if first != nil { // the same deed is asked already: its question, its card, and its time begins anew
		first.same, first.at = append(first.same, h), k.Cfg.Now()
	} else {
		k.confirm.open = append(k.confirm.open, &asking{Held: h, at: k.Cfg.Now()})
	}
	k.confirm.mu.Unlock()
	if first != nil {
		k.confirmLog("same", h, map[string]any{"as": first.ID, "why": "the same deed is asked already: one question and one card"})
		return "asked"
	}
	k.publishConfirms()
	k.carLater()
	if !h.Spoken {
		k.View.SayKey("security", "important+ask", askKey(h.ID), fmt.Sprintf("Before %s goes, ask the person now, once, exactly "+
			"this and nothing else: \"%s\" They answer %s, in their own words or on your screen's card. Their answer is "+
			"theirs: you cannot give it, and nothing you call answers it; call nothing for it, and do not ask for it again "+
			"by calling the tool again.", h.Tool, heldQuestion(h.What), k.answersInWords(", or ")), onHerScreens) // her card asks it
	}
	k.loop.mu.Lock()
	k.loop.askedN++ // a person was asked: a round's gain that is neither progress nor waste (pursuit.go)
	k.loop.mu.Unlock()
	return "asked"
}

// ConfirmFrom: a person's words from where they came (a turn in the room, a direct or group message, content): an
// answer to the newest open question when the words are one (yes, no, always), told to her rules. → whether the words
// answered (were taken as an answer, whatever her rules made of them).
func (k *Core) ConfirmFrom(via, words string) bool {
	answered, _ := k.ConfirmSays(via, words)
	return answered
}

// ConfirmSays: ConfirmFrom, and what became of the answer, in words for her voice (done, left, or not a yes that
// counts: the question still waits). F7 (the harness, 2026-12-19): "Yes, remove it." from a person whose yes did not
// count, and her voice said "Okay, it's been removed from your calendar".
func (k *Core) ConfirmSays(via, words string) (answered bool, became string) {
	return k.ConfirmSaysTaken(via, words, nil)
}

// ConfirmSaysTaken: ConfirmSays, with taken called once the words are known to be the answer, before her rules are
// told it (they take a while): her voice's calls on the same turn are then refused as their answer's, not run beside
// it (claudia, Pocket 184, S6: "Yes, delete it." after her question; home_routines KEEP ran before the turn was spent,
// "I keep the routine, and it is on", and the yes retired it after).
func (k *Core) ConfirmSaysTaken(via, words string, taken func()) (answered bool, became string) {
	a, choice := k.answerFor(words)
	if a == nil {
		return false, ""
	}
	if taken != nil {
		taken()
	}
	became = k.answerConfirm(a, choice, via)
	// her voice's turn takes what became of it in its own context (the caller's, with taken): the note saying it again
	// is withdrawn, never a NOTE turn later (claudia, G6 on Hestia: "it is already done" came as its own turn twice,
	// minutes after, and "That's taken care of. Otherwise, your to-do list is empty." over a read of two items)
	if taken != nil && k.View != nil {
		k.View.Withdraw(doneKey(a.ID))
	}
	return true, became
}

// ConfirmFromLater: ConfirmFrom for words a plugin hands her while it is running (a channel's message, its chat_in):
// whether they answer is said at once, and the answer is told on its own goroutine. Told within the plugin's call, a
// yes that releases a send to the same plugin waited for that plugin, which waited for the call to return: her
// WhatsApp froze on a person's "Yes" (Hestia, 2026-12-17 09:32: nothing received after it, the question lapsed).
func (k *Core) ConfirmFromLater(via, words string) bool {
	a, choice := k.answerFor(words)
	if a == nil {
		return false
	}
	go k.answerConfirm(a, choice, via)
	return true
}

// answerFor: the newest open question and the answer the words are to it (nil: not an answer, or none open).
func (k *Core) answerFor(words string) (*asking, string) {
	choice := answerIn(words, !k.Cfg.NoStandingYes)
	if choice == "" {
		return nil, ""
	}
	k.confirm.mu.Lock()
	defer k.confirm.mu.Unlock()
	if n := len(k.confirm.open); n > 0 {
		return k.confirm.open[n-1], choice
	}
	return nil, ""
}

// Asking: the IDs of the held calls a question is open for, oldest question first.
func (k *Core) Asking() []string {
	k.confirm.mu.Lock()
	defer k.confirm.mu.Unlock()
	ids := make([]string, 0, len(k.confirm.open))
	for _, a := range k.confirm.open {
		ids = append(ids, a.ID)
		for _, h := range a.same { // held again as the same deed: asked by the same question
			ids = append(ids, h.ID)
		}
	}
	return ids
}

// ConfirmTap: the card's option tapped on one of her screens (a person in the room). → an error when no such question
// is open, or another answer has it at this moment.
func (k *Core) ConfirmTap(card, choice string) error {
	return k.confirmTap(card, choice, ByTap)
}

// confirmTap: ConfirmTap, by a way (ByMessage: a direct chat's reply that names the option).
func (k *Core) confirmTap(card, choice, by string) error {
	id := strings.TrimPrefix(card, ConfirmCard)
	k.confirm.mu.Lock()
	var a *asking
	for _, o := range k.confirm.open {
		if o.ID == id {
			a = o
		}
	}
	k.confirm.mu.Unlock()
	if a == nil {
		return fmt.Errorf("no question waits for this answer")
	}
	if !slices.Contains(k.confirmAnswers(), choice) {
		return fmt.Errorf("an answer is %s", k.answersInWords(" or "))
	}
	if _, took := k.answerConfirmAs(a, choice, ViaRoom, true, by); !took {
		return errNotOpen
	}
	return nil
}

// answerConfirm tells her rules the answer and does what they conclude. → what became of it, in words.
func (k *Core) answerConfirm(a *asking, choice, via string) string {
	became, _ := k.answerConfirmAs(a, choice, via, false, "")
	return became
}

// answerConfirmAs: answerConfirm, tapped on one of her screens or not. Where she tells people apart (Cfg.Seats) the
// role of whoever answered is told with a yes and an always, and taken away with it (her link keeps nothing of a
// beat): her rules decide whether that yes is theirs to give.
//
// ONE ANSWER HAS A QUESTION AT A TIME (took): the question is claimed before her rules are told, and an answer that
// comes while another has it is not taken (EXP-T15's "one action admission": a spoken yes and a touch on the card at
// one moment each found the question open, each told her rules and each answered the held call: the deed was made
// twice, 2 of 10 in the car's test). An answer her rules do not count gives the question back, and takes its mark
// from the card with it: the card closes with the answer that settled it, never with one that did not count.
// by: how it was answered, for the card ("": said, or a message where the words came by a direct one).
func (k *Core) answerConfirmAs(a *asking, choice, via string, tapped bool, by string) (became string, took bool) {
	if !k.claim(a) {
		return answeredElsewhere, false
	}
	waits := func() { // nothing was settled: the question waits for another answer
		k.unmarkCard(ConfirmCard+a.ID, a.ID)
		k.unclaim(a)
	}
	edge := map[string]string{ConfirmYes: "confirm_given", ConfirmAlways: "confirm_always", ConfirmNo: "confirm_refused"}[choice]
	if by == "" {
		by = BySaid // the host's reading of a turn in the room
		if via == ViaDirect {
			by = ByMessage
		}
	}
	k.markCard(ConfirmCard+a.ID, a.ID, CardAnswered, choice, by)
	// the question is the host's to keep (her link hands each conclusion over): told again with its answer
	atom := fmt.Sprintf("%s(%s,%s,%s)", edge, a.Deed, a.Class, via)
	told := []string{a.question(), atom}
	who := k.answererAtom(a.Deed, a.Class, choice, via, tapped)
	if who != "" {
		told = append(told, who)
	}
	out, err := k.tellSecurity(told...)
	k.confirmLog("answer", a.Held, map[string]any{"told": atom, "who": who, "concluded": out, "error": errText(err)})
	switch {
	case err != nil:
		waits()
		return fmt.Sprintf("Nothing is done yet: her rules could not be told the answer (%v).", err), true
	case has(out, "release_always", a.Deed, a.Class):
		return k.settle(a, ConfirmAlways, "released", "the person's always"), true
	case has(out, "release", a.Deed, a.Class), has(out, "consented", a.Deed, a.Class):
		return k.settle(a, ConfirmYes, "released", "the person's yes"), true
	case has(out, "drop", a.Deed, a.Class):
		return k.settle(a, ConfirmNo, "dropped", "the person's no"), true
	}
	// her rules concluded neither: she still waits
	waits()
	return "That answer is not one that counts from there: nothing was done, and the question still waits.", true
}

// confirmLapse: a question open past its time lapses (each beat).
func (k *Core) confirmLapse() {
	now := k.Cfg.Now()
	k.confirm.mu.Lock()
	var late []*asking
	for _, a := range k.confirm.open {
		if now-a.at >= confirmOpen {
			late = append(late, a)
		}
	}
	k.confirm.mu.Unlock()
	for _, a := range late {
		if !k.claim(a) { // an answer has it at this moment: that answer settles it, or the next beat lapses it
			continue
		}
		k.markCard(ConfirmCard+a.ID, a.ID, CardLapsed, "", "")
		atom := fmt.Sprintf("confirm_lapsed(%s,%s)", a.Deed, a.Class)
		out, err := k.tellSecurity(a.question(), atom)
		k.confirmLog("lapsed", a.Held, map[string]any{"told": atom, "concluded": out, "error": errText(err)})
		k.settle(a, ConfirmNo, "dropped", "nobody answered")
		k.View.Say("security", "info", fmt.Sprintf("Nobody answered whether you may %s: say in a few words that you left it.", a.What),
			fmt.Sprintf("Nobody answered whether I may %s, so I left it.", a.What))
	}
}

// settle carries out the conclusion: the held call answered (its result said), the question closed, and logged.
func (k *Core) settle(a *asking, choice, became, why string) string {
	h := a.Held
	res, err := h.Answer(choice)
	k.confirm.mu.Lock()
	same := slices.Clone(a.same)
	k.confirm.mu.Unlock()
	for _, twin := range same { // the same deed held again: answered by this answer, and never made a second time
		_, e := twin.Answer(ConfirmNo)
		k.confirmLog("same_closed", twin, map[string]any{"as": h.ID, "choice": choice, "why": "one answer for one deed: made once, with the first", "error": errText(e)})
	}
	k.close(a)
	k.confirmLog(became, h, map[string]any{"choice": choice, "why": why, "result": res, "error": errText(err)})
	if choice == ConfirmNo {
		return "Left as the answer was no: nothing was done to " + h.What + "." // she leaves it, in her own words
	}
	var pending Pending
	if errors.As(err, &pending) { // asked for on the yes, and not yet seen to have happened: neither done nor failed
		k.View.SayKey("security", "important", doneKey(a.ID), fmt.Sprintf("The person said yes, and it is asked for (call "+
			"nothing for it, not again): you were to %s. %s", h.What, string(pending)),
			fmt.Sprintf("On your yes I have asked for it, and it is not yet seen to have happened: I was to %s.", h.What))
		return fmt.Sprintf("The yes was taken, and it is asked for, not yet seen to have happened: %s. %s", h.What, onlyAsked)
	}
	if err != nil {
		k.View.Say("security", "important", fmt.Sprintf("The person said yes to %s, but it did not go: %v. Tell them in a sentence.", h.What, err),
			fmt.Sprintf("You said yes to %s, but it did not go: %v.", h.What, err))
		return fmt.Sprintf("The yes was taken, but %s did not go: %v.", h.What, err)
	}
	// done already, by her host: the deed in words reads as an order ("draft a mail to …"), so it says it is done and
	// that nothing is to be called (Hestia, 2026-12-13, case 10: the voice drafted again by the name)
	k.View.SayKey("security", "important", doneKey(a.ID), fmt.Sprintf("The person said yes, and it is already done (call "+
		"nothing for it, not again): you were to %s. Tell them in a few words that it is done.", h.What),
		fmt.Sprintf("On your yes it is done: I was to %s.", h.What))
	return "Done on the yes: " + h.What + "."
}

func (k *Core) close(a *asking) {
	k.confirm.mu.Lock()
	k.confirm.open = slices.DeleteFunc(k.confirm.open, func(o *asking) bool { return o == a })
	k.confirm.mu.Unlock()
	k.publishConfirms()
	// its question leaves her voice: a note still waiting, or queued again after the person spoke over it, would ask
	// what is answered, and she would call its step on the note alone (claudia's addendum 2: a held FORGET's)
	k.View.Withdraw(askKey(a.ID))
}

// askKey: the key of a held call's question to her voice (view SayKey, Withdraw).
func askKey(id string) string { return "ask:" + id }

// doneKey: the key of the note that a held call went on the yes (settle): withdrawn when her voice is told it with
// the answer's own turn (ConfirmSaysTaken).
func doneKey(id string) string { return "done:" + id }

// confirmAnswers: what a question of hers may be answered with here: yes, no, and the standing yes unless the
// deployment has none (Cfg.NoStandingYes).
func (k *Core) confirmAnswers() []string {
	if k.Cfg.NoStandingYes {
		return []string{ConfirmYes, ConfirmNo}
	}
	return []string{ConfirmYes, ConfirmNo, ConfirmAlways}
}

// answersInWords: confirmAnswers as her words name them: "yes, no, or always", "yes or no".
func (k *Core) answersInWords(last string) string {
	a := k.confirmAnswers()
	if len(a) == 2 {
		return a[0] + " or " + a[1]
	}
	return strings.Join(a[:len(a)-1], ", ") + last + a[len(a)-1]
}

// ConfirmCards: the questions open now, each a card with yes, no and always (her plans' card).
func (k *Core) ConfirmCards() []metishome.ChoiceCard {
	k.confirm.mu.Lock()
	defer k.confirm.mu.Unlock()
	var cards []metishome.ChoiceCard
	if !k.questionsShown() { // in a car, on the road: said, nothing to read or to touch
		return nil
	}
	for _, a := range k.confirm.open {
		var options []metishome.ChoiceOption
		for _, id := range k.confirmAnswers() {
			options = append(options, metishome.ChoiceOption{ID: id, Meaning: id})
		}
		cards = append(cards, metishome.ChoiceCard{Member: "security", Generation: a.ID, ChoiceOffer: metishome.ChoiceOffer{
			ID: ConfirmCard + a.ID, Premises: []string{a.question(), a.asked()}, Options: options}})
	}
	return cards
}

func (k *Core) publishConfirms() {
	if k.Cfg.OnConfirmCards != nil {
		k.Cfg.OnConfirmCards(k.ConfirmCards())
	}
	k.publishViews()
}

// tellSecurity tells her rules an edge of the confirmation protocol (nil, nil without them).
func (k *Core) tellSecurity(atoms ...string) ([]string, error) {
	if k.gate == nil {
		return nil, nil
	}
	out, err := k.tellHeld(k.gate, atoms...)
	if err == nil && len(out) > 0 {
		// her director answers every question with what it concludes of her pursuits, a confirmation's too: the first
		// question asked with a wish reached (a lapse while the bedroom warmed) ends it there, and that end is kept as
		// any beat's is (pursuitKeep); left here, her director had dropped the wish and nothing of hers ended it
		k.pursuitKeep(out)
	}
	return out, err
}

func (k *Core) confirmLog(kind string, h Held, d map[string]any) {
	if k.Log == nil {
		return
	}
	d["id"], d["plugin"], d["tool"], d["deed"], d["class"], d["demander"] = h.ID, h.Plugin, h.Tool, h.Deed, h.Class, h.Demander
	if h.Requested {
		d["requested"] = true
	}
	k.Log.Append(k.Cfg.Now(), "confirm", kind, h.ID, "", d, 1)
}

// has: a conclusion name(deed,class,…) among out.
func has(out []string, name, deed, class string) bool {
	p := name + "(" + deed + "," + class
	return slices.ContainsFunc(out, func(a string) bool {
		a = strings.ReplaceAll(a, " ", "")
		return strings.HasPrefix(a, p+")") || strings.HasPrefix(a, p+",")
	})
}

// answerIn: the answer the words are, when they are one: a short turn that says yes, no or always and nothing that
// turns it ("yes, share it", "no, leave it", "always"); else "" (a longer turn, or one that says both, is not taken:
// she still waits, and the person can say it plainly or tap the card).
// standing: the standing yes is an answer here (Cfg.NoStandingYes: it is not, and its word is no word of an answer:
// "always" alone answers nothing, "yes, always" is a yes for this once).
func answerIn(words string, standing bool) string {
	w := strings.Fields(strings.ToLower(nonWord.ReplaceAllString(words, " ")))
	if len(w) == 0 || len(w) > 6 {
		return ""
	}
	in := func(set ...string) bool {
		return slices.ContainsFunc(w, func(x string) bool { return slices.Contains(set, x) })
	}
	yes := in("yes", "yeah", "yep", "sure", "ok", "okay", "allow", "confirm", "confirmed", "da")
	// a verb of the person's own (cancel, stop) is a request of theirs, never an answer: "Cancel the tea timer." with a
	// question open was taken as its no and refused (claudia, Pocket 184, S7); a plain no still answers
	no := in("no", "nope", "don't", "dont", "not", "deny", "nu")
	always := standing && in("always", "mereu", "întotdeauna")
	switch {
	case always && !no:
		return ConfirmAlways
	case yes && !no:
		return ConfirmYes
	case no && !yes && !always:
		return ConfirmNo
	}
	return ""
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}']+`)
