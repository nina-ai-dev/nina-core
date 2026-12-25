package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/tasks"
)

// A stand-in's temperament runs while it stands in, held in the mood chosen for it, and Nina's stays hers (standin.go;
// nina-controller's finding 2026-12-25: Live's "Her temperament: hold" of a stand-in was kept and shown, never applied;
// its fence: a stand-in's moods never change what Nina's own look and temperament settings do when she is back).
// CONTROL: a mood not its own, and a persona that never stood in, are refused; Nina's look is never the stand-in's.
func TestAStandInsTemperamentRunsWhileItStandsInAndNinasStaysHers(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.mood == nil {
		t.Fatal("the rig has no temperament")
	}
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "catalog", "persona.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	ada := filepath.Join(t.TempDir(), "persona.yaml") // the same moods, each its own words: "ADA. ..."
	if err := os.WriteFile(ada, []byte(strings.ReplaceAll(string(raw), "prompt: ", "prompt: ADA. ")), 0o644); err != nil {
		t.Fatal(err)
	}
	prompt := func(mood string) string { return r.k.mood.C.Moods[mood].Prompt }
	block := func(words string) bool { // her voice's persona block, the last given
		r.v.mu.Lock()
		defer r.v.mu.Unlock()
		for i := len(r.v.context) - 1; i >= 0; i-- {
			if c := r.v.context[i]; strings.Contains(c, "You ") || strings.Contains(c, "ADA.") {
				return strings.Contains(c, words)
			}
		}
		return false
	}
	look := func() string {
		r.k.mu.Lock()
		defer r.k.mu.Unlock()
		return r.k.settings.Persona
	}
	now := func() string {
		r.k.mu.Lock()
		defer r.k.mu.Unlock()
		return r.k.moodState.Mood
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 100 && !ok(); i++ {
			time.Sleep(50 * time.Millisecond)
		}
		if !ok() {
			t.Fatalf("never: %s (mood %q)", what, now())
		}
	}

	if _, err := r.k.Action("look", "graphite"); err != nil { // Nina's look pinned: calm
		t.Fatal(err)
	}
	wait("Nina calm, by her look", func() bool { return now() == "calm" && block(prompt("calm")) && !block("ADA.") })

	if err := r.k.StandIn("ada", ada); err != nil {
		t.Fatal(err)
	}
	if err := r.k.HoldMood("ada", "lively"); err != nil {
		t.Fatal(err)
	}
	wait("Ada lively, her own words", func() bool { return now() == "lively" && block("ADA. "+prompt("lively")) })
	if h := r.k.HeldMood("ada"); h != "lively" {
		t.Errorf("Ada's hold reads %q", h)
	}
	// the fence: Nina's look and her selector are untouched by Ada's hold
	if h := r.k.HeldMood(""); h != "calm" {
		t.Errorf("Nina's hold is %q while Ada stands in (want her look's calm)", h)
	}
	if h := r.k.mood.Held(time.Now()); h != "calm" {
		t.Errorf("Nina's selector holds %q while Ada stands in", h)
	}
	// CONTROL: refused
	if err := r.k.HoldMood("ada", "grumpy"); err == nil {
		t.Error("CONTROL: a mood not Ada's was held")
	}
	if err := r.k.HoldMood("bob", "calm"); err == nil {
		t.Error("CONTROL: a persona that never stood in was held")
	}

	if err := r.k.StandIn("", ""); err != nil { // Nina is back: her look's mood, her words
		t.Fatal(err)
	}
	wait("Nina back, calm, her words", func() bool { return now() == "calm" && block(prompt("calm")) && !block("ADA.") })

	if err := r.k.StandIn("ada", ada); err != nil { // Ada again: her hold came back with her
		t.Fatal(err)
	}
	wait("Ada again, still lively", func() bool { return now() == "lively" && block("ADA. "+prompt("lively")) })
	if err := r.k.HoldMood("ada", ""); err != nil {
		t.Fatal(err)
	}
	if h := r.k.HeldMood("ada"); h != "" {
		t.Errorf("Ada let go still holds %q", h)
	}
	if err := r.k.StandIn("", ""); err != nil {
		t.Fatal(err)
	}

	// Nina's own hold is her look: one road
	if err := r.k.HoldMood("", "focus"); err != nil {
		t.Fatal(err)
	}
	if p := look(); p != "inkblue" {
		t.Errorf("Nina held in focus: her look is %q (want inkblue)", p)
	}
	if err := r.k.HoldMood("", ""); err != nil {
		t.Fatal(err)
	}
	if p := look(); p != "auto" {
		t.Errorf("Nina following her days: her look is %q (want auto)", p)
	}
	if err := r.k.HoldMood("", "grumpy"); err == nil {
		t.Error("CONTROL: a mood not Nina's was held")
	}
}
