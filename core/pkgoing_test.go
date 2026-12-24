package core

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// What a plugin's state says of the class it keeps reaches her director at each change, whoever caused it: the radio
// started and stopped on its screen, and taken away while it plays. Revisor's finding 4 (s-9421bfa0, step 4): before,
// her director heard her own deeds only. And never twice: one token for each begin, so the state that confirms her
// own deed is not a second begin, whichever of the two comes first.
func TestHerDirectorHearsWhatAPluginsStateSaysOfItsClass(t *testing.T) {
	k := noHome(t, true)
	n := &radioNode{reads: "sounding", say: says("confirmed", "Radio Paradise")}
	radio(t, k, n)
	told := func() (n int) { // how often her director was told what the state says (her log: package-going)
		_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			if e.Kind == "package-going" {
				n++
			}
			return nil
		}, "ontology")
		return n
	}
	// going: what her director holds, and how often it was told by the state so far. Her director keeps a class going
	// once however often it hears the begin, so only the count of what was told shows a begin told twice.
	going := func(want, rows int, what string) {
		t.Helper()
		end := time.Now().Add(2 * time.Second)
		for (goingNow(t, k, "music") != want || told() != rows) && time.Now().Before(end) {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(60 * time.Millisecond) // and it stays so: nothing more is on its way
		if g, n := goingNow(t, k, "music"), told(); g != want || n != rows {
			t.Fatalf("%s: her director holds music going %d times, want %d; told by the state %d times, want %d", what, g, want, n, rows)
		}
	}
	state := func(on bool) {
		t.Helper()
		if err := k.PackageGoing("web-radio", "music", on); err != nil {
			t.Fatal(err)
		}
	}
	state(true)
	going(1, 1, "started on its screen")
	state(true)
	going(1, 1, "the same state said again")
	state(false)
	going(0, 2, "stopped on its screen")
	state(false)
	going(0, 2, "stopped, said again")

	if st, text := askRadio(k, "RADIO_PLAY"); st != "done" {
		t.Fatal(st, text)
	}
	going(1, 2, "CONTROL: her own play")
	state(true)
	going(1, 2, "her own play, and then its state says so")
	if st, text := askRadio(k, "RADIO_STOP"); st != "done" {
		t.Fatal(st, text)
	}
	// a read of its state from before her stop that waited behind the stop looks only now: it tells nothing
	k.pk.mu.Lock()
	own := k.pk.loaded["web_radio"]
	k.pk.mu.Unlock()
	own.call.Lock()
	k.toldGoing(own, "web_radio")
	own.call.Unlock()
	going(0, 2, "her own stop, and what its state said before it")
	state(false)
	going(0, 2, "her own stop, and then its state says so")

	// a play that is only sent: the state that confirms it comes before her director hears the deed
	later := make(chan Carried, 1)
	n.say = func(context.Context) (Carried, error) { return Carried{Status: "sent", Later: later}, nil }
	if st, text := askRadio(k, "RADIO_PLAY"); st != "sent" {
		t.Fatal(st, text)
	}
	state(true)
	going(0, 2, "sent, its end not known: what the state says waits")
	later <- Carried{Status: "confirmed"}
	close(later)
	going(1, 2, "the deed confirmed after its state said so")

	// a play whose end is never known (a newer deed took its place): the state says what is
	state(false)
	going(0, 3, "stopped on its screen again")
	never := make(chan Carried)
	n.say = func(context.Context) (Carried, error) { return Carried{Status: "sent", Later: never}, nil }
	if st, text := askRadio(k, "RADIO_PLAY"); st != "sent" {
		t.Fatal(st, text)
	}
	state(true)
	going(0, 3, "sent, not known yet")
	close(never)
	going(1, 4, "never known, and its state says that it plays")

	if err := k.UnloadPackage("web-radio"); err != nil {
		t.Fatal(err)
	}
	going(0, 5, "taken away while it plays")
}

// Only of a class its offers begin or end, and only of a package that is loaded with a delegate.
func TestOnlyOfAClassThePackageKeeps(t *testing.T) {
	k := noHome(t, true)
	radio(t, k, &radioNode{reads: "quiet", say: says("confirmed", "")})
	for _, c := range []struct{ plugin, class, want string }{
		{"web-radio", "cooking", `none of its offers begins or ends "cooking"`},
		{"weather", "music", "no package with a delegate"},
	} {
		if err := k.PackageGoing(c.plugin, c.class, true); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %s: %v", c.plugin, c.class, err)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if g := goingNow(t, k, "music") + goingNow(t, k, "cooking"); g != 0 {
		t.Errorf("her director holds %d going", g)
	}
	if err := k.PackageGoing("web_radio", "music", false); err != nil { // CONTROL: by its package's name too
		t.Error(err)
	}
}

// Her director's own table says what is a class of hers; with no director nothing is.
func TestAKnownClassIsHerDirectors(t *testing.T) {
	k := noHome(t, true)
	for class, want := range map[string]bool{"music": true, "weather": true, "feed": true, "climate": true, "wether": false, "": false, "begin": false, "Music": false} {
		if got, asked := k.KnownClass(class); got != want || !asked {
			t.Errorf("%q: %v (asked %v), want %v", class, got, asked, want)
		}
	}
	if known, asked := noHome(t, false).KnownClass("music"); known || asked {
		t.Errorf("with no director: known %v, asked %v", known, asked)
	}
}

// A package's host says what one of its things is, by a type of its port; her link keeps it by the package's name. A
// type the port does not have, and a package that is not loaded, are refused.
func TestAPackagesThingIsOfATypeOfItsPort(t *testing.T) {
	k := noHome(t, true)
	if err := k.PackageThing("web-radio", "kitchen", "radio_set"); err == nil || !strings.Contains(err.Error(), "no package is loaded by that name") {
		t.Errorf("before it is loaded: %v", err)
	}
	radio(t, k, &radioNode{reads: "sounding"})
	types := k.gate.L.Plugins["web_radio"].Bridge.Types
	if len(types) == 0 {
		t.Fatal("the radio's port has no type")
	}
	var kind string
	for kind = range types {
		break
	}
	if err := k.PackageThing("web-radio", "kitchen", kind); err != nil { // by the plugin's name, as its host knows it
		t.Fatalf("a type of its port (%s): %v", kind, err)
	}
	if got := k.gate.L.Plugins["web_radio"].Bridge.Devices["kitchen"]; got != kind {
		t.Errorf("her link has it as %q, want %q", got, kind)
	}
	if err := k.PackageThing("web-radio", "hall", "lamp_of_nobody"); err == nil || !strings.Contains(err.Error(), "has no type lamp_of_nobody in its port") {
		t.Errorf("a type its port does not have: %v", err)
	}
	if err := k.PackageThing("web-radio", "kitchen", ""); err != nil || len(k.gate.L.Plugins["web_radio"].Bridge.Devices) != 0 {
		t.Errorf("forgotten: %v, %v", err, k.gate.L.Plugins["web_radio"].Bridge.Devices)
	}
	// no thing yet: only whether its port has the type, and nothing is kept
	if err := k.PackageThing("web-radio", "", kind); err != nil || len(k.gate.L.Plugins["web_radio"].Bridge.Devices) != 0 {
		t.Errorf("the type alone: %v, %v", err, k.gate.L.Plugins["web_radio"].Bridge.Devices)
	}
	if err := k.PackageThing("web-radio", "", "lamp_of_nobody"); err == nil || err.Error() != "web_radio has no type lamp_of_nobody in its port" {
		t.Errorf("a type its port does not have, with no thing: %v", err)
	}
	if err := noHome(t, false).PackageThing("web-radio", "kitchen", kind); err == nil {
		t.Error("with no director a thing was declared")
	}
}

// What a person had done is hers to take back with a word after she starts again too, where she has no home (the
// car): kept in her log each time it changes, and given back to her link when her director is opened. Revisor's
// finding 10e (s-9421bfa0 step 4): in the car nothing of it was kept.
func TestWhatAPersonHadDoneIsKeptOverARestartWithNoHome(t *testing.T) {
	db := filepath.Join(t.TempDir(), "nina.db")
	start := func() (*Core, func()) {
		L, err := nlog.Open(db)
		if err != nil {
			t.Fatal(err)
		}
		k, err := Open(context.Background(), Config{Log: L, NoHome: true, Root: t.TempDir(), Temperament: "-"})
		if err != nil {
			t.Fatal(err)
		}
		openDirector(t, k)
		return k, func() { L.Close() }
	}
	k, stop := start()
	if got := k.gate.L.DoneDeeds(); len(got) != 0 {
		t.Fatalf("CONTROL, a first start: %+v", got)
	}
	n := &radioNode{reads: "sounding", say: func(context.Context) (Carried, error) { return Carried{Status: "confirmed"}, nil }}
	radio(t, k, n)
	if st, text := askRadio(k, "RADIO_PLAY"); st != "done" {
		t.Fatalf("the play: %s %q", st, text)
	}
	before := k.gate.L.DoneDeeds()
	if len(before) != 1 || before[0].Plugin != "web_radio" || before[0].Class != "music" || before[0].Deed != "begin" {
		t.Fatalf("what her link holds as done: %+v", before)
	}
	stop()
	k, stop = start() // she starts again, on the same log
	defer stop()
	if got := k.gate.L.DoneDeeds(); !reflect.DeepEqual(got, before) {
		t.Errorf("after her restart: %+v, want %+v", got, before)
	}
}
