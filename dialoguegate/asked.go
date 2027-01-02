package dialoguegate

import (
	"regexp"
	"slices"
	"strings"
)

// A DEED ASKED FOR NOW, read without a call. What a turn asked for is her voice's to say, with its call (force.go); a mind
// that answers "I can't do that now" by itself makes none, and her rules are never asked. This reads one shape and no other,
// for one thing alone: to notice that (the car's carcore/asked.go). Nothing is done on a reading.
//
// The shape is an order that is the whole of its words: a deed, by the word her rules or the tool have for it ("open"), and a thing it
// can be done to, by its own name or its class ("driver's window", "window"), with nothing else said but whose or which
// ("my", "the"). Both words are the host's, from what its tools do just now: there is no list of them here. One word more
// ("a bit", "when it's dry", "settings"), a question, or a deed or a thing that no tool has: nothing is read.

// Doable is a deed that a tool can do just now, and a thing it can be done to.
type Doable struct {
	Tool  string // the tool
	Deed  string // her rules' word for what it does ("shut")
	Verb  string // ... and the tool's own ("close"); "": the same
	Class string // ... and for what it does it to
	Thing string // the thing's own name
}

// Order is a deed asked for now: the words of the order, and every Doable that it may mean.
type Order struct {
	Words string
	Of    []Doable
	All   []Doable // ... among these
}

var (
	askedAnd   = regexp.MustCompile(`(?i)\s*,?\s*\b(?:and then|and|then)\b\s*|\s*,\s*`)
	askedCould = regexp.MustCompile(`(?i)\b(?:can|could|will|would) you\b`) // whether she can, or that she does it: not known
	askedEnds  = regexp.MustCompile(`[^.!?;\n]+[.!?;\n]*`)
	// what says whose, which or that it is a wish, and nothing of when, how far or what else
	askedBeside = []string{"the", "my", "our", "a", "this", "that", "please", "now", "up", "for", "me"}
)

// AskedNow: what the words ask for now, among what can be done. names: hers, which an order may begin with.
func AskedNow(words string, can []Doable, names ...string) (out []Order) {
	words = laterSpaces.ReplaceAllString(strings.ReplaceAll(words, "’", "'"), " ")
	for _, s := range askedEnds.FindAllString(words, -1) {
		if strings.Contains(s, "?") || askedCould.MatchString(s) {
			continue
		}
		var of []Order
		whole, before := true, ""
		for _, part := range askedAnd.Split(strings.TrimRight(s, ".!;\n "), -1) {
			if part = laterOpened(part, names); part == "" {
				continue // her name, a yes
			}
			a := Order{Words: part, Of: ordered(part, can), All: can}
			if len(a.Of) == 0 && before != "" { // "open my window and the roof"
				a.Words = before + " " + part
				a.Of = ordered(a.Words, can)
			}
			before, _, _ = strings.Cut(a.Words, " ")
			if whole = len(a.Of) > 0; !whole {
				break // said to somebody else ("Elena, ..."), or more than was read
			}
			of = append(of, a)
		}
		if whole {
			out = append(out, of...)
		}
	}
	return out
}

func ordered(words string, can []Doable) (of []Doable) {
	for _, d := range can {
		if orders(tokens(words), d) {
			of = append(of, d)
		}
	}
	return of
}

// orders: these words are that deed on that thing, and nothing else.
func orders(w []string, d Doable) bool {
	n := 0
	for _, deed := range []string{d.Deed, d.Verb} {
		if t := tokens(strings.ReplaceAll(deed, "_", " ")); len(t) > 0 && len(w) > len(t) && slices.Equal(w[:len(t)], t) {
			n = len(t)
		}
	}
	if n == 0 {
		return false
	}
	thing, class := tokens(d.Thing), tokens(strings.ReplaceAll(d.Class, "_", " "))
	named, kind := 0, 0
	for _, x := range w[n:] {
		switch {
		case slices.Contains(class, x) || slices.Contains(class, strings.TrimSuffix(x, "s")):
			kind++
		case slices.Contains(thing, x):
			named++
		case !slices.Contains(askedBeside, x):
			return false
		}
	}
	return kind > 0 && kind == len(class) || named > 0 && named+kind == len(thing)
}

// GoesOn: the note with this text, when it comes, is no turn of its own: the person's turn goes on with it. Without this a
// call made on a note asks for nothing of theirs (Judge, 1: news is nobody's word), and that stays so for every other
// note. It is for a host that sends her mind back to what the person just said and that she called nothing for. What
// she calls then is judged as ever, by the words of that turn. Another turn of the person's before it ends this. false:
// the current turn is not a person's any more, and the note would be one as any other.
func (g *Gate) GoesOn(text string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cur == nil || g.cur.Note {
		return false
	}
	g.goOn = text
	return true
}

// goneOn: a turn's event is that note's, and the person's turn stays the current one (g.mu held).
func (g *Gate) goneOn(note bool, text string) bool {
	on := note && g.goOn != "" && g.cur != nil && !g.cur.Note && strings.Contains(text, g.goOn)
	g.goOn = ""
	return on
}
