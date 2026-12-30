package core

import (
	"context"
	"errors"
	"fmt"
	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// A package whose acts are carried out outside its rules: by a call of its plugin (the car's: a node of its own). The
// order of one of its deeds (s-9421bfa0, 2.5): her director is asked; the plugin's own rules decide on readings taken
// now; the delegate makes the call; and what the delegate says became of it is what her director hears. Its rules
// letting it through is never "done".

// CarryWait bounds a delegate's call.
const CarryWait = 3 * time.Second

// Carried is what became of a delegate's call: Status sent (the plugin took it; whether it happened comes later),
// confirmed (it happened) or failed (it did not). Text: the plugin's words for it.
//
// Later, for what is not known at the answer (sent, or an error): what became of it in the end, given once: confirmed
// or failed. Closed with nothing given, it is never known, and stays noted as sent. Whoever returns it must give or
// close it.
//
// Late, of an end given through Later: what its delegate has to tell the person when that end comes AFTER her answer
// (a car's port: "what you asked for did not come about"); nil: nothing. She calls it then, once. An end that came
// within her wait (Config.SentWait) is her answer itself, and Late is not called: the person is told once.
type Carried struct {
	Status, Text string
	Later        <-chan Carried
	Late         func()
}

// Delegate makes the call of a verb its rules let through. An error is an outcome not known: the call may have
// arrived, and it is never made again for her.
type Delegate func(ctx context.Context, verb string, f ontolink.Frame) (Carried, error)

// carryOut: a person's call of a package with a delegate. → as the link's Person. ctx: the call's: what the turn behind
// it was (its force) and where that reading comes from (its quote), as her dialogue gate named them, go to her director
// with the question, as with a deed of one of her modules' tools (judgeDeed), and never to the plugin. A deed her
// director doubts is held for the person's yes (holdCarried): then text is the question, and o is still doubted.
//
// Before her director, a deed of a class that a package judges is put to that package (judgeStep), and what it said
// goes with the deed to its call, now or at the person's yes: a held deed is judged once, when it is asked.
func (k *Core) carryOut(ctx context.Context, own *ownRules, from, role, position, name, verb string, f ontolink.Frame) (o ontolink.Outcome, text string, err error) {
	own.call.Lock() // one at a time: its readings, its rules and its call are one deed's
	said := dialoguegate.SaidOf(ctx)
	if len(k.Cfg.HoldClasses) > 0 {
		var class string
		k.hold(func() { _, class, _ = k.gate.L.Offered(name, verb, f) })
		said = k.benchHeld(said, name, verb, class)
	}
	j, f, end, words := k.judgeStep(ctx, own, from, role, position, name, verb, f, said.Force)
	if end != nil {
		own.call.Unlock()
		return *end, words, nil
	}
	ask := f
	if said.Force != "" || said.Quote != "" {
		ask = maps.Clone(f)
		if said.Force != "" {
			ask["force"] = said.Force
		}
		if said.Quote != "" { // none: a request the interpreter read with no words of the person's: held for their yes
			ask["quote"] = said.Quote
		}
	}
	var t ontolink.Ticket
	k.whenFree(func() error {
		k.hold(func() { t, o, err = k.gate.L.Ask(role, name, verb, ask) })
		return err
	})
	switch {
	case errors.Is(err, ontolink.ErrDirectorFailed) || errors.Is(err, ontolink.ErrDirectorBusy):
		own.call.Unlock()
		return o, "", nil
	case err == nil && o.Status == "doubted" && !t.Expires.IsZero(): // held: a yes may release it until then
		own.call.Unlock() // the yes comes later, or never: nothing of this deed is under way
		return k.holdCarried(ctx, own, from, name, verb, f, t, o, j)
	case err != nil || o.Status != "admitted":
		own.call.Unlock()
		return o, "", err
	}
	defer own.call.Unlock()
	return k.carryRest(own, from, name, verb, f, t, j)
}

// A director that is busy is routing, or has something waiting: nothing was asked, and it is well to ask again at a
// later beat (dagent.ErrDirectorBusy). A deed is somebody's request and they wait for its answer, so the question
// is asked again for a short while before the deed is given up: with her personality's members under the same
// director it routes at her start and whenever one of them has something to say, and a plugin's deed asked in
// that moment was refused for it ("could not be asked now").
var (
	busyWait  = 3 * time.Second
	busyPause = 100 * time.Millisecond
)

// whenFree asks, and asks again while the director is busy, for busyWait at most; then it stands as it is (busy).
func (k *Core) whenFree(ask func() error) {
	for end := time.Now().Add(busyWait); ; time.Sleep(busyPause) {
		if err := ask(); !errors.Is(err, ontolink.ErrDirectorBusy) || !time.Now().Before(end) {
			return
		}
	}
}

// holdCarried: a deed of a package with a delegate that her director doubted, asked of the person as a doubted deed of
// a module's tool is (HoldDoubted): the ticket is kept, their yes releases it (Link.Confirm), and the yes makes the
// rest of the deed: its rules on readings taken then, the one call, what became of it. A no drops it. → the doubt and
// the question for whoever called; or, when her rules let it go at once, what became of the deed.
// j: what its judge said when it was asked: as old as the question, and the yes is called on it (judged once).
func (k *Core) holdCarried(ctx context.Context, own *ownRules, from, name, verb string, f ontolink.Frame, t ontolink.Ticket, doubt ontolink.Outcome, j Judged) (o ontolink.Outcome, text string, err error) {
	args := map[string]any{}
	for key, v := range f {
		args[key] = v
	}
	id, went := fmt.Sprintf("d-%d", t.ID), false
	k.HoldForConfirmation(Held{ID: id, Demander: "rules", Plugin: name, Tool: verb, Deed: t.Deed, Class: t.Class,
		What: heldWords(t.Deed, t.Class, args), Why: doubt.Said, Spoken: len(dialoguegate.SaidOf(ctx).Quote) > 0,
		Answer: func(choice string) (string, error) {
			if choice == ConfirmNo {
				var e error
				k.hold(func() { e = k.gate.L.Done(t, ontolink.Outcome{Status: "dropped"}) })
				k.packageLog("held", map[string]any{"plugin": name, "verb": verb, "answer": "no", "error": errText(e)})
				return "", nil
			}
			var rt ontolink.Ticket
			var ro ontolink.Outcome
			var e error
			k.hold(func() { rt, ro, e = k.gate.L.Confirm(t, Owner) }) // the person who answered: their yes counts
			switch {
			case e != nil:
				return "", e
			case rt.ID == 0: // declined: no ticket released
				return "", fmt.Errorf("her rules did not release it (%s)", firstNonEmpty(ro.Reason, ro.Status))
			}
			own.call.Lock()
			o, text, err = k.carryRest(own, from, name, verb, f, rt, j)
			own.call.Unlock()
			went = true
			status, words := packageWords(name, verb, o, text, err)
			k.packageLog("held", map[string]any{"plugin": name, "verb": verb, "answer": "yes", "status": o.Status,
				"reason": o.Reason, "error": errText(err)})
			switch status {
			case "done":
				return words, nil
			case "sent", "unknown": // asked for, and what became of it is not known yet, or never will be
				return words, Pending(words)
			}
			return "", errors.New(words)
		}})
	switch {
	case went: // her rules' own yes (the owner near): the deed was made at once
		return o, text, err
	case slices.Contains(k.Asking(), id): // open: the person is asked
		return doubt, k.heldAsks(heldWords(t.Deed, t.Class, args), doubt.Said, true), nil
	}
	return doubt, "", nil // her registry would not ask it: the refusal stands
}

// carryRest: a deed her director let through, with own.call held: the plugin's own rules on readings taken now, the
// delegate's one call, and what became of it told to her director.
//
// j: what the deed's judge said of it (judge.go). THE SAME CHECK AS AT THE STEP (B): a deed of a judged class is not
// called unless j says that its judge let it go on. Every way to this call must hand it over; its zero value says that
// nothing was asked, and ends the deed.
func (k *Core) carryRest(own *ownRules, from, name, verb string, f ontolink.Frame, t ontolink.Ticket, j Judged) (o ontolink.Outcome, text string, err error) {
	deed := func(status, reason string) ontolink.Outcome {
		return ontolink.Outcome{Status: status, Reason: reason, Deed: t.Deed, Class: t.Class}
	}
	settle := func(status string) {
		var e error
		k.hold(func() { e = k.gate.L.Done(t, ontolink.Outcome{Status: status}) })
		if e != nil {
			k.Log.Diagnostic(k.Cfg.Now(), "core", "package deed", e.Error())
		}
	}
	if !t.Read && !k.judgedAtCall(t.Class, j) {
		settle("declined")
		k.packageLog("judged", map[string]any{"plugin": name, "verb": verb, "deed": t.Deed, "class": t.Class, "judge": j.By,
			"went": false, "why": "not_judged"})
		return deed("declined", "not_judged"), "", nil
	}
	cmd := own.p.Bridge.Offers[verb].Cmd
	if t.Read {
		cmd = own.p.Bridge.Own[verb].Cmd
	}
	ok, why, err := k.itsRules(own, name, verb, cmd, f)
	if err != nil {
		settle("failed")
		return deed("failed", "its_rules"), "", err
	}
	if !ok {
		settle("declined")
		k.packageLog("its-rules", map[string]any{"plugin": name, "verb": verb, "went": false, "why": why})
		return deed("declined", "refused"), why, nil // why: the plugin's own sentence, for the person (packageWords)
	}
	ctx, cancel := context.WithTimeout(context.Background(), CarryWait)
	defer cancel()
	c, err := callDelegate(ctx, own.carry, verb, f)
	if err == nil && c.Status != "sent" && c.Status != "confirmed" && c.Status != "failed" {
		err = fmt.Errorf("its delegate said %q, which is no outcome", c.Status)
	}
	if err != nil { // not known: never as done and never as undone
		k.packageLog("carry", map[string]any{"plugin": name, "verb": verb, "status": "unknown", "error": err.Error()})
		if c.Later == nil { // and nothing will say: her link closes its ticket as not known (the fourth end)
			settle("unknown")
		} else {
			settle("sent")
			k.settleLater(own, from, name, verb, t, c.Later)
		}
		return deed("sent", "unknown"), "", nil
	}
	k.packageLog("carry", map[string]any{"plugin": name, "verb": verb, "status": c.Status, "text": c.Text})
	c = k.soon(name, verb, c)
	settle(c.Status)
	switch c.Status {
	case "sent":
		k.settleLater(own, from, name, verb, t, c.Later)
	case "confirmed":
		k.notedBy(own, name, t, true)
		k.calledBy(from, t, c.Text)
	}
	return deed(c.Status, ""), c.Text, nil
}

// soon: what became of a deed that its plugin only took, when the plugin says so within her wait (Config.SentWait).
//
// A plugin that confirms a deed by its state (a zone's temperature asked of the car, a station tuned) answers "sent"
// and knows the end a moment later. Without a wait she was ALWAYS answered "asked for, not yet seen to have
// happened", also when the car confirmed in half a second, and her model said it as done all the same (ivx-image,
// 25 December 2026: "Make it warmer": "I've set" in 3 of 4, against "Do not say that it is done"). With it the usual
// case is told as what it is: done, or that it did not work; only a deed that takes longer is "asked for", and its
// end is told later as before.
//
// → c as it stands now: confirmed or failed when that came within the wait (then nothing is left to tell later, and
// the end's Late is not called); else c as it was. Closed within the wait with nothing given, or given no outcome:
// that is the later telling's to say, and it is handed on as it came.
func (k *Core) soon(name, verb string, c Carried) Carried {
	if c.Status != "sent" || c.Later == nil || k.Cfg.SentWait <= 0 {
		return c
	}
	began := time.Now()
	wait := time.NewTimer(k.Cfg.SentWait)
	defer wait.Stop()
	select {
	case end, known := <-c.Later:
		if known && (end.Status == "confirmed" || end.Status == "failed") {
			k.packageLog("carry-soon", map[string]any{"plugin": name, "verb": verb, "status": end.Status, "text": end.Text,
				"after_ms": time.Since(began).Milliseconds()})
			return Carried{Status: end.Status, Text: firstNonEmpty(end.Text, c.Text)}
		}
		// not her answer: it is the later telling's, as it came (closed with nothing given: never known)
		again := make(chan Carried, 1)
		if known {
			again <- end
		}
		close(again)
		c.Later = again
	case <-wait.C:
	}
	return c
}

// settleLater: her director hears what became of a deed that was only sent, when its delegate knows. A plugin taken
// away meanwhile took its tickets with it: then there is nothing to settle, and the link says so in her log.
//
// own.call is held here by whoever called (carryRest), and taken again when the end is known: a deed's crossing and
// the telling of what the plugin's state says (pkgoing.go) are never at once, so that nothing is noted twice.
func (k *Core) settleLater(own *ownRules, from, name, verb string, t ontolink.Ticket, later <-chan Carried) {
	if later == nil {
		return
	}
	own.sent(1)
	go func() {
		c, known := <-later
		if known && c.Late != nil { // before own.call: a word to the person, nothing of the deed's crossing
			c.Late()
		}
		own.call.Lock()
		defer own.call.Unlock()
		defer k.toldGoing(own, name) // what its state said meanwhile waited for this
		defer own.sent(-1)
		var err error
		switch {
		case known && c.Status == "confirmed":
			k.hold(func() { err = k.gate.L.Confirmed(t) })
			k.notedBy(own, name, t, false)
			k.calledBy(from, t, c.Text)
		case known && c.Status == "failed":
			k.hold(func() { err = k.gate.L.Done(t, ontolink.Outcome{Status: "failed"}) })
		default:
			// Never known: her link closes the ticket as a sent one that no reading will confirm (metis-runtime
			// 60f99ce: nothing is noted, what the request began is left, a person's deed stays theirs to take back).
			// Before, nothing was said and the ticket stayed open until the plugin went (revisor's finding 10f).
			// What goes on of its class is then the plugin's state's word (pkgoing.go).
			c.Status = "unknown"
			k.hold(func() { err = k.gate.L.Done(t, ontolink.Outcome{Status: "unknown"}) })
		}
		k.packageLog("carry-later", map[string]any{"plugin": name, "verb": verb, "status": c.Status, "text": c.Text, "error": errText(err)})
	}()
}

// calledBy: a deed of a plugin's package that a person's own call carried out, confirmed at once or when its port
// settled it: hers to see through, as a home device's deed is (rulesAsking.Done): its receipt written and her rules
// told called(D, K) (memberCalled), so that her member does not carry it again (s-c1be9513 step C, A.3: before, no
// package's deed left a receipt). Not a read, not hers (her proposal, her acting task), and only under the switch.
func (k *Core) calledBy(from string, t ontolink.Ticket, text string) {
	if !t.Read && personsCall(from) && t.Deed != "" && t.Class != "" && k.member() {
		go k.memberCalled(t.Deed, t.Class, metishome.Outcome{Status: "done", Text: text})
	}
}

func callDelegate(ctx context.Context, d Delegate, verb string, f ontolink.Frame) (c Carried, err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("its delegate panicked: %v", e)
		}
	}()
	return d(ctx, verb, f)
}

// itsRules: the plugin's own rules asked about one command, on readings taken now. → whether they let it through,
// and when they refused it, WHY in the plugin's own words: the sentence (its %% line) of the rule of its that
// concluded refused(cmd) in this beat ("" when none did, or the rule has none). The plugin wrote that sentence for a
// person ("That zone is as warm as it can be set."); before, it was dropped here and she could only say that its
// rules "did not take it now" (claudia, 24 December 2026: a zone the car keeps answered "not ready right now").
func (k *Core) itsRules(own *ownRules, name, verb, cmd string, f ontolink.Frame) (ok bool, why string, err error) {
	in := append([]string{"cmd(" + cmd + ")"}, own.p.Readings(verb, f)...) // the readings outside the hold: a call of its plugin
	k.hold(func() {
		k.pk.mu.Lock()
		on := k.pk.loaded[name] == own
		k.pk.mu.Unlock()
		if !on { // taken away meanwhile, its runtime closed
			err = fmt.Errorf("%s was turned off", name)
			return
		}
		fired, st, e := own.p.M.BeatEvents(in...)
		if err = e; err != nil {
			return
		}
		ok = st["done("+cmd+")"] > 0
		if !ok {
			for _, ev := range fired {
				for _, c := range ev.Produce {
					if c.Atom == "refused("+cmd+")" {
						why = strings.TrimSpace(own.p.M.P.Doc(ev.Index).Line)
					}
				}
			}
		}
		_, err = own.p.M.Take(append(in, "done("+cmd+")", "refused("+cmd+")")...)
	})
	return ok, why, err
}

// benchHeld: a test build's hold (Config.HoldClasses): a request for a deed of one of its classes that came with the
// person's words is put to her director as one that came with none. A call that names no reading (her own, a
// routine's) and one that is no request are left as they are.
func (k *Core) benchHeld(said dialoguegate.Said, plugin, what, class string) dialoguegate.Said {
	if class == "" || said.Force != dialoguegate.Request || said.Quote == "" || said.Quote == "none" || !slices.Contains(k.Cfg.HoldClasses, class) {
		return said
	}
	k.Log.Append(k.Cfg.Now(), "sys", "bench_hold", "", "", map[string]any{"plugin": plugin, "what": what, "class": class}, 1)
	said.Quote = "none"
	return said
}
