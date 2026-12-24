package core

import (
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/tasks"
	semhome "github.com/nina-ai-dev/nina-home/home"
)

// Her machine past its limit is a hazard: the people around hear of it at once, quiet or not, once per crossing.
func TestHerMachineOverheatingIsSaidAtOnceEvenInQuiet(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil || r.k.World == nil {
		t.Skip("no ontology or world")
	}
	said := func() int {
		r.v.mu.Lock()
		defer r.v.mu.Unlock()
		n := 0
		for _, s := range r.v.notes {
			if strings.Contains(s, "past its limit") {
				n++
			}
		}
		return n
	}
	at := r.k.Cfg.Now()
	reading := func(c string) {
		t.Helper()
		at += 30
		if _, err := r.k.World.Apply(hev(semhome.Event{At: at, Kind: "machine", Value: c, Ref: "cpu-thermal", Limit: 75})); err != nil {
			t.Fatal(err)
		}
		r.k.checkMachine()
	}
	r.k.Narration("urgent", "settings") // quiet is asked
	r.k.View.Reached = func() bool { return false }
	r.k.View.After = func(_ time.Duration, f func()) func() { f(); return func() {} }
	reading("60")
	if said() != 0 {
		t.Fatal("said while cool")
	}
	reading("79")
	reading("81")
	if n := said(); n != 1 {
		t.Fatalf("past its limit, quiet asked: said %d times\n%v", n, r.v.notes)
	}
	// her mind was not reached (a key missing, no network): the same is kept in words for the person (unsaid.go)
	if got := r.k.Unsaid(); len(got) != 1 || got[0].Domain != "machine" || !strings.HasPrefix(got[0].Words, "The machine I run on is at ") || !strings.Contains(got[0].Words, " °C, past its limit of 75 °C. ") ||
		!strings.Contains(got[0].Words, "give it air") || strings.Contains(got[0].Words, "Tell the people") {
		t.Errorf("past its limit, her mind not reached: kept for the person %+v", got)
	}
	reading("60")
	reading("58")
	reading("80")
	reading("82")
	if n := said(); n != 2 {
		t.Fatalf("cooled and past it again: said %d times", n)
	}
}
