package core

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/rigenv"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// carCatalog: a catalog whose composition is hers in a car (nina-narratives workspaces/car: her personality's, with
// the authority unit in its director), built here as liveCatalog builds the live one. Skipped where the narratives
// checkout beside this one has no such workspace yet.
func carCatalog(t *testing.T) string {
	car := os.Getenv("NINA_TEST_CAR")
	if car == "" {
		car, _ = filepath.Abs("../../nina-narratives/workspaces/car/domains")
	}
	if _, err := os.Stat(filepath.Join(car, "composition.yaml")); err != nil {
		t.Skipf("no car workspace at %s", car)
	}
	rigenv.Metisc(t)
	cmd := exec.Command(os.Getenv("METISC"), "build", ".")
	cmd.Dir = car
	cmd.Env = append(os.Environ(), "METIS_HOME="+filepath.Dir(filepath.Dir(filepath.Dir(car)))) // its director takes her ontology from the checkout's root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("metisc build (the car workspace): %v\n%s", err, out)
	}
	if m := regexp.MustCompile(`(?m)^image \S+ (v-[0-9a-f]+)`).FindSubmatch(out); m != nil {
		olds, _ := filepath.Glob(filepath.Join(car, "build", "*.image.v-*"))
		for _, d := range olds {
			if !strings.HasSuffix(d, "."+string(m[1])) {
				os.RemoveAll(d)
			}
		}
	}
	cat, _ := filepath.Abs("../testdata/catalog")
	root := t.TempDir()
	for _, f := range []string{"character.yaml", "persona.yaml", "world"} {
		if err := os.Symlink(filepath.Join(cat, f), filepath.Join(root, f)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(car, filepath.Join(root, "domains")); err != nil {
		t.Fatal(err)
	}
	return root
}

// answering: wait until her rules answer in this rig. In the first moments of a fresh rig on her personality's
// composition (and so on the car's) a told edge can come back with nothing concluded: measured on her personality's
// own image, a no left its question open in 3 to 4 of 30 fresh rigs, and in none of 30 after 400 ms. That is her
// core's start, not these rules; until it is found, a test that reads what her rules conclude waits for them first.
func answering(t *testing.T, r *rig) {
	t.Helper()
	for i := 0; i < 100; i++ {
		id := "warm-" + strconv.Itoa(i)
		st := r.k.HoldForConfirmation(Held{ID: id, Demander: "plugin", Plugin: "car", Tool: "car_do", Deed: "pause", Class: "play", What: "pause the play",
			Answer: func(string) (string, error) { return "", nil }})
		if st != "asked" {
			t.Fatalf("warming up: a held call was %s", st)
		}
		r.k.ConfirmFrom(ViaRoom, "no")
		if len(r.k.Asking()) == 0 {
			return
		}
		r.k.confirm.mu.Lock() // her rules did not answer yet: the throwaway question is taken off, and asked again
		r.k.confirm.open = nil
		r.k.confirm.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("her rules never answered a no in this rig")
}

// The table is the deployment's and her host only reads it: a position it has gives its role, any other a guest's.
func TestASeatsRoleIsTheTablesAndAnUnknownPlaceIsAGuests(t *testing.T) {
	s := &Seats{Roles: map[string]string{"first": Owner, "second": Member, "third": Guest, "odd": "captain"}, Screen: "first"}
	for at, want := range map[string]string{"first": Owner, "second": Member, "third": Guest, "odd": Guest, "nowhere": Guest, "": Guest} {
		if got := s.RoleAt(at); got != want {
			t.Errorf("at %q: %s, want %s", at, got, want)
		}
	}
	k := &Core{}
	k.HeardFrom("third")
	if k.asksAs() != Owner || k.answersAs(ViaRoom, false) != "" || k.answererAtom("open", "opening", ConfirmYes, ViaRoom, false) != "" {
		t.Errorf("CONTROL: with no table she cannot tell people apart: asks as %s, answers as %q", k.asksAs(), k.answersAs(ViaRoom, false))
	}
	k.Cfg.Seats = s
	if k.asksAs() != Guest || k.answererAtom("open", "opening", ConfirmYes, ViaRoom, false) != "answerer(open,opening,guest)" {
		t.Errorf("heard from the third: asks as %s, %s", k.asksAs(), k.answererAtom("open", "opening", ConfirmYes, ViaRoom, false))
	}
	if got := k.answererAtom("open", "opening", ConfirmAlways, ViaRoom, true); got != "answerer(open,opening,owner)" {
		t.Errorf("a tap is from her screens' seat: %s", got)
	}
	if got := k.answererAtom("open", "opening", ConfirmYes, ViaDirect, false); got != "answerer(open,opening,owner)" {
		t.Errorf("a known person's direct message keeps the owner's standing: %s", got)
	}
	if got := k.answererAtom("open", "opening", ConfirmYes, ViaModel, false); got != "answerer(open,opening,guest)" {
		t.Errorf("her model's words get the speaker's role (the channel is mute in her rules): %s", got)
	}
	if got := k.answererAtom("open", "opening", ConfirmNo, ViaRoom, false); got != "" {
		t.Errorf("a no is not guarded, nothing is told with it: %s", got)
	}
	k.HeardFrom("first")
	if k.asksAs() != Owner || k.answersAs(ViaRoom, false) != Owner {
		t.Errorf("heard from the first: asks as %s", k.asksAs())
	}
	k.HeardFrom("")
	if k.asksAs() != Guest {
		t.Errorf("a place her sense cannot name: asks as %s, want a guest", k.asksAs())
	}
}

// WHERE SHE TELLS PEOPLE APART, A YES COUNTS ONLY FROM WHO MAY GIVE IT (subject nina-roles-cabin, Part A): on her
// composition in a car, with a seat table of two positions, a held call to open a window (a guest may not open) goes
// on the yes of the owner's seat and of a tap on her screen there, never on a yes from any other place; a guest's yes
// releases what a guest may do (pausing what plays), a guest's "always" is a yes for this once, and anyone's no drops
// the call. A request is its own yes only from the owner's seat. CONTROL: on the same composition with no table her
// host tells no role, and no yes releases anything (in that composition nothing lets a yes through unless its giver's
// role is told: absent is not a yes).
func TestWhereSheTellsPeopleApartAYesCountsOnlyFromWhoMayGiveIt(t *testing.T) {
	rigRoot = carCatalog(t)
	defer func() { rigRoot = "" }()
	r := newRig(t, tasks.Mechanisms{})
	if r.k.gate == nil {
		t.Fatal("her composition in a car opened without her rules")
	}
	answering(t, r)
	const front, back = "place_one", "place_two" // invented positions: the table is a deployment's data
	seats := &Seats{Roles: map[string]string{front: Owner}, Screen: front}
	var answered []string
	held := func(id, deed, class string, requested bool) Held {
		return Held{ID: id, Demander: "plugin", Plugin: "car", Tool: "car_do", Deed: deed, Class: class, What: deed + " the " + class,
			Requested: requested,
			Answer:    func(choice string) (string, error) { answered = append(answered, id+":"+choice); return "done", nil }}
	}
	hold := func(id, deed, class string) {
		t.Helper()
		if got := r.k.HoldForConfirmation(held(id, deed, class, false)); got != "asked" {
			t.Fatalf("%s, %s %s held: %s, want asked", id, deed, class, got)
		}
	}
	got := func() string { return strings.Join(answered, " ") }

	// CONTROL first: no table. Her host tells no role, so no yes is let through, by word or by tap.
	hold("c-0", "open", "opening")
	if !r.k.ConfirmFrom(ViaRoom, "yes") || got() != "" || len(r.k.Asking()) != 1 {
		t.Fatalf("CONTROL: with no role told a yes went through: answered %q, open %v", got(), r.k.Asking())
	}
	if err := r.k.ConfirmTap(ConfirmCard+"c-0", ConfirmYes); err != nil || got() != "" {
		t.Fatalf("CONTROL: with no role told a tap went through: %v, answered %q", err, got())
	}
	if !r.k.ConfirmFrom(ViaRoom, "no") || got() != "c-0:no" { // a no is anyone's, told or not
		t.Fatalf("CONTROL: a no with no role told: answered %q", got())
	}
	answered = nil

	// A yes told with no role stays unreleased when, later, the owner's role comes with a yes to another question:
	// the role names its question (and her host tells each answer with its own question, in one beat).
	hold("c-first", "open", "opening")
	if !r.k.ConfirmFrom(ViaRoom, "yes") || got() != "" {
		t.Fatalf("a yes with no role told went through: %q", got())
	}
	r.k.Cfg.Seats = seats
	hold("c-second", "pause", "play")
	r.k.HeardFrom(front)
	if !r.k.ConfirmFrom(ViaRoom, "yes") || got() != "c-second:yes" {
		t.Fatalf("the owner's yes to the second question: answered %q, want only the second", got())
	}
	if ids := r.k.Asking(); len(ids) != 1 || ids[0] != "c-first" {
		t.Fatalf("the first question after the second's yes: open %v, want it still held", ids)
	}
	if !r.k.ConfirmFrom(ViaRoom, "no") || got() != "c-second:yes c-first:no" {
		t.Fatalf("closing the first: %q", got())
	}
	answered = nil

	hold("c-1", "open", "opening")
	for _, at := range []string{back, "", "a_place_the_table_does_not_have"} {
		r.k.HeardFrom(at)
		answeredIt, became := r.k.ConfirmSays(ViaRoom, "Yes, open it.")
		if !answeredIt || got() != "" || len(r.k.Asking()) != 1 || !strings.Contains(became, "still waits") {
			t.Fatalf("a yes heard from %q: answered %q, open %v, %q: not theirs to give", at, got(), r.k.Asking(), became)
		}
	}
	r.k.HeardFrom(back)
	if !r.k.ConfirmFrom(ViaRoom, "always") || got() != "" {
		t.Fatalf("a guest's always to what a guest may not do: answered %q", got())
	}
	if !r.k.ConfirmFrom(ViaModel, "yes") || got() != "" {
		t.Fatalf("her model's yes: answered %q", got())
	}
	r.k.HeardFrom(front)
	if !r.k.ConfirmFrom(ViaModel, "yes") || got() != "" {
		t.Fatalf("her model's yes with the owner speaking: answered %q: the channel is mute whoever speaks", got())
	}
	if !r.k.ConfirmFrom(ViaRoom, "yes") || got() != "c-1:yes" || len(r.k.Asking()) != 0 {
		t.Fatalf("the owner's yes: answered %q, open %v", got(), r.k.Asking())
	}

	// a tap on her screen is from the screen's seat, whoever spoke last
	hold("c-2", "open", "opening")
	r.k.HeardFrom(back)
	if err := r.k.ConfirmTap(ConfirmCard+"c-2", ConfirmYes); err != nil || got() != "c-1:yes c-2:yes" {
		t.Fatalf("a tap on her screen: %v, answered %q", err, got())
	}
	// a known person's direct message keeps the owner's standing
	hold("c-3", "open", "opening")
	if !r.k.ConfirmFrom(ViaDirect, "yes") || !strings.HasSuffix(got(), " c-3:yes") {
		t.Fatalf("a direct message's yes: answered %q", got())
	}
	// what a guest may do themselves, a guest's yes releases; a guest's always is a yes for this once
	hold("c-4", "pause", "play")
	if !r.k.ConfirmFrom(ViaRoom, "yes") || !strings.HasSuffix(got(), " c-4:yes") {
		t.Fatalf("a guest's yes to pausing: answered %q", got())
	}
	hold("c-5", "pause", "play")
	if !r.k.ConfirmFrom(ViaRoom, "always") || !strings.HasSuffix(got(), " c-5:yes") {
		t.Fatalf("a guest's always to pausing: answered %q, want this once (yes)", got())
	}
	// CONTROL: the owner's always stands
	hold("c-6", "pause", "play")
	r.k.HeardFrom(front)
	if !r.k.ConfirmFrom(ViaRoom, "always") || !strings.HasSuffix(got(), " c-6:always") {
		t.Fatalf("CONTROL: the owner's always: answered %q", got())
	}
	// anyone may say no
	hold("c-7", "open", "opening")
	r.k.HeardFrom(back)
	if !r.k.ConfirmFrom(ViaRoom, "no") || !strings.HasSuffix(got(), " c-7:no") || len(r.k.Asking()) != 0 {
		t.Fatalf("a guest's no: answered %q, open %v", got(), r.k.Asking())
	}

	// a request is its own yes only from who may ask it: a guest's is put as a question, the owner's goes at once
	n := len(answered)
	if st := r.k.HoldForConfirmation(held("c-8", "open", "opening", true)); st != "asked" || len(answered) != n {
		t.Fatalf("a call held for what a guest asked for: %s, answered %q", st, got())
	}
	r.k.HeardFrom(front)
	if !r.k.ConfirmFrom(ViaRoom, "yes") || !strings.HasSuffix(got(), " c-8:yes") {
		t.Fatalf("... and the owner's yes to it: answered %q", got())
	}
	if st := r.k.HoldForConfirmation(held("c-9", "open", "opening", true)); st != "released" {
		t.Fatalf("CONTROL: a call held for what the owner asked for: %s, want released", st)
	}

	// who asks: a guest's request for what a guest may not do is turned away before any call is made
	r.k.HeardFrom(back)
	if done, refusal := r.k.JudgeDeed("car", "car_do", "open", "opening"); done != nil || !strings.Contains(refusal, "Not done") {
		t.Fatalf("a guest opened a window (%q)", refusal)
	}
	r.k.HeardFrom(front)
	if done, refusal := r.k.JudgeDeed("car", "car_do", "open", "opening"); refusal != "" || done == nil {
		t.Fatalf("CONTROL: the owner asking to open a window: refused %q", refusal)
	} else {
		done(true)
	}
}

// THE CAR'S STATE IS LOOKED AT ONCE WHEN IT CHANGED: what her rules are told and what her log says are one value. Its
// source is live: here it says another state at each look, as a car that drives off between two looks does.
func TestTheCarsStateIsLookedAtOnceForHerRulesAndHerLog(t *testing.T) {
	rigRoot = carCatalog(t)
	defer func() { rigRoot = "" }()
	r := newRig(t, tasks.Mechanisms{})
	answering(t, r)
	r.k.Cfg.Seats = &Seats{Roles: map[string]string{"place_one": Owner}, Screen: "place_one"}
	looks := 0
	states := []string{CarParked, CarDriving}
	r.k.Cfg.Car = func() string { looks++; return states[(looks-1)%2] }
	r.k.Cfg.CarSource = "fixture"
	for i, want := range []string{CarParked, CarDriving, CarParked} {
		looks = i // the next look reads states[i%2]
		r.k.CarChanged()
		if looks != i+1 {
			t.Fatalf("change %d: %d looks at the car's state, want one", i, looks-i)
		}
		var row map[string]any
		_ = r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			if e.Kind == "car" {
				row = nil
				_ = json.Unmarshal(e.Data, &row)
			}
			return nil
		}, "confirm")
		shown := false
		for _, c := range row["concluded"].([]any) {
			shown = shown || c == "ask_shown"
		}
		if row["car"] != want || shown != (want == CarParked) {
			t.Fatalf("change %d: her log says the car is %v and her rules concluded %v; want %s, a card only while it stands", i, row["car"], row["concluded"], want)
		}
	}
}

// IN A CAR, HOW A QUESTION IS PUT FOLLOWS THE CAR'S STATE (ruling R2): a held question is on her screens while the
// car stands, parked or started; on the road, and where the car's state is not known or its source says a word of its
// own, it is not, and comes back when the car stands again. It stays open all the while and takes the same answers
// from the same people: the owner's yes in words releases it on the road. CONTROL: outside a car (no state source)
// the card is always there.
func TestInACarAQuestionIsShownOnlyWhileTheCarStands(t *testing.T) {
	rigRoot = carCatalog(t)
	defer func() { rigRoot = "" }()
	r := newRig(t, tasks.Mechanisms{})
	const front = "place_one"
	answering(t, r)
	r.k.Cfg.Seats = &Seats{Roles: map[string]string{front: Owner}, Screen: front}
	var answered []string
	hold := func(id string) {
		t.Helper()
		st := r.k.HoldForConfirmation(Held{ID: id, Demander: "plugin", Plugin: "car", Tool: "car_do", Deed: "open", Class: "opening", What: "open the opening",
			Answer: func(choice string) (string, error) { answered = append(answered, id+":"+choice); return "done", nil }})
		if st != "asked" {
			t.Fatalf("%s held: %s", id, st)
		}
	}
	shown := func() int { return len(r.k.ConfirmCards()) }
	views := func() (n int) {
		for _, v := range r.k.openViews() {
			if v.Kind == "confirm" {
				n++
			}
		}
		return n
	}
	hold("q-0")
	if shown() != 1 || views() != 1 {
		t.Fatalf("CONTROL: outside a car the question is on her screens: %d cards, %d views", shown(), views())
	}
	r.k.ConfirmFrom(ViaRoom, "no")

	state := CarParked
	r.k.Cfg.Car = func() string { return state }
	r.k.Cfg.CarSource = "fixture" // a bench's stand-in, named as one
	for _, tc := range []struct {
		state string
		want  int
	}{{CarParked, 1}, {CarStarted, 1}, {CarDriving, 0}, {CarUnknown, 0}, {"rolling", 0}, {"", 0}, {CarParked, 1}} {
		state = tc.state
		r.k.CarChanged()
		if len(r.k.Asking()) != 0 {
			t.Fatalf("a question left open: %v", r.k.Asking())
		}
		hold("q-" + tc.state)
		if shown() != tc.want || views() != tc.want {
			t.Fatalf("held while the car is %q: %d cards, %d views, want %d", tc.state, shown(), views(), tc.want)
		}
		if len(r.k.Asking()) != 1 {
			t.Fatalf("held while the car is %q: the question is not open", tc.state)
		}
		r.k.ConfirmFrom(ViaRoom, "no")
	}
	// one question while the car's state moves under it: off her screens on the road, back when it stands
	state = CarParked
	r.k.CarChanged()
	hold("q-moving")
	for _, tc := range []struct {
		state string
		want  int
	}{{CarStarted, 1}, {CarDriving, 0}, {CarUnknown, 0}, {CarDriving, 0}, {CarStarted, 1}, {CarDriving, 0}} {
		state = tc.state
		r.k.CarChanged()
		if shown() != tc.want || views() != tc.want || len(r.k.Asking()) != 1 {
			t.Fatalf("the car became %q: %d cards, %d views, want %d; open %v", tc.state, shown(), views(), tc.want, r.k.Asking())
		}
	}
	// her log names the source with every state taken: a fixture's word is never read there as the platform's
	var taken, named int
	_ = r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		var d map[string]any
		if json.Unmarshal(e.Data, &d) != nil {
			return nil
		}
		switch {
		case e.Kind == "car":
			taken++
			if d["source"] == "fixture" {
				named++
			}
		case e.Kind == "asked" && d["car_source"] != nil:
			taken++
			if d["car_source"] == "fixture" {
				named++
			}
		}
		return nil
	}, "confirm")
	if taken < 14 || named != taken {
		t.Fatalf("her log names the car's source in %d of %d states taken", named, taken)
	}
	// on the road it is still hers to ask and theirs to answer, in words: who may answer does not follow the car
	answered = nil
	r.k.HeardFrom("a_place_behind")
	if r.k.ConfirmFrom(ViaRoom, "yes"); len(answered) != 0 {
		t.Fatalf("on the road a guest's yes went through: %v", answered)
	}
	r.k.HeardFrom(front)
	if r.k.ConfirmFrom(ViaRoom, "yes"); strings.Join(answered, " ") != "q-moving:yes" {
		t.Fatalf("on the road the owner's yes in words: %v", answered)
	}
}
