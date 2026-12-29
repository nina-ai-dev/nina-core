package dialoguegate

// What of the person's words a deed holds (the gate's check 4b).
//
// A person's turn is a run of words, each said once. A deed is asked for with words of the turn; two wishes said in
// one sentence are two stretches of it, one wish is one. The quote that comes with a call is as wide as its
// interpreter made it ("Open the passenger's window and play some jazz." came whole with both calls, the car's SITL,
// 2026-12-29, and the second was refused; quoted by halves, both passed), so the quote alone cannot be the unit.
//
// What the gate can see without interpreting is where in the words a call NAMES ITSELF. A command names a deed and a
// thing; its call carries the deed in its name (tool, card, intent) and the thing in its arguments. A call names
// itself in its quote when the quote holds two words at least that the call holds too, one of them of the deed's
// name; its stretch is the tightest run of the turn's words that holds each of them once. Such a deed holds its
// stretch. A call that does not name itself there is its interpreter's reading of the sentence as a whole (a wish
// taken up for the person, a thing kept, "yeah, please" for ON): it holds its quote whole, as every deed did before.
//
// Nothing here rests on the interpreter's say-so (how wide it quoted, what it named the turn), and there is no list
// of words: the turn's words, the tool's name and the arguments' values are all there is.

// hold: the words of a turn that one committed deed holds.
type hold struct {
	key, deed string
	from, to  int           // its stretch, as positions in the turn's words; from < 0: none, it holds its quote whole
	fly       chan struct{} // open while its call runs
	back      bool          // its call came back
}

// come: the hold's call came back.
func (h *hold) come() {
	if !h.back {
		h.back = true
		close(h.fly)
	}
}

// apart: do two holds lie apart: each a stretch, and neither reaching into the other?
func (h *hold) apart(o *hold) bool {
	return h.from >= 0 && o.from >= 0 && (h.to < o.from || o.to < h.from)
}

// holdOf: what p would hold of its turn's words.
func holdOf(t *Turn, p Proposal) *hold {
	h := &hold{key: onceKey(p), deed: deed(p), from: -1, to: -1, fly: make(chan struct{})}
	if t != nil {
		h.from, h.to = stretch(tokens(t.Words), p)
	}
	return h
}

// heldBy: the hold on quote q that refuses mine: another deed's, not apart from it (g.mu held). nil: none.
func (g *Gate) heldBy(q string, mine *hold) *hold {
	for _, h := range g.quote[q] {
		if h.deed != mine.deed && !h.apart(mine) {
			return h
		}
	}
	return nil
}

// stretch: where in the turn's words a call names itself (from < 0: nowhere).
func stretch(words []string, p Proposal) (from, to int) {
	if p.Kind == "answer" { // an answer names its option by the card's own ids, not in words
		return -1, -1
	}
	quoted, name, own := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, x := range tokens(p.Evidence) {
		quoted[x] = true
	}
	for _, x := range tokens(p.Tool + " " + str(p.Args["card"]) + " " + str(p.Args["intent"])) { // the deed's name (deed)
		name[x], own[x] = true, true
	}
	for _, v := range p.Args {
		valueWords(v, own)
	}
	its, named := map[string]bool{}, false // the quote's words that are the call's too
	for _, x := range words {
		if quoted[x] && own[x] {
			its[x] = true
			named = named || name[x]
		}
	}
	if len(its) < 2 || !named {
		return -1, -1
	}
	from, to = -1, -1
	for i, x := range words { // the tightest run that holds each of them once
		if !its[x] {
			continue
		}
		seen := map[string]bool{}
		for j := i; j < len(words); j++ {
			if its[words[j]] {
				seen[words[j]] = true
			}
			if len(seen) == len(its) {
				if from < 0 || j-i < to-from {
					from, to = i, j
				}
				break
			}
		}
	}
	return from, to
}

// valueWords: the words of an argument's value, into set: a text's, a number's as it is written, and those of each
// member of a list or of a table (its values, never its keys: they are the tool's, not what was asked).
func valueWords(v any, set map[string]bool) {
	switch x := v.(type) {
	case string:
		for _, w := range tokens(x) {
			set[w] = true
		}
	case []any:
		for _, y := range x {
			valueWords(y, set)
		}
	case []string:
		for _, y := range x {
			valueWords(y, set)
		}
	case map[string]any:
		for _, y := range x {
			valueWords(y, set)
		}
	case nil, bool:
	default: // a number
		for _, w := range tokens(str(x)) {
			set[w] = true
		}
	}
}
