package dialoguegate

import (
	"regexp"
	"slices"
	"strings"
)

// A WISH FOR LATER: words that ask for something to be done, and not now: at an occasion ("open my window when we drive
// off"). What her voice names a turn with (force.go) comes with a call, and a mind that only says "Sure, I'll do that"
// makes none: then nothing but the person's own words says that something was asked for later. So these are read here,
// by the host, for one thing alone: whether such a wish was made, and at which occasion. Nothing is done on a reading;
// what it is good for is to notice that nothing was kept (a host's: the car's carcore/promised.go), and not to do at
// once what was asked for later (Gate.NotNow).
//
// It is read narrowly. A wish it misses is as it was before; one it makes up would have her correct what nobody said.
// So the occasion is one of the host's, said of who sits in it or the car ("when we", "once the car"; never "it", which may be the rain), and what is asked begins
// as an order does, with a verb of what a device does, or is wished in so many words ("I'd like the roof open").
// English only: in another language nothing is read, and a host has only what her calls tell.

// Occasion is one thing a host can wait for. Its patterns are regular expressions without groups, read in any case.
type Occasion struct {
	Kind string // the host's word for it
	Does string // what follows "when we", "once the car": `(?:park|stop)s?`
	Said string // the whole of it where it is said without "when": `on arrival` ("": never)
	// Place: a name follows ("when we get to" the lake): whatever stands there until what is asked begins
	Place bool
}

// Later is one wish for later in a person's words.
type Later struct {
	Wish  string // what is wanted, as they said it
	Words string // the occasion, as they said it, with what was said beside it where it is not sure
	Kind  string // ... and the host's word for it
	Place string // the place named with it
	// Sure: nothing was said beside the occasion that could make it another one ("when we stop" and "when we stop at
	// the bakery")
	Sure bool
}

// Quoted: are these words, a call's evidence, those of the wish or of its occasion?
func (w Later) Quoted(evidence string) bool { return said(w.Wish+" "+w.Words, evidence) }

// LaterReader reads a host's occasions.
type LaterReader struct {
	kinds []Occasion
	res   []*regexp.Regexp
}

const (
	laterWhen = `(?:when|once|as soon as|after|the moment|(?:the )?next time)`
	laterWho  = `(?:we|i|you|the car|my car)(?:'re|'ve|'m|'s| are| have| am| is| has)?(?: (?:all|both|finally|actually|just|then|safely|next|first))*`
)

// NewLaterReader: a pattern that does not compile panics: they are the host's constants.
func NewLaterReader(kinds ...Occasion) *LaterReader {
	r := &LaterReader{kinds: kinds}
	for _, k := range kinds {
		p := laterWhen + ` ` + laterWho + ` (?:` + k.Does + `)`
		if k.Said != "" {
			p += `|(?:` + k.Said + `)`
		}
		r.res = append(r.res, regexp.MustCompile(`(?i)\b(?:`+p+`)\b`))
	}
	return r
}

var (
	laterSentence = regexp.MustCompile(`[.!?;\n]+`)
	laterSpaces   = regexp.MustCompile(`\s+`)
	laterAnd      = regexp.MustCompile(`(?i)\s*(?:,\s*)?\b(?:and then|and|then|also)\b\s*|\s*,\s*`)
	laterBefore   = regexp.MustCompile(`(?i)(?:^|,|\b(?:and|then|also))\s*$`)
	// what an order is opened with, and no part of it
	laterOpening = regexp.MustCompile(`(?i)^(?:(?:hey|hi|hello|ok|okay|yes|so|well|please|and|then|also|just|no)\b,?\s*|` +
		`(?:can|could|would|will) you\b\s*|i (?:want|need) you to\b\s*|i(?:'d| would) like you to\b\s*)`)
	laterWished = regexp.MustCompile(`(?i)^(?:i want|i need|i(?:'d| would) like(?: to have)?|(?:can|could|may) (?:i|we) have)\b.*\b(?:` +
		`open(?:ed)?|closed|shut|on|off|up|down|(?:un)?locked|playing|warm(?:er)?|cool(?:er)?|louder|quieter|dark(?:er)?|brighter)\b`)
	laterEach     = regexp.MustCompile(`(?i)\b(?:every|each|always|whenever|from now on)\b`) // that is a routine, and no wish for once
	laterAtOnce   = regexp.MustCompile(`(?i)\b(?:now|right away|at once|immediately)\b`)     // "open mine now and the others when we park": not read
	laterIs       = regexp.MustCompile(`(?i)\b(?:is|are|was|were|isn't|aren't)\b`)           // "open windows are loud": no order
	laterGoesOn   = regexp.MustCompile(`(?i)^ \w+ing\b`)                                     // "when we stop talking": not the host's occasion
	laterStopping = regexp.MustCompile(`(?i)^stop \w+ing\b`)                                 // "stop telling me": no wish that something be done
)

// laterVerbs: what a device is asked to do. Nothing here moves a car or a seat ("drive", "change", "move"): that is
// not kept for later, and her voice says so by itself.
var laterVerbs = []string{"open", "close", "shut", "lock", "unlock", "turn", "switch", "set", "put", "start", "stop", "play", "pause",
	"resume", "mute", "unmute", "raise", "lower", "roll", "fold", "unfold", "warm", "heat", "cool", "dim", "brighten",
	"activate", "deactivate", "enable", "disable", "show", "hide", "call", "send", "read", "record", "take"}

// laterOpened: the words without what they are opened with: her name, "please", "could you".
func laterOpened(words string, names []string) string {
	s := strings.Trim(words, " ,")
	for {
		t := laterOpening.ReplaceAllString(s, "")
		for _, n := range names {
			if n = strings.TrimSpace(n); n != "" && (strings.EqualFold(t, n) || len(t) > len(n) && strings.EqualFold(t[:len(n)], n) && strings.ContainsRune(" ,", rune(t[len(n)]))) {
				t = t[len(n):]
			}
		}
		if t = strings.TrimLeft(t, " ,"); t == s {
			return s
		}
		s = t
	}
}

// laterOrder: what is asked in these words, without what it is opened with ("" nothing is).
func laterOrder(words string, names []string) string {
	s := laterOpened(words, names)
	if laterAtOnce.MatchString(s) {
		return ""
	}
	if laterWished.MatchString(s) {
		return s
	}
	if w := tokens(s); len(w) < 2 || !slices.Contains(laterVerbs, w[0]) || laterIs.MatchString(s) || laterStopping.MatchString(s) {
		return ""
	}
	return s
}

// laterOrders: the orders in these words, each with what belongs to it ("open my window and the roof" is one).
func laterOrders(words string, names []string) (out []string) {
	at := 0
	rest := words
	var from, to int // the order being read, in words; to 0: none
	for {
		cut, next := len(rest), len(rest)
		if m := laterAnd.FindStringIndex(rest); m != nil {
			cut, next = m[0], m[1]
		}
		if part := rest[:cut]; laterOrder(part, names) != "" {
			if to > 0 {
				if o := laterOrder(words[from:to], names); o != "" {
					out = append(out, o)
				}
			}
			from, to = at, at+cut
		} else if to > 0 && strings.TrimSpace(part) != "" {
			to = at + cut
		} else if w := tokens(laterOpened(part, names)); len(w) == 1 && strings.HasPrefix(strings.TrimSpace(rest[cut:]), ",") {
			return nil // "Elena, open your window": said to somebody else
		}
		if next >= len(rest) {
			break
		}
		rest, at = rest[next:], at+next
	}
	if to > 0 {
		if o := laterOrder(words[from:to], names); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// Read: the wishes for later in a person's words, in their order. names: hers, which an order may begin with.
func (r *LaterReader) Read(words string, names ...string) (out []Later) {
	words = laterSpaces.ReplaceAllString(strings.ReplaceAll(words, "’", "'"), " ")
	before := "" // the sentence before, where it had no occasion of its own
	for _, s := range laterSentence.Split(words, -1) {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if laterEach.MatchString(s) {
			before = ""
			continue
		}
		type at struct{ from, to, kind int }
		var found []at
		for k, re := range r.res {
			for _, m := range re.FindAllStringIndex(s, -1) {
				found = append(found, at{m[0], m[1], k})
			}
		}
		slices.SortStableFunc(found, func(a, b at) int { return a.from - b.from })
		end := 0
		var ones []at
		for _, f := range found {
			if f.from >= end {
				ones, end = append(ones, f), f.to
			}
		}
		end = 0
		for i, f := range ones {
			next := len(s)
			if i+1 < len(ones) {
				next = ones[i+1].from
			}
			w := Later{Kind: r.kinds[f.kind].Kind, Words: s[f.from:f.to]}
			pre, post := s[end:f.from], s[f.to:next]
			if laterGoesOn.MatchString(post) {
				continue
			}
			if r.kinds[f.kind].Place {
				w.Place = placeNamed(post, names)
				if w.Place == "" {
					end = f.to
					continue
				}
				post = post[strings.Index(post, w.Place)+len(w.Place):]
				w.Words += " " + w.Place
			}
			w.Sure = strings.Trim(post, " ") == "" || strings.HasPrefix(strings.TrimSpace(post), ",") || laterAnd.FindStringIndex(post) != nil && laterAnd.FindStringIndex(post)[0] == 0 ||
				laterOrder(firstPart(post), names) != ""
			if !w.Sure {
				w.Words += strings.TrimRight(firstPart(post), " ")
			}
			was, will := laterOrders(pre, names), laterOrders(post, names)
			end = f.to
			switch {
			case len(will) > 0 && (laterBefore.MatchString(pre) || len(was) == 0): // "when we park, open the boot"
				for _, o := range will {
					w.Wish = o
					out = append(out, w)
				}
				end = next
			case len(was) > 0: // "open the boot when we park": the last of what was asked
				w.Wish = was[len(was)-1]
				out = append(out, w)
			case strings.TrimSpace(pre) == "" && strings.Trim(post, " ,") == "" && len(ones) == 1: // "Open the boot. When we park."
				if was := laterOrders(before, names); len(was) > 0 {
					w.Wish = was[len(was)-1]
					out = append(out, w)
				}
			}
		}
		before = ""
		if len(ones) == 0 {
			before = s
		}
	}
	return out
}

func firstPart(s string) string {
	if m := laterAnd.FindStringIndex(s); m != nil && m[0] > 0 {
		return s[:m[0]]
	}
	return s
}

// placeNamed: the name that follows, until a comma, an "and", or what is asked.
func placeNamed(s string, names []string) string {
	s = strings.TrimSpace(firstPart(s))
	for i := range s {
		if i > 0 && s[i-1] == ' ' && laterOrder(s[i:], names) != "" {
			return strings.TrimSpace(s[:i])
		}
	}
	return s
}

// assentWords: words that say yes, or that one has heard, and ask for nothing of their own.
var assentWords = []string{"yes", "yeah", "yep", "yup", "sure", "ok", "okay", "please", "right", "correct", "exactly", "fine", "good",
	"great", "perfect", "thanks", "thank", "da", "ja", "oui", "sí", "si", "так", "да"}

// assentWith: words that may stand beside them and still ask for nothing of their own.
var assentWith = []string{"do", "it", "that", "so", "you", "of", "course", "go", "ahead", "i", "mean", "want", "sounds", "all", "the"}

// Assents: the words only agree with what was said before; they name no deed and no time ("yes, do that", and not "yes,
// open it now").
func Assents(words string) bool {
	w := tokens(strings.ReplaceAll(words, "’", "'"))
	return slices.ContainsFunc(w, func(x string) bool { return slices.Contains(assentWords, x) }) &&
		!slices.ContainsFunc(w, func(x string) bool { return !slices.Contains(assentWords, x) && !slices.Contains(assentWith, x) })
}

// SaidIn: are most of the quote's words among these words?
func SaidIn(words, quote string) bool { return said(words, quote) }
