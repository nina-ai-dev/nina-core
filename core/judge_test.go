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
world: {in: [], out: [cmd, own_thing, others_thing, no_thing]}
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
pred go_on : warden.                     % reports
pred refer : warden.
stage serve {
  %% The thing is the asker's own: the deed may go on.
  through [dyn] : cmd(judge) * $own_thing -o go_on * done(judge).
  %% The thing is somebody else's.
  referred [dyn] : cmd(judge) * $others_thing -o refer * done(judge).
  %% Nothing is known of it.
  unknown [dyn] : cmd(judge) * $no_thing -o refused(judge).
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
    WARDEN_JUDGE: [[own_thing], [others_thing], [no_thing]]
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

// IT CLOSES SHUT, each way. (A): a judge that was refused when it was loaded shuts its classes: what it judges is read
// before the package is taken, and kept.
func TestAJudgeThatIsNotThereShutsItsClasses(t *testing.T) {
	shut := func(t *testing.T, k *Core, n *soundNode, name, why string) {
		t.Helper()
		st, text := playOn(k, "front")
		if st != "refused" || n.made() != 0 {
			t.Fatalf("%s: %s %q, %d calls: the deed went on", name, st, text, n.made())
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
		o, _, err = k.carryRest(own, "web_radio", "RADIO_PLAY", f, tk, c.j)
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
	if st != "refused" || !strings.Contains(text, "Ask the person") || n.made() != 0 || len(k.Asking()) != 1 || w.asked() != 1 {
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
