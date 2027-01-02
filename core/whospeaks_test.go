package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// heardBy is her director with every question written down as it reaches it.
type heardBy struct {
	ontolink.Director
	mu    *sync.Mutex
	asked *[][]string
	busy  *int // how many questions from now on find her busy
}

func (h heardBy) Question(atoms ...string) ([]string, error) {
	out, _, err := h.QuestionFired(atoms...)
	return out, err
}

func (h heardBy) QuestionFired(atoms ...string) ([]string, []ontolink.Fired, error) {
	h.mu.Lock()
	if *h.busy > 0 {
		*h.busy--
		h.mu.Unlock()
		return nil, nil, ontolink.ErrDirectorBusy
	}
	*h.asked = append(*h.asked, slices.Clone(atoms))
	h.mu.Unlock()
	return h.Director.(ontolink.FiredDirector).QuestionFired(atoms...)
}

// overhear: what her director is asked from now on, as a function that gives it and forgets it.
func overhear(k *Core) func() [][]string { f, _ := overhearBusy(k); return f }

func overhearBusy(k *Core) (func() [][]string, *int) {
	h := heardBy{mu: &sync.Mutex{}, asked: &[][]string{}, busy: new(int)}
	k.hold(func() {
		if d, ok := k.gate.L.D.(placedDirector); ok {
			h.Director, d.inner = d.inner, nil
			d.inner = h
			k.gate.L.D = d
			return
		}
		h.Director = k.gate.L.D
		k.gate.L.D = h
	})
	return func() [][]string {
		h.mu.Lock()
		defer h.mu.Unlock()
		out := *h.asked
		*h.asked = nil
		return out
	}, h.busy
}

// places: of the questions that say who asks or how to put one, the places told with each ("" none, "a b" two).
func places(asked [][]string) (out []string) {
	for _, q := range asked {
		if slices.ContainsFunc(q, asks) || slices.Contains(q, "question_due") {
			out = append(out, strings.Join(slices.DeleteFunc(slices.Clone(q), func(a string) bool { return !placesAsker(a) }), " "))
		}
	}
	return out
}

// carRig: her rules in a car, in that state, over the car's real director. The rig warms her rules up with a held
// question. Put while they are busy with her start, it is asked again on a goroutine when they are free (carLater), with
// a look of its own and from no place; that may be, but in these tests it would come into the middle of another asking.
// So it is not asked again here.
func carRig(t *testing.T, state string) *rig {
	t.Helper()
	wait := owedWait
	owedWait = 0
	t.Cleanup(func() { owedWait = wait })
	rigRoot = carCatalog(t)
	rigConfig = func(c *Config) { c.Car, c.CarSource = func() string { return state }, "fixture" }
	defer func() { rigRoot, rigConfig = "", nil }()
	r := newRig(t, tasks.Mechanisms{})
	answering(t, r)
	return r
}

func spokenFrom(from string) context.Context {
	return dialoguegate.WithQuote(dialoguegate.WithForce(dialoguegate.WithFrom(context.Background(), from), dialoguegate.Request), dialoguegate.QuoteHeard)
}

// IN A CAR EXACTLY ONE OF THE THREE IS TOLD WITH EVERY ASKING, by whichever way it comes: a plugin's tool, one of her
// own cards, a held question, what a person asked that is no deed. The call's own place, and unknown where no voice
// says one.
func TestInACarEveryAskingSaysWhereItCameFrom(t *testing.T) {
	r := carRig(t, CarDriving)
	heard := overhear(r.k)
	ways := map[string]func(context.Context){
		"a tool's deed": func(ctx context.Context) {
			if done, why := r.k.JudgeDeedIn(ctx, "web-radio", "radio", "begin", "music", dialoguegate.SaidOf(ctx)); done != nil {
				done(true)
			} else {
				t.Fatalf("not admitted: %s", why)
			}
		},
		"her own card": func(ctx context.Context) {
			for _, h := range r.k.HomeTools() {
				if h.Name == "home_timers" { // the word named by her model is not taken
					h.Call(ctx, map[string]any{"intent": "SET", "minutes": 5, placeKey: dialoguegate.FromWheel})
				}
			}
		},
		"a held question": func(ctx context.Context) {
			r.k.HoldForConfirmation(Held{ID: "h-" + dialoguegate.From(ctx), Demander: "plugin", Plugin: "car", Tool: "car_do", Deed: "open", Class: "opening",
				What: "open the opening", From: dialoguegate.From(ctx), Answer: func(string) (string, error) { return "", nil }})
			r.k.ConfirmFrom(ViaRoom, "no")
		},
		"no tool's deed": func(ctx context.Context) {
			if _, err := r.k.TellAsked(ctx, "driving_wish(lower,driving_pace)", "helm(assisted)"); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, way := range ways {
		for from, want := range map[string]context.Context{
			"asker_drives": spokenFrom(dialoguegate.FromWheel), "asker_rides": spokenFrom(dialoguegate.FromElsewhere),
			"asker_unplaced": spokenFrom(dialoguegate.FromUnknown)} {
			heard()
			way(want)
			if got := places(heard()); len(got) == 0 || slices.ContainsFunc(got, func(s string) bool { return s != from }) {
				t.Errorf("%s: her director was told %q, want %s with each asking", name, got, from)
			}
		}
		heard()
		way(context.Background()) // no turn: a press, a typed line, a task
		if got := places(heard()); len(got) == 0 || slices.ContainsFunc(got, func(s string) bool { return s != "asker_unplaced" }) {
			t.Errorf("%s, no turn behind it: %q", name, got)
		}
	}
	heard()
	r.k.CarChanged() // nobody spoke
	if got := places(heard()); len(got) != 1 || got[0] != "asker_unplaced" {
		t.Errorf("the car moved: %q", got)
	}
	// the word goes no further than her director: no call's arguments in her log have it
	_ = r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if strings.Contains(string(e.Data), placeKey) {
			t.Errorf("her log (%s %s): %s", e.Stream, e.Kind, e.Data)
		}
		return nil
	})
}

// A WISH OF THE DRIVING is passed on from the wheel alone, and anybody else's is left for the driver to say; a fault's
// warning is put off for this drive by the driver alone. Her real rules (policy/helm, policy/faults).
func TestOnlyTheWheelsWishOfTheDrivingIsPassedOn(t *testing.T) {
	r := carRig(t, CarDriving)
	for _, c := range []struct {
		from   string
		passed bool
	}{{dialoguegate.FromElsewhere, false}, {dialoguegate.FromUnknown, false}, {dialoguegate.FromWheel, true}} {
		out, err := r.k.TellAsked(spokenFrom(c.from), "driving_wish(lower,driving_pace)", "helm(assisted)")
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(out, "pass_on(lower,driving_pace)"); got != c.passed {
			t.Errorf("a wish from %s: passed on %v, want %v (%v)", c.from, got, c.passed, out)
		}
		if got := slices.Contains(out, "for_the_driver(lower,driving_pace)"); got == c.passed {
			t.Errorf("a wish from %s: left for the driver %v (%v)", c.from, got, out)
		}
	}
	t.Run("a fault left for this drive", func(t *testing.T) {
		for from, left := range map[string]bool{dialoguegate.FromElsewhere: false, dialoguegate.FromUnknown: false, dialoguegate.FromWheel: true} {
			out, err := r.k.TellAsked(spokenFrom(from), "fault_defer_me(braking)", "fault_open(braking,carefully)")
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(out, "fault_later(braking)"); got != left {
				t.Errorf("asked from %s: left for this drive %v, want %v (%v)", from, got, left, out)
			}
		}
	})
}

// AT HOME NOTHING OF IT IS THERE: none of the three is told, whatever a turn says of its place, and nothing stands
// between her link and her director.
func TestAtHomeNobodyIsToldWhereAVoiceCameFrom(t *testing.T) {
	r := newRig(t, tasks.Mechanisms{})
	if r.k.gate == nil {
		t.Skip("no gate")
	}
	if _, is := r.k.gate.L.D.(placedDirector); is {
		t.Fatal("the car's director stands in a home")
	}
	heard := overhear(r.k)
	ctx := spokenFrom(dialoguegate.FromWheel)
	if done, _ := r.k.JudgeDeedIn(ctx, "web-radio", "radio", "begin", "music", dialoguegate.SaidOf(ctx)); done != nil {
		done(true)
	}
	r.k.Call(metishome.WithRole(ctx, FromVoice), "home_timers", map[string]any{"intent": "SET", "minutes": 5})
	r.k.HoldForConfirmation(Held{ID: "h", Demander: "plugin", Plugin: "x", Tool: "y", Deed: "open", Class: "opening", What: "open it",
		From: dialoguegate.FromWheel, Answer: func(string) (string, error) { return "", nil }})
	n := 0
	for _, q := range heard() {
		if slices.ContainsFunc(q, asks) {
			n++
		}
		if slices.ContainsFunc(q, placesAsker) {
			t.Errorf("told at home: %v", q)
		}
		if slices.ContainsFunc(q, saysCar) {
			t.Errorf("a car at home: %v", q)
		}
	}
	if n < 2 {
		t.Fatalf("CONTROL: %d askings heard, want the deed's and the card's", n)
	}
}

// Her director with no home (a car whose rules came as an image alone) is told it too, and an image that does not know
// the three is told none, and still answers.
func TestADirectorWithNoHomeIsToldWhereAVoiceCameFrom(t *testing.T) {
	root := carCatalog(t)
	images, _ := filepath.Glob(filepath.Join(root, "domains", "build", "*.image.v-*"))
	old, _ := filepath.Glob("../testdata/catalog/domains/build/home.image.v-*")
	for name, c := range map[string]struct {
		images []string
		want   string
	}{"the car's": {images, "asker_drives"}, "one that does not know it": {old, ""}} {
		if len(c.images) != 1 {
			t.Fatalf("%s: %v", name, c.images)
		}
		k := noHome(t, false)
		k.Cfg.Car = func() string { return CarParked }
		onto := ontologyDir(t)
		if o := filepath.Join(root, "domains", "ontology"); c.want != "" {
			if _, err := os.Stat(o); err == nil {
				onto = o
			}
		}
		if err := k.OpenDirector(DirectorConfig{Image: c.images[0], Ontology: onto}); err != nil {
			t.Fatal(name, err)
		}
		heard := overhear(k)
		ctx := spokenFrom(dialoguegate.FromWheel)
		done, why := k.JudgeDeedIn(ctx, "web-radio", "radio", "begin", "music", dialoguegate.SaidOf(ctx))
		if done == nil {
			t.Fatalf("%s: not admitted: %s", name, why)
		}
		done(true)
		asked := heard()
		if got := places(asked); len(got) != 1 || got[0] != c.want {
			b, _ := json.Marshal(got)
			t.Errorf("%s: told %s, want %q", name, b, c.want)
		}
		if c.want == "" {
			if got := cars(asked); !only(got, "") {
				t.Errorf("%s: told of the car %q", name, got)
			}
			continue
		}
		if got := cars(asked); !only(got, "car(parked)") { // and how the car stands, as with a home
			t.Errorf("%s: a deed told of the car %q", name, got)
		}
		k.CarChanged()
		k.Tell("question_due")
		k.Cfg.CarSeen = func() string { return CarDriving }
		k.Tell("car(parked)", "question_due") // its own look, and no second one
		if got := cars(heard()); len(got) != 3 || !only(got, "car(parked)") {
			t.Errorf("%s: told of the car %q, want it once with each", name, got)
		}
	}
}

// Where her director's memory is kept over a restart (rules.keep), the word is added before a question is written
// down: asked again at the next start, it is the whole question.
func TestAKeptQuestionSaysWhereItCameFrom(t *testing.T) {
	rigRoot = carCatalog(t)
	rigConfig = func(c *Config) { c.Car, c.RulesKeep = func() string { return CarParked }, true }
	defer func() { rigRoot, rigConfig = "", nil }()
	r := newRig(t, tasks.Mechanisms{})
	answering(t, r)
	ctx := spokenFrom(dialoguegate.FromElsewhere)
	if done, why := r.k.JudgeDeedIn(ctx, "web-radio", "radio", "begin", "music", dialoguegate.SaidOf(ctx)); done == nil {
		t.Fatal(why)
	}
	n := 0
	_ = r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if s := string(e.Data); strings.Contains(s, "asker(owner)") && strings.Contains(s, `"asker_rides"`) {
			n++
		}
		return nil
	}, "world")
	if n != 1 {
		t.Errorf("%d questions written with who asked and from where, want the one", n)
	}
}
