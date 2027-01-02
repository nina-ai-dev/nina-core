package dialoguegate

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// occasions as a car may have them.
var someOccasions = NewLaterReader(
	Occasion{Kind: "parked", Does: `(?:park|stop)(?:s|ped|ed)?|parked|come to a stop`, Said: `(?:when|once) parked`},
	Occasion{Kind: "driving", Does: `(?:drive|drives|driving)(?: off| away)?|leave|set off|(?:start|starts|started) (?:driving|moving)`},
	Occasion{Kind: "arrived", Does: `arrive|arrives|arrived|there|get there`, Said: `(?:on|upon) arrival`},
	Occasion{Kind: "place", Does: `get to|reach|arrive (?:at|in)|at|in`, Place: true})

func TestAWishForLaterIsReadInTheirWords(t *testing.T) {
	for _, c := range []struct{ words, want string }{
		{"Open my window when we drive off.", "open my window @driving"},
		{"Open my window, when we drive off.", "open my window @driving"},
		{"Nina, could you please open my window once we’ve parked?", "open my window @parked"},
		{"When we drive off, open my window.", "open my window @driving"},
		{"when we stop unlock the boot", "unlock the boot @parked"},
		{"Open the boot. When we park.", "open the boot @parked"},
		{"I'd like the roof open on arrival", "i'd like the roof open @arrived"},
		{"When we get to the lake, open the roof", "open the roof @place(the lake)"},
		{"when we reach Lindenau open the roof", "open the roof @place(Lindenau)"},
		{"Play some jazz as soon as the car starts moving", "play some jazz @driving"},
		// two in one turn, and what is for now beside one
		{"Open my window when we drive off and close the roof when we park.", "open my window @driving; close the roof @parked"},
		{"When we park, stop the music and turn off the heating", "stop the music @parked; turn off the heating @parked"},
		{"Close the roof, and when we park, open my window", "open my window @parked"},
		{"Close the roof and open my window when we park", "open my window @parked"},
		{"Open my window and the roof when we park", "open my window and the roof @parked"},
		{"when we drive off open my window and when we park close the roof", "open my window @driving; close the roof @parked"},
		{"Open my window when we drive off and play some jazz", "open my window @driving"},
		// another occasion may be meant: read, and not sure
		{"Open my window when we stop at the bakery", "open my window @parked?"},
		// nothing of the kind
		{"Open my window.", ""},
		{"Open my window now, please", ""},
		{"When do we arrive?", ""},
		{"What happens when we park?", ""},
		{"Do you open the window when we drive off?", ""},
		{"Don't open my window when we drive off", ""},
		{"Windows rattle when we drive off", ""},
		{"Open windows are loud when we drive off", ""},
		{"Elena, open your window when we drive off", ""},
		{"When we park, Elena, open your window", ""},
		{"Nina, when we park, please, open my window", "open my window @parked"},
		{"Stop telling me that when we park", ""},
		{"I want to sleep when we park", ""},
		{"Open the window before we drive off", ""},
		{"Open my window when it rains", ""},
		{"Open the roof when it stops raining", ""},
		{"Play some jazz when we stop talking", ""},
		{"Open my window now and the other one when we park", ""},
		{"Open my window now and close the roof when we park", "close the roof @parked"},
		{"Every time, open my window when we drive off", ""},
		{"Always stop the music when we park", ""},
		{"Change lanes when we drive off", ""},
		{"Move my seat back when we park", ""},
		{"Yes.", ""},
		{"", ""},
	} {
		var got []string
		for _, w := range someOccasions.Read(c.words, "Nina") {
			s := strings.ToLower(w.Wish) + " @" + w.Kind
			if w.Place != "" {
				s += "(" + w.Place + ")"
			}
			if !w.Sure {
				s += "?"
			}
			got = append(got, s)
		}
		if g := strings.Join(got, "; "); g != c.want {
			t.Errorf("%q: %q, want %q", c.words, g, c.want)
		}
	}
}

func TestWordsThatOnlyAgree(t *testing.T) {
	for words, want := range map[string]bool{"Yes.": true, "Yes, please do that.": true, "Okay, thanks": true, "Sure, go ahead": true,
		"Yes, open it now": false, "No": false, "Open it": false, "": false, "Yes, and the roof": false} {
		if Assents(words) != want {
			t.Errorf("%q: %v", words, !want)
		}
	}
}

// What the host says is for later is not done now: the call is not made, and is told the host's words. A read goes on.
func TestWhatIsForLaterIsNotDoneNow(t *testing.T) {
	g := New(true, nil)
	g.NoDeed = func(tool string, _ map[string]any) bool { return tool == "look" }
	var asked []string
	g.NotNow = func(tool, words, evidence string) string {
		asked = append(asked, fmt.Sprint(tool, "|", words, "|", evidence))
		if Assents(words) {
			return "It is for later."
		}
		return ""
	}
	n := 0
	call := func(tool, evidence string) map[string]any {
		return g.Wrap(tool, func(context.Context, map[string]any) map[string]any { n++; return map[string]any{"status": "done"} })(context.Background(),
			map[string]any{"act": Request, "evidence": evidence, "thing": "x"})
	}
	g.Observe(map[string]any{"ev": "turn", "turn": 1, "text": "Yes."})
	if r := call("open", "yes"); n != 0 || r["status"] != "refused" || r["text"] != "It is for later." {
		t.Errorf("called %d: %v", n, r)
	}
	if call("look", "yes"); n != 1 {
		t.Error("a read was held")
	}
	g.Observe(map[string]any{"ev": "turn", "turn": 2, "text": "Open it now."})
	if r := call("open", "open it now"); n != 2 || r["status"] != "done" {
		t.Errorf("called %d: %v", n, r)
	}
	if len(asked) != 2 || asked[0] != "open|Yes.|yes" {
		t.Errorf("asked %q", asked)
	}
}
