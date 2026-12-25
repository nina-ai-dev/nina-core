package core

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/persona"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// Somebody coming in after the place was empty is an occasion for a word of hers, when her rules say so: the first
// reading after her first start too (empty since then), not while the person asked for quiet (her narration: urgent
// things only), and again once they let her speak again.
func TestSomebodyComingInIsGreetedUnlessQuietIsAsked(t *testing.T) {
	rigConfig = func(c *Config) { c.GreetAfter = time.Millisecond } // before her loop runs
	t.Cleanup(func() { rigConfig = nil })
	r := newRig(t, tasks.All)
	rigConfig = nil
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	greeted := func() int {
		time.Sleep(300 * time.Millisecond)
		r.v.mu.Lock()
		defer r.v.mu.Unlock()
		n := 0
		for _, s := range r.v.notes {
			if strings.Contains(s, "has just come in") {
				n++
			}
		}
		return n
	}
	comes := func() { r.k.Presence(Presence{Present: true, Distance: 3}) }
	leaves := func() { r.k.Presence(Presence{}); time.Sleep(20 * time.Millisecond) }
	comes()
	if n := greeted(); n != 1 {
		t.Fatalf("the first person since her first start: %d greetings\n%v", n, r.v.notes)
	}
	leaves()
	comes()
	if n := greeted(); n != 2 {
		t.Fatalf("somebody came in: %d greetings\n%v", n, r.v.notes)
	}
	leaves()
	r.k.Narration("urgent", "settings")
	comes()
	if n := greeted(); n != 2 {
		t.Fatalf("greeted while quiet was asked: %d", n)
	}
	leaves()
	r.k.Narration("important", "settings")
	comes()
	if n := greeted(); n != 3 {
		t.Fatalf("quiet is over: %d greetings", n)
	}
}

// Somebody greeted who is still there a while later, nobody having spoken, may hear one remark; not when they left,
// and not twice for one arrival.
func TestSomebodyWhoLingersMayHearOneRemark(t *testing.T) {
	rigConfig = func(c *Config) { c.GreetAfter, c.SmallTalkAfter = time.Millisecond, 200*time.Millisecond } // before her loop
	t.Cleanup(func() { rigConfig = nil })
	r := newRig(t, tasks.All)
	rigConfig = nil
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	remarks := func() int {
		r.v.mu.Lock()
		defer r.v.mu.Unlock()
		n := 0
		for _, s := range r.v.notes {
			if strings.Contains(s, "still here and nobody has spoken") {
				n++
			}
		}
		return n
	}
	r.k.Presence(Presence{Present: true, Distance: 3})
	r.k.Presence(Presence{})
	time.Sleep(20 * time.Millisecond)
	r.k.Presence(Presence{Present: true, Distance: 3}) // greeted
	time.Sleep(600 * time.Millisecond)
	if n := remarks(); n != 1 {
		t.Fatalf("lingered: %d remarks\n%v", n, r.v.notes)
	}
	r.k.Presence(Presence{})
	time.Sleep(20 * time.Millisecond)
	r.k.Presence(Presence{Present: true, Distance: 3})
	r.k.Presence(Presence{}) // gone before the remark was due
	time.Sleep(600 * time.Millisecond)
	if n := remarks(); n != 1 {
		t.Fatalf("a remark to nobody: %d", n)
	}
}

// Greeting is her own setting (the maintainer, 2026-12-19: a plugin that only turns it on "is just the fancy settings
// ... it's nina mood which decides how much nina ingage in conversation"): off until the person turns it on, with no
// plugin's day in play; then her mood decides how far she goes: asleep she greets nobody, composed she greets and
// leaves it there, lively she also makes one remark to somebody who stays. CONTROLS: nothing chosen, nobody is
// greeted; turned off again, nobody is. (An older plugin's day turning it on, whatever her mood: the tests above.)
func TestHerGreetingIsHerSettingAndHerMoodsMeasure(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	if r.k.mood == nil {
		t.Fatal("the rig has no temperament")
	}
	r.k.mood.Tune(func(c *persona.Config) { // her file's own times are minutes: a test's are not
		if c.GreetAfter <= 0 || c.SmallTalkAfter <= 0 {
			t.Fatalf("her temperament file has no times for a greeting: %v, %v", c.GreetAfter, c.SmallTalkAfter)
		}
		c.GreetAfter, c.SmallTalkAfter = time.Millisecond, 150*time.Millisecond
	})
	if r.k.Cfg.GreetAfter != 0 {
		t.Fatal("the rig's config greets by itself")
	}
	said := func(words string) int {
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
	remarks := func() int { return said("still here and nobody has spoken") }
	mood := func(m string) {
		t.Helper()
		r.k.mood.Override(m, time.Unix(int64(r.k.Cfg.Now()), 0).Add(time.Hour))
		r.k.mu.Lock()
		r.k.moodAt = time.Time{}
		r.k.mu.Unlock()
		r.k.temperament()
		r.k.mu.Lock()
		got := r.k.moodState.Mood
		r.k.mu.Unlock()
		if got != m {
			t.Fatalf("her mood is %q, not %q", got, m)
		}
	}
	visit := func() { // somebody comes in after the place was empty, stays past the remark's time, and leaves
		r.k.Presence(Presence{})
		time.Sleep(20 * time.Millisecond)
		r.k.Presence(Presence{Present: true, Distance: 3})
		time.Sleep(600 * time.Millisecond)
		r.k.Presence(Presence{})
		time.Sleep(20 * time.Millisecond)
	}
	set := func(arg string) {
		t.Helper()
		if ok, err := r.k.Action("greet", arg); !ok || err != nil {
			t.Fatalf("greet %q: %v %v", arg, ok, err)
		}
	}
	mood("lively")
	visit()
	if greetings() != 0 || remarks() != 0 {
		t.Fatalf("CONTROL: nothing chosen, and she spoke: %d greetings, %d remarks", greetings(), remarks())
	}
	set("on")
	visit()
	if greetings() != 1 || remarks() != 1 {
		t.Fatalf("on, lively: %d greetings, %d remarks\n%v", greetings(), remarks(), r.v.notes)
	}
	mood("calm") // composed: a greeting, and no remark
	visit()
	if greetings() != 2 || remarks() != 1 {
		t.Fatalf("on, calm: %d greetings, %d remarks", greetings(), remarks())
	}
	mood("sleep")
	visit()
	if greetings() != 2 || remarks() != 1 {
		t.Fatalf("on, asleep: %d greetings, %d remarks", greetings(), remarks())
	}
	mood("lively")
	set("off")
	visit()
	if greetings() != 2 || remarks() != 1 {
		t.Fatalf("CONTROL: turned off, and she spoke: %d greetings, %d remarks", greetings(), remarks())
	}
	if _, err := r.k.Action("greet", "sometimes"); err == nil {
		t.Fatal("CONTROL: a switch took a word that is neither on nor off")
	}
}

// A meeting going on (it minds noise): somebody coming in is not greeted across the room, only when they come near
// her (OFFICE-SENSING.md 4.1; agency tell_hushed over the radar's nobody_near). CONTROL: the same arrival near her.
func TestAMeetingHoldsTheGreetingUnlessTheyComeNear(t *testing.T) {
	rigConfig = func(c *Config) { c.GreetAfter = time.Millisecond } // before her loop runs
	t.Cleanup(func() { rigConfig = nil })
	r := newRig(t, tasks.All)
	rigConfig = nil
	if r.k.gate == nil || !r.k.gate.L.T.Preds["nobody_near"] {
		t.Skip("no ontology, or one before nobody_near")
	}
	greetings := func() (said, held int) {
		time.Sleep(300 * time.Millisecond)
		err := r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			var d struct{ Said bool }
			if e.Kind == "greeting" && json.Unmarshal(e.Data, &d) == nil {
				if d.Said {
					said++
				} else {
					held++
				}
			}
			return nil
		}, "presence")
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if _, err := r.k.tellHeld(r.k.gate, "noted(begin,meeting)"); err != nil {
		t.Fatal(err)
	}
	r.k.Presence(Presence{Present: true, Distance: 3}) // in the doorway, the meeting going on
	if said, held := greetings(); said != 0 || held != 1 {
		t.Fatalf("an arrival across the room in a meeting: %d said, %d held", said, held)
	}
	r.k.Presence(Presence{})
	time.Sleep(20 * time.Millisecond)
	r.k.Presence(Presence{Present: true, Near: true, Distance: 1}) // CONTROL: comes in and up to her
	if said, held := greetings(); said != 1 || held != 1 {
		t.Fatalf("an arrival near her in a meeting: %d said, %d held", said, held)
	}
}

// Do-not-disturb, from her card or a phone, holds the greeting as her narration setting does.
func TestDoNotDisturbHoldsTheGreeting(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil || r.k.World == nil {
		t.Skip("no ontology")
	}
	if err := r.k.DND(true, "phone"); err != nil {
		t.Fatal(err)
	}
	if !r.k.quietNow() {
		t.Fatal("do not disturb: not quiet")
	}
	if err := r.k.DND(false, "phone"); err != nil {
		t.Fatal(err)
	}
	if r.k.quietNow() {
		t.Fatal("do not disturb off: quiet still")
	}
}

// Do-not-disturb's three sources ask the same quiet: the switch, the phone, and a time span of her settings; it
// ends when the last of them does.
func TestDoNotDisturbByTheSwitchThePhoneAndTheTimeOfDay(t *testing.T) {
	var at atomic.Int64                                                                  // her clock, in seconds: the test moves it while her loop reads it
	at.Store(time.Date(2026, 12, 7, 21, 0, 0, 0, time.Local).Unix())                     // a Monday evening
	rigConfig = func(c *Config) { c.Now = func() float64 { return float64(at.Load()) } } // before her loop runs
	t.Cleanup(func() { rigConfig = nil })
	r := newRig(t, tasks.All)
	rigConfig = nil
	if r.k.gate == nil || r.k.World == nil {
		t.Skip("no ontology")
	}
	quiet := func(want bool, what string) {
		t.Helper()
		r.k.dndSync(false)
		if got := r.k.quietNow(); got != want {
			t.Fatalf("%s: quiet %v, want %v (%v)", what, got, want, r.k.dndView())
		}
	}
	quiet(false, "nothing asked")
	if done, err := r.k.Action("dnd_spans", `[{"name":"Night","from":"22:00","to":"07:00","days":[1,2,3,4,5]}]`); !done || err != nil {
		t.Fatal(done, err)
	}
	quiet(false, "before the span")
	at.Add(int64((90 * time.Minute).Seconds())) // 22:30 Monday
	quiet(true, "in the span")
	if why := r.k.dndView()["why"]; why != "schedule Night" {
		t.Fatalf("why: %v", why)
	}
	at.Store(time.Date(2026, 12, 12, 6, 0, 0, 0, time.Local).Unix()) // Saturday 06:00: Friday's night still
	quiet(true, "the morning after a day of the span")
	at.Store(time.Date(2026, 12, 13, 6, 0, 0, 0, time.Local).Unix()) // Sunday 06:00: Saturday is not one of its days
	quiet(false, "the morning after a day that is not")
	if err := r.k.DNDFrom(true, "phone"); err != nil {
		t.Fatal(err)
	}
	quiet(true, "the phone")
	if err := r.k.DNDFrom(true, "settings"); err != nil {
		t.Fatal(err)
	}
	if err := r.k.DNDFrom(false, "phone"); err != nil {
		t.Fatal(err)
	}
	quiet(true, "the switch, the phone's ended")
	if err := r.k.DNDFrom(false, "settings"); err != nil {
		t.Fatal(err)
	}
	quiet(false, "all ended")
	// her panel's action, as her settings card sends it: the switch, by the card unless it names the phone
	if done, err := r.k.Action("dnd", "on"); !done || err != nil {
		t.Fatal(done, err)
	}
	quiet(true, "the card's switch")
	if v := r.k.dndView(); v["on"] != true || v["why"] != "settings" {
		t.Fatalf("after the card's on: %v", v)
	}
	if done, err := r.k.Action("dnd", " off "); !done || err != nil {
		t.Fatal(done, err)
	}
	quiet(false, "the card's switch off")
	if done, err := r.k.Action("dnd", "on phone"); !done || err != nil {
		t.Fatal(done, err)
	}
	if v := r.k.dndView(); v["on"] != false || v["phone"] != true {
		t.Fatalf("after the phone's on: %v", v)
	}
	if done, err := r.k.Action("dnd", "off phone"); !done || err != nil {
		t.Fatal(done, err)
	}
	quiet(false, "the phone's off")
	if done, err := r.k.Action("dnd", "later"); !done || err == nil {
		t.Fatalf("a word that is neither on nor off: %v %v", done, err)
	}
	if _, err := r.k.Action("dnd_spans", `[{"from":"25:00","to":"07:00"}]`); err == nil {
		t.Fatal("a time that is none was taken")
	}
}

// A start is not "never seen empty": the place has been empty since her last presence event before it. The office's
// Pi powered off overnight greets the morning's first person; a restart a minute after somebody was at the screen
// greets nobody (they may still be there); a log with no presence event at all counts from her first start.
func TestTheFirstPersonAfterHerStartIsGreetedAfterAnEmptyNight(t *testing.T) {
	for _, c := range []struct {
		name   string
		seed   func(L *nlog.Log, now float64)
		greets int
	}{
		{"left in the evening, Pi off overnight", func(L *nlog.Log, now float64) {
			L.Append(now-13*3600, "presence", "near", "", "", map[string]any{"distance": 0.8}, 1)
			L.Append(now-13*3600+60, "presence", "left", "", "", map[string]any{}, 1)
		}, 1},
		{"restarted a minute after somebody was near (control)", func(L *nlog.Log, now float64) {
			L.Append(now-3600, "presence", "left", "", "", map[string]any{}, 1)
			L.Append(now-60, "presence", "near", "", "", map[string]any{"distance": 1.2}, 1)
		}, 0},
		{"no presence event ever, first start long ago", func(L *nlog.Log, now float64) {
			L.Append(now-8*3600, "sys", "start", "", "", map[string]any{}, 1)
		}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			rigLog = filepath.Join(t.TempDir(), "nina.db")
			L, err := nlog.Open(rigLog)
			if err != nil {
				t.Fatal(err)
			}
			c.seed(L, float64(time.Now().UnixNano())/1e9)
			L.Close()
			rigConfig = func(c *Config) { c.GreetAfter = 10 * time.Minute } // the office's (day.yaml: greet_after 10m)
			t.Cleanup(func() { rigConfig, rigLog = nil, "" })
			r := newRig(t, tasks.All)
			rigConfig = nil
			if r.k.gate == nil {
				t.Skip("no ontology")
			}
			r.k.Presence(Presence{Present: true, Distance: 3})
			time.Sleep(300 * time.Millisecond)
			r.v.mu.Lock()
			defer r.v.mu.Unlock()
			n := 0
			for _, s := range r.v.notes {
				if strings.Contains(s, "has just come in") {
					n++
					if !strings.HasPrefix(s, "important+asleep: ") { // said while she sleeps: the person did not come near
						t.Fatalf("a greeting not marked to be said asleep: %q", s)
					}
				}
			}
			if n != c.greets {
				t.Fatalf("%d greetings, want %d\n%v", n, c.greets, r.v.notes)
			}
		})
	}
}

// When a do-not-disturb sync returns, the quiet is as the sources ask: also when her beat syncs at the same moment
// (CI under the race detector: the card's switch on, and not quiet just after; core/dnd.go). CONTROL: before the
// change, not quiet, and after it is off again, not quiet.
func TestADoNotDisturbSyncReturnsWhenTheQuietIsTold(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil || r.k.World == nil {
		t.Skip("no ontology")
	}
	if r.k.quietNow() {
		t.Fatal("CONTROL: quiet before anything asked it")
	}
	for i := 0; i < 40; i++ {
		on := i%2 == 0
		r.k.mu.Lock()
		r.k.settings.DND = on // the switch as a source changes it; the syncs below tell it
		r.k.mu.Unlock()
		var wg sync.WaitGroup
		var wrong atomic.Int32
		start := make(chan struct{})
		for j := 0; j < 3; j++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				r.k.dndSync(false)
				if r.k.quietNow() != on {
					wrong.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()
		if n := wrong.Load(); n != 0 {
			t.Fatalf("round %d (asked %v): %d of 3 syncs returned before the quiet was so", i, on, n)
		}
	}
	if r.k.quietNow() {
		t.Fatal("CONTROL: quiet after the last off")
	}
}
