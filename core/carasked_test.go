package core

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// cars: what each question says of the car ("" nothing, "a b" two).
func cars(asked [][]string) (out []string) {
	for _, q := range asked {
		out = append(out, strings.Join(slices.DeleteFunc(slices.Clone(q), func(a string) bool { return !saysCar(a) }), " "))
	}
	return out
}

func only(got []string, want string) bool {
	return len(got) > 0 && !slices.ContainsFunc(got, func(s string) bool { return s != want })
}

// EVERY QUESTION TO HER RULES IN A CAR SAYS HOW THE CAR STANDS, ONCE, whichever way it comes, and asks nobody who may
// keep it waiting while her director is held (Car): it is told what the source last said (CarSeen). An asking that
// has looked itself is told with its own look and no second one.
func TestInACarEveryQuestionSaysHowItStandsOnce(t *testing.T) {
	// The rig warms her rules up with a held question. Put while they are busy with her start, it is asked again on a
	// goroutine when they are free (carLater), with a look of its own, which it may have; here it would come into the
	// middle of another way. Not asked again in this test.
	defer func(d time.Duration) { owedWait = d }(owedWait)
	owedWait = 0
	r := carRig(t, CarDriving)
	looks, state := 0, CarDriving
	r.k.Cfg.Car = func() string { looks++; return CarStarted }
	r.k.Cfg.CarSeen = func() string { return state }
	heard, busy := overhearBusy(r.k)
	ctx := spokenFrom(dialoguegate.FromWheel)
	for name, way := range map[string]func(){
		"a deed": func() { r.k.JudgeDeedIn(ctx, "web-radio", "radio", "begin", "music", dialoguegate.SaidOf(ctx)) },
		"her own idea": func() {
			r.k.JudgeDeedIn(context.WithValue(context.Background(), herOwnTask{}, true), "web-radio", "radio", "begin", "music", dialoguegate.Said{})
		},
		"her own card": func() {
			r.k.Call(metishome.WithRole(ctx, FromVoice), "home_timers", map[string]any{"intent": "SET", "minutes": 5})
		},
		"a routine's step": func() {
			r.k.Call(metishome.WithRole(context.Background(), FromStanding), "home_timers", map[string]any{"intent": "SET", "minutes": 6, "routine": "x"})
		},
		"a host's occasion": func() { r.k.Tell("question_due") },
		"her loop's":        func() { tellHer(t, r, "question_due") },
		"an answer": func() {
			r.k.confirm.mu.Lock()
			r.k.confirm.open = []*asking{{Held: Held{ID: "a", Demander: "plugin", Deed: "open", Class: "opening", Answer: func(string) (string, error) { return "", nil }}, at: r.k.Cfg.Now()}}
			r.k.confirm.mu.Unlock()
			r.k.ConfirmFrom(ViaRoom, "no")
		},
	} {
		for _, state = range []string{CarDriving, CarParked, "a word of its own"} {
			want := carIs(carWord(state))
			heard()
			looks = 0
			way()
			if got := cars(heard()); !only(got, want) || looks != 0 {
				t.Errorf("%s: her rules were told %q, want %s with each question; %d looks that may wait, want none", name, got, want, looks)
			}
		}
	}
	// those that look themselves: one look, and that one is told
	state = CarDriving
	for name, way := range map[string]func(){
		"the car moved": r.k.CarChanged,
		"a held question": func() {
			r.k.HoldForConfirmation(Held{ID: "h", Demander: "plugin", Plugin: "car", Tool: "car_do", Deed: "open", Class: "opening", What: "open it",
				Answer: func(string) (string, error) { return "", nil }})
		},
	} {
		heard()
		looks = 0
		way()
		if got := cars(heard()); !slices.Equal(got, []string{carIs(CarStarted)}) || looks != 1 {
			t.Errorf("%s: %q with %d looks, want its own one", name, got, looks)
		}
	}
	heard()
	r.k.Tell("car(parked)", "question_due")
	if got := cars(heard()); !slices.Equal(got, []string{"car(parked)"}) {
		t.Errorf("a host's Tell with its own look: %q", got)
	}
	// told late, it is told with how the car stands then
	*busy = 1
	r.k.Tell("car(parked)", "question_due")
	if got := heard(); len(got) != 0 || r.k.gate.L.Owed() != 1 {
		t.Fatalf("CONTROL: her director was busy: asked %v, owed %d", got, r.k.gate.L.Owed())
	}
	r.k.JudgeDeedIn(ctx, "web-radio", "radio", "begin", "music", dialoguegate.SaidOf(ctx))
	if got := cars(heard()); len(got) < 2 || !only(got, carIs(CarDriving)) {
		t.Errorf("told late: %q, want the state now with each", got)
	}
}

// stepsOnce concludes that one more step is wanted, once.
type stepsOnce struct{ asked *[][]string }

func (s stepsOnce) Question(atoms ...string) ([]string, error) {
	*s.asked = append(*s.asked, slices.Clone(atoms))
	if len(*s.asked) == 1 {
		return []string{stepWanted}, nil
	}
	return nil, nil
}

// A question's further step is the same question: it has the same look of the car.
func TestAQuestionsNextStepHasTheSameLook(t *testing.T) {
	rigRoot = carCatalog(t)
	rigConfig = func(c *Config) { c.Car, c.RulesKeep = func() string { return CarParked }, true }
	defer func() { rigRoot, rigConfig = "", nil }()
	r := newRig(t, tasks.Mechanisms{})
	state := CarDriving
	r.k.Home.Hold(func() { // not her rules' own: a director that wants a step
		var asked [][]string
		r.k.Cfg.CarSeen = func() string { defer func() { state = CarParked }(); return state }
		d := placedDirector{r.k, keptDirector{r.k, stepsOnce{&asked}}}
		if _, err := d.Question("question_due"); err != nil {
			t.Fatal(err)
		}
		r.k.Cfg.CarSeen = nil
		if got := cars(asked); !slices.Equal(got, []string{"car(driving)", "car(driving)"}) || !slices.Contains(asked[1], nextStep) {
			t.Errorf("asked %v", asked)
		}
	})
}

// WHAT THE CAR'S STATE BARS IS BARRED FOR A DEED, and she is told why in the rule's own sentence: her real rules
// (policy/latch). CONTROL: the car parked, the same deed is not turned away; the sentence is of this asking alone.
func TestWhatTheCarsStateBarsIsBarredForADeed(t *testing.T) {
	r := carRig(t, CarParked)
	state := CarParked
	r.k.Cfg.CarSeen = func() string { return state }
	ctx := spokenFrom(dialoguegate.FromWheel)
	ask := func() string {
		done, why := r.k.JudgeDeedIn(ctx, "cabin", "cabin_open_door", "open", "door", dialoguegate.SaidOf(ctx))
		if done != nil {
			done(false)
			return ""
		}
		return why
	}
	for _, c := range []struct {
		state string
		goes  bool
	}{{CarParked, true}, {CarStarted, false}, {CarDriving, false}, {CarUnknown, false}, {CarParked, true}} {
		state = c.state
		why := ask()
		if (why == "") != c.goes {
			t.Errorf("a door, the car %s: %q, want it to go: %v", state, why, c.goes)
		}
		if !c.goes && (!strings.Contains(why, "from here") || strings.Contains(why, "not_allowed")) {
			t.Errorf("a door, the car %s: her words have no reason: %q", state, why)
		}
	}
	state = CarDriving
	ask()
	o := ontolink.Outcome{Status: "declined", Reason: "not_allowed"}
	r.k.askedFrom("", func() { o = r.k.whyNot(o) })
	if o.Said != "" {
		t.Errorf("an asking no rule was asked about has an earlier one's reason: %q", o.Said)
	}
}

// A package's deed turned away is told in the rule's sentence where there is one; without it, as before.
func TestAPackagesDeedTurnedAwayIsToldWhy(t *testing.T) {
	o := ontolink.Outcome{Status: "declined", Reason: "not_allowed", Deed: "open", Class: "door", Said: "The car must be parked."}
	if _, got := packageWords("cabin", "CABIN_OPEN", o, "", nil); got != "Not done: The car must be parked. Say so; do not try another way." {
		t.Error(got)
	}
	o.Said = ""
	if _, got := packageWords("cabin", "CABIN_OPEN", o, "", nil); !strings.Contains(got, "declined by her rules (not_allowed)") {
		t.Error(got)
	}
}
