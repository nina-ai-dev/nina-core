package core

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// WHO SPEAKS, IN A CAR: with every asking her director is told exactly one of three readings (nina-narratives
// ontology/policy/driving): the voice came from the wheel's place, from elsewhere, or its place is not known. Her
// rules give the driver alone what only a driver may say (a pace, a lane, a way); an unknown voice is never taken for
// the driver's. It says where one voice came from and nothing of who anybody is: no role, no name and no seat is read
// from it, or from a seat for it (seats.go is another matter and is left as it was).
//
// The word comes with the turn (dialoguegate From) and goes with its call, to the question her link asks. What no
// voice of a turn is behind (a press, a typed line, a task, a routine, her own idea) is unknown. Outside a car
// (Config.Car nil) none of the three is told. It is written nowhere by this code but with the question's other atoms,
// where those are written.

var askerPlaces = map[string]string{
	dialoguegate.FromWheel:     "asker_drives",
	dialoguegate.FromElsewhere: "asker_rides",
	dialoguegate.FromUnknown:   "asker_unplaced",
}

// askerPlace: the one reading for a turn from there: none outside a car, nor where her image does not know it.
func (k *Core) askerPlace(from string) []string {
	if k.Cfg.Car == nil {
		return nil
	}
	a, ok := askerPlaces[from]
	if !ok {
		a = askerPlaces[dialoguegate.FromUnknown]
	}
	return k.knownOnly([]string{a})
}

// askedFrom: hold, for a question on a turn that came from there.
func (k *Core) askedFrom(from string, f func()) {
	k.hold(func() {
		k.place, k.turned = from, "" // what turned an earlier asking away is no reason for this one
		defer func() { k.place = "" }()
		f()
	})
}

// placedDirector is her link's director in a car: to every question it adds the car's state (car.go carAtom), and to
// one that says who asks, where they spoke from, each unless the question says so itself (Held, TellAsked). What was
// added is not handed back as something she concluded.
type placedDirector struct {
	k     *Core
	inner ontolink.Director
}

// tellsWhoSpeaks puts it in front of her director (her link's, just made): a home's in a car alone, so that in
// a home there is none of it; her own with no home always, which tells nothing until she is said to be in a car.
func (k *Core) tellsWhoSpeaks() {
	if k.gate != nil && (k.Cfg.Car != nil || k.own != nil) {
		k.hold(func() { k.gate.L.D = placedDirector{k, k.gate.L.D} })
	}
}

func (d placedDirector) Question(atoms ...string) ([]string, error) {
	out, _, err := d.QuestionFired(atoms...)
	return out, err
}

func (d placedDirector) QuestionFired(atoms ...string) (out []string, fired []ontolink.Fired, err error) {
	var added []string
	asking := slices.ContainsFunc(atoms, asks)
	if !slices.ContainsFunc(atoms, saysCar) {
		added = d.k.carAtom() // the car's state, with whatever is asked (car.go)
	}
	if asking && !slices.ContainsFunc(atoms, placesAsker) {
		added = append(added, d.k.askerPlace(d.k.place)...)
	}
	atoms = append(slices.Clone(atoms), added...)
	if fd, ok := d.inner.(ontolink.FiredDirector); ok {
		out, fired, err = fd.QuestionFired(atoms...)
	} else {
		out, err = d.inner.Question(atoms...)
	}
	if asking {
		d.k.turned = turnedAway(fired)
	}
	if d.k.Cfg.Car != nil && d.k.Cfg.Concluded != nil {
		for _, x := range fired {
			d.k.Cfg.Concluded(slices.Clone(x.Produce), sentenceOf(x))
		}
	}
	if len(added) > 0 {
		out = slices.DeleteFunc(slices.Clone(out), func(a string) bool { return slices.Contains(added, a) })
	}
	return out, fired, err
}

// unwrittenDirector is the innermost of a car's: it adds the host's readings that no log may have (Config.TurnReadings),
// beneath her kept memory, which writes each question with all it was told, and beneath her link; the row her runtime
// writes of the question has them taken out (written). A question asked again
// at a start is told them as they are then, where they are not known yet. Only what her rules know is told, and none of
// it is handed back. It stands under a home's rules alone: a core without one writes down the ground rules it fired.
type unwrittenDirector struct {
	k     *Core
	inner ontolink.Director
}

// tellsUnwritten puts it in front of her director, before anything is kept.
func (k *Core) tellsUnwritten() {
	if k.gate != nil && k.Cfg.Car != nil && k.Cfg.TurnReadings != nil {
		k.hold(func() { k.gate.L.D = unwrittenDirector{k, k.gate.L.D} })
	}
}

func (d unwrittenDirector) Question(atoms ...string) ([]string, error) {
	out, _, err := d.QuestionFired(atoms...)
	return out, err
}

func (d unwrittenDirector) QuestionFired(atoms ...string) (out []string, fired []ontolink.Fired, err error) {
	added := d.k.knownOnly(d.k.Cfg.TurnReadings(whereAsked(atoms, d.k.place), slices.ContainsFunc(atoms, asks)))
	atoms = append(slices.Clone(atoms), added...)
	d.k.unwritten = added
	defer func() { d.k.unwritten = nil }()
	if fd, ok := d.inner.(ontolink.FiredDirector); ok {
		out, fired, err = fd.QuestionFired(atoms...)
	} else {
		out, err = d.inner.Question(atoms...)
	}
	return d.k.written(out), fired, err
}

// written: a question's atoms without those no log may have. Her director is held.
func (k *Core) written(atoms []string) []string {
	return slices.DeleteFunc(slices.Clone(atoms), func(a string) bool { return slices.Contains(k.unwritten, a) })
}

// whereAsked: where a question's voice came from: the reading it brings itself (Held, TellAsked), else the turn's.
func whereAsked(atoms []string, from string) string {
	for word, a := range askerPlaces {
		if slices.Contains(atoms, a) {
			return word
		}
	}
	if from == "" {
		return dialoguegate.FromUnknown
	}
	return from
}

// sentenceOf: a fired rule's own sentence for a person, its slots bound; one in brackets is none.
func sentenceOf(x ontolink.Fired) string {
	s := strings.TrimSpace(x.Line)
	if strings.HasPrefix(s, "(") {
		return ""
	}
	return s
}

// turnedAway: the sentence of the rule that turned the asking away, its slots bound ("" none, or one in brackets,
// which is no word to a person). Her link keeps it for a doubt alone (ontolink Outcome.Said).
func turnedAway(fired []ontolink.Fired) string {
	for _, x := range fired {
		if slices.ContainsFunc(x.Produce, func(p string) bool { return strings.HasPrefix(p, "turned_away(") }) {
			if s := sentenceOf(x); s != "" {
				return s
			}
		}
	}
	return ""
}

// whyNot: o, an asking's outcome just now, with the sentence of the rule that turned it away (her director held).
func (k *Core) whyNot(o ontolink.Outcome) ontolink.Outcome {
	if k.Cfg.Car != nil && o.Status == "declined" && o.Reason == "not_allowed" && o.Said == "" {
		o.Said = k.turned
	}
	return o
}

// asks: the atom that makes a question an asking (ontolink's Ask and AskAll give it).
func asks(atom string) bool { return strings.HasPrefix(atom, "asker(") }

func placesAsker(atom string) bool {
	for _, a := range askerPlaces {
		if a == atom {
			return true
		}
	}
	return false
}

// placeKey carries the word with a call of one of her own cards to the gate of her home's service, which is given the
// call and no context, as the turn's force and quote go. Only placed writes it, for the service alone, and the gate
// takes it off: no row of her log that has a call's arguments has it.
const placeKey = "spoken_from"

// unplaced: args without a key of that name that came with the call (her model's): never let through.
func unplaced(args map[string]any) map[string]any {
	if _, has := args[placeKey]; !has {
		return args
	}
	args = maps.Clone(args)
	delete(args, placeKey)
	return args
}

// placed: args as her home's service is given them: in a car with the word, where there is one to say.
func (k *Core) placed(ctx context.Context, args map[string]any) map[string]any {
	args = unplaced(args)
	if from := dialoguegate.From(ctx); k.Cfg.Car != nil && from != dialoguegate.FromUnknown {
		if args = maps.Clone(args); args == nil {
			args = map[string]any{}
		}
		args[placeKey] = from
	}
	return args
}

// placeIn takes the word off a call's arguments (the service's own copy; its lock is held).
func placeIn(args map[string]any) string {
	from, _ := args[placeKey].(string)
	delete(args, placeKey)
	return from
}

// placeAgain: her director was busy, and the service asks with the same arguments later.
func placeAgain(args map[string]any, from string) {
	if args != nil && from != "" {
		args[placeKey] = from
	}
}

// TellAsked tells her director what a person's turn asked of her that is no deed of a tool's (in a car: a wish of the
// driving, driving_wish(M); that it is left, unwish(M); a fault's warning put off, fault_defer_me(P)): Tell, with who
// asks, and in a car where they spoke from. ctx: the turn's call's, as the dialogue gate gives it. One turn is one
// question. Told late, her director having been busy, it still says from where it was asked.
func (k *Core) TellAsked(ctx context.Context, atoms ...string) ([]string, error) {
	role, _ := k.asksFrom()
	atoms = append(slices.Clone(atoms), fmt.Sprintf("asker(%s)", role))
	return k.Tell(append(atoms, k.askerPlace(dialoguegate.From(ctx))...)...)
}
