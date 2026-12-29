package dialoguegate

// What a person's turn is owed (the car's SITL, 2026-12-29: "Passenger window opened. Swiss Jazz is now playing." with
// no call at all; "It starts." with no radio; nothing reached the gate, so it had no verdict).
//
// A person's turn mints one `owed`. The first call of the turn consumes it, whatever becomes of that call: the
// interpreter took the words to its tools, and what the tools answered is what it says. A turn spent as the answer to
// her open question consumes it too. Left at the reply's end, the turn was answered by words alone. That is right for
// most turns (talk, thanks, a question answered from what she knows), and the gate does not read her words to tell.
// What it can see without interpreting is whether the person's words NAME one of her deeds, by the same test as a
// call's own words (holds.go), made over what is declared of each deed: its name, and the values its parameters
// enumerate. Then one line goes to the interpreter, once in the turn, where the mind can still be asked before its
// answer is said (a text mind: WordsAlone); it says what is so (no tool was called) and leaves the reading to the
// interpreter. A voice that has already said it is only counted (the row "words_alone").
//
// The row holds no word of the person's and names no deed (which deed their words name tells two of their words):
// how many, whether the interpreter was asked, and the count so far.

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
)

// declared: what is declared of one of her deeds beside its name.
type declared struct {
	values []string // the values its parameters enumerate
}

// gateArgs: the gate's own arguments in a tool's declaration: no part of what the tool does.
var gateArgs = map[string]bool{"evidence": true, "also": true, "act": true, SaidTo: true, "force": true}

// Declare tells the gate a deed's parameters as her voice has them declared (a JSON schema): the values they
// enumerate are words a person may name the deed's thing by. Without it a deed is known by its name alone (Wrap).
func (g *Gate) Declare(name string, parameters map[string]any) {
	d := &declared{}
	props, _ := parameters["properties"].(map[string]any)
	for k, p := range props {
		if !gateArgs[k] {
			enumerated(p, &d.values)
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.deeds == nil {
		g.deeds = map[string]*declared{}
	}
	g.deeds[name] = d
}

// enumerated: the values a parameter's schema enumerates, its members' and its fields' too, into out.
func enumerated(schema any, out *[]string) {
	s, _ := schema.(map[string]any)
	*out = append(*out, strs(s["enum"])...)
	if s["items"] != nil {
		enumerated(s["items"], out)
	}
	props, _ := s["properties"].(map[string]any)
	for _, p := range props {
		enumerated(p, out)
	}
}

// isDeed: name is one of her deeds (Wrap): a person's words may name it.
func (g *Gate) isDeed(name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.deeds == nil {
		g.deeds = map[string]*declared{}
	}
	if g.deeds[name] == nil {
		g.deeds[name] = &declared{}
	}
}

// named: her deeds that the words name, in the order they are named in (g.mu held). A deed is named as a call names
// itself (stretch): two of its words at least are in the words, one of them of its tool's name. The values it
// enumerates stand where a call's arguments do; an intent it enumerates is one of them here (a call's is of its name:
// the call chose it, a declaration lists them all, and "on" and "off" would name a deed between them).
func (g *Gate) named(words string) []string {
	said := tokens(words)
	type at struct {
		deed string
		from int
	}
	var found []at
	for name, d := range g.deeds {
		p := Proposal{Kind: "request", Tool: name, Evidence: words, Args: map[string]any{"": d.values}}
		if from, _ := stretch(said, p); from >= 0 {
			found = append(found, at{name, from})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].from != found[j].from {
			return found[i].from < found[j].from
		}
		return found[i].deed < found[j].deed
	})
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.deed
	}
	return out
}

// spend: a call of the turn consumes what the turn is owed.
func (g *Gate) spend(t *Turn) {
	if t == nil {
		return
	}
	g.mu.Lock()
	t.owed = false
	g.mu.Unlock()
}

// NoCallYet opens the line for the interpreter when a person's turn that names a deed was answered by words alone.
const NoCallYet = "No tool has been called in this turn: nothing has been done, opened, started or changed."

func aloneLine(deeds []string) string {
	return NoCallYet + " The person's words name " + strings.Join(deeds, ", ") + ". If they asked for that, call it " +
		"now with their words. If they did not, or you cannot, answer and say only what is so."
}

// alone: turn t ends in words and no call (g.mu held). What it was owed is consumed here, so this happens once in a
// turn. → the line for the interpreter where its mind can still be asked (mind) and the gate enforces; "": none.
func (g *Gate) alone(t *Turn, mind bool) string {
	if t == nil || t.Note || !t.owed {
		return ""
	}
	t.owed = false
	deeds := g.named(t.Words)
	if len(deeds) == 0 {
		return ""
	}
	g.wordsAlone++
	asked := mind && g.Enforce
	g.rec("words_alone", t.ID, map[string]any{"deeds": len(deeds), "asked": asked, "n": g.wordsAlone})
	if !asked {
		return ""
	}
	return aloneLine(deeds)
}

// WordsAlone is the text mind's question where a round of a turn that has had no call ends in words (fsttm-live
// dialogue.Tools.Closing): the line to ask the interpreter again with, in place of saying that answer; "": none, the
// answer is said. Her words are hers: the gate does not read them. The turn is the one whose words the call's context
// carries (dialogue.ToolTurnWords), waited for briefly as a tool call's is (Wait); another turn's, or none: no line.
func (g *Gate) WordsAlone(ctx context.Context, said string) string {
	return g.wordsAloneIn(dialogue.ToolTurnWords(ctx), said)
}

func (g *Gate) wordsAloneIn(turn, said string) string {
	words := tokens(turn)
	if len(words) == 0 || strings.TrimSpace(said) == "" {
		return ""
	}
	wait := g.Wait
	if wait == 0 {
		wait = 300 * time.Millisecond
	}
	for deadline := time.Now().Add(wait); ; time.Sleep(20 * time.Millisecond) {
		g.mu.Lock()
		if t := g.cur; t != nil && slices.Equal(tokens(t.Words), words) {
			line := g.alone(t, true)
			g.mu.Unlock()
			return line
		}
		g.mu.Unlock()
		if time.Now().After(deadline) {
			return ""
		}
	}
}
