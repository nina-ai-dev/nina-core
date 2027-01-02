package dialoguegate

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

var canDo = []Doable{{Tool: "cabin_open", Deed: "open", Class: "window", Thing: "driver's window"}, {Tool: "cabin_open", Deed: "open", Class: "window", Thing: "rear left window"},
	{Tool: "cabin_open", Deed: "open", Class: "window", Thing: "roof"}, {Tool: "cabin_open", Deed: "open", Class: "door", Thing: "driver's door"}, {Tool: "cabin_open", Deed: "open", Class: "door", Thing: "trunk"}, {Tool: "cabin_open", Deed: "open", Class: "door", Thing: "hood"},
	{Tool: "cabin_close", Deed: "shut", Verb: "close", Class: "window", Thing: "driver's window"}, {Tool: "cabin_close", Deed: "shut", Verb: "close", Class: "window", Thing: "roof"}}

func TestADeedAskedForNowIsReadFromWhatCanBeDone(t *testing.T) {
	for _, c := range []struct{ words, want string }{
		{"Open my window.", "Open my window"},
		{"Nina, please open the hood!", "open the hood"},
		{"Open the driver's door", "Open the driver's door"},
		{"Open the left rear window now", "Open the left rear window now"},
		{"Open all windows", ""}, // "all" is more than one call
		{"Open the windows.", "Open the windows"},
		{"Open my window and close the roof.", "Open my window; close the roof"},
		{"Shut the roof.", "Shut the roof"},
		{"Open my window and the roof.", "Open my window; Open the roof"},
		{"It's hot. Open my window.", "Open my window"},
		// a question, a statement, talk about it, a no
		{"Open my window?", ""},
		{"Can you open my window", ""},
		{"Is my window open?", ""},
		{"It's stuffy.", ""},
		{"Open windows are loud.", ""},
		{"She said open my window.", ""},
		{"No.", ""},
		{"No, don't open my window.", ""},
		// more than that, or for later
		{"Open my window a bit.", ""},
		{"Open my window when we drive off.", ""},
		{"Open my window when it stops raining.", ""},
		{"Open the window settings.", ""},
		{"Elena, open your window.", ""},
		{"Elena, open the window.", ""},
		// nothing does it
		{"Open the glovebox.", ""},
		{"Lock the driver's door.", ""},
		{"Close the trunk.", ""},
		{"Drive faster.", ""},
	} {
		var got []string
		for _, a := range AskedNow(c.words, canDo, "Nina") {
			got = append(got, a.Words)
		}
		if g := strings.Join(got, "; "); g != c.want {
			t.Errorf("%q: %q, want %q", c.words, g, c.want)
		}
	}
	a := AskedNow("open the hood", canDo)
	if len(a) != 1 || len(a[0].Of) != 1 || a[0].Of[0].Thing != "hood" {
		t.Errorf("the hood is %v", a)
	}
}

// A note is nobody's word, and a deed made on one is refused; the one note a host says is the person's turn going on
// is judged by that turn: its words, and no others.
func TestAPersonsTurnGoesOnWithTheHostsNote(t *testing.T) {
	run := func(steps ...string) (outcomes []string) {
		g := New(true, nil)
		n := 0
		open := g.Wrap("cabin_open", func(context.Context, map[string]any) map[string]any {
			return map[string]any{"status": "ok", "text": "Open."}
		})
		for i, s := range steps {
			what, text, _ := strings.Cut(s, " ")
			switch what {
			case "person", "note":
				g.Observe(map[string]any{"ev": "turn", "turn": fmt.Sprint(i), "text": text, "note": what == "note", "from": FromWheel})
			case "goes":
				g.GoesOn(text)
			case "call":
				n++
				r := open(context.Background(), map[string]any{"act": "request", "evidence": text, "n": n})
				outcomes = append(outcomes, str(r["status"]))
			}
		}
		return outcomes
	}
	const ask = "person open my window"
	for _, c := range []struct {
		name  string
		steps []string
		want  string
	}{
		{"any note", []string{ask, "note news", "call open my window"}, refused},
		{"the host's", []string{ask, "goes again", "note NOTE: again", "call open my window"}, "ok"},
		{"other words", []string{ask, "goes again", "note NOTE: again", "call close the roof"}, refused},
		{"another note than that", []string{ask, "goes again", "note news", "call open my window"}, refused},
		{"the note after it", []string{ask, "goes again", "note again", "note again", "call open my window"}, refused},
		{"they spoke before it", []string{ask, "goes again", "person never mind", "note again", "call open my window"}, refused},
		{"they spoke before it, and it quotes that", []string{ask, "goes again", "person close it again", "note again", "call close it again"}, refused},
		{"nobody had spoken", []string{"note news", "goes again", "note again", "call again"}, refused},
	} {
		if got := run(c.steps...); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: %v, want %s", c.name, got, c.want)
		}
	}
}
