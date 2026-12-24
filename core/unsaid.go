package core

// What she had to tell and her voice did not say (view.Port.Unsaid; the package's words on why a note has words for
// the person): a ring, a late outcome, an alert, when there is no voice, or her voice took the note and her mind is
// not reached (no key in a car, no network). It is a row of her log (stream view, kind unsaid) and an event of her
// panel, "unsaid" {domain, level, words, why, at}; the last few are kept for a screen that opens later (Unsaid).
// Where they are shown is her host's and its screens': her core does not draw.
//
// Her mind's reach is her host's to tell (View.Reached): her core does not know her dialogue's status.

import (
	"slices"

	"github.com/nina-ai-dev/nina-core/view"
)

// Why a note is made with no words for the person (view.Line.Words ""). Each is a decision, named where the note is
// made.
const (
	nothingLost  = "" // nothing is lost with the note: a greeting, a remark she may offer
	onHerScreens = "" // her screens have it already: a card that asks, her task's answer, what a finger touched
	// owed: NOT WRITTEN YET. Her rules' narration (what they did, what became of a wish, an idea, her stock, a
	// which-one's answer) is worded for her model and kept as such while she cannot speak; a ring's sentence is
	// her timers'. Until they are, such a note unsaid is lost as before.
	owed = ""
)

// UnsaidNote is one note her voice did not say, in words for the person.
type UnsaidNote struct {
	Domain string  `json:"domain"`
	Level  string  `json:"level"`
	Words  string  `json:"words"`
	Why    string  `json:"why"` // view.NoVoice | view.Unreached
	At     float64 `json:"at"`
}

// unsaidMax: how many are kept for a screen that opens later.
const unsaidMax = 8

func (k *Core) noteUnsaid(l view.Line, why string) {
	n := UnsaidNote{Domain: l.Domain, Level: l.Level, Words: l.Words, Why: why, At: k.Cfg.Now()}
	k.unsaidMu.Lock()
	k.unsaidKept = append(k.unsaidKept, n)
	if over := len(k.unsaidKept) - unsaidMax; over > 0 {
		k.unsaidKept = k.unsaidKept[over:]
	}
	k.unsaidMu.Unlock()
	d := map[string]any{"domain": n.Domain, "level": n.Level, "words": n.Words, "why": n.Why, "at": n.At}
	if k.Log != nil {
		k.Log.Append(n.At, "view", "unsaid", l.Domain+l.Key, "", d, 1)
	}
	if p, ok := k.Voice().(interface{ Log(string, map[string]any) }); ok { // to her panel's screens
		p.Log("unsaid", d)
	}
}

// Unsaid: the last notes her voice did not say, oldest first.
func (k *Core) Unsaid() []UnsaidNote {
	k.unsaidMu.Lock()
	defer k.unsaidMu.Unlock()
	return slices.Clone(k.unsaidKept)
}
