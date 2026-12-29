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
	failed    bool          // … and did not happen (an error, a failure), though it keeps its words
	args      map[string]value
}

// value: an argument's value as the call was judged with it (its tool may change the arguments it is given): its
// text, and its words.
type value struct {
	text  string
	words map[string]bool
}

func valuesOf(args map[string]any) map[string]value {
	out := make(map[string]value, len(args))
	for k, v := range args {
		ws := map[string]bool{}
		valueWords(v, ws)
		out[k] = value{str(v), ws}
	}
	return out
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
	h := &hold{key: onceKey(p), deed: deed(p), from: -1, to: -1, fly: make(chan struct{}), args: valuesOf(p.Args)}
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

// againUnsaid ends the reason of a call refused as the same deed again for a thing that was not said (4c).
const againUnsaid = ", and again for what they did not say"

// sameAgain (4c): the hold of the same deed that refuses p: a call of it that did not fail, from which p differs in
// one argument alone, where that call's value was in the person's words and p's is not (g.mu held). nil: none.
//
// Two calls of one tool, card and intent are the same deed to 4b, whatever their arguments, so that a call put right
// may follow one that failed. Where one tool does a deed to any of many things, a second thing then rode on the first
// one's words: "Open the window." quoted for the window, and again for the trunk (the car's cabin_open). The word that
// filled the argument is spent: the same argument filled again, with something the words do not hold, was not asked.
// Passing as before: a retry after a failure; two things both said ("the window and the trunk"); several where none
// was said (the lights of each room on "lights on"); calls that differ in more (a statement and a wish told to
// consider, rules-run-on finding 6).
func (g *Gate) sameAgain(q string, t *Turn, p Proposal, mine *hold) *hold {
	if t == nil || p.Kind != "request" {
		return nil
	}
	said := map[string]bool{} // the quote's words as the person said them
	quoted := map[string]bool{}
	for _, x := range tokens(p.Evidence) {
		quoted[x] = true
	}
	for _, x := range tokens(t.Words) {
		said[x] = quoted[x]
	}
	theirs := func(v value) bool { // is one of the value's words the person's?
		for w := range v.words {
			if said[w] {
				return true
			}
		}
		return false
	}
	for _, h := range g.quote[q] {
		if h.deed != mine.deed || h.failed || h.key == mine.key {
			continue
		}
		differs, n := "", 0
		for k, v := range h.args {
			if v.text != mine.args[k].text {
				differs, n = k, n+1
			}
		}
		for k := range mine.args {
			if _, both := h.args[k]; !both {
				differs, n = k, n+1
			}
		}
		if was, is := h.args[differs], mine.args[differs]; n == 1 && theirs(was) && len(is.words) > 0 && !theirs(is) {
			return h
		}
	}
	return nil
}
