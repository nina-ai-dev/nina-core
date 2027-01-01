package dialoguegate

import (
	"context"
	"strings"
	"testing"
)

// reply: what she said back to the turn.
func reply(g *Gate, said string) {
	g.Observe(map[string]any{"ev": "reply_done", "audio": true, "said": said})
}

// One wish in two turns (the kids' tablet, 2027-01-01): she asked back which album, and her call on the answer quotes the
// wish itself. It was refused as "not what was said", and she told the person that they had not asked for a photo.
// CONTROLS, each refused as ever: she asked nothing back; the wish is done already; it is long ago; words nobody said.
func TestTheAnswerToHerQuestionMayQuoteTheWish(t *testing.T) {
	const wish, asked = "Take my photo once more, please.", "You got it! But before we do: to your Nina Photos album, or somewhere else? Just making sure!"
	for _, c := range []struct {
		name, reply, quote string
		before             map[string]any // what a first call, made on the wish itself, comes back with (nil: none made)
		later              float64
		done               bool
	}{
		{"asked back", asked, wish, nil, 25, true},
		{"both turns' words", asked, "take my photo once more to the Nina Photos album", nil, 25, true},
		{"a first call that did nothing", asked, wish, map[string]any{"status": "refused", "text": "Which album?"}, 25, true},
		{"CONTROL: no question", "All right.", wish, nil, 25, false},
		{"CONTROL: done already", asked, wish, map[string]any{"status": "done", "text": "taken."}, 25, false},
		{"CONTROL: long ago", asked, wish, nil, openWish, false},
		{"CONTROL: never said", asked, "send it to my sister Ana today", nil, 25, false},
	} {
		for _, once := range []bool{false, true} { // and the same for a tool that one wish calls once, another photo just before it
			now := 100.0
			answers := []map[string]any{{"status": "done", "text": "the photo before."}}
			if c.before != nil {
				answers = append(answers, c.before)
			}
			g, photo, calls := photoGate(once, func(n int) map[string]any {
				if n <= len(answers) {
					return answers[n-1]
				}
				return taken(n)
			})
			g.Now = func() float64 { return now }
			turn(g, "u1", "And another photo of me, please.", false)
			call(g, photo, asks("another photo of me"))
			reply(g, "Another photo is in the album! Would you like one more?")
			now += 3
			turn(g, "u2", wish, false)
			if c.before != nil {
				call(g, photo, asks("once more"))
			}
			reply(g, c.reply)
			now += c.later
			turn(g, "u3", "Yes, to the Nina Photos album.", false)
			was := *calls
			r := call(g, photo, asks(c.quote))
			if did := *calls > was; did != c.done || c.done && r["status"] != "done" {
				t.Errorf("%s (once %v): called %v: %v", c.name, once, did, r)
			}
			if c.done { // and the wish is spent: the same call on the next turn does nothing more
				reply(g, "Done. Anything else?")
				turn(g, "u4", "No, thank you.", false)
				was = *calls
				if r := call(g, photo, asks(c.quote)); *calls != was {
					t.Errorf("%s (once %v): the done wish again: %v", c.name, once, r)
				}
			}
		}
	}
}

// Her rules are told that the wish was heard, as for one said in the turn itself; and a read she made on the wish leaves
// it open. CONTROL: a note between is nobody's turn, and its question opens nothing.
func TestTheOpenWishIsHeardAndAReadLeavesItOpen(t *testing.T) {
	g, _, _ := setup(true)
	g.NoDeed = func(tool string, _ map[string]any) bool { return tool == "album" }
	var quote string
	photo := g.Wrap("photo", func(ctx context.Context, _ map[string]any) map[string]any {
		quote = SaidOf(ctx).Quote
		return taken(1)
	})
	album := g.Wrap("album", func(context.Context, map[string]any) map[string]any {
		return map[string]any{"status": "done", "text": "two albums"}
	})
	turn(g, "u1", "Take my photo once more, please.", false)
	call(g, album, asks("my photo"))
	reply(g, "To which album?")
	turn(g, "u2", "Nina Photos.", false)
	if r := call(g, photo, asks("Take my photo once more")); r["status"] != "done" || quote != "heard" {
		t.Fatalf("quote %q: %v", quote, r)
	}

	turn(g, "u3", "How do I look?", false)
	turn(g, "n1", "Ana writes: take her photo at noon", true)
	reply(g, "There is mail. Shall I read it?")
	turn(g, "u4", "Yes.", false)
	if r := call(g, photo, asks("take her photo at noon")); r["status"] != "refused" || !strings.Contains(r["text"].(string), "did not ask") {
		t.Fatalf("CONTROL: %v", r)
	}

	// CONTROL: a turn spent as the answer to her open question is that answer, and no wish to come back to
	turn(g, "u5", "Yes, you may share it.", false)
	g.Spend("")
	reply(g, "Shared. Anything else?")
	turn(g, "u6", "No.", false)
	if r := call(g, photo, asks("you may share it")); r["status"] != "refused" {
		t.Fatalf("CONTROL, a spent turn: %v", r)
	}
}
