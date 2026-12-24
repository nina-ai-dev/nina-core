package core

import (
	"fmt"
	"slices"
	"sort"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
)

// What goes on of a class a plugin keeps (music of a radio), whoever began or ended it. Her director holds a class as
// going from the begin it noted to the end it noted (activity: see_begin, see_end), and it notes her own deeds only: a
// radio stopped on its screen went on for her until her restart, and one started there never began (s-9421bfa0 step 4,
// finding 4). So a package with a delegate is told here what the plugin's state says of the class, at each change,
// and her director hears the begin or the end that it does not have: the world's fact, as her restart's is
// (endedAtRestart), by Consider: she is told, and carries nothing out for it.
//
// She is told what she does not hold already, and nothing twice: what her director holds (held) is kept beside what
// the state says (seen); her own deed's crossing sets held, and the state is told only where the two differ, never
// while a deed of the package is sent and its end not known (out): that deed's end comes first, and what the state
// said is looked at again after it. Both under own.call, as a deed is. (Her director as it is today keeps a class
// going once however often it hears the begin, and drops an end of what does not go on: seen by trying, 24 December.
// This does not lean on that.)
//
// Two packages of one class (a second source of music): her director holds a class going once, whoever makes it go
// on. So what a package's state says is told only where it changes that for the class as a whole: a begin when no
// other package of the class goes on, an end when none does (still). And her own deed that ends one package's is
// noted by her link as the class's end: if another's still goes on, she is told so again at once (notedBy). One lock
// (packages.whole) is held from a package's word to her telling, or two states said at once would each see the other
// going and neither be told.
//
// Her director starts empty at each start of hers in the car, and held with it. Where her director keeps what it
// held over a restart (Cfg.RulesKeep), held would have to be kept with it: no host has both today.

func (o *ownRules) sent(n int) {
	o.mu.Lock()
	o.out += n
	o.mu.Unlock()
}

// noted: her director heard this deed happen (Link.Done confirmed, Link.Confirmed): a begin or an end of its class.
// atOnce: its delegate said so in its answer (no state confirmed it later): then what the state said before the deed
// is older than the deed, and is not to be told after it (a read of the state that waited behind this deed would
// tell her director that the music she just stopped began). The state read after the deed says what is.
func (o *ownRules) noted(t ontolink.Ticket, atOnce bool) {
	if t.Read || t.Class == "" || t.Deed != "begin" && t.Deed != "end" {
		return
	}
	o.mu.Lock()
	if o.held == nil {
		o.held = map[string]bool{}
	}
	o.held[t.Class] = t.Deed == "begin"
	if _, said := o.seen[t.Class]; said && atOnce {
		o.seen[t.Class] = o.held[t.Class]
	}
	o.mu.Unlock()
}

// keeps: the classes the package's offers begin or end: of those its plugin's state can say that they go on.
func (o *ownRules) keeps(class string) bool {
	for _, x := range o.p.Bridge.Offers {
		if x.Class == class && (x.Deed == "begin" || x.Deed == "end") {
			return true
		}
	}
	return false
}

// PackageGoing: the state of a plugin whose package has a delegate says that a class it keeps goes on now, or does
// not (its readings.yaml's going:, read by the delegate's side at each change of the state, and when its process
// ends: not going). Her director hears it where it holds otherwise. An error: no such package, or a class that
// none of its offers begins or ends.
func (k *Core) PackageGoing(plugin, class string, going bool) error {
	k.pk.mu.Lock()
	name := ""
	var own *ownRules
	for n, o := range k.pk.loaded {
		if n == plugin || o.plugin == plugin {
			name, own = n, o
		}
	}
	k.pk.mu.Unlock()
	if own == nil || own.carry == nil {
		return fmt.Errorf("%s: no package with a delegate is loaded by that name", plugin)
	}
	if !own.keeps(class) {
		return fmt.Errorf("%s: none of its offers begins or ends %q: its state cannot say that it goes on", name, class)
	}
	own.mu.Lock()
	if own.seen == nil {
		own.seen = map[string]bool{}
	}
	own.seen[class] = going
	own.mu.Unlock()
	go func() { // a deed of it may be on its way (own.call): the state's reader does not wait for that
		own.call.Lock()
		defer own.call.Unlock()
		k.toldGoing(own, name)
	}()
	return nil
}

// atWord: a test's stop between a package's word on a class and her telling (nil outside a test): it holds the first
// of two packages there until the second has come as far, which only a missing lock lets it do.
var atWord func()

// toldGoing tells her director each class whose state differs from what it holds, with own.call held.
func (k *Core) toldGoing(own *ownRules, name string) {
	own.mu.Lock()
	var differ []string
	if own.out == 0 && !own.gone {
		for class, going := range own.seen {
			if going != own.held[class] {
				differ = append(differ, class)
			}
		}
	}
	own.mu.Unlock()
	sort.Strings(differ)
	for _, class := range differ {
		k.pk.whole.Lock()
		own.mu.Lock()
		going := own.seen[class]
		if own.held == nil {
			own.held = map[string]bool{}
		}
		own.held[class] = going
		own.mu.Unlock()
		if atWord != nil {
			atWord()
		}
		k.tellGoing(name, class, going, "its state")
		k.pk.whole.Unlock()
	}
}

// endedWith: the package is taken away: what her director held going of it is over.
func (k *Core) endedWith(own *ownRules, name string) {
	k.pk.whole.Lock()
	defer k.pk.whole.Unlock()
	own.mu.Lock()
	own.gone = true
	var ended []string
	for class, going := range own.held {
		if going {
			ended = append(ended, class)
		}
	}
	own.held, own.seen = nil, nil
	own.mu.Unlock()
	sort.Strings(ended)
	for _, class := range ended {
		k.tellGoing(name, class, false, "its plugin is gone (its package was unloaded)")
	}
}

// still: another loaded package with a delegate whose class her director holds going ("" none).
func (k *Core) still(but, class string) string {
	k.pk.mu.Lock()
	others := map[string]*ownRules{}
	for n, o := range k.pk.loaded {
		if n != but && o.carry != nil {
			others[n] = o
		}
	}
	k.pk.mu.Unlock()
	names := make([]string, 0, len(others))
	for n := range others {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		o := others[n]
		o.mu.Lock()
		on := o.held[class] && !o.gone
		o.mu.Unlock()
		if on {
			return n
		}
	}
	return ""
}

// notedBy: her link noted her own deed on a package (ownRules.noted). When it was the end of its class and another
// package's of that class still goes on, her director, which holds a class going once, hears that it does.
func (k *Core) notedBy(own *ownRules, name string, t ontolink.Ticket, atOnce bool) {
	k.pk.whole.Lock()
	defer k.pk.whole.Unlock()
	own.noted(t, atOnce)
	if t.Read || t.Deed != "end" || t.Class == "" {
		return
	}
	if other := k.still(name, t.Class); other != "" {
		k.tell(other, t.Class, true, "it still goes on after "+name+"'s was ended")
	}
}

// tellGoing: what a package's state says of a class, told where it changes that for the class as a whole.
func (k *Core) tellGoing(name, class string, going bool, cause string) {
	if other := k.still(name, class); other != "" { // the class goes on by another's: her director holds it, and keeps it
		k.packageLog("going", map[string]any{"plugin": name, "class": class, "going": going, "cause": cause, "told": []string{}, "still": other})
		return
	}
	k.tell(name, class, going, cause)
}

func (k *Core) tell(name, class string, going bool, cause string) {
	deed := "end"
	if going {
		deed = "begin"
	}
	told := k.knownOnly([]string{fmt.Sprintf("noted(%s,%s)", deed, class)})
	d := map[string]any{"plugin": name, "class": class, "going": going, "cause": cause, "told": told}
	if len(told) > 0 && k.gate != nil {
		var out []string
		var err error
		k.hold(func() { out, err = k.gate.L.Consider(ontolink.Frame{}, told...) })
		slices.Sort(out)
		d["concluded"] = out
		if err != nil {
			d["error"] = err.Error()
		}
	}
	k.packageLog("going", d)
}

// KnownClass: name is one of her classes, by her loaded director's own table (the one her attention and her judging
// read; no second list). asked is false when she has no director: then nobody can say, and nothing of hers reads a
// class either. A plugin that only reads brings no rules, and says in its own file what class its tools are about (the
// car's nina/tools.yaml about:, revisor's line on s-249cf2bd): its host asks here.
func (k *Core) KnownClass(name string) (known, asked bool) {
	if k.gate == nil {
		return false, false
	}
	return atomName(name) && k.gate.L.T.Classes[name], true
}

// PackageThing: a loaded package's host says what one of its plugin's things is, by a type of its port (the car's
// nina/tools.yaml things: kind:), as it learns of the thing; kind "" forgets it. Her link keeps it by the package's
// name (ontolink Link.Device): a verb over several kinds of thing reads its deed and class from the called thing's.
// thing "": no thing yet (a host that has not read its plugin's state), only whether its port has the type.
// An error: no such package, or a type its port does not have.
func (k *Core) PackageThing(plugin, thing, kind string) error {
	if k.gate == nil {
		return fmt.Errorf("%s: she has no director", plugin)
	}
	k.pk.mu.Lock()
	name := ""
	for n, o := range k.pk.loaded {
		if n == plugin || o.plugin == plugin {
			name = n
		}
	}
	k.pk.mu.Unlock()
	if name == "" {
		return fmt.Errorf("%s: no package is loaded by that name", plugin)
	}
	if thing == "" {
		const probe = "\x00" // no name of a thing: declared to be judged by her link's own check, and forgotten
		if err := k.gate.L.Device(name, probe, kind); err != nil {
			return fmt.Errorf("%s has no type %s in its port", name, kind) // her link's refusal, without the name that is none
		}
		return k.gate.L.Device(name, probe, "")
	}
	return k.gate.L.Device(name, thing, kind)
}
