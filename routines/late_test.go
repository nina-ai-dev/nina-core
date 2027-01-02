package routines

import (
	"strings"
	"testing"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

func (r *rig) at(now float64) { r.mu.Lock(); defer r.mu.Unlock(); r.now = now }

func (r *rig) why(kind string) (why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.log {
		if e.Kind == kind {
			why = e.Why
		}
	}
	return why
}

const warm = `[{"card":"home_air","intent":"WARM"}]`

// Where she is switched off for hours (Late), the time that passed meanwhile, which the world's schedule hands over at
// her next start, does not start its routine; a short delay does. CONTROL: with no Late every one starts, as in a home.
func TestAMomentHoursLateIsLetGo(t *testing.T) {
	const due = 27000.0
	for _, c := range []struct {
		late, by float64
		runs     bool
	}{{1800, 0, true}, {1800, 600, true}, {1800, 11 * 3600, false}, {0, 11 * 3600, true}} {
		r := newRig(t, nil)
		r.h.Late = c.late
		r.ask("PROPOSE", map[string]any{"name": "morning", "at": "07:30", "every": "weekdays", "steps": warm})
		r.ask("KEEP", map[string]any{})
		r.at(due + c.by)
		r.h.DueAt("m:morning", due)
		r.settle()
		if got := len(r.calls) == 1; got != c.runs {
			t.Errorf("late %v, by %v s: ran %v, want %v (%v)", c.late, c.by, got, c.runs, r.kinds())
		}
		if why := r.why("missed"); (why == "") != c.runs || !c.runs && !strings.Contains(why, "late") {
			t.Errorf("late %v, by %v s: its log says %q", c.late, c.by, why)
		}
		if last := r.h.Defs()[0].Last; (last > 0) != c.runs {
			t.Errorf("late %v, by %v s: last ran %v", c.late, c.by, last)
		}
	}
}

// A run that waited, or was between two steps, when she was switched off is not gone on with hours later; after a
// short time it is.
func TestARunIsNotGoneOnWithHoursLater(t *testing.T) {
	r := newRig(t, nil)
	r.ask("PROPOSE", map[string]any{"name": "evening", "at": "22:00", "steps": evening})
	r.ask("KEEP", map[string]any{})
	r.h.Due("m:evening")
	r.settle() // its first step done, its wait until 1600
	waiting := append([]Event(nil), r.log...)
	between := append(waiting[:4:4], Event{Kind: "step", Run: "r1", N: 0, Card: "home_lights", Status: "done", At: 1000}, Event{Kind: "wait", Run: "r1", N: 1, At: 1000}, Event{Kind: "resumed", Run: "r1", At: 1600})
	for _, c := range []struct {
		what  string
		past  []Event
		now   float64
		calls int
	}{{"waiting, a minute late", waiting, 1660, 1}, {"waiting, hours late", waiting, 1600 + 8*3600, 0},
		{"between steps, a minute late", between, 1660, 1}, {"between steps, hours late", between, 1600 + 8*3600, 0}} {
		b := newRig(t, c.past)
		b.h.Late = 1800
		b.at(c.now)
		b.put("w:r1", sw.Sched{Slot: "w:r1", At: 1600})
		b.settle()
		if strings.HasPrefix(c.what, "waiting") {
			b.h.DueAt("w:r1", 1600)
			b.settle()
		}
		if len(b.calls) != c.calls || b.state["r1"] != "" {
			t.Errorf("%s: calls %v, its slot %q (%v)", c.what, b.calls, b.state["r1"], b.kinds())
		}
		if (b.why("missed") == "") != (c.calls == 1) {
			t.Errorf("%s: %v", c.what, b.kinds())
		}
	}
}

// What a deed done for a while owes is done however late.
func TestWhatIsOwedIsNotLetGo(t *testing.T) {
	r := newRig(t, nil)
	r.h.Late = 1800
	id, err := r.h.Owe("fan off again", 2000, "mara", "t1", Step{Card: "home_air", Args: map[string]any{"intent": "OFF"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.at(2000 + 9*3600)
	r.h.DueAt("m:"+id, 2000)
	r.settle()
	if len(r.calls) != 1 || len(r.h.Defs()) != 0 {
		t.Fatalf("calls %v, kept %v (%v)", r.calls, r.h.Defs(), r.kinds())
	}
}

// A step a routine may not hold where she is (May) is refused when it is read back, with May's word and no other, and
// again before it is done, when what was allowed is not any more: its run ends there. CONTROL: another step is kept.
func TestAStepARoutineMayNotHold(t *testing.T) {
	r := newRig(t, nil)
	shut := map[string]bool{"home_gate": true}
	r.h.May = func(card string, args map[string]any) string {
		if shut[card] {
			return "A routine opens no gate."
		}
		return ""
	}
	r.ask("PROPOSE", map[string]any{"name": "gate", "at": "07:00", "steps": `[{"card":"home_gate","intent":"OPEN"}]`})
	if _, drafted := r.h.Draft(); drafted || !r.h.Barred() || r.h.Why() != "A routine opens no gate." {
		t.Fatalf("read back %v, barred %v, %q", drafted, r.h.Barred(), r.h.Why())
	}
	r.ask("PROPOSE", map[string]any{"name": "gate", "at": "07:00", "steps": `[{"card":"vacuum","intent":"GO"}]`})
	if r.h.Barred() || !strings.Contains(r.h.Why(), "no card") {
		t.Fatalf("a card that is not here is not May's word: %v %q", r.h.Barred(), r.h.Why())
	}
	r.ask("PROPOSE", map[string]any{"name": "morning", "at": "07:30", "steps": `[{"card":"home_air","intent":"WARM"},{"card":"home_music","intent":"PLAY"}]`})
	r.ask("KEEP", map[string]any{})
	if r.h.Barred() || len(r.h.Defs()) != 1 {
		t.Fatalf("one that may: %q", r.h.Why())
	}
	shut["home_air"] = true
	r.h.Due("m:morning")
	r.settle()
	if len(r.calls) != 0 || r.why("ended") != "its step was refused: A routine opens no gate." {
		t.Fatalf("calls %v, %q", r.calls, r.why("ended"))
	}
}

// A second delivery of the very same scheduled moment, even after the
// run has finished, is not a second request. A later moment still runs.
func TestOneScheduledMomentStartsOnlyOnce(t *testing.T) {
	r := newRig(t, nil)
	r.h.Late = 1800
	r.ask("PROPOSE", map[string]any{"name": "morning", "at": "07:30", "every": "weekdays", "steps": warm})
	r.ask("KEEP", map[string]any{})
	for i, due := range []float64{27000, 27000, 27000, 27000 + 86400} {
		if i == 2 {
			r = newRig(t, r.log)
			r.h.Late = 1800
		}
		r.at(due + float64(i))
		r.h.DueAt("m:morning", due)
		r.settle()
		if got, want := len(r.calls), []int{1, 1, 0, 1}[i]; got != want {
			t.Fatalf("arrival %d: %d calls want %d", i, got, want)
		}
	}
}

// A stale page may refer to a name that now belongs only to a draft.
func TestAnOldSwitchCannotKeepANewDraft(t *testing.T) {
	r := newRig(t, nil)
	r.ask("PROPOSE", map[string]any{"name": "morning", "at": "07:30", "every": "weekdays", "steps": warm})
	r.ask("KEEP", map[string]any{"name": "morning", "kept_only": true})
	if _, ok := r.h.Draft(); !ok || len(r.h.Defs()) != 0 || !r.h.flags["unknown"] {
		t.Fatal("the switch accepted a draft")
	}
	r.ask("KEEP", map[string]any{"name": "morning"})
	if _, ok := r.h.Draft(); ok || len(r.h.Defs()) != 1 {
		t.Fatal("the spoken yes did not accept the draft")
	}
}

func TestForgettingCancelsOnlyTheMatchingRevision(t *testing.T) {
	for _, name := range []string{"morning", "evening"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil)
			for _, id := range []string{"morning", "evening"} {
				r.ask("PROPOSE", map[string]any{"name": id, "at": "07:30", "every": "weekdays", "steps": warm})
				r.ask("KEEP", map[string]any{"name": id})
			}
			r.ask("CHANGE", map[string]any{"name": "morning", "at": "07:00", "every": "weekdays", "steps": warm})
			r.ask("FORGET", map[string]any{"name": name})
			for _, host := range []*rig{r, newRig(t, r.log)} {
				d, ok := host.h.Draft()
				if ok != (name == "evening") || (ok && d.Name != "morning") {
					t.Errorf("draft after forgetting %s: %q, present %v", name, d.Name, ok)
				}
			}
		})
	}
}

// The switch is turned off before the first call returns. Its stop report
// reaches the rules on the next beat, too late to guard the next step.
func TestOffWhileWaitingForAStep(t *testing.T) {
	const steps = `[{"card":"home_air","intent":"WARM"},{"card":"home_music","intent":"PLAY"}]`
	for _, off := range []bool{false, true} {
		r := newRig(t, nil)
		r.ask("PROPOSE", map[string]any{"name": "morning", "at": "07:30", "steps": steps})
		r.ask("KEEP", map[string]any{})
		r.h.record(Event{Kind: "started", Run: "r1", ID: "morning"})
		r.state["r1"] = "under_way"
		call := r.h.Call
		var past []Event
		r.h.Call = func(o Origin, card string, args map[string]any) (string, string) {
			if o.Step == 0 {
				if off {
					r.ask("OFF", map[string]any{"name": "morning"})
				}
				past = append([]Event(nil), r.log...)
			}
			return call(o, card, args)
		}
		r.h.advance("r1", r.h.runs["r1"])
		r.settle()
		restart := newRig(t, past)
		restart.settle()
		want := 2
		if off {
			want = 1
		}
		if len(r.calls) != want || len(restart.calls) != want-1 || r.state["r1"] != "" || restart.state["r1"] != "" {
			t.Errorf("off %v: live %v, replay %v, states %v %v", off, r.calls, restart.calls, r.state, restart.state)
		}
	}
}

// A time may be queued locally or already offered to the rules when
// the press arrives. Turning it back on is for the next time.
func TestOffBetweenDueAndStart(t *testing.T) {
	for _, offered := range []bool{false, true} {
		r := newRig(t, nil)
		r.ask("PROPOSE", map[string]any{"name": "morning", "at": "07:30", "steps": warm})
		r.ask("KEEP", map[string]any{})
		r.h.Due("m:morning")
		if offered {
			r.h.Members(0)
			r.h.Tick(nil)
		}
		r.ask("OFF", map[string]any{"name": "morning"})
		r.ask("KEEP", map[string]any{"name": "morning"})
		if offered {
			r.state["r1"] = "under_way"
			r.h.OnEvent("start", []string{"r1"}, nil)
		}
		r.settle()
		if len(r.calls) != 0 || r.state["r1"] != "" || r.h.Defs()[0].Last != 0 {
			t.Errorf("offered %v: cancelled start ran: %v %v", offered, r.calls, r.state)
		}
		r.h.Due("m:morning")
		r.settle()
		if len(r.calls) != 1 {
			t.Errorf("offered %v: calls after next time %v", offered, r.calls)
		}
	}
}
