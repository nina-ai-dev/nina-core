package core

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// WHAT NO LOG MAY HAVE REACHES HER DIRECTOR AND NO LOG (Config.TurnReadings): with each question, from where its turn
// came, and only what her rules know; neither her link's row of the question nor the one her kept memory writes has it,
// nor is it handed back as concluded. CONTROL: what comes by the host's readings is in the row her kept memory writes.
func TestATurnsReadingsAreInNoLog(t *testing.T) {
	wait := owedWait // as carRig: what the warming leaves owed is not asked again into this test
	owedWait = 0
	t.Cleanup(func() { owedWait = wait })
	rigRoot = carCatalog(t)
	type look struct {
		from   string
		person bool
	}
	var looks []look
	const secret, open = "helm(assisted)", "road(calm)"
	rigConfig = func(c *Config) {
		c.Car, c.RulesKeep = func() string { return CarDriving }, true
		c.HostReadings = func() []string { return []string{open} }
		c.TurnReadings = func(from string, person bool) []string {
			looks = append(looks, look{from, person})
			return []string{secret, "no_word_of_hers(assisted)"}
		}
	}
	defer func() { rigRoot, rigConfig = "", nil }()
	r := newRig(t, tasks.Mechanisms{})
	answering(t, r)
	var heard []string
	r.k.hold(func() { // the last before her director: what it is really asked
		p := r.k.gate.L.D.(placedDirector)
		d := p.inner.(keptDirector)
		u := d.inner.(unwrittenDirector)
		u.inner = tellsAll{u.inner, &heard}
		d.inner = u
		p.inner = d
		r.k.gate.L.D = p
	})
	for from, want := range map[string]look{dialoguegate.FromWheel: {dialoguegate.FromWheel, true}, dialoguegate.FromUnknown: {dialoguegate.FromUnknown, true}} {
		looks, heard = nil, nil
		out, err := r.k.TellAsked(spokenFrom(from), "driving_wish(pace_easy)")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(looks, want) {
			t.Errorf("%s: looked as %v, want %v", from, looks, want)
		}
		if !slices.Contains(heard, secret) || slices.ContainsFunc(heard, func(a string) bool { return strings.HasPrefix(a, "no_word") }) {
			t.Errorf("%s: her director was told %q", from, heard)
		}
		if slices.Contains(out, secret) {
			t.Errorf("handed back as concluded: %q", out)
		}
	}
	looks = nil
	r.k.Tell("question_due")
	if len(looks) == 0 || slices.ContainsFunc(looks, func(l look) bool { return l != look{dialoguegate.FromUnknown, false} }) {
		t.Errorf("nobody asked: %v", looks)
	}
	control := false
	_ = r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		control = control || strings.Contains(string(e.Data), open)
		if strings.Contains(string(e.Data), secret) {
			t.Errorf("her log (%s %s): %s", e.Stream, e.Kind, e.Data)
		}
		return nil
	})
	if !control {
		t.Error("CONTROL: a host's reading is in no row either: this looked at nothing")
	}
}

// A HOST HEARS WHAT EACH RULE MADE, IN THE RULE'S SENTENCE (Config.Concluded). CONTROL: a question no rule fires for.
func TestAHostHearsWhatWasConcludedAndWhy(t *testing.T) {
	r := carRig(t, CarDriving)
	var got []string
	r.k.Cfg.Concluded = func(made []string, sentence string) {
		for _, a := range made {
			got = append(got, a+": "+sentence)
		}
	}
	r.k.hold(func() { got = nil })
	r.k.JudgeDeedIn(spokenFrom(dialoguegate.FromWheel), "web-radio", "radio", "open", "door", dialoguegate.Said{Force: dialoguegate.Request, Quote: dialoguegate.QuoteHeard})
	if !slices.ContainsFunc(got, func(s string) bool {
		return strings.HasPrefix(s, "turned_away(open,door): ") && strings.Contains(s, "door") && !strings.Contains(s, "{")
	}) {
		t.Errorf("a door on the road: %q", got)
	}
	got = nil
	r.k.Tell("road(calm)")
	if len(got) != 0 {
		t.Errorf("CONTROL: %q", got)
	}
}

// tellsAll: a director with all it was asked since.
type tellsAll struct {
	ontolink.Director
	heard *[]string
}

func (h tellsAll) Question(atoms ...string) ([]string, error) {
	out, _, err := h.QuestionFired(atoms...)
	return out, err
}

func (h tellsAll) QuestionFired(atoms ...string) ([]string, []ontolink.Fired, error) {
	*h.heard = append(*h.heard, atoms...)
	return h.Director.(ontolink.FiredDirector).QuestionFired(atoms...)
}
