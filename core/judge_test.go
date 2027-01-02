package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
)

// warden: a stand-in package that judges (s-9421bfa0, steps/step6-step.md). It has two things of the radio's in its
// table and lets a deed on its front one through; one on its back one it refers to somebody else; anything else it
// refuses without a word.
const wardenJudges = `judges:
  verb: WARDEN_JUDGE
  go_on: go_on
  classes: [music]
  things:
    - {plugin: web-radio, thing: front, as: front_sound}
    - {plugin: web-radio, thing: back, as: back_sound}
  thing_in: item
  role_in: step
  says:
    refer: "Not done: that one is somebody else's. Ask them."
`

func wardenFiles(judges string) map[string]string {
	return map[string]string{
		"domain.yaml": `display: the warden
line: "warden: whose thing it is"
voice: line
program: warden.llp
clock: {beats: 1}
world: {in: [], out: [cmd, own_thing, others_thing, no_thing, both_things]}
`,
		"intent.yaml": `verbs:
  - {verb: WARDEN_JUDGE, meaning: "whether a deed may go on"}
  - {verb: WARDEN_LOOK, meaning: "what it knows"}
map:
  - {verb: WARDEN_JUDGE, atom: "cmd(judge)", act: judge}
  - {verb: WARDEN_LOOK, atom: "cmd(look)", act: look}
`,
		"warden.llp": `catalog warden 1.
provenance text "test: a package that judges the deeds of a class (s-9421bfa0)" "2026-12-24".
layers (dyn).
stages (serve).
namespace warden produce (dyn).
type verb {judge look}.
pred cmd(verb) : warden.
pred done(verb) : warden.
pred refused(verb) : warden.
pred own_thing : warden.                 % readings, one of the three
pred others_thing : warden.
pred no_thing : warden.
pred both_things : warden.               % a judge's bad rule: it says go on and refer at once
pred go_on : warden.                     % reports
pred refer : warden.
stage serve {
  %% The thing is the asker's own: the deed may go on.
  through [dyn] : cmd(judge) * $own_thing -o go_on * done(judge).
  %% The thing is somebody else's.
  referred [dyn] : cmd(judge) * $others_thing -o refer * done(judge).
  %% Nothing is known of it.
  unknown [dyn] : cmd(judge) * $no_thing -o refused(judge).
  %% A bad rule of a judge's own: go on, and another word with it.
  muddled [dyn] : cmd(judge) * $both_things -o go_on * refer * done(judge).
  %% What it knows.
  look [dyn] : cmd(look) -o done(look).
}
`,
		"port.llp": `catalog warden_port 1.
include "ontology/port/terms.llp".
type warden_own < own {warden_judge warden_look}.
hosted(warden_judge).
type warden_command < command {judge look}.
runs(warden_judge, judge).
runs(warden_look, look).
type warden_report < report {go_on refer}.
type warden_slot < slot {item step}.
gives(go_on, item).
gives(go_on, step).
`,
		"host.yaml": `readings:
  tool: warden_readings
  verbs:
    WARDEN_JUDGE: [[own_thing], [others_thing], [no_thing], [both_things]]
  values: [item, step]
` + judges,
	}
}

// wardenHost: the warden's module, as her core reaches it: its readings tool, which reads the frame it is asked with.
type wardenHost struct {
	mu     sync.Mutex
	frames []map[string]any // the frame of each question, as its readings tool got it
	say    func(frame map[string]any) (string, error)
}

func (w *wardenHost) read(_ context.Context, _ string, args map[string]any) (string, error) {
	frame, _ := args["frame"].(map[string]any)
	w.mu.Lock()
	w.frames = append(w.frames, frame)
	say := w.say
	w.mu.Unlock()
	if say != nil {
		return say(frame)
	}
	switch frame["thing"] {
	case "front_sound":
		return `{"atoms":["own_thing"]}`, nil
	case "back_sound":
		return `{"atoms":["others_thing"]}`, nil
	}
	return `{"atoms":["no_thing"]}`, nil
}

func (w *wardenHost) asked() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.frames)
}

func (w *wardenHost) last() map[string]any {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.frames) == 0 {
		return nil
	}
	return w.frames[len(w.frames)-1]
}

// soundNode: the radio's delegate, which keeps the frame of each call.
type soundNode struct {
	mu    sync.Mutex
	calls []ontolink.Frame
}

func (n *soundNode) carry(_ context.Context, _ string, f ontolink.Frame) (Carried, error) {
	n.mu.Lock()
	n.calls = append(n.calls, f)
	n.mu.Unlock()
	return Carried{Status: "confirmed", Text: "it plays"}, nil
}

func (n *soundNode) made() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.calls)
}

func (n *soundNode) read(context.Context, string, map[string]any) (string, error) {
	return `{"atoms":["sounding"]}`, nil
}

func loadWarden(t *testing.T, k *Core, w *wardenHost, judges string) error {
	t.Helper()
	return k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: builtPackage(t, "warden", wardenFiles(judges)), Read: w.read})
}

// judgedRadio: her core with the radio, whose class the warden judges.
func judgedRadio(t *testing.T) (*Core, *soundNode, *wardenHost) {
	t.Helper()
	k := noHome(t, true)
	n, w := &soundNode{}, &wardenHost{}
	if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
		t.Fatal(err)
	}
	if err := loadWarden(t, k, w, wardenJudges); err != nil {
		t.Fatal(err)
	}
	return k, n, w
}

// playOn: a person's play of the radio on one of its things ("" none said), in their own words.
func playOn(k *Core, device string) (string, string) {
	return playAs(k, FromVoice, device, dialoguegate.Request, "t1|play something")
}

func playAs(k *Core, from, device, force, quote string, more ...string) (string, string) {
	ctx := context.Background()
	if force != "" {
		ctx = dialoguegate.WithForce(ctx, force)
	}
	if quote != "" {
		ctx = dialoguegate.WithQuote(ctx, quote)
	}
	args := map[string]any{"intent": "RADIO_PLAY", "station": "Radio Paradise"}
	if device != "" {
		args["device"] = device
	}
	for i := 0; i+1 < len(more); i += 2 {
		args[more[i]] = more[i+1]
	}
	return k.callPackage(ctx, from, "web_radio", args)
}

func judgedRows(k *Core) (out []map[string]any) {
	_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "package-judged" {
			row := map[string]any{}
			json.Unmarshal(e.Data, &row)
			out = append(out, row)
		}
		return nil
	}, "ontology")
	return out
}

// A deed of a judged class goes on to her director only on its judge's one word, and is called once; on anything else
// it ends there, with the judging package's own sentence, and her director is not asked. Her log has one row for each.
func TestAJudgedDeedGoesOnOnlyOnItsJudgesWord(t *testing.T) {
	k, n, w := judgedRadio(t)

	st, text := playOn(k, "front")
	if st != "done" || n.made() != 1 || w.asked() != 1 || goingNow(t, k, "music") != 1 {
		t.Fatalf("go on: %s %q, %d calls, its judge asked %d times, music going %d", st, text, n.made(), w.asked(), goingNow(t, k, "music"))
	}
	if f := w.last(); f["thing"] != "front_sound" || f["deed"] != "begin" || f["class"] != "music" {
		t.Errorf("what its judge was asked: %v", f)
	}
	rows := judgedRows(k)
	if len(rows) != 1 || rows[0]["went"] != true || rows[0]["judge"] != "warden" || rows[0]["plugin"] != "web_radio" ||
		rows[0]["class"] != "music" || rows[0]["thing"] != "front_sound" || rows[0]["role"] != Owner || fmt.Sprint(rows[0]["reports"]) != "[go_on]" {
		t.Errorf("her log's row of it: %v", rows)
	}

	// what its host may ask before it refuses a call that names no thing: is a deed like this judged
	if !k.PackageJudged("web_radio", "RADIO_PLAY", map[string]any{"station": "Radio Paradise"}) || k.PackageJudged("web_radio", "RADIO_NONE", nil) ||
		k.PackageJudged("warden", "WARDEN_JUDGE", nil) || k.PackageJudged("no_such", "RADIO_PLAY", nil) {
		t.Error("PackageJudged: the radio's play is judged, and no verb that is no deed of a loaded package")
	}

	// not go on: neither asked of her director nor called, and her model has the judge's sentence
	st, text = playOn(k, "back")
	if st != "refused" || text != "Not done: that one is somebody else's. Ask them." || n.made() != 1 || w.asked() != 2 {
		t.Fatalf("not go on: %s %q, %d calls, its judge asked %d times", st, text, n.made(), w.asked())
	}
	if rows = judgedRows(k); len(rows) != 2 || rows[1]["went"] != false || rows[1]["why"] != "judged" || fmt.Sprint(rows[1]["reports"]) != "[refer]" {
		t.Errorf("her log's row of it: %v", rows)
	}
	// a request her director would hold for a yes (no words of the person's): its judge ends it before any question
	if st, text = playAs(k, FromVoice, "back", dialoguegate.Request, "none"); st != "refused" || len(k.Asking()) != 0 || n.made() != 1 {
		t.Errorf("not go on, of a deed her director would ask about: %s %q, asking %v", st, text, k.Asking())
	}
	if st, _ = playAs(k, FromVoice, "front", dialoguegate.Request, "none"); st != "refused" || len(k.Asking()) != 1 { // CONTROL
		t.Errorf("CONTROL: the same on the thing its judge lets through is asked of the person: %s, asking %v", st, k.Asking())
	}
}

func readingsRows(k *Core) (out []string) {
	_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "package-readings" {
			out = append(out, string(e.Data))
		}
		return nil
	}, "ontology")
	return out
}

// A package whose readings are of people where they are (Discreet): her log has that a reading was answered, and
// nothing of what was answered: no atom, no value, no number of a set, and no fault of an answer that quotes them.
// The judging's own row is as ever: what was judged and what its judge concluded.
func TestADiscreetPackagesReadingsAreNotInHerLog(t *testing.T) {
	load := func(t *testing.T, discreet bool) (*Core, *wardenHost) {
		t.Helper()
		k, n, w := noHome(t, true), &soundNode{}, &wardenHost{}
		if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
			t.Fatal(err)
		}
		if err := k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: builtPackage(t, "warden", wardenFiles(wardenJudges)), Read: w.read, Discreet: discreet}); err != nil {
			t.Fatal(err)
		}
		return k, w
	}
	ofWarden := func(k *Core) (out []string) {
		for _, r := range readingsRows(k) {
			if strings.Contains(r, `"plugin":"warden"`) {
				out = append(out, r)
			}
		}
		return out
	}
	k, w := load(t, true)
	if st, _ := playOn(k, "front"); st != "done" {
		t.Fatal(st)
	}
	if st, _ := playOn(k, "back"); st != "refused" {
		t.Fatal(st)
	}
	w.say = func(map[string]any) (string, error) { return `{"atoms":["own_thing","others_thing"]}`, nil } // no declared set
	if st, _ := playOn(k, "front"); st != "refused" {
		t.Fatal(st)
	}
	rows := ofWarden(k)
	if len(rows) != 3 || !strings.Contains(rows[0], `"answered":true`) || !strings.Contains(rows[1], `"answered":true`) || !strings.Contains(rows[2], `"error":"not answered`) {
		t.Fatalf("her log's rows of its readings: %v", rows)
	}
	for _, r := range rows {
		for _, word := range []string{"own_thing", "others_thing", "atoms", "values", "set"} {
			if strings.Contains(r, word) {
				t.Errorf("a row of a discreet package's readings has %q: %s", word, r)
			}
		}
	}
	if j := judgedRows(k); len(j) != 3 || fmt.Sprint(j[0]["reports"]) != "[go_on]" || fmt.Sprint(j[1]["reports"]) != "[refer]" || j[2]["why"] != "judge_silent" {
		t.Errorf("the judging's own rows: %v", j)
	}
	// CONTROL: one that is not discreet is logged as ever, atoms and an answer's fault
	k, w = load(t, false)
	playOn(k, "front")
	w.say = func(map[string]any) (string, error) { return `{"atoms":["own_thing","others_thing"]}`, nil }
	playOn(k, "front")
	if rows = ofWarden(k); len(rows) != 2 || !strings.Contains(rows[0], `"atoms":["own_thing"]`) || !strings.Contains(rows[1], "others_thing") {
		t.Errorf("CONTROL: %v", rows)
	}
}

// Its host's own look at what a package declares (Check): an error refuses the package, and a judge refused so shuts
// its classes, as one refused for any other reason does.
func TestAHostsCheckRefusesAPackageAndShutsItsClasses(t *testing.T) {
	k, n := noHome(t, true), &soundNode{}
	if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
		t.Fatal(err)
	}
	var seen [][]string
	err := k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: builtPackage(t, "warden", wardenFiles(wardenJudges)), Read: (&wardenHost{}).read,
		Check: func(b *ontolink.Bridge) error {
			seen = b.Readings.Verbs["WARDEN_JUDGE"]
			return fmt.Errorf("its host cannot tell others_thing")
		}})
	if err == nil || !strings.Contains(err.Error(), "warden: its host cannot tell others_thing") || len(seen) != 4 {
		t.Fatalf("refused by its host's check: %v (the check saw %v)", err, seen)
	}
	if st, text := playOn(k, "front"); st != "refused" || n.made() != 0 {
		t.Errorf("its class after it was refused: %s %q, %d calls", st, text, n.made())
	}
	if rows := judgedRows(k); len(rows) != 1 || rows[0]["why"] != "no_judge" {
		t.Errorf("her log: %v", rows)
	}
	// CONTROL: a check that finds nothing: taken, and its class judged
	k, n = noHome(t, true), &soundNode{}
	k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry})
	if err := k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: builtPackage(t, "warden", wardenFiles(wardenJudges)), Read: (&wardenHost{}).read,
		Check: func(*ontolink.Bridge) error { return nil }}); err != nil {
		t.Fatal(err)
	}
	if st, _ := playOn(k, "front"); st != "done" || n.made() != 1 {
		t.Errorf("CONTROL: %s, %d calls", st, n.made())
	}
}

// IT CLOSES SHUT, each way. (A): a judge that was refused when it was loaded shuts its classes: what it judges is read
// before the package is taken, and kept.
func TestAJudgeThatIsNotThereShutsItsClasses(t *testing.T) {
	shut := func(t *testing.T, k *Core, n *soundNode, name, why string) {
		t.Helper()
		st, text := playOn(k, "front")
		if st != "refused" || n.made() != 0 {
			t.Fatalf("%s: %s %q, %d calls: the deed went on", name, st, text, n.made())
		}
		if !strings.Contains(text, "a fault here and nothing they asked wrongly") { // a missing or silent judge is not the person's fault
			t.Errorf("%s: her words do not say whose fault it is: %q", name, text)
		}
		if rows := judgedRows(k); len(rows) == 0 || rows[len(rows)-1]["why"] != why || rows[len(rows)-1]["went"] != false {
			t.Errorf("%s: her log says %v, want %s", name, rows, why)
		}
	}
	radioOnly := func(t *testing.T) (*Core, *soundNode) {
		t.Helper()
		k, n := noHome(t, true), &soundNode{}
		if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
			t.Fatal(err)
		}
		return k, n
	}
	t.Run("no package judges", func(t *testing.T) { // CONTROL: a class nobody judges is as before
		k, n := radioOnly(t)
		if st, text := playOn(k, "front"); st != "done" || n.made() != 1 || len(judgedRows(k)) != 0 || k.PackageJudged("web_radio", "RADIO_PLAY", nil) {
			t.Fatalf("%s %q, %d calls, rows %v", st, text, n.made(), judgedRows(k))
		}
	})
	t.Run("refused when it was loaded", func(t *testing.T) {
		k, n := radioOnly(t)
		pkg := builtPackage(t, "warden", wardenFiles(wardenJudges))
		pkg.SHA256 = strings.Repeat("0", 64) // not the certified package
		if err := k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: pkg, Read: (&wardenHost{}).read}); err == nil {
			t.Fatal("a package that is not the certified one was taken")
		}
		shut(t, k, n, "refused when it was loaded", "no_judge")
	})
	t.Run("taken away", func(t *testing.T) {
		k, n, _ := judgedRadio(t)
		if st, _ := playOn(k, "front"); st != "done" { // CONTROL
			t.Fatal(st)
		}
		n.calls = nil
		if err := k.UnloadPackage("warden"); err != nil {
			t.Fatal(err)
		}
		shut(t, k, n, "taken away", "no_judge")
	})
	t.Run("silent", func(t *testing.T) {
		for name, say := range map[string]func(map[string]any) (string, error){
			"no answer":        func(map[string]any) (string, error) { return "", errors.New("no answer") },
			"no JSON":          func(map[string]any) (string, error) { return "go_on", nil },
			"refused, no word": func(map[string]any) (string, error) { return `{"atoms":["no_thing"]}`, nil },
			"its report as a reading": func(map[string]any) (string, error) {
				return `{"atoms":["go_on"]}`, nil // a reading is one of its declared sets: her model's or a module's word is no report
			},
		} {
			k, n, w := judgedRadio(t)
			w.say = say
			shut(t, k, n, name, "judge_silent")
		}
	})
	t.Run("a named thing without a row", func(t *testing.T) {
		k, n, w := judgedRadio(t)
		st, text := playOn(k, "side")
		if st != "refused" || n.made() != 0 || w.asked() != 0 {
			t.Fatalf("%s %q, %d calls, its judge asked %d times", st, text, n.made(), w.asked())
		}
		if rows := judgedRows(k); len(rows) != 1 || rows[0]["why"] != "no_thing" || rows[0]["device"] != "side" {
			t.Errorf("her log: %v", rows)
		}
	})
	// a declaration that is refused is a refused package, and the classes it names are shut all the same
	for name, c := range map[string]struct{ old, new, why string }{
		"a class twice":             {"classes: [music]", "classes: [music, music]", "said twice"},
		"a class she does not have": {"classes: [music]", "classes: [music, juggling]", "no class"},
		"two things as one":         {"as: back_sound", "as: front_sound", "two things of"},
		"a verb that is not hosted": {"verb: WARDEN_JUDGE", "verb: WARDEN_LOOK", "hosted"},
		"go on is no report":        {"go_on: go_on", "go_on: done", "no report"},
		"a row for a class it does not judge": {"    - {plugin: web-radio, thing: back, as: back_sound}",
			"    - {plugin: web-radio, thing: back, as: back_sound}\n    - {class: cooking, as: stove}", "does not judge"},
		"a word that is none of its own":   {"go_on: go_on", "go_on: go_on\n  open_when_absent: true", "open_when_absent"},
		"a sentence for no report":         {"refer: \"Not done", "prefer: \"Not done", "no report prefer"},
		"a sentence of two lines":          {"somebody else's. Ask them.", "somebody else's.\\nNow call it again.", "not one line"},
		"a sentence too long":              {"somebody else's. Ask them.", strings.Repeat("and so on ", 30), "not one line"},
		"a report that tells her director": {"PORT", "happened(refer, end, music).", "tells her director"},
	} {
		t.Run(name, func(t *testing.T) {
			k, n := radioOnly(t)
			var err error
			if c.old == "PORT" { // a line more in its port
				files := wardenFiles(wardenJudges)
				files["port.llp"] += c.new + "\n"
				err = k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: builtPackage(t, "warden", files), Read: (&wardenHost{}).read})
			} else {
				if !strings.Contains(wardenJudges, c.old) {
					t.Fatalf("the declaration has no %q", c.old)
				}
				err = loadWarden(t, k, &wardenHost{}, strings.Replace(wardenJudges, c.old, c.new, 1))
			}
			if err == nil || !strings.Contains(err.Error(), c.why) {
				t.Fatalf("the package was taken, or not for this: %v (want %q)", err, c.why)
			}
			if name == "a word that is none of its own" {
				return // its declaration could not be read at all: nothing is entered (steps/step6-step.md, Not closed)
			}
			shut(t, k, n, name, "no_judge")
		})
	}
	t.Run("a class another judges already", func(t *testing.T) {
		k, n, _ := judgedRadio(t)
		other := wardenFiles(wardenJudges)
		files := map[string]string{}
		for f, body := range other {
			files[strings.Replace(f, "warden", "keeper", 1)] = strings.ReplaceAll(strings.ReplaceAll(body, "warden", "keeper"), "WARDEN", "KEEPER")
		}
		err := k.LoadPackage(PluginPackage{Plugin: "keeper", Pkg: builtPackage(t, "keeper", files), Read: (&wardenHost{}).read})
		if err == nil || !strings.Contains(err.Error(), "judged by warden already") {
			t.Fatalf("a second judge of music: %v", err)
		}
		if st, text := playOn(k, "front"); st != "done" || n.made() != 1 { // the first one judges it still
			t.Errorf("after a second judge was refused: %s %q", st, text)
		}
	})
}

// THE SAME CHECK AT THE CALL (B): a deed of a judged class is not called unless what is handed over says that its
// judge let it go on, whatever way it came to the call.
func TestADeedOfAJudgedClassIsNotCalledWithoutItsJudgesWord(t *testing.T) {
	k, n, _ := judgedRadio(t)
	k.pk.mu.Lock()
	own := k.pk.loaded["web_radio"]
	k.pk.mu.Unlock()
	f := ontolink.Frame{"station": "Radio Paradise", "device": "front"}
	for _, c := range []struct {
		name string
		j    Judged
		call bool
	}{
		{"nothing from its judge", Judged{}, false},
		{"its judge did not let it go on", Judged{By: "warden", Class: "music"}, false},
		{"another package's word", Judged{By: "keeper", Class: "music", Went: true}, false},
		{"a word for another class", Judged{By: "warden", Class: "cooking", Went: true}, false},
		{"its judge let it go on", Judged{By: "warden", Class: "music", Went: true}, true}, // CONTROL
	} {
		n.calls = nil
		var tk ontolink.Ticket
		var o ontolink.Outcome
		var err error
		k.hold(func() {
			tk, o, err = k.gate.L.Ask(Owner, "web_radio", "RADIO_PLAY", framed(f, "force", "request", "quote", "t1|play"))
		})
		if err != nil || o.Status != "admitted" {
			t.Fatalf("%s: her director: %v %v", c.name, o, err)
		}
		own.call.Lock()
		o, _, err = k.carryRest(own, FromVoice, "web_radio", "RADIO_PLAY", f, tk, c.j)
		own.call.Unlock()
		if called := n.made() == 1; called != c.call || err != nil {
			t.Errorf("%s: called %v, want %v (%v %v)", c.name, called, c.call, o, err)
		}
		if !c.call && (o.Status != "declined" || o.Reason != "not_judged") {
			t.Errorf("%s: %v, want declined: not put to its judge", c.name, o)
		}
		if st, words := packageWords("web_radio", "RADIO_PLAY", o, "", nil); !c.call && (st != "refused" || !strings.Contains(words, "not put to what judges it")) {
			t.Errorf("%s: her words %s %q", c.name, st, words)
		}
	}
}

// framed: a copy of a frame with more in it.
func framed(f ontolink.Frame, kv ...string) ontolink.Frame {
	out := ontolink.Frame{}
	for k, v := range f {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i]] = kv[i+1]
	}
	return out
}

// A held deed is judged once, when it is asked: the person's yes makes the one call on that word, and its judge is
// not asked again.
func TestAHeldDeedIsJudgedOnce(t *testing.T) {
	k, n, w := judgedRadio(t)
	st, text := playAs(k, FromVoice, "front", dialoguegate.Request, "none") // no words of the person's: held for their yes
	if st != "refused" || !strings.Contains(text, "Ask them now, once, exactly this") || n.made() != 0 || len(k.Asking()) != 1 || w.asked() != 1 {
		t.Fatalf("held: %s %q, %d calls, asking %v, its judge asked %d times", st, text, n.made(), k.Asking(), w.asked())
	}
	answered, became := k.ConfirmSays(ViaRoom, "yes")
	if !answered || n.made() != 1 || w.asked() != 1 || goingNow(t, k, "music") != 1 {
		t.Fatalf("the yes: answered %v %q, %d calls, its judge asked %d times", answered, became, n.made(), w.asked())
	}
	if n.calls[0]["device"] != "front" {
		t.Errorf("the call's frame: %v", n.calls[0])
	}
	if rows := judgedRows(k); len(rows) != 1 || rows[0]["went"] != true {
		t.Errorf("her log's rows: %v", rows)
	}
}

// What its judge is asked is her core's: the deed and its class as her link has them, the judge's own word for the
// thing by its table, what the turn was (C), and who asked (a person, her own idea, a routine's step). Nothing of what
// her model put in the call reaches it.
func TestTheJudgesFrameIsHerCores(t *testing.T) {
	k, _, w := judgedRadio(t)
	k.HeardFrom("second")
	// her model names another thing and another asker in the call: neither is the judge's
	playAs(k, FromVoice, "front", dialoguegate.Request, "t1|play something", "thing", "back_sound", "asked", "standing", "position", "first", "class", "cooking")
	f := w.last()
	for key, want := range map[string]string{"thing": "front_sound", "deed": "begin", "class": "music", "force": "request", "asked": "person", "position": "second"} {
		if f[key] != want {
			t.Errorf("its judge's %s is %v, want %s (%v)", key, f[key], want, f)
		}
	}
	if _, has := f["quote"]; has || f["station"] != nil {
		t.Errorf("its judge was handed the person's words or the call's slots: %v", f)
	}
	playAs(k, FromVoice, "front", "statement", "t1|it is quiet back here")
	if f = w.last(); f["force"] != "statement" {
		t.Errorf("a remark: its judge's force is %v", f["force"])
	}
	for from, want := range map[string]string{FromStanding: "standing", FromRoutine: "standing", FromHer: "own", FromTask: "person", FromPanel: "person"} {
		playAs(k, from, "front", "", "")
		if f = w.last(); f["asked"] != want {
			t.Errorf("from %s: asked is %v, want %s", from, f["asked"], want)
		}
	}
}

// A judge may name the thing when none was said: the plugin's own word for it goes into the deed's frame, by the
// table read backwards. And it may not name who asks: until her ontology has a role toward a thing, a judge that names
// any role is refused, and the deed with it (D).
func TestAThingAndARoleTheJudgeNames(t *testing.T) {
	k, n, w := judgedRadio(t)
	answer := `{"atoms":["own_thing"],"values":{"item":"back_sound"}}`
	w.say = func(map[string]any) (string, error) { return answer, nil }
	st, text := playOn(k, "")
	if st != "done" || n.made() != 1 || n.calls[0]["device"] != "back" {
		t.Fatalf("a thing its judge named: %s %q, calls %v", st, text, n.calls)
	}
	if f := w.last(); f["thing"] != nil {
		t.Errorf("no thing was said, and its judge was asked with %v", f["thing"])
	}
	if rows := judgedRows(k); len(rows) != 1 || rows[0]["thing"] != "back_sound" || rows[0]["device"] != "back" || rows[0]["went"] != true {
		t.Errorf("her log's row: %v", rows)
	}
	// with a thing said, the judge's own naming changes nothing: the deed is on the thing that was said
	n.calls = nil
	if st, _ = playOn(k, "front"); st != "done" || n.calls[0]["device"] != "front" {
		t.Errorf("a thing was said, and its judge named another: %s, calls %v", st, n.calls)
	}
	// a thing its table does not have
	n.calls, answer = nil, `{"atoms":["own_thing"],"values":{"item":"roof_sound"}}`
	if st, text = playOn(k, ""); st != "refused" || n.made() != 0 {
		t.Errorf("a thing its judge named and its table does not have: %s %q", st, text)
	}
	// no thing said and none named: it goes on as it is (what the plugin then needs is its own to say)
	n.calls, answer = nil, `{"atoms":["own_thing"]}`
	if st, text = playOn(k, ""); st != "done" || n.made() != 1 || n.calls[0]["device"] != "" {
		t.Errorf("no thing said, none named: %s %q, calls %v", st, text, n.calls)
	}
	// a role
	for _, role := range []string{Owner, Guest, "holder"} {
		n.calls, answer = nil, fmt.Sprintf(`{"atoms":["own_thing"],"values":{"step":%q}}`, role)
		st, text = playOn(k, "front")
		rows := judgedRows(k)
		if st != "refused" || n.made() != 0 || rows[len(rows)-1]["why"] != "judge_role" || rows[len(rows)-1]["judge_role"] != role || rows[len(rows)-1]["role"] != Owner {
			t.Errorf("its judge named the role %s: %s %q, %d calls, row %v", role, st, text, n.made(), rows[len(rows)-1])
		}
	}
}

// A verb its port says is hosted is her host's: called from her voice or a task it is refused, and what her model put
// in the call reaches no readings tool. Asked by her core, the same verb is answered.
func TestAHostedVerbIsNotHerVoices(t *testing.T) {
	k, n, w := judgedRadio(t)
	for _, from := range []string{FromVoice, FromTask} {
		st, text := k.callPackage(context.Background(), from, "warden", map[string]any{"intent": "WARDEN_JUDGE", "thing": "front_sound", "class": "music"})
		if st != "refused" || w.asked() != 0 || !strings.Contains(text, "not for you to call") {
			t.Errorf("from %s: %s %q, its readings asked %d times", from, st, text, w.asked())
		}
	}
	// CONTROL: a verb of its own that is not hosted is called as before
	if st, text := k.callPackage(context.Background(), FromVoice, "warden", map[string]any{"intent": "WARDEN_LOOK"}); st != "done" {
		t.Errorf("CONTROL, a verb of its own that is not hosted: %s %q", st, text)
	}
	// CONTROL: her core asks the hosted verb, and it is answered
	if st, _ := playOn(k, "front"); st != "done" || w.asked() != 1 || n.made() != 1 {
		t.Errorf("CONTROL, asked by her core: %s, its readings asked %d times", st, w.asked())
	}
}

// Which row counts (revisor's precision 1): with a thing named in the frame only that thing's row of that plugin, never
// the plugin's alone or a class's; with none named, the plugin's alone, then the class's.
func TestWhichRowOfTheTableCounts(t *testing.T) {
	s := JudgeSpec{Things: []JudgedThing{
		{Plugin: "hvac", Thing: "rear", As: "rear_air"},
		{Plugin: "hvac", As: "all_air"},
		{Class: "music", As: "speakers"},
		{Plugin: "audio", As: "speakers"},
	}}
	for _, c := range []struct {
		plugin, device, class, as string
		found                     bool
	}{
		{"hvac", "rear", "climate", "rear_air", true},
		{"hvac", "roof", "climate", "", false}, // named, and the table does not have it: never the plugin's alone
		{"hvac", "roof", "music", "", false},   // nor the class's
		{"radio", "front", "music", "", false}, // named, of a plugin with a row for its class only
		{"hvac", "", "climate", "all_air", true},
		{"radio", "", "music", "speakers", true},
		{"audio", "", "climate", "speakers", true},
		{"radio", "", "climate", "", false},
	} {
		if as, found := s.thingAs(c.plugin, c.device, c.class); as != c.as || found != c.found {
			t.Errorf("%s %q of class %s: %q %v, want %q %v", c.plugin, c.device, c.class, as, found, c.as, c.found)
		}
	}
	if thing, found := s.thingOf("hvac", "rear_air"); thing != "rear" || !found {
		t.Errorf("backwards: %q %v", thing, found)
	}
	if _, found := s.thingOf("hvac", "all_air"); found { // the plugin as one thing is no thing of it to name
		t.Error("backwards: a row for the plugin alone named a thing")
	}
	if _, found := s.thingOf("audio", "rear_air"); found {
		t.Error("backwards: another plugin's thing")
	}
}

// What a package says it judges is read from its folder as nina-plugin-check reads it: none said is none; a word that
// is not the declaration's own is an error.
func TestReadingADeclaration(t *testing.T) {
	dir := t.TempDir()
	if s, err := ReadJudges(dir); s != nil || err != nil {
		t.Errorf("no host.yaml: %v %v", s, err)
	}
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(dir, "host.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("readings: {tool: some_readings}\n")
	if s, err := ReadJudges(dir); s != nil || err != nil {
		t.Errorf("a host.yaml that says none: %v %v", s, err)
	}
	write("readings: {tool: some_readings}\n" + wardenJudges)
	s, err := ReadJudges(dir)
	if err != nil || s.Verb != "WARDEN_JUDGE" || s.GoOn != "go_on" || !slices.Equal(s.Classes, []string{"music"}) || len(s.Things) != 2 ||
		s.ThingIn != "item" || s.RoleIn != "step" || len(s.Says) != 1 {
		t.Fatalf("the warden's: %+v %v", s, err)
	}
	if why := s.Check(func(c string) bool { return c == "music" }); len(why) != 0 {
		t.Errorf("the warden's declaration by itself: %v", why)
	}
	write(strings.Replace(wardenJudges, "go_on: go_on", "go_on: go_on\n  open: true", 1))
	if _, err := ReadJudges(dir); err == nil || !strings.Contains(err.Error(), "open") {
		t.Errorf("a word that is none of its own: %v", err)
	}
}

// "Whatever way a deed came in" (revisor, the step's code, fault 1): the step stands on the delegate's way, so a deed
// of a judged class that comes another way is not done. A package WITHOUT a delegate carries its deeds out by its own
// rules: its deed of a judged class is declined as not judged, its judge is not asked, and her log says so. Before, it
// was done with nobody asked. CONTROL: the same package with no judge of its class does it.
func TestADeedOfAJudgedClassWithoutADelegateIsNotDone(t *testing.T) {
	load := func(judged bool) (*Core, *wardenHost) {
		k := noHome(t, true)
		n, w := &soundNode{}, &wardenHost{}
		if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read}); err != nil {
			t.Fatal("the radio without a delegate: ", err)
		}
		if judged {
			if err := loadWarden(t, k, w, wardenJudges); err != nil {
				t.Fatal(err)
			}
		}
		return k, w
	}
	k, w := load(true)
	st, text := playOn(k, "front")
	rows := judgedRows(k)
	if st != "refused" || !strings.Contains(text, "was not put to what judges it") || w.asked() != 0 {
		t.Errorf("a deed of a judged class, its package without a delegate: %s %q, its judge asked %d times; want refused as not judged, nobody asked", st, text, w.asked())
	}
	if len(rows) != 1 || rows[0]["why"] != "not_judged" || rows[0]["judge"] != "warden" || rows[0]["class"] != "music" || rows[0]["went"] != false ||
		rows[0]["cause"] != "owner: RADIO_PLAY of web_radio" {
		t.Errorf("her log's rows of it: %v", rows)
	}
	var call map[string]any
	_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "package-call" {
			call = nil
			_ = json.Unmarshal(e.Data, &call)
		}
		return nil
	}, "ontology")
	if call["status"] != "declined" || call["reason"] != "not_judged" {
		t.Errorf("the call's own row: %v", call)
	}
	// CONTROL: nobody judges its class: it is done
	k, _ = load(false)
	if st, text := playOn(k, "front"); st != "done" {
		t.Errorf("CONTROL: the same package with no judge of its class: %s %q, want done", st, text)
	}
}

// The same for a module's tool (judgeDeed): a deed of a class that a package judges is not done by that way, and her
// log says why. CONTROL: of a class nobody judges it is asked of her director as before.
func TestAModulesDeedOfAJudgedClassIsNotDone(t *testing.T) {
	k, _, w := judgedRadio(t)
	said := dialoguegate.Said{Force: dialoguegate.Request, Quote: "t1|play something"}
	done, refusal := k.JudgeDeedAs("a-module", "its_play", "begin", "music", said)
	if done != nil || !strings.Contains(refusal, "was not put to what judges it") || w.asked() != 0 {
		t.Errorf("a module's deed of a judged class: done %v, %q, its judge asked %d times", done != nil, refusal, w.asked())
	}
	var row map[string]any
	_ = k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		if e.Kind == "tool-deed" {
			row = nil
			_ = json.Unmarshal(e.Data, &row)
		}
		return nil
	}, "ontology")
	if row["status"] != "declined" || row["reason"] != "not_judged" || row["judge"] != "warden" || row["class"] != "music" {
		t.Errorf("her log's row of it: %v", row)
	}
	// CONTROL: the same deed where nobody judges music goes to her director, which admits a request in the person's words
	free := noHome(t, true)
	if done, refusal := free.JudgeDeedAs("a-module", "its_play", "begin", "music", said); done == nil || refusal != "" {
		t.Errorf("CONTROL: with no judge of music: done %v, %q; want admitted", done != nil, refusal)
	} else {
		done(true)
	}
}

// Who asks and from where are ONE look (revisor, the step's code, fault 2). A deed that waits behind another deed of
// its plugin while somebody else is heard is judged with the role AND the seat of whoever asked it: never one
// speaker's role at the other's seat, which for a cabin's judge is the owner's word on another's place.
func TestWhoAsksAndWhereFromAreOneLook(t *testing.T) {
	k, _, w := judgedRadio(t)
	k.Cfg.Seats = &Seats{Roles: map[string]string{"first": Owner, "second": Guest}, Screen: "first"}
	k.pk.mu.Lock()
	own := k.pk.loaded["web_radio"]
	k.pk.mu.Unlock()
	k.HeardFrom("first")
	own.call.Lock() // another deed of the radio is under way
	done := make(chan struct{})
	go func() { playOn(k, "front"); close(done) }()
	time.Sleep(300 * time.Millisecond) // the deed has looked who asks, and waits for the radio
	k.HeardFrom("second")              // somebody else speaks meanwhile
	own.call.Unlock()
	<-done
	rows := judgedRows(k)
	if len(rows) == 0 || w.last() == nil {
		t.Fatal("the deed was not judged")
	}
	role, position := rows[len(rows)-1]["role"], w.last()["position"]
	if byRole := map[any]any{"owner": "first", "guest": "second"}[role]; byRole != position {
		t.Errorf("judged with the role %v at the seat %v: one speaker's role at the other's seat", role, position)
	}
	if role != "owner" {
		t.Logf("the test's own: the deed looked only after the second speaker was heard (%v at %v); nothing shown this run", role, position)
	}
	// and without Seats, or as a named speaker: the place is still where the turn was heard
	k.Cfg.Seats = nil
	if r, p := k.asksFrom(); r != Owner || p != "second" {
		t.Errorf("without a table of seats: %s at %q, want the owner at second", r, p)
	}
	k.Cfg.Seats = &Seats{Roles: map[string]string{"first": Owner, "second": Guest}}
	if r, p := k.asksFrom(); r != Guest || p != "second" {
		t.Errorf("with the table: %s at %q, want a guest at second", r, p)
	}
	if r := k.asksAs(); r != Guest {
		t.Errorf("asksAs says %s where asksFrom says a guest", r)
	}
}

// The judge's frame is beside its readings ONLY WHILE HER CORE ASKS (revisor: no test had it). After a judging, a
// readings call of the judging package that is not her core's judging is handed none of it.
func TestTheJudgesFrameIsGoneAfterTheJudging(t *testing.T) {
	k, _, w := judgedRadio(t)
	k.HeardFrom("second")
	if st, _ := playOn(k, "front"); st != "done" || w.asked() != 1 || w.last()["thing"] != "front_sound" {
		t.Fatalf("the judged deed: %s, asked %d times, %v", st, w.asked(), w.last())
	}
	// her link asks the judging package's verb with nothing beside it, as any later question of it would be
	k.hold(func() { _, _ = k.gate.L.Person(Owner, "warden", "WARDEN_JUDGE", nil) })
	if w.asked() != 2 {
		t.Fatalf("the test's own: the later question read nothing (%d readings)", w.asked())
	}
	for _, key := range []string{"thing", "deed", "class", "position", "asked", "force"} {
		if v, has := w.last()[key]; has {
			t.Errorf("a readings call after the judging was handed the judged deed's %s (%v): %v", key, v, w.last())
		}
	}
}

// "classes: music", a word where a list belongs (revisor: a likely slip; as written it refused the judge and LEFT THE
// CLASS OPEN): read as the one class it says. The judge is taken and judges it.
func TestAClassSaidAsAWordIsThatClass(t *testing.T) {
	k, n, w := noHome(t, true), &soundNode{}, &wardenHost{}
	if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
		t.Fatal(err)
	}
	word := strings.Replace(wardenJudges, "classes: [music]", "classes: music", 1)
	if word == wardenJudges {
		t.Fatal("the test's declaration has no list to replace")
	}
	if err := loadWarden(t, k, w, word); err != nil {
		t.Fatalf("classes: music: %v", err)
	}
	if st, text := playOn(k, "back"); st != "refused" || text != "Not done: that one is somebody else's. Ask them." || n.made() != 0 || w.asked() != 1 {
		t.Errorf("a deed of the class said as a word: %s %q, %d calls, its judge asked %d times", st, text, n.made(), w.asked())
	}
	if st, _ := playOn(k, "front"); st != "done" || n.made() != 1 {
		t.Errorf("CONTROL: the thing its judge lets through: %s, %d calls", st, n.made())
	}
}

// THE RULE BEHIND IT (ivx-controller): a judges: entry that cannot be read, not even for the classes it names, shuts
// EVERY class, never none: it is entered as a refused judge of all. A deed of a class it never named is not done, and
// her log names the judge. Loaded again with a declaration that can be read, only what it names is judged.
func TestADeclarationThatCannotBeReadShutsEveryClass(t *testing.T) {
	for name, entry := range map[string]string{
		"its classes are no list and no word": strings.Replace(wardenJudges, "classes: [music]", "classes: {music: yes}", 1),
		"the entry is a word":                 "judges: music\n",
		"the entry is a list":                 "judges: [music]\n",
		// read, and it cannot say what it meant: no class, and a class her ontology does not have (a slip of a letter)
		"it names no class":            strings.Replace(wardenJudges, "classes: [music]", "classes:", 1),
		"an empty list of classes":     strings.Replace(wardenJudges, "classes: [music]", "classes: []", 1),
		"a class she does not have":    strings.Replace(wardenJudges, "classes: [music]", "classes: [musik]", 1),
		"one class of two she has not": strings.Replace(wardenJudges, "classes: [music]", "classes: [cooking, musik]", 1),
	} {
		t.Run(name, func(t *testing.T) {
			k, n, w := noHome(t, true), &soundNode{}, &wardenHost{}
			if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
				t.Fatal(err)
			}
			if st, _ := playOn(k, "front"); st != "done" || n.made() != 1 { // CONTROL: nobody judges it yet
				t.Fatalf("CONTROL: %s, %d calls", st, n.made())
			}
			if err := loadWarden(t, k, w, entry); err == nil {
				t.Fatal("a declaration that cannot be read was taken")
			}
			st, text := playOn(k, "front")
			if st != "refused" || n.made() != 1 || w.asked() != 0 {
				t.Fatalf("a deed of a class it could not name: %s %q, %d calls: the class stayed open", st, text, n.made())
			}
			rows := judgedRows(k)
			if len(rows) != 1 || rows[0]["why"] != "no_judge" || rows[0]["judge"] != "warden" || rows[0]["class"] != "music" {
				t.Errorf("her log's row: %v", rows)
			}
			if !k.PackageJudged("web_radio", "RADIO_PLAY", map[string]any{"station": "Radio Paradise"}) {
				t.Error("PackageJudged: a class shut by a judge that cannot be read is judged")
			}
			// the same check at the call, whatever way a deed came in: admitted by her director, and not called
			k.pk.mu.Lock()
			own := k.pk.loaded["web_radio"]
			k.pk.mu.Unlock()
			f := ontolink.Frame{"station": "Radio Paradise", "device": "front"}
			var tk ontolink.Ticket
			var o ontolink.Outcome
			var err error
			k.hold(func() {
				tk, o, err = k.gate.L.Ask(Owner, "web_radio", "RADIO_PLAY", framed(f, "force", "request", "quote", "t1|play"))
			})
			if err != nil || o.Status != "admitted" {
				t.Fatalf("her director: %v %v", o, err)
			}
			own.call.Lock()
			o, _, err = k.carryRest(own, FromVoice, "web_radio", "RADIO_PLAY", f, tk, Judged{})
			own.call.Unlock()
			if n.made() != 1 || err != nil || o.Status != "declined" || o.Reason != "not_judged" {
				t.Errorf("at the call: %d calls, %v %v; want declined, not put to its judge", n.made(), o, err)
			}
			// the same judge with a declaration that can be read: what it names, and nothing else
			if err := k.UnloadPackage("warden"); err != nil {
				t.Log(err) // refused, it was never loaded
			}
			if err := loadWarden(t, k, w, wardenJudges); err != nil {
				t.Fatalf("the same judge, readable: %v", err)
			}
			if st, _ = playOn(k, "front"); st != "done" || n.made() != 2 || w.asked() != 1 {
				t.Errorf("after it was loaded properly: %s, %d calls, its judge asked %d times", st, n.made(), w.asked())
			}
		})
	}
}

// A judge's bad rule (revisor's (a)): one rule of its own that concludes go on AND another word. Its deed does not go
// on: only the one report alone lets it, and the judge's sentence for the other is not given either (two words are
// no word).
func TestGoOnAmongOtherReportsIsNotGoOn(t *testing.T) {
	k, n, w := judgedRadio(t)
	w.say = func(map[string]any) (string, error) { return `{"atoms":["both_things"]}`, nil }
	st, text := playOn(k, "front")
	if st != "refused" || n.made() != 0 || w.asked() != 1 {
		t.Fatalf("go on and refer at once: %s %q, %d calls", st, text, n.made())
	}
	rows := judgedRows(k)
	if len(rows) != 1 || rows[0]["went"] != false || rows[0]["why"] != "judged" || !strings.Contains(fmt.Sprint(rows[0]["reports"]), "go_on") ||
		!strings.Contains(fmt.Sprint(rows[0]["reports"]), "refer") {
		t.Errorf("her log's row: %v", rows)
	}
	if strings.Contains(text, "somebody else's") {
		t.Errorf("the sentence of one of two words was given: %q", text)
	}
	w.say = nil
	if st, _ = playOn(k, "front"); st != "done" || n.made() != 1 { // CONTROL
		t.Errorf("CONTROL: go on alone: %s, %d calls", st, n.made())
	}
}

// A declaration with a word that is none of its own is not taken, and the classes it names are shut all the same:
// they are read loosely, and entered as a refused judge's (revisor, the step's code). What stays open is only a file
// broken or gone.
func TestADeclarationSheDoesNotTakeShutsItsClasses(t *testing.T) {
	k := noHome(t, true)
	n, w := &soundNode{}, &wardenHost{}
	if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(wardenJudges, "go_on: go_on", "go_on: go_on\n  open: true", 1)
	if err := loadWarden(t, k, w, bad); err == nil || !strings.Contains(err.Error(), "open") {
		t.Fatalf("a declaration with a word that is none of its own: %v, want refused for it", err)
	}
	if st, text := playOn(k, "front"); st != "refused" || n.made() != 0 || w.asked() != 0 {
		t.Errorf("a deed of the class it names: %s %q, %d calls; want shut", st, text, n.made())
	}
	if rows := judgedRows(k); len(rows) != 1 || rows[0]["why"] != "no_judge" || rows[0]["judge"] != "warden" {
		t.Errorf("her log's rows: %v", rows)
	}
	// CONTROL: it names a class she has, so it shuts that one and no other
	k.pk.mu.Lock()
	music, cooking := k.judgedBy("music"), k.judgedBy("cooking")
	k.pk.mu.Unlock()
	if known, _ := k.KnownClass("cooking"); !known || music != "warden" || cooking != "" {
		t.Errorf("what a refused judge of music shuts: music by %q, cooking by %q (she has cooking: %v)", music, cooking, known)
	}
	// a declaration of which not even the classes can be read is a judge of every class, to be entered refused
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "host.yaml"), []byte("judges:\n  classes: {music: yes}\n  open: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err := ReadJudges(dir); s == nil || err == nil || !s.every || len(s.Classes) != 0 {
		t.Errorf("classes that are no list: %+v %v, want a judge of every class and an error", s, err)
	}
	// none said, and a file that is not there: no judge at all
	if err := os.WriteFile(filepath.Join(dir, "host.yaml"), []byte("readings: {tool: x}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err := ReadJudges(dir); s != nil || err != nil {
		t.Errorf("no judges: said: %+v %v", s, err)
	}
	if s, err := ReadJudges(t.TempDir()); s != nil || err != nil {
		t.Errorf("no host.yaml: %+v %v", s, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "host.yaml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err := ReadJudges(dir); s == nil || err == nil || !slices.Equal(s.Classes, []string{"music"}) || s.Verb != "" {
		t.Errorf("a word that is none of its own: %+v %v, want its classes alone beside the error", s, err)
	}
}

// Part (d) of the bar: WHICH CLASSES NEED A JUDGE IS SAID BY HER COMPOSITION (her director's rows, Tables.Judged),
// not by the judge. A deed of such a class is done by nobody while nothing judges it, whatever the reason: no file
// of a judge's can open it, least of all one that cannot be read. The rows are the runtime's to read from her
// director's image (its own test); here the table is given.
func TestAClassHerCompositionSaysIsJudgedIsShutWhileNothingJudgesIt(t *testing.T) {
	radio := func(t *testing.T, judged ...string) (*Core, *soundNode) {
		t.Helper()
		k, n := noHome(t, true), &soundNode{}
		if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
			t.Fatal(err)
		}
		k.hold(func() {
			for _, c := range judged {
				k.gate.L.T.Judged[c] = true
			}
		})
		return k, n
	}
	shut := func(t *testing.T, k *Core, n *soundNode, made int, by string) {
		t.Helper()
		before := len(judgedRows(k))
		st, text := playOn(k, "front")
		if st != "refused" || n.made() != made {
			t.Fatalf("%s %q, %d calls: THE CLASS IS OPEN", st, text, n.made())
		}
		if !strings.Contains(text, "is not there") || !strings.Contains(text, "a fault here and nothing they asked wrongly") {
			t.Errorf("her words do not say whose fault it is: %q", text)
		}
		rows := judgedRows(k)
		if len(rows) != before+1 {
			t.Fatalf("her log: %v", rows)
		}
		if r := rows[len(rows)-1]; r["why"] != "no_judge" || r["judge"] != by || r["class"] != "music" || r["went"] != false {
			t.Errorf("her log's row: %v, want no_judge by %s", r, by)
		}
		if !k.PackageJudged("web_radio", "RADIO_PLAY", map[string]any{"station": "Radio Paradise"}) {
			t.Error("PackageJudged: false of a class her composition says is judged")
		}
		// the same check at the call, whatever way a deed came in: admitted by her director, and not called
		k.pk.mu.Lock()
		own := k.pk.loaded["web_radio"]
		k.pk.mu.Unlock()
		f := ontolink.Frame{"station": "Radio Paradise", "device": "front"}
		var tk ontolink.Ticket
		var o ontolink.Outcome
		var err error
		k.hold(func() {
			tk, o, err = k.gate.L.Ask(Owner, "web_radio", "RADIO_PLAY", framed(f, "force", "request", "quote", "t1|play"))
		})
		if err != nil || o.Status != "admitted" {
			t.Fatalf("her director: %v %v", o, err)
		}
		forged := []Judged{{}, {By: NoJudge, Class: "music", Went: true}}
		if by == NoJudge { // no judge of now: a word of any judge's is no word (one that was there and is taken away gave its word then)
			forged = append(forged, Judged{By: "warden", Class: "music", Went: true})
		}
		for _, handed := range forged {
			own.call.Lock()
			o, _, err = k.carryRest(own, FromVoice, "web_radio", "RADIO_PLAY", f, tk, handed)
			own.call.Unlock()
			if n.made() != made || err != nil || o.Status != "declined" || o.Reason != "not_judged" {
				t.Errorf("at the call, handed %+v: %d calls, %v %v; want declined, not put to its judge", handed, n.made(), o, err)
			}
		}
	}
	t.Run("CONTROL: her composition names another class", func(t *testing.T) {
		k, n := radio(t, "cooking")
		if st, text := playOn(k, "front"); st != "done" || n.made() != 1 || len(judgedRows(k)) != 0 || k.PackageJudged("web_radio", "RADIO_PLAY", nil) {
			t.Fatalf("%s %q, %d calls, rows %v", st, text, n.made(), judgedRows(k))
		}
	})
	t.Run("no judge was ever loaded", func(t *testing.T) {
		k, n := radio(t, "music")
		shut(t, k, n, 0, NoJudge)
	})
	t.Run("its judge's file is no YAML at all", func(t *testing.T) { // the slip as revisor made it
		k, n := radio(t, "music")
		files := wardenFiles(wardenJudges)
		files["host.yaml"] = "judges: {verb: WARDEN_JUDGE\n  classes [music\n\t- :\n"
		if err := k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: builtPackage(t, "warden", files), Read: (&wardenHost{}).read}); err == nil {
			t.Fatal("a host.yaml that is no YAML was taken")
		}
		if spec, err := ReadJudges(builtPackage(t, "warden", files).Dir); spec != nil || err == nil {
			t.Fatalf("CONTROL: the file says something of a judge after all: %+v, %v", spec, err)
		}
		shut(t, k, n, 0, NoJudge)
		k.hold(func() { delete(k.gate.L.T.Judged, "music") }) // CONTROL: without her composition's row this file leaves it open
		if st, _ := playOn(k, "front"); st != "done" || n.made() != 1 {
			t.Fatalf("CONTROL: without the row: %s, %d calls", st, n.made())
		}
	})
	t.Run("a judge that was refused names another class", func(t *testing.T) {
		k, n := radio(t, "music")
		pkg := builtPackage(t, "warden", wardenFiles(strings.Replace(wardenJudges, "classes: [music]", "classes: [cooking]", 1)))
		pkg.SHA256 = strings.Repeat("0", 64)
		if err := k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: pkg, Read: (&wardenHost{}).read}); err == nil {
			t.Fatal("a package that is not the certified one was taken")
		}
		shut(t, k, n, 0, NoJudge)
	})
	t.Run("its judge is there, then taken away", func(t *testing.T) {
		k, n := radio(t, "music")
		w := &wardenHost{}
		if err := loadWarden(t, k, w, wardenJudges); err != nil {
			t.Fatal(err)
		}
		if st, text := playOn(k, "front"); st != "done" || n.made() != 1 || w.asked() != 1 { // its judge's word, as without the row
			t.Fatalf("with its judge: %s %q, %d calls, asked %d", st, text, n.made(), w.asked())
		}
		if rows := judgedRows(k); len(rows) != 1 || rows[0]["judge"] != "warden" || rows[0]["went"] != true {
			t.Fatalf("her log: %v", rows)
		}
		if err := k.UnloadPackage("warden"); err != nil {
			t.Fatal(err)
		}
		shut(t, k, n, 1, "warden")
	})
}

// A judge whose readings are declared by families (the runtime's second form: of each family exactly one atom
// holds, a free atom holds or does not) is asked as one declared by sets is. Before her core asked the runtime
// whether a verb fetches (Has), it looked at the sets alone: such a judge was never asked and every deed of its
// class was refused as "did not answer". The safe direction, and a judge that nobody notices is not judging.
func TestAJudgeDeclaredByFamiliesIsAsked(t *testing.T) {
	k, n, w := noHome(t, true), &soundNode{}, &wardenHost{}
	if err := k.LoadPackage(PluginPackage{Plugin: "web-radio", Pkg: builtPackage(t, "web_radio", webRadioFiles), Read: n.read, Carry: n.carry}); err != nil {
		t.Fatal(err)
	}
	files := wardenFiles(wardenJudges)
	sets := "  verbs:\n    WARDEN_JUDGE: [[own_thing], [others_thing], [no_thing], [both_things]]\n"
	if !strings.Contains(files["host.yaml"], sets) {
		t.Fatal("the fixture's sets are written another way")
	}
	files["host.yaml"] = strings.Replace(files["host.yaml"], sets,
		"  families:\n    WARDEN_JUDGE: {one_of: [[own_thing, others_thing, no_thing]], any_of: [both_things]}\n", 1)
	if err := k.LoadPackage(PluginPackage{Plugin: "warden", Pkg: builtPackage(t, "warden", files), Read: w.read}); err != nil {
		t.Fatal(err)
	}
	if st, text := playOn(k, "front"); st != "done" || n.made() != 1 || w.asked() != 1 {
		t.Fatalf("its own thing: %s %q, %d calls, its judge asked %d times", st, text, n.made(), w.asked())
	}
	if st, text := playOn(k, "back"); st != "refused" || n.made() != 1 || w.asked() != 2 || !strings.Contains(text, "somebody else's") {
		t.Fatalf("another's thing: %s %q, %d calls, asked %d", st, text, n.made(), w.asked())
	}
	// an answer that is no answer of these families (two atoms of one family) is none: silent, as with sets
	w.say = func(map[string]any) (string, error) { return `{"atoms":["own_thing","others_thing"]}`, nil }
	if st, _ := playOn(k, "front"); st != "refused" || n.made() != 1 {
		t.Fatalf("two of one family: %s, %d calls", st, n.made())
	}
	if rows := judgedRows(k); rows[len(rows)-1]["why"] != "judge_silent" {
		t.Errorf("her log: %v", rows[len(rows)-1])
	}
}

// A step of a routine that calls an installed package's card is asked of her director as a routine's step, whoever
// spoke last: the role is the call's, not the seat's.
func TestAPackagesStepOfARoutineIsAskedAsStanding(t *testing.T) {
	k, _, w := judgedRadio(t)
	k.HeardFrom("second")
	for from, want := range map[string]string{FromStanding: FromStanding, FromVoice: Owner} {
		playAs(k, from, "front", dialoguegate.Request, "t1|play something")
		var role any
		k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
			var d map[string]any
			if e.Kind == "package-call" && json.Unmarshal(e.Data, &d) == nil {
				role = d["role"]
			}
			return nil
		}, "ontology")
		if role != want {
			t.Errorf("from %s: asked of her director as %v, want %s", from, role, want)
		}
	}
	if f := w.last(); f == nil {
		t.Error("its judge was not asked")
	}
}

func TestWhatAPackagesVerbIsToTheAgency(t *testing.T) {
	k, _, _ := judgedRadio(t)
	for _, c := range []struct {
		pkg, verb string
		want      []PackageDeed
		known     bool
	}{{"nothing", "PLAY", nil, false}, {"web_radio", "NOTHING", nil, false}, {"warden", "WARDEN_LOOK", nil, true},
		{"web_radio", "RADIO_PLAY", []PackageDeed{{"begin", "music"}}, true}} {
		if got, known := k.PackageDeeds(c.pkg, c.verb); known != c.known || !slices.Equal(got, c.want) {
			t.Errorf("%s %s: %v %v", c.pkg, c.verb, got, known)
		}
	}
}
