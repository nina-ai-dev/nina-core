package core

// An installed plugin's own rules (docs/design/module-hosts.md, accepted 2026-12-10): a marketplace plugin cannot add
// itself to her compiled composition, so one with rules of its own (the kitchen) brings its certified package (its
// image, port.rows and intent.yaml), and it runs on a runtime of its own beside hers (ontolink.Load). Its card is
// its intent.yaml's; each call is asked of her director, carried out on its runtime and told to her director
// (ontolink's Person). What its rules read of the world comes from its module, as its host.yaml declares (readings:
// its tool, asked with the verb and the frame; the answer checked by ReadAnswer). A wait it begins is carried by her
// timers, and its ring is told back (WaitOver).

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// PluginPackage is an installed plugin's package and the way to its module.
type PluginPackage struct {
	Plugin string           // the installed plugin that brings it
	Pkg    ontolink.Package // its files, and the SHA-256 its marketplace listing pins (never the plugin's own word)
	// Read calls a tool of the plugin's module (its host.yaml's readings: tool) with args → its answer's text
	Read func(ctx context.Context, tool string, args map[string]any) (string, error)
	// Carry makes the calls its rules let through (carry.go); nil: its acts are its rules' own, on its runtime
	Carry Delegate
	// Check: its host's own look at what it declares, once its files are read and before it is taken. An error
	// refuses it; a judge refused so shuts its classes, as one refused for any other reason does.
	Check func(*ontolink.Bridge) error
	// Discreet: its readings are of people where they are. Her log then keeps of a reading that it was answered, or
	// that it was not: neither its atoms, nor its values, nor which of the verb's declared sets it was (a set's
	// number is its atoms to anyone who holds its host.yaml), nor an answer's fault, which may quote them.
	Discreet bool
}

// ReadingsWait bounds a readings call: it is made inside the link's lock and the home's Hold.
const ReadingsWait = 2 * time.Second

type ownRules struct {
	plugin string // the installed plugin that brought it
	p      *ontolink.Plugin
	// discreet: her log keeps of its readings only that they were answered (PluginPackage.Discreet)
	discreet bool
	carry    Delegate         // its calls, when they are made outside its rules
	linked   *ontolink.Plugin // with a delegate, what the link has of it: its port, and no runtime for the link to run
	call     sync.Mutex       // with a delegate, one call at a time
	mu       sync.Mutex
	values   ontolink.Frame // the last readings answer's values: its reports' frame (a wait's minutes, an item)
	// With a delegate, what goes on of the classes it begins and ends (pkgoing.go): held, what her director holds as
	// going; seen, what the plugin's state says; out, its deeds sent whose end is not known yet; gone, unloaded.
	held, seen map[string]bool
	out        int
	gone       bool
	// A judge (judge.go), while her core asks it: asking, her core's frame for its readings; reported, what its
	// rules reported of that question.
	asking   ontolink.Frame
	reported []string
}

func (o *ownRules) setValues(v ontolink.Frame) {
	o.mu.Lock()
	o.values = v
	o.mu.Unlock()
}

func (o *ownRules) report(r string) ontolink.Frame {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.asking != nil {
		o.reported = append(o.reported, r)
	}
	f := ontolink.Frame{}
	for k, v := range o.values {
		f[k] = v
	}
	return f
}

type packages struct {
	mu sync.Mutex
	// whole: held while one package's word on a class (its state's, her own deed's end, its being taken away) is set
	// against the others' and her director told: of a class two packages keep, she is told once (pkgoing.go)
	whole  sync.Mutex
	loaded map[string]*ownRules
	cards  map[string]metishome.Tool // each card made once: kept when it is turned off, and offered only while on (PackageOn)
	order  []string
	waits  map[string][2]string // a timer's subject → the procedure and the wait it carries (WaitOver at its ring)
	going  map[string]string    // an open procedure of a package → its plugin's package (kept in her log: packages going)
	about  map[string]string    // an open procedure → the person's words for it (its begin's frame: "pasta")
	class  map[string]string    // an open procedure → its class, as her link began it
	asking string               // the words of the call being asked now (calls are one at a time: Home.Hold)
	told   bool                 // what was going before her restart: said once
	dirs   map[string]string    // each package's folder (its intent.yaml: the card, and the rules that ask, asksOf)
	// judges: each package that said it judges, kept when it is refused or taken away; judged: a class → the package
	// that judges its deeds, there or not (judge.go)
	judges map[string]*aJudge
	judged map[string]string
}

// LoadPackage checks an installed plugin's package and puts it beside her domains. Refused, with the reason: without
// her home's gate (no director to ask), a package that is not the certified one or does not fit her ontology, or a
// name she has already.
func (k *Core) LoadPackage(pp PluginPackage) error {
	name := pp.Pkg.Name
	if !k.judges() {
		return fmt.Errorf("%s: her home's gate is off (no ontology): no director to ask about its acts, so it is not loaded", name)
	}
	k.pk.mu.Lock()
	_, already := k.pk.loaded[name]
	k.pk.mu.Unlock()
	if already {
		return nil
	}
	// What it judges is read first and kept whatever becomes of the package (judge.go, A): a judge that is refused
	// below shuts its classes, it does not open them.
	judges, err := ReadJudges(pp.Pkg.Dir)
	if err != nil {
		if judges != nil { // a declaration she does not take, whose classes could be read: entered as refused, and shut
			_ = k.enterJudge(name, judges)
			k.refuseJudge(name, err.Error())
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	if judges != nil {
		if err := k.enterJudge(name, judges); err != nil {
			return err
		}
	}
	refused := func(err error) error {
		if judges != nil {
			k.refuseJudge(name, err.Error())
		}
		return err
	}
	card, err := metishome.ToolForDir(pp.Pkg.Dir, name)
	if err != nil {
		return refused(fmt.Errorf("%s: its card: %w", name, err))
	}
	p, err := ontolink.Load(k.gate.L.T, pp.Pkg)
	if err != nil {
		return refused(err)
	}
	if judges != nil {
		if why := judges.fits(p.Bridge, pp.Carry != nil); len(why) > 0 {
			p.M.Close()
			return refused(fmt.Errorf("%s: %s", name, strings.Join(why, "; ")))
		}
	}
	if pp.Check != nil {
		if err := pp.Check(p.Bridge); err != nil {
			p.M.Close()
			return refused(fmt.Errorf("%s: %w", name, err))
		}
	}
	own := &ownRules{plugin: pp.Plugin, p: p, discreet: pp.Discreet}
	p.Readings = k.readingsOf(name, p.Bridge, pp.Read, own)
	p.Report = own.report
	p.Told = k.toldOf(name, p.Bridge, pp.Read)
	linked := p
	if pp.Carry != nil {
		if len(p.Bridge.Reports) > 0 || p.Bridge.Told != nil { // the link's work after an act it runs itself
			p.M.Close()
			return refused(fmt.Errorf("%s: its rules report or its host is told (host.yaml), which a package with a delegate does not have yet", name))
		}
		own.carry, own.linked = pp.Carry, &ontolink.Plugin{Bridge: p.Bridge}
		linked = own.linked
	}
	k.hold(func() { err = k.gate.L.Add(name, linked) })
	if err != nil {
		p.M.Close()
		return refused(err)
	}
	k.pk.mu.Lock()
	if k.pk.loaded == nil {
		k.pk.loaded, k.pk.cards = map[string]*ownRules{}, map[string]metishome.Tool{}
	}
	k.pk.loaded[name] = own
	if _, had := k.pk.cards[name]; !had {
		k.pk.order = append(k.pk.order, name)
	}
	k.pk.cards[name] = card
	if k.pk.dirs == nil {
		k.pk.dirs = map[string]string{}
	}
	k.pk.dirs[name] = pp.Pkg.Dir
	k.pk.mu.Unlock()
	k.packageLog("loaded", map[string]any{"plugin": name, "sha256": pp.Pkg.SHA256})
	k.endedAtRestart()
	return nil
}

// endedAtRestart: a procedure of a package going when she stopped is not taken up again (its state is its runtime's,
// and that starts empty): it ended with her restart, and she says so, once.
func (k *Core) endedAtRestart() {
	k.pk.mu.Lock()
	if k.pk.told || k.Log == nil {
		k.pk.mu.Unlock()
		return
	}
	k.pk.told = true
	k.pk.mu.Unlock()
	e, ok, err := k.Log.Latest(context.Background(), "packages", "going")
	var was map[string]json.RawMessage
	if err != nil || !ok || json.Unmarshal(e.Data, &was) != nil || len(was) == 0 {
		return
	}
	var what, procs, classes []string // the person's words; the ids for her log only
	for proc, raw := range was {
		var g goingRecord
		if json.Unmarshal(raw, &g) != nil { // an older row: the plugin's name alone
			json.Unmarshal(raw, &g.Plugin)
		}
		if g.Class != "" && !slices.Contains(classes, g.Class) {
			classes = append(classes, g.Class)
		}
		w := g.Plugin
		if g.About != "" {
			w = fmt.Sprintf("the %s (%s)", g.About, g.Plugin)
		}
		what, procs = append(what, w), append(procs, g.Plugin+" "+proc)
	}
	sort.Strings(what)
	sort.Strings(procs)
	k.Log.Append(k.Cfg.Now(), "packages", "going", "", "her restart", map[string]goingRecord{}, 1)
	d := map[string]any{"procedures": procs, "said": what}
	if k.Cfg.RulesKeep && k.gate != nil && len(classes) > 0 {
		// what her director kept is back (keep.go): it hears these ended with her restart, as she says they did
		sort.Strings(classes)
		var told []string
		for _, c := range classes {
			told = append(told, "noted(end,"+c+")")
		}
		var out []string
		var err error
		k.hold(func() { out, err = k.gate.L.Consider(ontolink.Frame{}, k.knownOnly(told)...) })
		d["told"], d["concluded"] = told, out
		if err != nil {
			d["error"] = err.Error()
		}
	}
	k.packageLog("ended-at-restart", d)
	if k.View != nil {
		go k.View.Say("packages", "important", fmt.Sprintf("You were restarted, and what was going ended with it: %s (its steps are "+
			"not kept across a restart). Tell the person in a few words, when the moment is quiet, so they can start it again.", strings.Join(what, ", ")),
			fmt.Sprintf("I was restarted, and what was going ended with it: %s. It can be started again.", strings.Join(what, ", ")))
	}
}

// goingRecord: an open procedure of a package, as her log keeps it across a restart.
type goingRecord struct {
	Plugin string `json:"plugin"`
	About  string `json:"about,omitempty"` // the words its begin was asked with ("tomato pasta")
	Class  string `json:"class,omitempty"` // its class, as her link began it (what her director holds going)
}

// packageCrossing: the link's crossing of a package's procedure, beginning or ending, as the link types it
// (ontolink Crossing.Proc; called inside the link's lock: only the map and a log row). A wait that is over ends nothing.
func (k *Core) packageCrossing(c ontolink.Crossing) {
	p := c.Proc
	if p == nil || p.How == ontolink.ProcWaitOver {
		return
	}
	what := c.What
	k.pk.mu.Lock()
	defer k.pk.mu.Unlock()
	proc, name := p.ID, p.Plugin
	if p.How == ontolink.ProcBegins {
		if _, ours := k.pk.loaded[name]; !ours {
			return
		}
		if k.pk.going == nil {
			k.pk.going = map[string]string{}
		}
		k.pk.going[proc] = name
		if k.pk.about == nil {
			k.pk.about = map[string]string{}
		}
		k.pk.about[proc] = k.pk.asking
		if k.pk.class == nil {
			k.pk.class = map[string]string{}
		}
		k.pk.class[proc] = p.Class
	} else if _, ours := k.pk.going[proc]; ours {
		delete(k.pk.going, proc)
		delete(k.pk.about, proc)
		delete(k.pk.class, proc)
	} else {
		return
	}
	if k.Log != nil {
		now := map[string]goingRecord{}
		for p, n := range k.pk.going {
			now[p] = goingRecord{Plugin: n, About: k.pk.about[p], Class: k.pk.class[p]}
		}
		k.Log.Append(k.Cfg.Now(), "packages", "going", "", what, now, 1)
	}
}

// PackageCard makes the card of an installed plugin's package that is off, without loading it: her voice's tools are
// fixed when her voice starts, so a plugin turned on while she runs has its card there already (a call says it is off
// until then). Only from the certified files (its digest is its pin): nothing unchecked goes into her tools.
func (k *Core) PackageCard(pp PluginPackage) error {
	name := pp.Pkg.Name
	if k.gate == nil {
		return fmt.Errorf("%s: her home's gate is off: no card", name)
	}
	got, err := ontolink.Digest(pp.Pkg)
	if err != nil {
		return fmt.Errorf("%s: its files: %w", name, err)
	}
	if pp.Pkg.SHA256 == "" || !strings.EqualFold(got, pp.Pkg.SHA256) {
		return fmt.Errorf("%s: it is not the certified package (sha256 %s, want %q)", name, got, pp.Pkg.SHA256)
	}
	if _, taken := k.gate.L.Plugins[name]; taken {
		return fmt.Errorf("%s: she has a domain of that name", name)
	}
	card, err := metishome.ToolForDir(pp.Pkg.Dir, name)
	if err != nil {
		return fmt.Errorf("%s: its card: %w", name, err)
	}
	k.pk.mu.Lock()
	defer k.pk.mu.Unlock()
	if k.pk.cards == nil {
		k.pk.loaded, k.pk.cards = map[string]*ownRules{}, map[string]metishome.Tool{}
	}
	if _, had := k.pk.cards[name]; !had {
		k.pk.order = append(k.pk.order, name)
		k.pk.cards[name] = card
	}
	return nil
}

// PackageOn: whether tool is the card of a plugin's own package (owned), and whether its rules are loaded now (on): a
// card of a plugin turned off is not offered to her voice (app liveOffer; the user, 2026-12-20: a plugin's tools go
// with the plugin on, not with it installed).
func (k *Core) PackageOn(tool string) (owned, on bool) {
	k.pk.mu.Lock()
	defer k.pk.mu.Unlock()
	for name, c := range k.pk.cards {
		if c.Function.Name == tool {
			return true, k.pk.loaded[name] != nil
		}
	}
	return false, false
}

// UnloadPackage takes the package a plugin brought away (the plugin turned off, updated, uninstalled; named by the
// plugin or its package): what of it was going is over for her director (Link.Remove); its card stays and says it is
// off. Nothing loaded by that name: nothing to do.
func (k *Core) UnloadPackage(plugin string) error {
	k.pk.mu.Lock()
	name := ""
	var own *ownRules
	for n, o := range k.pk.loaded {
		if n == plugin || o.plugin == plugin {
			name, own = n, o
		}
	}
	delete(k.pk.loaded, name)
	k.pk.mu.Unlock()
	if name == "" {
		return nil
	}
	var err error
	k.endedWith(own, name) // what her director held going of it is over with it: the link ends its procedures only
	k.hold(func() {
		if own.linked != nil { // the link takes away, and closes, only a plugin with a runtime
			own.linked.M = own.p.M
		}
		err = k.gate.L.Remove(name)
	})
	k.packageLog("unloaded", map[string]any{"plugin": name, "error": errText(err)})
	return err
}

// readingsOf: what its rules read for an act of a verb its host.yaml declares readings for, from its module.
func (k *Core) readingsOf(name string, b *ontolink.Bridge, read func(context.Context, string, map[string]any) (string, error), own *ownRules) func(string, ontolink.Frame) []string {
	return func(verb string, f ontolink.Frame) []string {
		if !b.Readings.Has(verb) { // in either form: by sets, or by families (a verb declared by families fetches too)
			return nil
		}
		own.setValues(nil)
		if read == nil {
			k.packageLog("readings", map[string]any{"plugin": name, "verb": verb, "error": "no module to ask"})
			return nil
		}
		frame := map[string]any{}
		for key, v := range f {
			frame[key] = v
		}
		own.mu.Lock()
		for key, v := range own.asking { // a judge asked by her core: her core's frame, over anything else (judge.go)
			frame[key] = v
		}
		own.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), ReadingsWait)
		defer cancel()
		raw, err := read(ctx, b.Readings.Tool, map[string]any{"verb": verb, "frame": frame})
		var a ontolink.Answer
		if err == nil {
			a, err = b.ReadAnswer(verb, []byte(raw))
		}
		if err != nil { // no answer: her rules decide without it
			why := err.Error()
			if own.discreet {
				why = "not answered, or with nothing that the verb declares"
			}
			k.packageLog("readings", map[string]any{"plugin": name, "verb": verb, "error": why})
			return nil
		}
		own.setValues(a.Values)
		if own.discreet {
			k.packageLog("readings", map[string]any{"plugin": name, "verb": verb, "answered": true})
			return a.Atoms
		}
		k.packageLog("readings", map[string]any{"plugin": name, "verb": verb, "atoms": a.Atoms, "values": a.Values})
		return a.Atoms
	}
}

// toldOf: what its rules did with each act, told to its module's told tool (host.yaml's told:), so that the module
// keeps its state (a recipe's step) by what was decided. Inside the link's lock: bounded as readings are; a failure is
// logged (the module's state may then be behind: its next readings say what it has).
func (k *Core) toldOf(name string, b *ontolink.Bridge, read func(context.Context, string, map[string]any) (string, error)) func(string, ontolink.Act) {
	if b.Told == nil {
		return nil
	}
	return func(verb string, a ontolink.Act) {
		reports := append([]string{}, a.Reports...)
		args := map[string]any{"verb": verb, "cmd": a.Cmd, "done": a.Done, "refused": a.Refused, "advanced": a.Advanced, "reports": reports}
		err := fmt.Errorf("no module to tell")
		if read != nil {
			ctx, cancel := context.WithTimeout(context.Background(), ReadingsWait)
			_, err = read(ctx, b.Told.Tool, args)
			cancel()
		}
		k.packageLog("told", map[string]any{"plugin": name, "verb": verb, "act": args, "error": errText(err)})
		if o, ok := b.Offers[verb]; ok && a.Done { // a cooking begun or ended: the stock looked at again (stock.go)
			k.stockAfter(o.Class, fmt.Sprintf("%s %s done (%s)", o.Deed, o.Class, name))
		}
	}
}

// PackageTools: the installed packages' cards, as a task's or her voice's tools.
func (k *Core) PackageTools(from string) []tasks.Tool {
	k.pk.mu.Lock()
	defer k.pk.mu.Unlock()
	var out []tasks.Tool
	for _, name := range k.pk.order {
		name, t := name, k.pk.cards[name]
		out = append(out, tasks.Tool{Name: t.Function.Name, Description: t.Function.Description, Parameters: t.Function.Parameters,
			Domain: name, Call: func(ctx context.Context, args map[string]any) (string, string) {
				at := k.Log.Last()
				st, text := k.callPackage(ctx, from, name, args)
				o := k.askedAgain(ctx, name, at, metishome.Outcome{Status: st, Text: text}, 0) // a rule of it that asks
				return o.Status, o.Text
			}})
	}
	return out
}

// PackageDeed is a deed on a class of hers.
type PackageDeed struct{ Deed, Class string }

// PackageDeeds are what a verb of an installed package is to the agency: one deed, or one for each kind of thing it
// goes for, whichever is meant. known false: no such package is loaded, or no such verb. known with none: the verb is
// the package's own, no deed of hers (a page shown). For a host that must say what a call may be before it is made.
func (k *Core) PackageDeeds(name, verb string) (deeds []PackageDeed, known bool) {
	k.pk.mu.Lock()
	own := k.pk.loaded[name]
	k.pk.mu.Unlock()
	if own == nil {
		return nil, false
	}
	b := own.p.Bridge
	o, offered := b.Offers[verb]
	if !offered {
		_, known = b.Own[verb]
		return nil, known
	}
	if len(o.Kinds) == 0 {
		return []PackageDeed{{o.Deed, o.Class}}, true
	}
	for _, kind := range slices.Sorted(maps.Keys(o.Kinds)) {
		if d := (PackageDeed{o.Kinds[kind].Deed, o.Kinds[kind].Class}); !slices.Contains(deeds, d) {
			deeds = append(deeds, d)
		}
	}
	return deeds, true
}

// callPackage: a call of an installed package's card, asked of her director and carried out on its runtime.
func (k *Core) callPackage(ctx context.Context, from, name string, args map[string]any) (status, text string) {
	verb, _ := args["intent"].(string)
	if verb == "" {
		return "error", dialoguegate.Repair("the call needs an intent")
	}
	f := personsFrame(args)
	k.pk.mu.Lock()
	own, on := k.pk.loaded[name]
	k.pk.mu.Unlock()
	if !on {
		return "refused", fmt.Sprintf("Not done: %s is off (its rules are not loaded). Say so.", name)
	}
	// A verb its port says is hosted is her host's to call, never her voice's or a task's: what a hosted verb reads
	// (a judge's frame, judge.go) is safe only while her model can supply none of it.
	if own.p.Bridge.Own[verb].Hosted {
		k.packageLog("call", map[string]any{"plugin": name, "verb": verb, "from": from, "status": "declined", "reason": "hosted"})
		return "refused", fmt.Sprintf("Not done: %s of %s is not for you to call: it is asked by Nina's own host only. Do not call it again.", strings.ToLower(verb), name)
	}
	role, position := k.asksFrom() // who asks and from where: one look, handed down together
	if from == FromStanding {      // a routine's step: nobody speaks now, whoever spoke last. Asked as her home's cards are
		role, position = FromStanding, ""
	}
	var o ontolink.Outcome
	var err error
	said := "" // a delegate's words for what became of it
	if own.carry != nil {
		o, said, err = k.carryOut(ctx, own, from, role, position, name, verb, f)
	} else if deed, class, by := k.judgeFor(name, verb, f); by != "" {
		// A deed of a judged class goes on only by the step before her director, which is on the delegate's way
		// (carryOut). A package without a delegate carries its deeds out by its own rules, with no place for the
		// check at the call: its deed of such a class is not put to the judge, so it is not done (revisor, the
		// step's code, fault 1: "whatever way a deed came in").
		k.packageLog("judged", map[string]any{"plugin": name, "verb": verb, "deed": deed, "class": class, "judge": by,
			"role": role, "went": false, "why": "not_judged", "cause": askCause(role, verb, name)})
		o = ontolink.Outcome{Status: "declined", Reason: "not_judged", Deed: deed, Class: class}
	} else {
		k.whenFree(func() error { // busy: asked again for a short while (carry.go)
			k.askedFrom(dialoguegate.From(ctx), func() {
				k.pk.mu.Lock()
				k.pk.asking = frameWords(f)
				k.pk.mu.Unlock()
				o, err = k.gate.L.Person(role, name, verb, f)
				o = k.whyNot(o)
				k.pk.mu.Lock()
				k.pk.asking = ""
				k.pk.mu.Unlock()
			})
			if err == nil && o.Status == "busy" { // Person gives a busy director as an outcome, with no error
				return ontolink.ErrDirectorBusy
			}
			return err
		})
	}
	k.packageLog("call", map[string]any{"plugin": name, "verb": verb, "frame": f, "from": from, "role": role,
		"status": o.Status, "reason": o.Reason, "because": o.Because, "error": errText(err), "cause": askCause(role, verb, name)})
	return packageWordsOn(f["device"], name, verb, o, said, err)
}

// askCause: the cause her link gives the question a call of a package's verb asks of her director (ontolink
// Link.Person, Link.Ask). The call's row in her log says it, and so does the row of the rules that question fired
// (director.go, "fired"): by it the two are one step of her trace. A test holds it to the link's own.
func askCause(role, verb, plugin string) string {
	return fmt.Sprintf("%s: %s of %s", role, verb, plugin)
}

// onlyAsked: what her model is told to say of a deed that is asked for and not yet seen to have happened. It says
// what TO say before what not to: told only "Do not say that it is done", her model said it as done in 3 of 4
// ("I've set", "I've increased"; ivx-image, 25 December 2026, a car's climate).
const onlyAsked = "Tell the person that you have asked for it. Do not say that it is done."

// packageWords: what became of a package's call, for whoever made it: its status and her words. said: a delegate's
// words for what became of it; of a doubted deed that is asked, the question; of a deed its own rules refused, the
// refusing rule's sentence (carry.go itsRules).
func packageWords(name, verb string, o ontolink.Outcome, said string, err error) (status, text string) {
	what := strings.ToLower(verb)
	if o.Deed != "" {
		what = o.Deed + " " + o.Class
	}
	switch {
	case err != nil:
		return "error", fmt.Sprintf("Not done: %s could not be asked or carried out (%v). Say so; do not try another way.", name, err)
	case o.Status == "confirmed" && said != "":
		return "done", fmt.Sprintf("Done: %s (%s): %s", what, name, said)
	case o.Status == "confirmed":
		return "done", fmt.Sprintf("Done: %s (%s).", what, name)
	case o.Status == "sent" && o.Reason == "unknown":
		return "unknown", fmt.Sprintf("Not known: %s was asked to %s, and did not say what became of it. Say so; do not ask it again unless the person does.", name, what)
	case o.Status == "sent":
		return "sent", strings.TrimSpace(fmt.Sprintf("Asked for, not yet seen to have happened: %s (%s). %s %s", what, name, onlyAsked, said))
	case o.Status == "failed" && said != "":
		return "failed", fmt.Sprintf("It did not work: %s (%s): %s", what, name, said)
	case o.Status == "doubted" && said != "": // held, and asked of the person (holdCarried)
		return "refused", said
	case o.Status == "doubted":
		return "refused", fmt.Sprintf("Not done yet: to %s is not easily taken back, and needs the person's yes. Ask them whether to do exactly this.", what)
	case o.Status == "declined" && judgeReasons[o.Reason]:
		words, _ := judgeWords(name, what, o.Reason, said)
		return "refused", words
	case o.Status == "declined" && o.Reason == "refused" && said != "": // its own rule's sentence, written for a person
		return "refused", fmt.Sprintf("Not done: %s Say so; do not try another way.", said)
	case o.Status == "declined" && o.Reason == "refused":
		return "refused", fmt.Sprintf("Not done: %s's own rules did not take it now (to %s: not ready, or not in a state for it). Say so; do not try another way.", name, what)
	case o.Status == "declined" && o.Reason == "not_allowed" && o.Said != "": // her own rule's sentence for it
		return "refused", fmt.Sprintf("Not done: %s Say so; do not try another way.", o.Said)
	case o.Status == "declined":
		why := o.Reason
		if len(o.Because) > 0 {
			why += ": " + strings.Join(o.Because, ", ")
		}
		return "refused", fmt.Sprintf("Not done: to %s was declined by her rules (%s). Say so, and why; do not try another way.", what, why)
	}
	return "failed", fmt.Sprintf("It did not work: %s (%s %s).", what, o.Status, o.Reason)
}

// carryWait: one of her own proposals the link asks the host to carry out (Link.Carry). Only a wait of an installed
// plugin's procedure is carried: a timer for its minutes, its ring told back (WaitOver). Any other is dropped, as it
// was before a host carried any (its ticket closed, nothing done or told). Called inside the link's lock: both are
// done apart.
func (k *Core) carryWait(pr ontolink.Proposal) bool {
	t, f := pr.Ticket, pr.Frame
	if t.Deed != "begin" || t.Class != "timer" || f["for"] == "" || f["wait"] == "" || f["minutes"] == "" {
		go func() {
			k.hold(func() { k.gate.L.Done(t, ontolink.Outcome{Status: "dropped"}) })
			k.packageLog("not-carried", map[string]any{"deed": t.Deed, "class": t.Class, "plugin": t.Plugin, "verb": t.Verb})
		}()
		return false
	}
	k.pk.mu.Lock()
	subject := k.waitWords(f)
	if k.pk.waits == nil {
		k.pk.waits = map[string][2]string{}
	}
	k.pk.waits[subject] = [2]string{f["for"], f["wait"]} // the ids are the host's: she says the person's words
	k.pk.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), k.Cfg.CallTimeout)
		defer cancel()
		o := k.Call(metishome.WithRole(ctx, FromRoutine), "home_timers", map[string]any{"intent": "SET", "minutes": f["minutes"], "subject": subject})
		status := "confirmed"
		if o.Status != "done" {
			status = "failed"
		}
		var err error
		k.hold(func() { err = k.gate.L.Done(t, ontolink.Outcome{Status: status}) })
		k.packageLog("wait", map[string]any{"for": f["for"], "wait": f["wait"], "minutes": f["minutes"], "timer": o.Status, "error": errText(err)})
	}()
	return true
}

// waitWords: what she calls a procedure's wait when it is set and when it rings: the procedure's own words (what its
// begin was asked with: "the pasta"; else its plugin: "the kitchen") and the step, when the module's values name it
// ("the pasta: simmer"). One already taken is told apart. Called with pk.mu held.
func (k *Core) waitWords(f ontolink.Frame) string {
	what := k.pk.about[f["for"]]
	if what == "" {
		what = firstNonEmpty(k.pk.going[f["for"]], "procedure")
	}
	if !strings.HasPrefix(strings.ToLower(what), "the ") {
		what = "the " + what
	}
	if step := strings.TrimSpace(firstNonEmpty(f["step"], f["what"])); step != "" {
		what += ": " + step
	}
	s := what
	for i := 2; ; i++ {
		if _, taken := k.pk.waits[s]; !taken {
			return s
		}
		s = fmt.Sprintf("%s (%d)", what, i)
	}
}

// personsFrame: a call's arguments that are the person's (its slots), without the gate's own (the intent, the force
// and quote of the turn, its manner, its act): what a package is asked, and what a doubted request is asked in words
// (yes.go heldWords).
func personsFrame(args map[string]any) ontolink.Frame {
	f := ontolink.Frame{}
	for key, v := range args {
		switch key {
		case "intent", "force", "quote", "manner", "for_minutes", "act":
			continue
		}
		if v != nil {
			f[key] = fmt.Sprint(v)
		}
	}
	return f
}

// frameWords: the person's words in a call's frame ({recipe: pasta} → "pasta"), its slots in order.
func frameWords(f ontolink.Frame) string {
	var keys, out []string
	for key := range f {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if v := strings.TrimSpace(f[key]); v != "" {
			out = append(out, v)
		}
	}
	return strings.Join(out, " ")
}

// waitRang: a timer rang; if it carried a procedure's wait, her director is told the wait is over.
func (k *Core) waitRang(subject string) {
	k.pk.mu.Lock()
	w, ok := k.pk.waits[subject]
	delete(k.pk.waits, subject)
	k.pk.mu.Unlock()
	if !ok || k.gate == nil {
		return
	}
	go func() {
		var err error
		k.hold(func() { err = k.gate.L.WaitOver(w[0], w[1]) })
		k.packageLog("wait-over", map[string]any{"for": w[0], "wait": w[1], "error": errText(err)})
	}()
}

func (k *Core) packageLog(kind string, d map[string]any) {
	if k.Log != nil {
		k.Log.Append(k.Cfg.Now(), "ontology", "package-"+kind, "", "", d, 1)
	}
}
