package core

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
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

// Two packages of one class, two sources of music. Her director holds music going once, whoever makes it go on: it
// hears a begin when the first begins and an end when the last ends; and when her own deed ends one while the other
// still plays, it hears at once that music still goes on.
func TestTwoPackagesOfOneClass(t *testing.T) {
	k := noHome(t, true)
	a := &radioNode{reads: "sounding", say: says("confirmed", "Radio Paradise")}
	radio(t, k, a)
	pod := map[string]string{} // the same package under another name: a second source of music
	for f, body := range webRadioFiles {
		pod[strings.ReplaceAll(f, "radio", "pod")] = strings.ReplaceAll(strings.ReplaceAll(body, "radio", "pod"), "RADIO", "POD")
	}
	b := &radioNode{reads: "sounding", say: says("confirmed", "a podcast")}
	if err := k.LoadPackage(PluginPackage{Plugin: "web-pod", Pkg: builtPackage(t, "web_pod", pod), Read: b.read, Carry: b.carry}); err != nil {
		t.Fatal(err)
	}
	rows := func() (out []string) { // her log's rows of what a state said: who, going or not, and whether she was told
		_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			var d struct {
				Plugin string
				Going  bool
				Told   []string
				Still  string
			}
			if e.Kind == "package-going" && json.Unmarshal(e.Data, &d) == nil {
				out = append(out, strings.TrimSpace(fmt.Sprintf("%s %v %s %s", d.Plugin, d.Going, strings.Join(d.Told, ","), d.Still)))
			}
			return nil
		}, "ontology")
		return out
	}
	is := func(want int, last, what string) {
		t.Helper()
		var got []string
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if got = rows(); len(got) > 0 && got[len(got)-1] == last && goingNow(t, k, "music") == want {
				break
			}
		}
		time.Sleep(60 * time.Millisecond)
		if got = rows(); len(got) == 0 || got[len(got)-1] != last || goingNow(t, k, "music") != want {
			t.Fatalf("%s: her director holds music going %d times, want %d; her log's rows %q, want the last %q", what, goingNow(t, k, "music"), want, got, last)
		}
	}
	state := func(plugin string, on bool) {
		t.Helper()
		if err := k.PackageGoing(plugin, "music", on); err != nil {
			t.Fatal(err)
		}
	}
	state("web-radio", true)
	is(1, "web_radio true noted(begin,music)", "the radio begins")
	state("web-pod", true)
	is(1, "web_pod true  web_radio", "the podcast begins while the radio plays: she holds music going already")
	state("web-radio", false)
	is(1, "web_radio false  web_pod", "the radio ends, the podcast still plays: no end is told")
	state("web-pod", false)
	is(0, "web_pod false noted(end,music)", "the last ends")

	// her own deed ends one while the other still plays
	state("web-radio", true)
	is(1, "web_radio true noted(begin,music)", "the radio again")
	state("web-pod", true)
	is(1, "web_pod true  web_radio", "and the podcast")
	if st, text := askRadio(k, "RADIO_STOP"); st != "done" {
		t.Fatal(st, text)
	}
	is(1, "web_pod true noted(begin,music)", "her stop of the radio: music still goes on, by the podcast")
	state("web-radio", false) // the radio's state says what her deed did: nothing new
	state("web-pod", false)
	is(0, "web_pod false noted(end,music)", "the podcast ends")

	// one is taken away while the other plays
	state("web-radio", true)
	is(1, "web_radio true noted(begin,music)", "the radio once more")
	state("web-pod", true)
	is(1, "web_pod true  web_radio", "both again")
	if err := k.UnloadPackage("web-pod"); err != nil {
		t.Fatal(err)
	}
	is(1, "web_pod false  web_radio", "the podcast's package taken away: the radio still plays")
	// two states said at the same moment: she is told once, whichever was first
	state("web-radio", false)
	is(0, "web_radio false noted(end,music)", "the radio ends, alone")
	if err := k.LoadPackage(PluginPackage{Plugin: "web-pod", Pkg: builtPackage(t, "web_pod", pod), Read: b.read, Carry: b.carry}); err != nil {
		t.Fatal(err)
	}
	// Each is held between its word and her telling until the other has come as far, or 150 ms are over: with one lock
	// from the word to the telling the second cannot come, and she is told once; without it each sees the other going
	// and neither is told (seen in this test's first form, by chance).
	var here atomic.Int32
	atWord = func() {
		here.Add(1)
		for end := time.Now().Add(150 * time.Millisecond); here.Load() < 2 && time.Now().Before(end); time.Sleep(time.Millisecond) {
		}
	}
	before := len(rows())
	state("web-radio", true)
	state("web-pod", true)
	for end := time.Now().Add(3 * time.Second); len(rows()) < before+2 && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
	}
	atWord = nil
	told := 0
	for _, r := range rows()[before:] {
		if strings.Contains(r, "noted(begin,music)") {
			told++
		}
	}
	if got := rows()[before:]; len(got) != 2 || told != 1 || goingNow(t, k, "music") != 1 {
		t.Errorf("two begins at once: rows %q, told %d times, her director holds it %d times", got, told, goingNow(t, k, "music"))
	}
}

// A deed that was sent and is never known (revisor's finding 10f): her link closes its ticket as not known, where
// before nothing was said and the ticket stayed open until the plugin went. Nothing is noted of it: what goes on of
// its class is the plugin's state's word, before and after. And a call that is not answered at all, with nothing to
// come, is closed the same way.
func TestADeedNeverKnownClosesItsTicket(t *testing.T) {
	k := noHome(t, true)
	n := &radioNode{reads: "sounding", say: says("confirmed", "Radio Paradise")}
	radio(t, k, n)
	closed := func() (c int) { // her link's rows of a ticket closed as not known
		_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			if e.Kind == "crossing" && strings.Contains(string(e.Data), "not known, and closed") {
				c++
			}
			return nil
		}, "ontology")
		return c
	}
	wait := func(want int, what string) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); closed() != want && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		}
		if got := closed(); got != want {
			t.Fatalf("%s: %d tickets closed as not known, want %d", what, got, want)
		}
	}
	if st, text := askRadio(k, "RADIO_PLAY"); st != "done" || goingNow(t, k, "music") != 1 {
		t.Fatalf("the play: %s %q, music going %d times", st, text, goingNow(t, k, "music"))
	}
	wait(0, "CONTROL, a deed that was confirmed")

	// a stop that is sent, and whose end never comes (its channel closes with nothing said)
	later := make(chan Carried)
	n.say = func(context.Context) (Carried, error) { return Carried{Status: "sent", Later: later}, nil }
	if st, text := askRadio(k, "RADIO_STOP"); st != "sent" {
		t.Fatalf("the stop: %s %q", st, text)
	}
	wait(0, "sent, its end not yet known")
	close(later)
	wait(1, "its end never known")
	if g := goingNow(t, k, "music"); g != 1 {
		t.Errorf("an end of music that is not known: her director holds music going %d times, want 1 (nothing is noted of it)", g)
	}
	if err := k.PackageGoing("web-radio", "music", false); err != nil { // the radio's state says what is: it stopped
		t.Fatal(err)
	}
	for end := time.Now().Add(2 * time.Second); goingNow(t, k, "music") != 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if g := goingNow(t, k, "music"); g != 0 {
		t.Errorf("the state's word after it: music going %d times, want 0", g)
	}

	// a call that is not answered, and nothing is to come
	n.say = func(context.Context) (Carried, error) { return Carried{}, fmt.Errorf("its process is gone") }
	if st, text := askRadio(k, "RADIO_PLAY"); st != "unknown" {
		t.Fatalf("a play that is not answered: %s %q", st, text)
	}
	wait(2, "not answered, nothing to come")
}
