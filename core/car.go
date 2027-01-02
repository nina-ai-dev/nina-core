package core

import (
	"slices"
	"strings"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// The car's state as her rules name it (nina-narratives ontology/policy/driving, and the cabin domain's car): exactly
// one at a time. Unknown is a state of its own and never parked. The embedder's one table maps its source's states
// (a vehicle service's) to these four.
const (
	CarParked  = "parked"
	CarStarted = "started" // occupied, not moving, ready to drive
	CarDriving = "driving"
	CarUnknown = "state_unknown"
)

// carNow: the state told now, one of the four; anything else its source says is unknown.
func (k *Core) carNow() string { return carWord(k.Cfg.Car()) }

func carWord(s string) string {
	switch s {
	case CarParked, CarStarted, CarDriving:
		return s
	}
	return CarUnknown
}

// carSeen: the state for a question asked now with her director held: no look may wait there (her voice's next call,
// her beat and her log's keeping wait for the same lock).
func (k *Core) carSeen() string {
	if k.Cfg.CarSeen == nil {
		return k.carNow()
	}
	return carWord(k.Cfg.CarSeen())
}

// THE CAR'S STATE GOES WITH EVERY QUESTION her rules are asked in a car, once (whospeaks.go placedDirector, the one
// way to her director): what a state bars (nina-narratives ontology/policy/latch) is barred for a deed as for a held
// question. An asking that has looked already says so, and that look is the one told: CarChanged, a held question,
// a host's Tell with a car(...) of its own. One that is told late, her director having been busy, is told with the
// state of the moment it is told in, and not with the old look.
func (k *Core) carAtom() []string {
	if k.Cfg.Car == nil {
		return nil
	}
	if k.look != "" {
		return k.knownOnly([]string{k.look})
	}
	return k.knownOnly([]string{carIs(k.carSeen())})
}

func carIs(state string) string { return "car(" + state + ")" }

func saysCar(atom string) bool { return strings.HasPrefix(atom, "car(") }

// toldCar: her director is told the car's state with every question (tellsWhoSpeaks).
func (k *Core) toldCar() bool {
	if k.Cfg.Car == nil || k.gate == nil {
		return false
	}
	_, is := k.gate.L.D.(placedDirector)
	return is
}

// tellLooked: tellHeld, in a car on the look that atoms have with them.
func (k *Core) tellLooked(atoms ...string) (out []string, err error) {
	at := slices.IndexFunc(atoms, saysCar)
	if at < 0 || !k.judges() || !k.toldCar() {
		return k.tellHeld(k.gate, atoms...)
	}
	look := atoms[at]
	atoms = slices.DeleteFunc(slices.Clone(atoms), saysCar)
	k.hold(func() {
		k.look = look
		defer func() { k.look = "" }()
		out, err = k.gate.L.Tell(ontolink.Frame{}, atoms...)
	})
	return out, err
}

// carSource: the name of the car's state's source for her log; one that is not named is said to be so.
func (k *Core) carSource() string {
	if k.Cfg.CarSource == "" {
		return "unnamed"
	}
	return k.Cfg.CarSource
}

// carAtoms: with a held question, what her rules are told of the car and asked: how may it be put now. Nothing
// outside a car. Each call is one look at the car's state. from: where the turn behind the question came from
// (whospeaks.go).
func (k *Core) carAtoms(from string) []string {
	if k.Cfg.Car == nil {
		return nil
	}
	return k.carAtomsOf(k.carNow(), from)
}

func (k *Core) carAtomsOf(car, from string) []string {
	return append([]string{carIs(car), "question_due"}, k.askerPlace(from)...)
}

// putAs keeps what her rules said of the manner: a card goes on her screens only on their ask_shown. Said to be
// spoken, or nothing said (her composition has no such rule, or the car's state was not taken): no card.
func (k *Core) putAs(out []string) {
	if k.Cfg.Car == nil {
		return
	}
	shown := slices.Contains(out, "ask_shown")
	k.confirm.mu.Lock()
	k.confirm.unshown = !shown
	k.confirm.mu.Unlock()
}

// questionsShown: may her open questions be on her screens now. Outside a car, always. (Call with confirm.mu held.)
func (k *Core) questionsShown() bool { return k.Cfg.Car == nil || !k.confirm.unshown }

// CarChanged: the embedder says the car's state moved. Her rules are asked again how an open question is put, and
// her screens follow: a card open while parked leaves them on the road and comes back when the car stands. Who may
// answer it does not change with the car, and it can still be answered in words.
func (k *Core) CarChanged() {
	if k.Cfg.Car == nil {
		return
	}
	// ONE LOOK: the state her rules are told is the state her log says. Its source is live (a vehicle service asked
	// at the moment of need): a second look may read another state than the one that was judged.
	car := k.carNow()
	out, err := k.tellSecurity(k.carAtomsOf(car, dialoguegate.FromUnknown)...) // the car moved: nobody spoke
	if err != nil {
		out = nil
	}
	k.putAs(out)
	if k.Log != nil {
		k.Log.Append(k.Cfg.Now(), "confirm", "car", "", "", map[string]any{"car": car, "source": k.carSource(), "concluded": out, "error": errText(err)}, 1)
	}
	k.publishConfirms()
	k.carLater()
}

// owedWait: how long she waits for a busy director to be told what it is owed before she asks it again how her
// questions are put. It routes for a beat or a few (her first beats after a start), not for long.
var owedWait = 6 * time.Second

// carLater: her rules were busy when they were asked how an open question is put. The telling is then owed to them
// and told late, and what they conclude of it is read by nobody: the question stayed off her screens although the
// car stands, until the car's state moved. So they are asked again when nothing is owed any more (CarChanged: one
// look at the car, her screens follow). Asked once more at most per wait; given up after owedWait.
func (k *Core) carLater() {
	if k.Cfg.Car == nil || k.gate == nil || k.gate.L.Owed() == 0 {
		return
	}
	k.confirm.mu.Lock()
	going := k.confirm.again
	k.confirm.again = true
	k.confirm.mu.Unlock()
	if going {
		return
	}
	go func() {
		free := false
		for end := time.Now().Add(owedWait); !free && time.Now().Before(end); {
			time.Sleep(busyPause)
			free = k.gate.L.Owed() == 0
		}
		k.confirm.mu.Lock()
		k.confirm.again = false
		k.confirm.mu.Unlock()
		if free {
			k.CarChanged()
		}
	}()
}
