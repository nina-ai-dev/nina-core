package core

// The step before her director: a deed on a thing that another package's map has (s-9421bfa0, steps/step6-step.md,
// version 2 with revisor's four precisions; ruled by ivx-controller).
//
// A package may say in its host.yaml that it JUDGES the deeds of some of her classes. Her core has no word of what is
// judged or why (a cabin, a seat): it knows which classes are judged, a table (a plugin's thing → that package's word
// for it) and one question. Before Link.Ask, a deed of a judged class is put to the judging package, and only its one
// report for "go on" lets the deed reach her director. Anything else ends the deed there.
//
// IT CLOSES SHUT: a judge that was refused when it was loaded, that was taken away, or that does not answer shuts its
// classes; a named thing without a row is no deed; and the same check stands at the call (carryRest), whatever way a
// deed came in.

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	"gopkg.in/yaml.v3"
)

// JudgeSpec is a package's `judges:` (its host.yaml).
type JudgeSpec struct {
	Verb    string        `yaml:"verb"`    // a verb of its own that its port says is hosted: her core asks it, nobody else
	GoOn    string        `yaml:"go_on"`   // the one report of its rules after which the deed goes on to her director
	Classes ClassList     `yaml:"classes"` // her classes whose deeds it judges, any plugin's
	Things  []JudgedThing `yaml:"things"`  // which thing of a plugin is which thing of its own
	// ThingIn: the value of its readings' answer in which a thing it names stands, when it is asked with none
	// (revisor's precision 3). RoleIn: the same for a role it names. Until her ontology has a role toward a thing, a
	// judge that names any role is refused, and the deed with it (D).
	ThingIn string `yaml:"thing_in"`
	RoleIn  string `yaml:"role_in"`
	// Says: the package's own sentence for each report that is not GoOn, given to her model as it is. Her core reads
	// none of these words.
	Says map[string]string `yaml:"says"`
	// every: a declaration she does not take and that cannot say which classes it meant to shut: it could not be
	// read, it names no class, or it names one her ontology does not have. It is entered as a refused judge of EVERY
	// class, so none is left open (ivx-controller, s-9421bfa0: "never none"). Never set by a declaration.
	every bool
}

// ClassList is the classes a judge names: a list, or one word where a list belongs ("classes: heating"). The slip is
// read as the one class it says: refused, it would leave that class open.
type ClassList []string

func (c *ClassList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode { // nothing said is the class "", which her ontology does not have
		*c = ClassList{n.Value}
		return nil
	}
	var l []string
	if err := n.Decode(&l); err != nil {
		return err
	}
	*c = l
	return nil
}

// JudgedThing is one row of a judge's table. Plugin and Thing: that thing of that plugin; Plugin alone: a plugin that
// is one thing; Class alone: every plugin's deed of that class is on this thing. Plugin is the installed plugin's
// name (its plugin.yaml's), the one name an install has: a plugin named two ways would have two rows for one thing.
type JudgedThing struct {
	Plugin string `yaml:"plugin"`
	Thing  string `yaml:"thing"`
	Class  string `yaml:"class"`
	As     string `yaml:"as"`
}

// aJudge: what her core keeps of a judging package, from the moment its declaration is read: kept when the package is
// refused and when it is taken away (A), so that its classes stay shut until it is loaded.
type aJudge struct {
	spec JudgeSpec
	why  string // why its declaration is refused ("" it is taken)
}

// Judged is what a deed's judge said of it, handed from the step to the call (B). The zero value: nothing was asked
// of a judge, which ends a deed of a judged class at the call.
type Judged struct {
	By    string // the judging package
	Class string // the class it was judged by: the ticket's must be the same
	Went  bool   // its judge let it go on
}

// ReadJudges reads a package's declaration from its folder: nil when it says none. An error: its host.yaml cannot be
// read, or the declaration has a word that is not one of its own; with such a word, what is given back beside the
// error is only the classes it names, to be shut. A judges: entry of which not even the classes can be read is given
// back as a judge of every class (every), to be entered refused: all are shut, never none. (A host.yaml that is no
// YAML at all says nothing of a judge, and gives nothing back: that case is closed by her ontology's rows of which
// classes need a judge, not here.)
func ReadJudges(dir string) (*JudgeSpec, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "host.yaml"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var h struct {
		Judges yaml.Node `yaml:"judges"`
	}
	if err := yaml.Unmarshal(raw, &h); err != nil {
		return nil, fmt.Errorf("host.yaml: %w", err)
	}
	if h.Judges.IsZero() {
		return nil, nil
	}
	said, err := yaml.Marshal(&h.Judges)
	if err != nil {
		return nil, fmt.Errorf("host.yaml: judges: %w", err)
	}
	var s JudgeSpec
	d := yaml.NewDecoder(bytes.NewReader(said))
	d.KnownFields(true)
	if err := d.Decode(&s); err != nil {
		// Not a declaration she takes. The classes it names are read loosely all the same and given back with the
		// error, for whoever loads it to shut them (revisor, the step's code: the open case is then only a file
		// broken or gone).
		var loose struct {
			Classes ClassList `yaml:"classes"`
		}
		if yaml.Unmarshal(said, &loose) == nil && len(loose.Classes) > 0 {
			return &JudgeSpec{Classes: loose.Classes}, fmt.Errorf("host.yaml: judges: %w", err)
		}
		return &JudgeSpec{every: true}, fmt.Errorf("host.yaml: judges: %w", err)
	}
	return &s, nil
}

// judgeFor: the class her link makes of a call as it stands, and who judges it ("" nobody, or no deed as it stands).
func (k *Core) judgeFor(name, verb string, f ontolink.Frame) (deed, class, by string) {
	var ok bool
	k.hold(func() { deed, class, ok = k.gate.L.Offered(name, verb, f) })
	if !ok {
		return "", "", ""
	}
	by, _, _ = k.judgeOf(class)
	return deed, class, by
}

// Check: what is wrong with a declaration by itself (known: whether her ontology has a class). nina-plugin-check
// says the same.
func (s *JudgeSpec) Check(known func(class string) bool) (why []string) {
	bad := func(f string, a ...any) { why = append(why, "judges: "+fmt.Sprintf(f, a...)) }
	if !atomName(strings.ToLower(s.Verb)) {
		bad("verb %q is no verb", s.Verb)
	}
	if !atomName(s.GoOn) {
		bad("go_on %q is no report", s.GoOn)
	}
	if len(s.Classes) == 0 {
		bad("it names no class")
	}
	for i, c := range s.Classes {
		switch {
		case !atomName(c) || (known != nil && !known(c)):
			bad("her ontology has no class %q", c)
		case slices.Contains(s.Classes[:i], c):
			bad("class %s is said twice", c)
		}
	}
	type key struct{ plugin, thing, class string }
	rows, back := map[key]bool{}, map[[2]string]string{}
	for _, r := range s.Things {
		at := fmt.Sprintf("{plugin: %s, thing: %s, class: %s, as: %s}", r.Plugin, r.Thing, r.Class, r.As)
		switch {
		case r.As == "":
			bad("%s: it says no thing of the judge's own (as:)", at)
		case r.Class != "" && (r.Plugin != "" || r.Thing != ""):
			bad("%s: a row is for a plugin's thing, for a plugin or for a class, not two of them", at)
		case r.Class == "" && r.Plugin == "":
			bad("%s: it names neither a plugin nor a class", at)
		case r.Class != "" && !slices.Contains(s.Classes, r.Class):
			bad("%s: a row for a class it does not judge", at)
		case rows[key{r.Plugin, r.Thing, r.Class}]:
			bad("%s: said twice", at)
		}
		rows[key{r.Plugin, r.Thing, r.Class}] = true
		if r.Plugin != "" && r.Thing != "" { // read backwards the table gives one answer (E)
			if other, had := back[[2]string{r.Plugin, r.As}]; had && other != r.Thing {
				bad("two things of %s, %s and %s, are both %s: a thing the judge names would be either", r.Plugin, other, r.Thing, r.As)
			}
			back[[2]string{r.Plugin, r.As}] = r.Thing
		}
	}
	for _, r := range sortedKeys(s.Says) {
		// a package's words reach her model as they are: held to what a sentence for a person is held to
		switch said := s.Says[r]; {
		case r == s.GoOn:
			bad("says: %s is the report to go on, which has no sentence", r)
		case strings.TrimSpace(said) == "" || len(said) > MaxJudgeSays || !utf8.ValidString(said) ||
			strings.ContainsFunc(said, func(c rune) bool { return c < ' ' || c == 0x7f }):
			bad("says: the sentence for %s is not one line of at most %d bytes", r, MaxJudgeSays)
		}
	}
	return why
}

// MaxJudgeSays bounds a judging package's sentence for one of its reports, in bytes.
const MaxJudgeSays = 240

// fits: what is wrong with a declaration against the package's own port, once that is read.
func (s *JudgeSpec) fits(b *ontolink.Bridge, delegate bool) (why []string) {
	bad := func(f string, a ...any) { why = append(why, "judges: "+fmt.Sprintf(f, a...)) }
	if delegate {
		bad("a package whose deeds are carried out by a delegate does not judge")
	}
	if o, own := b.Own[s.Verb]; !own || !o.Hosted || o.Effects != "state" {
		bad("its port does not say that %s is a verb of its own that passes and is hosted", s.Verb)
	}
	if _, reports := b.Reports[s.GoOn]; !reports {
		bad("its port has no report %s", s.GoOn)
	}
	// Her link tells her director what a report raises, shows, proposes or notes, and opens its waits, as it runs the
	// verb: a judging would then write into her world before the question is answered (revisor). A judge's reports
	// are words for her core and nothing else.
	for _, r := range sortedKeys(b.Reports) {
		if m := b.Reports[r]; len(m.Edges)+len(m.Readings)+len(m.Idea)+len(m.Noted) > 0 || m.Waits {
			bad("its report %s tells her director something (raises, shows, proposes, happened or opens_wait), which a package that judges may not", r)
		}
	}
	for _, r := range sortedKeys(s.Says) {
		if _, reports := b.Reports[r]; !reports {
			bad("says: its port has no report %s", r)
		}
	}
	for what, v := range map[string]string{"thing_in": s.ThingIn, "role_in": s.RoleIn} {
		if v != "" && (b.Readings == nil || !slices.Contains(b.Readings.Values, v)) {
			bad("%s: %s is no value of its readings", what, v)
		}
	}
	if s.ThingIn != "" && s.ThingIn == s.RoleIn {
		bad("thing_in and role_in are one value, %s", s.ThingIn)
	}
	return why
}

func sortedKeys[V any](m map[string]V) []string {
	out := slices.Collect(maps.Keys(m))
	slices.Sort(out)
	return out
}

// enterJudge: a package's declaration is entered before the package is taken (A): its classes are judged by it from
// now on, loaded or not. → what is wrong with it; then the package is refused, and the classes it names that nobody
// else judges are shut.
func (k *Core) enterJudge(name string, s *JudgeSpec) error {
	known := func(c string) bool { known, _ := k.KnownClass(c); return known }
	why := s.Check(known)
	// A declaration she does not take shuts the classes it names. One that names none she knows what to make of (no
	// class at all, or a class her ontology does not have: "heatng") cannot say what it meant to shut: every class
	// is, never none.
	if len(s.Classes) == 0 || slices.ContainsFunc(s.Classes, func(c string) bool { return !atomName(c) || !known(c) }) { // such a one is never taken
		s.every = true
	}
	k.pk.mu.Lock()
	defer k.pk.mu.Unlock()
	if k.pk.judges == nil {
		k.pk.judges, k.pk.judged = map[string]*aJudge{}, map[string]string{}
	}
	for c, by := range k.pk.judged { // what it said before (an update of it) is over
		if by == name {
			delete(k.pk.judged, c)
		}
	}
	for _, c := range s.Classes {
		if by, had := k.pk.judged[c]; had && by != name {
			why = append(why, fmt.Sprintf("judges: class %s is judged by %s already", c, by))
			continue
		}
		if atomName(c) {
			k.pk.judged[c] = name
		}
	}
	j := &aJudge{spec: *s, why: strings.Join(why, "; ")}
	k.pk.judges[name] = j
	if j.why != "" {
		return fmt.Errorf("%s: %s", name, j.why)
	}
	return nil
}

// refuseJudge: a judge whose package was refused after its declaration was entered: the entry stays and says why.
func (k *Core) refuseJudge(name, why string) {
	k.pk.mu.Lock()
	if j := k.pk.judges[name]; j != nil && j.why == "" {
		j.why = why
	}
	k.pk.mu.Unlock()
}

// judgedBy: who judges a class ("" nobody): the judge that names it; or, when none does, a refused judge whose
// declaration could not be read (every): it shuts every class. Under pk.mu.
func (k *Core) judgedBy(class string) string {
	if by := k.pk.judged[class]; by != "" {
		return by
	}
	for _, name := range slices.Sorted(maps.Keys(k.pk.judges)) {
		if j := k.pk.judges[name]; j.spec.every && j.why != "" {
			return name
		}
	}
	return ""
}

// NoJudge stands in her log for the judge of a class that her composition says is judged, and that no package
// judges: no package's name, so nothing a deed is handed over with can equal it.
const NoJudge = "(none)"

// needsJudge: her composition says a deed of this class is judged before her director (her director's own rows:
// Tables.Judged, the class tree closed over by the unit itself). It stands whatever became of the judge: never
// loaded, refused, a file that is no YAML at all, taken away. No such row in a composition without the unit.
func (k *Core) needsJudge(class string) bool {
	return class != "" && k.gate != nil && k.gate.L != nil && k.gate.L.T.Judged[class]
}

// judgeOf: who judges a class ("" nobody), its declaration, and whether it is there to be asked.
func (k *Core) judgeOf(class string) (by string, spec JudgeSpec, own *ownRules) {
	needs := k.needsJudge(class)
	k.pk.mu.Lock()
	defer k.pk.mu.Unlock()
	by = k.judgedBy(class)
	if by == "" {
		if needs {
			return NoJudge, JudgeSpec{}, nil
		}
		return "", JudgeSpec{}, nil
	}
	j := k.pk.judges[by]
	if j == nil || j.why != "" {
		return by, JudgeSpec{}, nil
	}
	return by, j.spec, k.pk.loaded[by] // nil: not loaded
}

// thingAs: the judge's word for the thing a deed is on. named: the frame names a thing: then only the row of that
// thing of that plugin counts, never the plugin's alone or a class's (revisor's precision 1: a thing somebody named
// and the table does not have must not be judged as another). found false with a named thing: no deed.
func (s *JudgeSpec) thingAs(plugin, device, class string) (as string, found bool) {
	if device != "" {
		for _, r := range s.Things {
			if r.Plugin == plugin && r.Thing == device {
				return r.As, true
			}
		}
		return "", false
	}
	for _, r := range s.Things {
		if r.Plugin == plugin && r.Thing == "" && r.Class == "" {
			return r.As, true
		}
	}
	for _, r := range s.Things {
		if r.Class != "" && r.Class == class {
			return r.As, true
		}
	}
	return "", false
}

// thingOf: the table read backwards: the plugin's own word for a thing the judge names.
func (s *JudgeSpec) thingOf(plugin, as string) (thing string, found bool) {
	for _, r := range s.Things {
		if r.Plugin == plugin && r.Thing != "" && r.As == as {
			return r.Thing, true
		}
	}
	return "", false
}

// judgeStep: the step, with own.call held and before her director is asked. f: the deed's frame as it will go to Ask
// (the plugin's own word for its thing in "device", when one was said). → what the judge said of it, for the call;
// the frame to go on with (the thing the judge named in it); and end: not nil ends the deed here, text its judge's
// sentence for her model.
func (k *Core) judgeStep(ctx context.Context, own *ownRules, from, role, position, name, verb string, f ontolink.Frame, force string) (j Judged, out ontolink.Frame, end *ontolink.Outcome, text string) {
	var deed, class string
	var ok bool
	k.hold(func() { deed, class, ok = k.gate.L.Offered(name, verb, f) })
	if !ok {
		return Judged{}, f, nil, "" // no deed as it stands: Ask declines it itself, and the call has the check (B)
	}
	by, spec, jown := k.judgeOf(class)
	if by == "" {
		return Judged{}, f, nil, ""
	}
	row := map[string]any{"plugin": name, "verb": verb, "deed": deed, "class": class, "judge": by, "role": role, "went": false,
		"cause": askCause(role, verb, name)}
	stop := func(reason, words string) (Judged, ontolink.Frame, *ontolink.Outcome, string) {
		row["why"] = reason
		k.packageLog("judged", row)
		return Judged{By: by, Class: class}, f, &ontolink.Outcome{Status: "declined", Reason: reason, Deed: deed, Class: class}, words
	}
	if jown == nil {
		return stop("no_judge", "")
	}
	plugin := own.plugin // the installed plugin's name; a package that came without one, by its own
	if plugin == "" {
		plugin = name
	}
	thing, found := spec.thingAs(plugin, f["device"], class)
	if f["device"] != "" {
		row["device"] = f["device"]
		if !found {
			return stop("no_thing", "")
		}
	}
	asked := "person"
	switch {
	case role == ontolink.Her || from == FromHer:
		asked = "own"
	case from == FromStanding || from == FromRoutine:
		asked = "standing"
	}
	// position: where whoever asks was heard, read with their role in one look (asksFrom), not here: this deed may
	// have waited for another of its plugin, and somebody else may have been heard since
	ask := ontolink.Frame{"deed": deed, "class": class, "asked": asked}
	for key, v := range map[string]string{"thing": thing, "position": position, "force": force} {
		if v != "" {
			ask[key] = v
		}
	}
	row["thing"], row["asked"] = thing, asked
	var o ontolink.Outcome
	var err error
	var reports []string
	var values ontolink.Frame
	k.askedFrom(dialoguegate.From(ctx), func() {
		jown.judging(ask)
		o, err = k.gate.L.Person(role, by, spec.Verb, nil)
		reports, values = jown.judged()
	})
	row["reports"], row["status"], row["error"] = reports, o.Status, errText(err)
	if err != nil || (o.Status != "confirmed" && len(reports) == 0) {
		return stop("judge_silent", "")
	}
	if len(reports) != 1 || reports[0] != spec.GoOn { // anything but the one word ends it: with the package's own sentence
		said := ""
		if len(reports) == 1 {
			said = spec.Says[reports[0]]
		}
		return stop("judged", said)
	}
	if spec.RoleIn != "" && values[spec.RoleIn] != "" { // (D): until her ontology has a role toward a thing, none is taken
		row["judge_role"] = values[spec.RoleIn]
		return stop("judge_role", "")
	}
	out = f
	if thing == "" && f["device"] == "" && spec.ThingIn != "" && values[spec.ThingIn] != "" {
		named := values[spec.ThingIn]
		row["thing"] = named
		device, has := spec.thingOf(plugin, named)
		if !has {
			return stop("no_thing", "")
		}
		out = maps.Clone(f)
		if out == nil {
			out = ontolink.Frame{}
		}
		out["device"] = device
		row["device"] = device
		// the class is the one the ticket will have, with the thing in the frame (precision 2): asked again
		var d2, c2 string
		var ok2 bool
		k.hold(func() { d2, c2, ok2 = k.gate.L.Offered(name, verb, out) })
		if !ok2 || d2 != deed || c2 != class {
			row["deed_on_it"], row["class_on_it"] = d2, c2
			return stop("no_thing", "")
		}
	}
	row["went"] = true
	k.packageLog("judged", row)
	return Judged{By: by, Class: class, Went: true}, out, nil, ""
}

// judgedAtCall: the same check at the call (B): a deed of a judged class is not called unless what was handed over
// says that its judge, the one of now, let a deed of this class go on.
func (k *Core) judgedAtCall(class string, j Judged) bool {
	needs := k.needsJudge(class)
	k.pk.mu.Lock()
	by := k.judgedBy(class)
	k.pk.mu.Unlock()
	if by == "" {
		return !needs // a class her composition says is judged, and nothing judges it: no word can have let it on
	}
	return j.Went && j.By == by && j.Class == class
}

// PackageJudged: whether a deed of a loaded package (its verb, with the arguments her voice's call would have) is of
// a class that a package judges: then what judges it is asked before her director (judgeStep), and may name the thing
// the deed is on, so its host need not refuse a call that names none. False where her link makes no deed of it as it
// stands (a verb over several kinds of thing with none named): nothing is judged then, and her link declines it.
func (k *Core) PackageJudged(pkg, verb string, args map[string]any) bool {
	if !k.judges() {
		return false
	}
	var class string
	var ok bool
	k.hold(func() { _, class, ok = k.gate.L.Offered(pkg, verb, personsFrame(args)) })
	if !ok {
		return false
	}
	if k.needsJudge(class) {
		return true
	}
	k.pk.mu.Lock()
	defer k.pk.mu.Unlock()
	return k.judgedBy(class) != ""
}

// judging: her core's frame for the judge's readings while it asks the judge. A verb of a package's own is handed no
// frame by her link, so that no words of her model reach its readings: this one is her core's.
func (o *ownRules) judging(f ontolink.Frame) {
	o.mu.Lock()
	o.asking, o.reported, o.values = f, nil, nil
	o.mu.Unlock()
}

// judged: what the judge reported and the values of its readings' answer, and the frame is taken away again.
func (o *ownRules) judged() ([]string, ontolink.Frame) {
	o.mu.Lock()
	defer o.mu.Unlock()
	r, v := o.reported, maps.Clone(o.values)
	o.asking, o.reported = nil, nil
	return r, v
}

// judgeReasons: why the step, or the check at the call, ends a deed.
var judgeReasons = map[string]bool{"judged": true, "no_judge": true, "judge_silent": true, "no_thing": true, "judge_role": true, "not_judged": true}

// judgeWords: her words for a deed its judge ended, by the reason; said: the judging package's own sentence.
// notTheirFault: what she is told to say when a deed is not done because its judge is missing or silent. The person
// asked for nothing wrong and can do nothing about it: the fault is the system's, and asking again or another way
// does not help (ivx-controller, s-9421bfa0: one judging package that cannot be read stops every deed of every
// plugin, and a person must hear that it is the car's fault and not theirs).
const notTheirFault = "Tell them it cannot be done at the moment, that this is a fault here and nothing they asked wrongly, " +
	"and that asking again will not help until it is put right. Do not try another way."

func judgeWords(name, what, reason, said string) (string, bool) {
	switch reason {
	case "judged":
		if said != "" {
			return said, true
		}
		return fmt.Sprintf("Not done: to %s was not let through by what judges it. Say so; do not try another way.", what), true
	case "no_judge":
		return fmt.Sprintf("Not done: what judges a deed like this (to %s) is not there, so %s is not asked. %s", what, name, notTheirFault), true
	case "judge_silent":
		return fmt.Sprintf("Not done: what judges a deed like this (to %s) did not answer, so %s is not asked. %s", what, name, notTheirFault), true
	case "no_thing":
		return fmt.Sprintf("Not done: the thing of %s that was named is not one that its judge knows. Say so; do not try another.", name), true
	case "judge_role":
		return fmt.Sprintf("Not done: what judges a deed like this (to %s) named who may ask it, which it may not. Say so; do not try another way.", what), true
	case "not_judged":
		return fmt.Sprintf("Not done: to %s was not put to what judges it. Say so; do not try another way.", what), true
	}
	return "", false
}
