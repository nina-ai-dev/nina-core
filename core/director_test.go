package core

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// noHome: a core as the car opens it: no world and no home; with, whether its director is open (the test catalog's).
func noHome(t *testing.T, with bool) *Core {
	t.Helper()
	L, err := nlog.Open(filepath.Join(t.TempDir(), "nina.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { L.Close() })
	k, err := Open(context.Background(), Config{Log: L, NoHome: true, Root: t.TempDir(), Temperament: "-"})
	if err != nil {
		t.Fatal(err)
	}
	if with {
		openDirector(t, k)
	}
	return k
}

func openDirector(t *testing.T, k *Core) {
	t.Helper()
	im, _ := filepath.Glob("../testdata/catalog/domains/build/home.image.v-*")
	if len(im) != 1 {
		t.Skipf("the test catalog's image is not built (./build.sh): %v", im)
	}
	if err := k.OpenDirector(DirectorConfig{Image: im[0], Ontology: ontologyDir(t)}); err != nil {
		t.Fatal(err)
	}
}

func goingNow(t *testing.T, k *Core, class string) int {
	t.Helper()
	n, err := k.own.m.Counts()
	if err != nil {
		t.Fatal(err)
	}
	return n["going("+class+")"]
}

func does(k *Core, deed, class string) (bool, string) {
	done, why := k.JudgeDeed("web-radio", "radio", deed, class)
	if done != nil {
		done(true)
	}
	return done != nil, why
}

// With no home and no director nobody would be asked, so no deed is done, and she can say why. CONTROL: the director
// opened, the same deed goes, and one that is nobody's to do is declined by her rules, not for want of them.
func TestWithNoDirectorNoDeedIsDone(t *testing.T) {
	k := noHome(t, false)
	ok, why := does(k, "begin", "music")
	if ok || !strings.Contains(why, "her rules") || !strings.Contains(why, "not running") {
		t.Fatalf("admitted %v with nobody asked: %q", ok, why)
	}
	if err := k.LoadPackage(PluginPackage{Plugin: "x", Pkg: ontolink.Package{Name: "x"}}); err == nil {
		t.Fatal("a package loaded with no director to ask about its acts")
	}
	openDirector(t, k)
	if ok, why := does(k, "begin", "music"); !ok {
		t.Fatalf("CONTROL: her director admits it: %q", why)
	}
	if ok, why := does(k, "begin", "meeting"); ok || strings.Contains(why, "not running") {
		t.Fatalf("CONTROL: a meeting is not hers to begin: %v %q", ok, why)
	}
}

// Her director is opened once, on its own files, and never beside a home's.
func TestADirectorThatCannotBeOpenedIsNamed(t *testing.T) {
	k := noHome(t, false)
	im, _ := filepath.Glob("../testdata/catalog/domains/build/home.image.v-*")
	if len(im) != 1 {
		t.Skip("the test catalog's image is not built (./build.sh)")
	}
	err := k.OpenDirector(DirectorConfig{Image: im[0], Ontology: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "her.rows") {
		t.Fatalf("the missing file is not named: %v", err)
	}
	if ok, _ := does(k, "begin", "music"); ok {
		t.Fatal("a deed went after her director failed to open")
	}
	openDirector(t, k)
	if err := k.OpenDirector(DirectorConfig{Image: im[0], Ontology: ontologyDir(t)}); err == nil {
		t.Fatal("opened twice")
	}
}

// Of what a device keeps one goes on however often it is begun, and one end ends it. CONTROL: what no device keeps
// goes on as often as it is begun (two dishes).
func TestASecondPlayReplacesTheFirst(t *testing.T) {
	k := noHome(t, true)
	for i := 0; i < 3; i++ {
		does(k, "begin", "music")
		if n := goingNow(t, k, "music"); n != 1 {
			t.Fatalf("play %d: %d going", i+1, n)
		}
	}
	if does(k, "end", "music"); goingNow(t, k, "music") != 0 {
		t.Fatal("stopped, and still going")
	}
	does(k, "begin", "cooking")
	if does(k, "begin", "cooking"); goingNow(t, k, "cooking") != 2 {
		t.Fatalf("CONTROL: two dishes: %d", goingNow(t, k, "cooking"))
	}
}

// radioNode: the radio's plugin, as its delegate and its readings.
type radioNode struct {
	mu    sync.Mutex
	calls []string
	reads string // the reading it gives
	say   func(ctx context.Context) (Carried, error)
}

func (n *radioNode) carry(ctx context.Context, verb string, f ontolink.Frame) (Carried, error) {
	n.mu.Lock()
	n.calls = append(n.calls, strings.TrimSpace(verb+" "+f["station"]))
	n.mu.Unlock()
	return n.say(ctx)
}

func (n *radioNode) read(context.Context, string, map[string]any) (string, error) {
	return `{"atoms":["` + n.reads + `"]}`, nil
}

func (n *radioNode) made() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return strings.Join(n.calls, ", ")
}

func says(status, text string) func(context.Context) (Carried, error) {
	return func(context.Context) (Carried, error) { return Carried{Status: status, Text: text}, nil }
}

func radio(t *testing.T, k *Core, n *radioNode) PluginPackage {
	t.Helper()
	pp := PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}
	if err := k.LoadPackage(pp); err != nil {
		t.Fatal(err)
	}
	return pp
}

func askRadio(k *Core, verb string) (string, string) {
	return k.callPackage(context.Background(), FromVoice, "web_radio", map[string]any{"intent": verb, "station": "Radio Paradise"})
}

// A deed is what its delegate says became of it, and her director hears that and nothing before it. An outcome not
// known is neither done nor undone, and the call is made once whatever came of it.
func TestAPackagesDeedIsWhatItsDelegateSays(t *testing.T) {
	k := noHome(t, true)
	n := &radioNode{reads: "sounding"}
	radio(t, k, n)
	for _, c := range []struct {
		name          string
		say           func(context.Context) (Carried, error)
		status, words string
		going         int
	}{
		{"failed", says("failed", "no such station"), "failed", "no such station", 0},
		{"sent", says("sent", "starting"), "sent", "Do not say that it is done", 0},
		{"an error", func(context.Context) (Carried, error) { return Carried{}, errors.New("no answer") }, "unknown", "Not known", 0},
		{"no outcome", says("fine", ""), "unknown", "Not known", 0},
		{"a panic", func(context.Context) (Carried, error) { panic("the node") }, "unknown", "Not known", 0},
		{"confirmed", says("confirmed", "Radio Paradise"), "done", "Radio Paradise", 1}, // CONTROL: this one happened
	} {
		n.calls, n.say = nil, func(ctx context.Context) (Carried, error) {
			if g := goingNow(t, k, "music"); g != 0 {
				t.Errorf("%s: noted before its delegate answered", c.name)
			}
			return c.say(ctx)
		}
		st, text := askRadio(k, "RADIO_PLAY")
		if st != c.status || !strings.Contains(text, c.words) || goingNow(t, k, "music") != c.going || n.made() != "RADIO_PLAY Radio Paradise" {
			t.Errorf("%s: %s %q, going %d, calls %q", c.name, st, text, goingNow(t, k, "music"), n.made())
		}
	}
}

// Its own rules decide before the call, on a reading taken now: nothing is called when they refuse. And WHY they
// refused reaches whoever asked in the plugin's own words: the sentence of the rule of its that refused (stop_none:
// "The radio is not playing."), which it wrote for a person; not the general "its own rules did not take it now".
func TestAPackagesRulesDecideBeforeTheCall(t *testing.T) {
	k := noHome(t, true)
	n := &radioNode{reads: "quiet", say: says("confirmed", "")}
	radio(t, k, n)
	st, text := askRadio(k, "RADIO_STOP")
	if st != "refused" || n.made() != "" {
		t.Fatalf("stop, quiet: %s, calls %q", st, n.made())
	}
	if text != "Not done: The radio is not playing. Say so; do not try another way." {
		t.Errorf("her words for what its own rule refused: %q", text)
	}
	// no rule of its concluded anything (a reading it has no rule for): the general sentence, as before
	n.reads = ""
	if st, text := askRadio(k, "RADIO_STOP"); st != "refused" || n.made() != "" || !strings.Contains(text, "own rules did not take it now") {
		t.Errorf("stop with no reading: %s %q, calls %q", st, text, n.made())
	}
	n.reads = "sounding"
	if st, _ := askRadio(k, "RADIO_STOP"); st != "done" || n.made() != "RADIO_STOP Radio Paradise" {
		t.Fatalf("CONTROL: stop, sounding: %s, calls %q", st, n.made())
	}
}

// A delegate that does not answer is left after CarryWait, and holds nobody meanwhile: her director answers others.
func TestASlowDelegateHoldsNobody(t *testing.T) {
	k := noHome(t, true)
	in := make(chan struct{})
	n := &radioNode{say: func(ctx context.Context) (Carried, error) { close(in); <-ctx.Done(); return Carried{}, ctx.Err() }}
	radio(t, k, n)
	got := make(chan string, 1)
	began := time.Now()
	go func() { st, _ := askRadio(k, "RADIO_PLAY"); got <- st }()
	<-in
	if ok, why := does(k, "begin", "lighting"); !ok || time.Since(began) > CarryWait/2 {
		t.Fatalf("another deed waited %v: %v %q", time.Since(began), ok, why)
	}
	if st := <-got; st != "unknown" || time.Since(began) > CarryWait+time.Second {
		t.Fatalf("%s after %v", st, time.Since(began))
	}
}

// Turned off while a call of it is out, it is taken away at once; its call's outcome is then nobody's; and it loads
// again.
func TestAPackageIsTakenAwayWhileItsCallIsOut(t *testing.T) {
	k := noHome(t, true)
	in, on := make(chan struct{}), make(chan struct{})
	n := &radioNode{say: func(context.Context) (Carried, error) { close(in); <-on; return Carried{Status: "confirmed"}, nil }}
	pp := radio(t, k, n)
	got := make(chan string, 1)
	go func() { st, _ := askRadio(k, "RADIO_PLAY"); got <- st }()
	<-in
	if err := k.UnloadPackage("web-radio"); err != nil {
		t.Fatal(err)
	}
	close(on)
	<-got
	if n := goingNow(t, k, "music"); n != 0 {
		t.Fatalf("%d going of a plugin that is gone", n)
	}
	if st, _ := askRadio(k, "RADIO_PLAY"); st != "refused" {
		t.Fatalf("off, and answered: %s", st)
	}
	n.say = says("confirmed", "")
	if err := k.LoadPackage(pp); err != nil {
		t.Fatal(err)
	}
	if st, text := askRadio(k, "RADIO_PLAY"); st != "done" {
		t.Fatalf("loaded again: %s %q", st, text)
	}
}

// A package that reports to her rules needs what only the link does after an act: refused with a delegate, in words.
func TestAPackageThatReportsHasNoDelegateYet(t *testing.T) {
	k := noHome(t, true)
	n := &radioNode{say: says("confirmed", "")}
	pkg := griddlePackage(t, "griddle")
	if err := k.LoadPackage(PluginPackage{Plugin: "g", Pkg: pkg, Carry: n.carry}); err == nil || !strings.Contains(err.Error(), "delegate") {
		t.Fatalf("%v", err)
	}
	if err := k.LoadPackage(PluginPackage{Plugin: "g", Pkg: pkg}); err != nil {
		t.Fatalf("CONTROL: without one: %v", err)
	}
}

// A deed that was only sent is settled later by its delegate, once: heard, it goes; it failed, or is never known, it
// does not. An error can be settled so too: the call may have arrived. Until then nothing is noted.
func TestADeedOnlySentIsSettledLater(t *testing.T) {
	for _, c := range []struct {
		name  string
		err   error
		later func(chan Carried)
		going int
	}{
		{"heard", nil, func(l chan Carried) { l <- Carried{Status: "confirmed"} }, 1},
		{"heard after no answer", errors.New("no answer"), func(l chan Carried) { l <- Carried{Status: "confirmed"} }, 1},
		{"failed", nil, func(l chan Carried) { l <- Carried{Status: "failed", Text: "no sound"} }, 0},
		{"never known", nil, func(l chan Carried) { close(l) }, 0},
		{"no outcome", nil, func(l chan Carried) { l <- Carried{Status: "fine"} }, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := noHome(t, true)
			later := make(chan Carried, 1)
			n := &radioNode{reads: "sounding", say: func(context.Context) (Carried, error) { return Carried{Status: "sent", Later: later}, c.err }}
			radio(t, k, n)
			if st, text := askRadio(k, "RADIO_PLAY"); st != "sent" && st != "unknown" {
				t.Fatalf("%s %q", st, text)
			}
			if g := goingNow(t, k, "music"); g != 0 {
				t.Fatalf("noted before it was heard")
			}
			c.later(later)
			said := waitLog(t, k, "package-carry-later")
			if g := goingNow(t, k, "music"); g != c.going {
				t.Fatalf("going %d, want %d: %s", g, c.going, said)
			}
		})
	}
}

// A plugin taken away before its deed is settled: nothing is left to settle, and a late word begins nothing.
func TestALateWordOfAPluginTakenAwayBeginsNothing(t *testing.T) {
	k := noHome(t, true)
	later := make(chan Carried, 1)
	n := &radioNode{reads: "sounding", say: func(context.Context) (Carried, error) { return Carried{Status: "sent", Later: later}, nil }}
	radio(t, k, n)
	askRadio(k, "RADIO_PLAY")
	if err := k.UnloadPackage("web-radio"); err != nil {
		t.Fatal(err)
	}
	later <- Carried{Status: "confirmed"}
	waitLog(t, k, "package-carry-later")
	if g := goingNow(t, k, "music"); g != 0 {
		t.Fatalf("going %d with no radio", g)
	}
}

// waitLog waits for a row of her log of this kind and gives its data.
func waitLog(t *testing.T, k *Core, kind string) (data string) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			if e.Kind == kind {
				data = string(e.Data)
			}
			return nil
		}, "ontology")
		if data != "" {
			return data
		}
	}
	t.Fatalf("her log has no %s", kind)
	return ""
}

// Many ask at once, and each is answered as if alone.
func TestManyAskHerDirectorAtOnce(t *testing.T) {
	k := noHome(t, true)
	var wrong atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				a, _ := does(k, "begin", "music")
				if b, _ := does(k, "begin", "meeting"); !a || b {
					wrong.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if wrong.Load() != 0 || goingNow(t, k, "music") != 1 {
		t.Fatalf("%d wrong, %d going", wrong.Load(), goingNow(t, k, "music"))
	}
}

// Her core's beat runs with a director and no home: what thinks of a world finds none, and stops there.
func TestHerBeatRunsWithADirectorAndNoHome(t *testing.T) {
	k := noHome(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	k.Run(ctx, 50*time.Millisecond)
	if ok, why := does(k, "begin", "music"); !ok {
		t.Fatalf("after its beats: %q", why)
	}
}

func askRadioAs(k *Core, verb, force, quote string) (string, string) {
	ctx := context.Background()
	if force != "" {
		ctx = dialoguegate.WithForce(ctx, force)
	}
	if quote != "" {
		ctx = dialoguegate.WithQuote(ctx, quote)
	}
	return k.callPackage(ctx, FromVoice, "web_radio", map[string]any{"intent": verb, "station": "Radio Paradise"})
}

// What the turn behind a call was reaches her director with a package's deed, as with a deed of her own tools: a
// question about the radio does not play it. Revisor's finding 2 (s-9421bfa0, step 4): before, every call was asked as
// the owner's plain request, whatever was said.
func TestWhatWasSaidReachesHerDirectorWithAPackagesDeed(t *testing.T) {
	k := noHome(t, true)
	n := &radioNode{reads: "sounding", say: says("confirmed", "Radio Paradise")}
	radio(t, k, n)
	for _, c := range []struct {
		name, force, quote string
		called             bool
	}{
		{"a question", dialoguegate.Question, "", false},
		{"a statement", "statement", "", false},
		{"a supposition", "supposition", "", false},
		{"a request in their words", dialoguegate.Request, "t1|play radio paradise", true}, // CONTROL
		{"nobody's turn (a button, a test)", "", "", true},                                 // CONTROL: as before
	} {
		n.calls = nil
		st, text := askRadioAs(k, "RADIO_PLAY", c.force, c.quote)
		if called := n.made() != ""; called != c.called {
			t.Errorf("%s: called %v, want %v (%s %q)", c.name, called, c.called, st, text)
		}
	}
}

// Where she has no home, her log says which of her rules each question to her director fired, with the rule's own
// sentence, its slots bound: the "why" beside the "what" of her trace (the car's narration card reads it).
func TestHerLogSaysWhichRuleFiredAndItsSentence(t *testing.T) {
	k := noHome(t, true)
	n := &radioNode{reads: "sounding", say: says("confirmed", "Radio Paradise")}
	radio(t, k, n)
	fired := func() (out []string) {
		_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			var d struct {
				Cause string
				Rules []struct{ Rule, Says string }
			}
			if e.Kind == "fired" && json.Unmarshal(e.Data, &d) == nil {
				for _, r := range d.Rules {
					out = append(out, d.Cause+" | "+r.Rule+" | "+r.Says)
				}
			}
			return nil
		}, "ontology")
		return out
	}
	if got := fired(); len(got) != 0 {
		t.Fatalf("before anything was asked: %q", got)
	}
	askRadioAs(k, "RADIO_PLAY", dialoguegate.Question, "t1|is the radio on")
	got := fired()
	if len(got) != 1 || !strings.HasPrefix(got[0], "owner: RADIO_PLAY of web_radio | leave[") || !strings.Contains(got[0], "F=question") ||
		!strings.Contains(got[0], "what was said was a question") || strings.Contains(got[0], "{") {
		t.Fatalf("a question about the radio: %q, want the rule that left it and its sentence with its slots bound", got)
	}
	askRadioAs(k, "RADIO_PLAY", dialoguegate.Request, "t2|play radio paradise")
	got = fired()
	if len(got) < 2 || !strings.Contains(got[1], "| admit[") || n.made() == "" {
		t.Errorf("a request in their own words: %q", got)
	}
	// the call's own row names the same cause as the rows of the rules its question fired: by it they are one step
	var calls, own int
	_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		var d struct{ Cause string }
		if e.Kind == "package-call" && json.Unmarshal(e.Data, &d) == nil {
			calls++
			for _, row := range got {
				if strings.HasPrefix(row, d.Cause+" | ") {
					own++
					break
				}
			}
		}
		return nil
	}, "ontology")
	if calls != 2 || own != 2 {
		t.Errorf("%d calls in her log, %d with the cause of the rules they fired, want 2 and 2 (%q)", calls, own, got)
	}
	for _, row := range got {
		if strings.Contains(row, "{") || strings.HasSuffix(row, "| ") {
			t.Errorf("a rule with no sentence, or one not bound: %q", row)
		}
	}
}

// A deed her director doubts has a way to a yes: the ticket is kept, the person is asked once, their yes makes the rest
// of the deed (its rules on a reading taken then, the one call, what became of it), and their no drops it. Revisor's
// finding 3: before, the ticket was kept by nobody and the question came round without end.
func TestADoubtedPackagesDeedGoesOnThePersonsYes(t *testing.T) {
	k := noHome(t, true)
	n := &radioNode{reads: "sounding", say: says("confirmed", "Radio Paradise")}
	radio(t, k, n)
	unquoted := func() (string, string) { return askRadioAs(k, "RADIO_PLAY", dialoguegate.Request, "none") }

	st, text := unquoted() // a request the interpreter read with no words of the person's: her rules hold it
	if st != "refused" || !strings.Contains(text, "Ask them now, once, exactly this") || n.made() != "" || len(k.Asking()) != 1 {
		t.Fatalf("held: %s %q, calls %q, asking %v", st, text, n.made(), k.Asking())
	}
	if answered, became := k.ConfirmSays(ViaRoom, "no"); !answered || n.made() != "" || len(k.Asking()) != 0 {
		t.Fatalf("a no: answered %v %q, calls %q, asking %v", answered, became, n.made(), k.Asking())
	}

	unquoted()
	answered, became := k.ConfirmSays(ViaRoom, "yes")
	if !answered || n.made() != "RADIO_PLAY Radio Paradise" || goingNow(t, k, "music") != 1 || len(k.Asking()) != 0 {
		t.Fatalf("a yes: answered %v %q, calls %q, going %d, asking %v", answered, became, n.made(), goingNow(t, k, "music"), k.Asking())
	}
	if !strings.Contains(became, "Radio Paradise") {
		t.Errorf("what became of the yes: %q", became)
	}

	// a yes to a deed its plugin only took is not "done"
	n.calls, n.say = nil, says("sent", "starting")
	unquoted()
	if _, became := k.ConfirmSays(ViaRoom, "yes"); n.made() == "" || strings.Contains(became, "Done") || !strings.Contains(became, "not yet seen") {
		t.Errorf("a yes to a deed only sent: calls %q, %q", n.made(), became)
	}
	n.say = says("confirmed", "Radio Paradise")

	// the yes makes the rest of the deed, its own rules too: a stop held while it plays, answered when it is quiet
	n.calls = nil
	if st, _ := askRadioAs(k, "RADIO_STOP", dialoguegate.Request, "none"); st != "refused" || len(k.Asking()) != 1 {
		t.Skipf("her rules do not hold an unquoted stop (%s): the last part has no case here", st)
	}
	n.reads = "quiet"
	if _, became := k.ConfirmSays(ViaRoom, "yes"); n.made() != "" || !strings.Contains(became, "The radio is not playing.") { // its refusing rule's own sentence
		t.Errorf("a yes to what its rules then refuse: calls %q, %q", n.made(), became)
	}
}
