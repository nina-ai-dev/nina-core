package core

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/persona"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// A HOST WHOSE PRESENCE IS NO RADAR'S TELLS HER THE OCCASION ALONE (a car: its seats; ivx-controller's orders "her
// moods run in the car: her look, temperament, greeting"). Arrived(empty since) is her greeting as Presence gives it,
// by her setting, her mood and how long the place was empty, and nothing else of Presence: no line of a room in her
// context, no presence known to her (so no remark to somebody who stays), and her log's row says whether she spoke
// and not for how long the place was empty. CONTROLS: nothing chosen, nobody is greeted; not empty for long enough,
// nobody; not known since when, nobody; quiet asked, nobody; asleep, nobody; turned off, nobody.
func TestAnArrivalToldByAHostIsHerGreetingAndNothingElse(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	if r.k.mood == nil {
		t.Fatal("the rig has no temperament")
	}
	r.k.mood.Tune(func(c *persona.Config) { c.GreetAfter, c.SmallTalkAfter = 10*time.Minute, 50*time.Millisecond })
	said := func(words string) int {
		time.Sleep(250 * time.Millisecond)
		r.v.mu.Lock()
		defer r.v.mu.Unlock()
		n := 0
		for _, s := range r.v.notes {
			if strings.Contains(s, words) {
				n++
			}
		}
		return n
	}
	greetings := func() int { return said("has just come in") }
	mood := func(m string) {
		t.Helper()
		r.k.mood.Override(m, time.Unix(int64(r.k.Cfg.Now()), 0).Add(time.Hour))
		r.k.mu.Lock()
		r.k.moodAt = time.Time{}
		r.k.mu.Unlock()
		r.k.temperament()
	}
	set := func(arg string) {
		t.Helper()
		if ok, err := r.k.Action("greet", arg); !ok || err != nil {
			t.Fatalf("greet %q: %v %v", arg, ok, err)
		}
	}
	hourAgo := func() float64 { return r.k.Cfg.Now() - 3600 }
	mood("lively")
	if r.k.Arrived(hourAgo()) || greetings() != 0 {
		t.Fatalf("CONTROL: nothing chosen, and she greeted: %d", greetings())
	}
	set("on")
	if r.k.Arrived(r.k.Cfg.Now()-60) || greetings() != 0 {
		t.Fatalf("CONTROL: empty for a minute where her file says ten, and she greeted: %d", greetings())
	}
	if r.k.Arrived(0) || greetings() != 0 {
		t.Fatalf("CONTROL: not known since when it was empty, and she greeted: %d", greetings())
	}
	if !r.k.Arrived(hourAgo()) || greetings() != 1 {
		t.Fatalf("on, lively, empty for an hour: %d greetings\n%v", greetings(), r.v.notes)
	}
	// answered in time, her word waits for no late answer: one that crossed later would say it a second time
	r.k.gate.L.Log(ontolink.Crossing{From: "director", To: "link", What: "say_now(arrival)", Cause: "the world (told late)"})
	if greetings() != 1 {
		t.Fatalf("a greeting said in time was said again on a late answer: %d", greetings())
	}
	// nothing else of Presence
	time.Sleep(300 * time.Millisecond) // past the remark's time
	if n := said("still here and nobody has spoken"); n != 0 {
		t.Errorf("a remark followed, and nobody told her who stays: %d", n)
	}
	r.k.mu.Lock()
	seen := r.k.presenceSeen
	r.k.mu.Unlock()
	if seen {
		t.Error("her presence is known from an arrival alone: what her rules have for the person would wait for a radar that is not there")
	}
	var rows []string
	r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		rows = append(rows, e.Kind+" "+string(e.Data))
		return nil
	}, "presence")
	if len(rows) != 1 || rows[0] != `greeting {"said":true}` { // read before the controls below add theirs
		t.Errorf("her log's rows of presence: %q; want the one greeting, with nothing of how long the place was empty", rows)
	}
	// CONTROL: quiet is asked (her narration: urgent things only): her rules hold the greeting, and the host is told so
	r.k.Narration("urgent", "settings")
	if r.k.Arrived(hourAgo()) || greetings() != 1 {
		t.Fatalf("CONTROL: quiet asked, and she greeted or the host was told she did: %d", greetings())
	}
	r.k.Narration("important", "settings")
	mood("sleep")
	if r.k.Arrived(hourAgo()) || greetings() != 1 {
		t.Fatalf("CONTROL: asleep, and she greeted: %d", greetings())
	}
	mood("lively")
	set("off")
	if r.k.Arrived(hourAgo()) || greetings() != 1 {
		t.Fatalf("CONTROL: turned off, and she greeted: %d", greetings())
	}
}
