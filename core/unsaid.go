package core

// What she had to tell and her voice did not say (view.Port.Unsaid; the package's words on why a note has words for
// the person): a ring, a late outcome, an alert, when there is no voice, or her voice took the note and her mind is
// not reached (no key in a car, no network). It is a row of her log (stream view, kind unsaid) and an event of her
// panel, "unsaid" {id, key, domain, level, words, why, at, lasts_ms, private}; the last few are kept for a screen that
// opens later (Unsaid), and her host is told each (Config.Unsaid) and when one is taken back (Config.UnsaidGone).
// Where they are shown is her host's and its screens': her core does not draw.
//
// Her mind's reach is her host's to tell (View.Reached): her core does not know her dialogue's status.

import (
	"slices"
	"strconv"
	"strings"
	"time"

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
//
// ID names it for whoever shows it elsewhere (a car's notices): a keyed note's is its domain and key, so that a newer
// note under the key replaces the older one there and UnsaidGone takes it back; a note without a key has its domain
// and the number of its row in her log (the row itself does not repeat it), never given twice. LastsMs: how long it is worth telling, from At; after it,
// it is neither shown nor said. Private: it may quote what a person asked of her, and is for them alone.
type UnsaidNote struct {
	ID      string  `json:"id"`
	Key     string  `json:"key,omitempty"` // the note's key (view.Line.Key); "": it cannot be taken back
	Domain  string  `json:"domain"`
	Level   string  `json:"level"`
	Words   string  `json:"words"`
	Why     string  `json:"why"` // view.NoVoice | view.Unreached
	At      float64 `json:"at"`
	LastsMs int64   `json:"lasts_ms"`
	Private bool    `json:"private"`
}

// How long a note not said is worth telling. A question of hers: as long as the question is open (AskLife: two
// minutes without an answer it lapses, confirm.go), told by its key, a question's (askKey); not by its level: "+ask"
// is on a late outcome too (late.go: past the narration knob). Anything else (a late outcome, an alert, what she
// holds): NoteLife. No note of hers is a standing state that is taken back when it ends yet; one
// that is would have its own, longer life here.
const (
	AskLife  = confirmOpen * time.Second
	NoteLife = 30 * time.Minute
)

// publicNotes: the notes of these makers say nothing of what a person asked: the machine she runs on, a plugin's
// health, her own restart. Every other is private: a late outcome names the deed somebody asked for, a question
// quotes it, what she keeps in mind is theirs. Named one by one: a maker not named here is private, the side to err on.
var publicNotes = map[string]bool{"machine": true, "plugin": true, "packages": true}

// unsaidLife: how long an unsaid note lasts, and whether it is its person's alone.
func unsaidLife(l view.Line) (lasts time.Duration, private bool) {
	lasts = NoteLife
	if strings.HasPrefix(l.Key, askKey("")) {
		lasts = AskLife
	}
	return lasts, !publicNotes[l.Domain]
}

// unsaidMax: how many are kept for a screen that opens later.
const unsaidMax = 8

func (k *Core) noteUnsaid(l view.Line, why string) {
	lasts, private := unsaidLife(l)
	n := UnsaidNote{Key: l.Key, Domain: l.Domain, Level: l.Level, Words: l.Words, Why: why, At: k.Cfg.Now(), LastsMs: lasts.Milliseconds(), Private: private}
	k.unsaidMu.Lock()
	k.unsaidN++
	number := int64(k.unsaidN)
	k.unsaidMu.Unlock()
	d := map[string]any{"domain": n.Domain, "level": n.Level, "words": n.Words, "why": n.Why, "at": n.At, "lasts_ms": n.LastsMs, "private": n.Private}
	if n.Key != "" {
		n.ID = n.Domain + "/" + n.Key
		d["id"], d["key"] = n.ID, n.Key
	}
	if k.Log != nil {
		if e, err := k.Log.Append(n.At, "view", "unsaid", l.Domain+l.Key, "", d, 1); err == nil {
			number = e.Seq
		}
	}
	if n.ID == "" { // its row's number: her log has the row under it, and no two notes share one
		n.ID = n.Domain + "/" + strconv.FormatInt(number, 10)
		d["id"] = n.ID
	}
	k.unsaidMu.Lock()
	if n.Key != "" { // a newer note under the key replaces the older
		k.unsaidKept = slices.DeleteFunc(k.unsaidKept, func(o UnsaidNote) bool { return o.ID == n.ID })
	}
	k.unsaidKept = append(k.unsaidKept, n)
	if over := len(k.unsaidKept) - unsaidMax; over > 0 {
		k.unsaidKept = k.unsaidKept[over:]
	}
	k.unsaidMu.Unlock()
	if p, ok := k.Voice().(interface{ Log(string, map[string]any) }); ok { // to her panel's screens
		p.Log("unsaid", d)
	}
	if k.Cfg.Unsaid != nil {
		k.Cfg.Unsaid(n)
	}
}

// unsaidGone: a note's key was taken back (view.Port.Withdraw: the question was answered or lapsed, what was asked for
// came about). If a note under it was kept as unsaid, it is no longer to be told: gone from what is kept, a row of her
// log (view, unsaid_gone), an event of her panel ("unsaid_gone" {id}) and her host's (Config.UnsaidGone). A key that
// no unsaid note was kept under: nothing.
func (k *Core) unsaidGone(key string) {
	var gone []UnsaidNote
	k.unsaidMu.Lock()
	k.unsaidKept = slices.DeleteFunc(k.unsaidKept, func(o UnsaidNote) bool {
		if o.Key != key {
			return false
		}
		gone = append(gone, o)
		return true
	})
	k.unsaidMu.Unlock()
	for _, n := range gone {
		d := map[string]any{"id": n.ID, "domain": n.Domain, "key": n.Key}
		if k.Log != nil {
			k.Log.Append(k.Cfg.Now(), "view", "unsaid_gone", n.Domain+n.Key, "", d, 1)
		}
		if p, ok := k.Voice().(interface{ Log(string, map[string]any) }); ok {
			p.Log("unsaid_gone", d)
		}
		if k.Cfg.UnsaidGone != nil {
			k.Cfg.UnsaidGone(n)
		}
	}
}

// Unsaid: the last notes her voice did not say, oldest first.
func (k *Core) Unsaid() []UnsaidNote {
	k.unsaidMu.Lock()
	defer k.unsaidMu.Unlock()
	return slices.Clone(k.unsaidKept)
}
