package core

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-core/tasks"
)

// A host's carrier (Config.Carriers: the car's, from its readings' table) is a way in for a quality's level as her
// ontology's own are: read from its member's level atoms, and a level that moves is an edge for her rules (became).
// CONTROL: without it, nothing of that quality is read.
func TestAHostsCarrierIsReadAsHerOntologysAre(t *testing.T) {
	warmth := Carrier{Quality: "warmth", Sphere: "here", Reads: CarrierReads{Member: "comfort",
		Low: map[string]string{"chill": "cold"}, Fair: map[string]string{"chill": "not_cold"}}}
	h := newMemberHome(t)
	r := h.open(t, func(c *Config) { c.Carriers = []Carrier{warmth} })
	h.cold(t, r)
	waitFor(t, "the host's warmth read low here, and told as an edge", func() bool {
		r.k.levelMu.Lock()
		defer r.k.levelMu.Unlock()
		return r.k.levelWas["warmth,here"] == "low" && r.k.levelMoved["warmth,here"] != 0
	})
	if l := r.k.levels()["temperature,here"]; l != "low" {
		t.Fatalf("her ontology's own carrier, beside the host's: temperature %q", l)
	}

	h2 := newMemberHome(t)
	r2 := h2.open(t)
	h2.cold(t, r2)
	if l, is := r2.k.levels()["warmth,here"]; is {
		t.Fatalf("CONTROL, no host carrier: warmth read %q", l)
	}
}

// A host's readings (Config.HostReadings) go with each question after what was said is laid over what is read, and
// agree with what stands (revisor, s-c1be9513): where a person's word replaced a sensor's unknown level, its origin
// is reported and the quality is not unread; where the word agrees with the sensor it is sensed; a level_by with no
// level standing is dropped; where the car reads an occurrence as still, an at of it her rules hold is dropped; a
// suspected of what is known either way is dropped. CONTROLS: a sensor's level that stands against the word keeps
// sensed; an at and a suspected the host says nothing against stay.
func TestAHostsReadingsAgreeWithWhatStands(t *testing.T) {
	h := newMemberHome(t)
	var host []string
	r := h.open(t, func(c *Config) { c.HostReadings = func() []string { return host } })
	tool, _ := r.k.ConsiderTool()
	say := func(q, l string) {
		t.Helper()
		if status, text := tool.Call(context.Background(), map[string]any{"what": "is", "quality": q, "level": l}); status != "done" {
			t.Fatalf("%s said %s: %s: %s", q, l, status, text)
		}
	}
	h.cold(t, r) // the bedroom's sensor: temperature low here; its humidity is not read
	say("humidity", "high")
	say("temperature", "low") // the person agrees with the sensor
	host = []string{"level_by(humidity,here,sensed)", "unread(humidity,here,stale)", "level_by(temperature,here,sensed)",
		"level_by(noise,here,sensed)", "unread(view,here,unsensed)", "going_on(cooling,here)", "road(calm)",
		"still(demisting,here)", "suspected(spray,outside)", "suspected(mist,here)", "suspected(cooling,here)"}
	world := r.k.hostReadings(append(r.k.loopWorld(r.k.levelAtoms()), "at(demisting,here)", "at(cooking,here)", "at(mist,here)"))
	for _, want := range []string{"level_is(humidity,here,high)", "level_is(temperature,here,low)", "level_by(humidity,here,reported)",
		"level_by(temperature,here,sensed)", "unread(view,here,unsensed)", "going_on(cooling,here)", "road(calm)",
		"still(demisting,here)", "suspected(spray,outside)", "at(cooking,here)", "at(mist,here)"} {
		if !slices.Contains(world, want) {
			t.Errorf("no %s in %v", want, world)
		}
	}
	for _, not := range []string{"level_by(humidity,here,sensed)", "unread(humidity,here,stale)", "level_by(temperature,here,reported)",
		"level_by(noise,here,sensed)", "at(demisting,here)", "suspected(mist,here)", "suspected(cooling,here)"} {
		if slices.Contains(world, not) {
			t.Errorf("%s in %v", not, world)
		}
	}
	// CONTROL: the person says high against the sensor's low: the sensor's stands, and so does its origin
	say("temperature", "high")
	world = r.k.hostReadings(r.k.loopWorld(r.k.levelAtoms()))
	if !slices.Contains(world, "level_is(temperature,here,low)") || !slices.Contains(world, "level_by(temperature,here,sensed)") ||
		slices.Contains(world, "level_by(temperature,here,reported)") {
		t.Errorf("CONTROL, the sensor's level stands against the word: %v", world)
	}
	// through her gate: what her rules know of them passes knownOnly with the rest
	host = []string{"nobody_near"}
	if w := r.k.gate.L.World(nil); !slices.Contains(w, "nobody_near") {
		t.Errorf("a host's reading her rules know is not in the question: %v", w)
	}
}

// Both hooks unset (Live): the question's readings are as before: nothing is added, and the carriers are her
// ontology's alone.
func TestWithNoHostHooksAQuestionsReadingsAreAsBefore(t *testing.T) {
	r := newRig(t, tasks.All)
	if _, ok := r.k.ConsiderTool(); !ok || r.k.gate == nil {
		t.Skip("no ontology to read, or the ontology is off")
	}
	in := []string{"level_is(humidity,here,high)", "at(demisting,here)", "suspected(spray,outside)"}
	if got := r.k.hostReadings(slices.Clone(in)); !reflect.DeepEqual(got, in) {
		t.Fatalf("no host's readings, and the question's changed: %v → %v", in, got)
	}
	if want := readCarriers(ontologyOf(r.k.Cfg)); !reflect.DeepEqual(r.k.carriers, want) {
		t.Fatalf("no host's carriers, and her carriers are not her ontology's:\n got %v\nwant %v", r.k.carriers, want)
	}
	w := r.k.gate.L.World(nil)
	r.k.Cfg.HostReadings = func() []string { return nil }
	if w2 := r.k.gate.L.World(nil); strings.Join(w, " ") != strings.Join(w2, " ") {
		t.Fatalf("a host with no readings changed the question: %v → %v", w, w2)
	}
}

// A missed moment must not leave an idea on the ledger of recent offers.
// The very same suggestion can still be made when the host lets it through.
func TestAnIdeaDeniedItsMomentIsNotKept(t *testing.T) {
	allow := false
	rigConfig = func(c *Config) { c.MayOffer = func(*Core) bool { return allow } }
	defer func() { rigConfig = nil }()
	r := newRig(t, tasks.All)
	offer := func() string { return r.k.loopOffer("one", "a test", "a reading", "an idea") }
	if got := offer(); got != "not offered" {
		t.Fatal(got)
	}
	allow = true
	if got := offer(); got != "said" && got != "kept" {
		t.Fatal(got)
	}
	if got := offer(); got != "offered before" {
		t.Fatal(got)
	}
}
