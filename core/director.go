package core

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/metis-lang-dev/metis-runtime/pkg/portlink"
)

// Her director with no home (the car, s-9421bfa0 item 1): on a runtime of its own, asked about plugins' deeds and
// their packages, and about nothing else. A home's director is its composition's, opened with its world (openHome).
//
// Four calls reach either one: a deed asked (judgeDeed, callPackage), its outcome (Done), a package loaded, a package
// removed. Each goes through judges and hold, so this director can move to a process of its own behind them. No beat
// thinks here: it answers when it is asked, and nothing of its own begins.

// DirectorConfig is where that director is.
type DirectorConfig struct {
	Image    string // the composition's image: its members/director is the program
	Ontology string // her ontology's folder: port/her.rows, the one file of it read (Metis has it compiled)
}

type ownDirector struct {
	mu sync.Mutex
	m  *portlink.Member
}

// OpenDirector gives a core opened with NoHome its director. Until then every deed is refused (judgeDeed).
func (k *Core) OpenDirector(c DirectorConfig) error {
	if !k.Cfg.NoHome || k.Home != nil {
		return fmt.Errorf("her director: this core has a home, whose director it asks")
	}
	if k.gate != nil {
		return fmt.Errorf("her director: it is open already")
	}
	m, err := portlink.Open("director", filepath.Join(c.Image, "members", "director"))
	if err != nil {
		return fmt.Errorf("her director: %w", err)
	}
	g, err := gateOfMember(m, c.Ontology)
	if err != nil {
		m.Close()
		return fmt.Errorf("her director: %w", err)
	}
	g.L.Log = func(c ontolink.Crossing) {
		k.Log.Append(k.Cfg.Now(), "ontology", "crossing", "", "", map[string]any{"from": c.From, "to": c.To, "what": c.What, "cause": c.Cause}, 1)
		k.packageCrossing(c)
	}
	// what a person had done, for a withdrawal to take back after she starts again as it would have before: kept in
	// her log and given back, as with a home (gate.go; revisor, s-9421bfa0 step 4, finding 10e: in the car nothing was)
	if ev, ok, err := k.Log.Latest(context.Background(), "ontology", "done-deeds"); err == nil && ok {
		var d struct {
			Deeds []ontolink.DoneDeed `json:"deeds"`
		}
		if json.Unmarshal(ev.Data, &d) == nil {
			g.L.RememberDone(d.Deeds)
		}
	}
	g.L.Kept = func(ds []ontolink.DoneDeed) {
		k.Log.Append(k.Cfg.Now(), "ontology", "done-deeds", "", "", map[string]any{"deeds": ds}, 1)
	}
	// Which of her rules each question fired, with the rule's own sentence: the "why" of her trace where she has no
	// home (the car's narration card reads these rows; with a home her loop says them itself, loopnarrate.go).
	g.L.Fired = func(_ ontolink.Frame, cause string, fired []ontolink.Fired) {
		rules := make([]map[string]any, 0, len(fired))
		for _, f := range fired {
			if f.Rule != "" {
				// says: the rule's %% sentence with its slots bound from the ground rule, as she would say it
				rules = append(rules, map[string]any{"rule": f.Rule, "says": k.sayRule(f.Doc, f.Rule, nil, nil), "kind": f.Kind})
			}
		}
		if len(rules) > 0 {
			k.Log.Append(k.Cfg.Now(), "ontology", "fired", "", "", map[string]any{"cause": cause, "rules": rules}, 1)
		}
	}
	k.gate, k.own = g, &ownDirector{m: m}
	k.tellsWhoSpeaks()
	attendCore.Store(k) // w_attend prices from this core's weights, as with a home's rules (attention.go)
	return nil
}

func gateOfMember(m *portlink.Member, ontology string) (*ontolink.Gate, error) {
	ports, err := m.P.Ports("weight")
	if err != nil {
		return nil, err
	}
	for _, p := range ports { // the runtime's own for a director, as a home's are bound: unbound, no question is answered
		w := dagent.DirectorWeights[p]
		if w == nil {
			return nil, fmt.Errorf("no weight for its port %s", p)
		}
		if err := m.P.BindWeight(p, w); err != nil {
			return nil, err
		}
	}
	t, err := ontolink.ReadTables(m, ontology)
	if err != nil {
		return nil, err
	}
	g, err := ontolink.NewGate(&ontolink.Link{T: t, Plugins: map[string]*ontolink.Plugin{}})
	if err != nil {
		return nil, err
	}
	g.L.D = oneGoing{MemberDirector: ontolink.MemberDirector{M: m}, kept: t.Kept}
	return g, nil
}

// oneGoing: of a class a device keeps (her port's device_kept: music, a light, heating) one is going, however often it
// is begun: a second play replaces the first, and one stop ends it. Her rules keep a token for each begin
// (activity.llp see_begin), right for what can go on twice (two timers, two dishes) and left so. The token names the
// class alone, so with two devices of one class the first stop ends it for both.
type oneGoing struct {
	ontolink.MemberDirector
	kept map[string]bool
}

func (d oneGoing) Question(atoms ...string) ([]string, error) {
	out, _, err := d.QuestionFired(atoms...)
	return out, err
}

func (d oneGoing) QuestionFired(atoms ...string) ([]string, []ontolink.Fired, error) {
	out, fired, err := d.MemberDirector.QuestionFired(atoms...)
	if err != nil {
		return out, fired, err
	}
	for _, a := range atoms {
		t, ok := dagent.ParseTerm(a)
		if !ok || t.Pred != "noted" || len(t.Args) != 2 || t.Args[0] != "begin" || !d.kept[t.Args[1]] {
			continue
		}
		going := "going(" + t.Args[1] + ")"
		n, err := d.M.Counts()
		if err != nil {
			return out, fired, err
		}
		if extra := n[going] - 1; extra > 0 {
			if _, err := d.M.P.Do(fmt.Sprintf("-%s %d", going, extra)); err != nil {
				return out, fired, fmt.Errorf("one %s: %w", going, err)
			}
		}
	}
	return out, fired, nil
}

// judges: whether there is a director to ask.
func (k *Core) judges() bool { return k.gate != nil && (k.Home != nil || k.own != nil) }

// hold runs f with the director held: the home's with its home, one of her own by itself.
func (k *Core) hold(f func()) {
	if k.Home != nil {
		k.Home.Hold(f)
		return
	}
	k.own.mu.Lock()
	defer k.own.mu.Unlock()
	f()
}

// unjudged: what a deed is told in a core with no home and no director. Nobody would have been asked, so it is not
// done. (A home with no ontology is another case: its composition's own rules decide.)
func (k *Core) unjudged(plugin, tool, deed, class string) string {
	k.Log.Append(k.Cfg.Now(), "ontology", "tool-deed", "", "", map[string]any{"plugin": plugin, "tool": tool,
		"deed": deed, "class": class, "status": "unjudged"}, 1)
	return fmt.Sprintf("Not done: to %s a %s has to be allowed by her rules, and they are not running now. Say so; do not try another way.",
		deed, strings.ReplaceAll(class, "_", " "))
}
