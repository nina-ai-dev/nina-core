package dialoguegate

import (
	"context"
	"strings"
)

// Where a turn came from, in a car: the wheel's place, elsewhere, or not known. It is a fact of the voice and never
// of who the person is: no seat names anybody here. Her host says it with the turn's event (the field "from"); a
// typed line, a press and a turn whose host says nothing are unknown, and unknown is never taken for the driver's.
// The gate carries it with the turn's calls to her director (nina-core core/whospeaks.go), and writes it nowhere.
const (
	FromWheel     = "wheel"
	FromElsewhere = "elsewhere"
	FromUnknown   = "unknown"
)

// placeWord: one of the three; anything else is unknown.
func placeWord(v any) string {
	switch s, _ := v.(string); s {
	case FromWheel, FromElsewhere:
		return s
	}
	return FromUnknown
}

type fromKey struct{}

// WithFrom carries where the turn a call belongs to came from.
func WithFrom(ctx context.Context, from string) context.Context {
	return context.WithValue(ctx, fromKey{}, placeWord(from))
}

// From: where the turn behind a call came from (FromUnknown where nothing says it).
func From(ctx context.Context) string { return placeWord(ctx.Value(fromKey{})) }

// fromOf: where the words of a call in turn t came from. words: the turn's as the dialogue itself ties them to this
// call ("": it does not say); others than t's, the call is of a turn the gate has not heard of yet. A quote said only
// in the wish that t answers is that turn's voice as well as t's: where the two came from different places it is
// unknown, so that nobody's yes makes another's wish the driver's. So it is of a call that quotes nothing while such a
// wish is open.
func (g *Gate) fromOf(t *Turn, quote, words string) string {
	if t == nil || t.Note || words != "" && words != t.Words {
		return FromUnknown
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	from := placeWord(t.From)
	heard := t.Words
	for b := t.answers; b != nil && !b.did && t.At-b.At < openWish && (strings.TrimSpace(quote) == "" || !said(heard, quote)); b = b.answers {
		if heard = b.Words + " " + heard; placeWord(b.From) != from {
			return FromUnknown
		}
	}
	return from
}
