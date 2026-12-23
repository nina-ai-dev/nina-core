package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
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
type Carried struct {
	Status, Text string
	Later        <-chan Carried
}

// Delegate makes the call of a verb its rules let through. An error is an outcome not known: the call may have
// arrived, and it is never made again for her.
type Delegate func(ctx context.Context, verb string, f ontolink.Frame) (Carried, error)

// carryOut: a person's call of a package with a delegate. → as the link's Person.
func (k *Core) carryOut(own *ownRules, role, name, verb string, f ontolink.Frame) (o ontolink.Outcome, text string, err error) {
	own.call.Lock() // one at a time: its readings, its rules and its call are one deed's
	defer own.call.Unlock()
	var t ontolink.Ticket
	k.hold(func() { t, o, err = k.gate.L.Ask(role, name, verb, f) })
	if errors.Is(err, ontolink.ErrDirectorFailed) || errors.Is(err, ontolink.ErrDirectorBusy) {
		return o, "", nil
	}
	if err != nil || o.Status != "admitted" {
		return o, "", err
	}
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
	cmd := own.p.Bridge.Offers[verb].Cmd
	if t.Read {
		cmd = own.p.Bridge.Own[verb].Cmd
	}
	ok, err := k.itsRules(own, name, verb, cmd, f)
	if err != nil {
		settle("failed")
		return deed("failed", "its_rules"), "", err
	}
	if !ok {
		settle("declined")
		return deed("declined", "refused"), "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), CarryWait)
	defer cancel()
	c, err := callDelegate(ctx, own.carry, verb, f)
	if err == nil && c.Status != "sent" && c.Status != "confirmed" && c.Status != "failed" {
		err = fmt.Errorf("its delegate said %q, which is no outcome", c.Status)
	}
	if err != nil { // not known: noted as sent, never as done and never as undone
		k.packageLog("carry", map[string]any{"plugin": name, "verb": verb, "status": "unknown", "error": err.Error()})
		settle("sent")
		k.settleLater(name, verb, t, c.Later)
		return deed("sent", "unknown"), "", nil
	}
	k.packageLog("carry", map[string]any{"plugin": name, "verb": verb, "status": c.Status, "text": c.Text})
	settle(c.Status)
	if c.Status == "sent" {
		k.settleLater(name, verb, t, c.Later)
	}
	return deed(c.Status, ""), c.Text, nil
}

// settleLater: her director hears what became of a deed that was only sent, when its delegate knows. A plugin taken
// away meanwhile took its tickets with it: then there is nothing to settle, and the link says so in her log.
func (k *Core) settleLater(name, verb string, t ontolink.Ticket, later <-chan Carried) {
	if later == nil {
		return
	}
	go func() {
		c, known := <-later
		var err error
		switch {
		case known && c.Status == "confirmed":
			k.hold(func() { err = k.gate.L.Confirmed(t) })
		case known && c.Status == "failed":
			k.hold(func() { err = k.gate.L.Done(t, ontolink.Outcome{Status: "failed"}) })
		default:
			c.Status = "unknown"
		}
		k.packageLog("carry-later", map[string]any{"plugin": name, "verb": verb, "status": c.Status, "text": c.Text, "error": errText(err)})
	}()
}

func callDelegate(ctx context.Context, d Delegate, verb string, f ontolink.Frame) (c Carried, err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("its delegate panicked: %v", e)
		}
	}()
	return d(ctx, verb, f)
}

// itsRules: the plugin's own rules asked about one command, on readings taken now. → whether they let it through.
func (k *Core) itsRules(own *ownRules, name, verb, cmd string, f ontolink.Frame) (ok bool, err error) {
	in := append([]string{"cmd(" + cmd + ")"}, own.p.Readings(verb, f)...) // the readings outside the hold: a call of its plugin
	k.hold(func() {
		k.pk.mu.Lock()
		on := k.pk.loaded[name] == own
		k.pk.mu.Unlock()
		if !on { // taken away meanwhile, its runtime closed
			err = fmt.Errorf("%s was turned off", name)
			return
		}
		var st map[string]int
		if _, st, err = own.p.M.Beat(in...); err != nil {
			return
		}
		ok = st["done("+cmd+")"] > 0
		_, err = own.p.M.Take(append(in, "done("+cmd+")", "refused("+cmd+")")...)
	})
	return ok, err
}
