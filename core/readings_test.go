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
// the two that speak of a level agree with the one that stands (revisor, s-c1be9513): where a person's word stands,
// its origin is reported, never the sensor's sensed, and the quality is not unread; a level_by with no level
// standing is dropped; the rest go as given. CONTROL: a sensor's level that stands against the word keeps sensed.
func TestAHostsReadingsAgreeWithTheLevelThatStands(t *testing.T) {
	r := newRig(t, tasks.All)
	tool, ok := r.k.ConsiderTool()
	if !ok || r.k.gate == nil {
		t.Skip("no ontology to read, or the ontology is off")
	}
	if status, text := tool.Call(context.Background(), map[string]any{"what": "is", "quality": "humidity", "level": "high"}); status != "done" {
		t.Fatalf("humidity said high: %s: %s", status, text)
	}
	r.k.Cfg.HostReadings = func() []string {
		return []string{"level_by(humidity,here,sensed)", "unread(humidity,here,stale)", "level_by(temperature,here,sensed)",
			"level_by(noise,here,sensed)", "unread(view,here,unsensed)", "going_on(cooling,here)", "road(calm)"}
	}
	// the sensor's fair is replaced by the person's high
	world := r.k.loopWorld([]string{"level_is(humidity,here,fair)", "level_is(temperature,here,low)"})
	if !slices.Contains(world, "level_is(humidity,here,high)") {
		t.Fatalf("the person's word does not stand: %v", world)
	}
	got := r.k.hostReadings(world)
	want := []string{"going_on(cooling,here)", "level_by(humidity,here,reported)", "level_by(temperature,here,sensed)",
		"road(calm)", "unread(view,here,unsensed)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the person's word stands for humidity:\n got %v\nwant %v", got, want)
	}
	// CONTROL: the sensor's low stands against the person's high: its origin is the sensor's
	world = r.k.loopWorld([]string{"level_is(humidity,here,low)"})
	got = r.k.hostReadings(world)
	if !slices.Contains(got, "level_by(humidity,here,sensed)") || slices.Contains(got, "level_by(humidity,here,reported)") {
		t.Errorf("CONTROL, the sensor's level stands: %v", got)
	}
	// through her gate: what her rules know of them passes knownOnly with the rest
	r.k.Cfg.HostReadings = func() []string { return []string{"nobody_near"} }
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
	if got := r.k.hostReadings([]string{"level_is(humidity,here,high)"}); got != nil {
		t.Fatalf("no host's readings, and some given: %v", got)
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
