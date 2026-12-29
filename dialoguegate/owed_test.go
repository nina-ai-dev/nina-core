package dialoguegate

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// carGate: a gate with the car's tools as its port wraps them (nina-car carcore/port: a deed behind Wrap, a read
// behind Addressed, each declared with the gate's own arguments beside its own). enumerated: the windows and the
// screen's views declared as enumerated values. The car as it ships declares them as free text, and names the values
// in the field's description, which is prose and no part of the test.
func carGate(enumerated bool) (g *Gate, rows *[]string, ran *int) {
	rows, ran = &[]string{}, new(int)
	g = New(true, func(kind, key string, data any) {
		if kind == "words_alone" {
			b, _ := json.Marshal(data)
			*rows = append(*rows, key+" "+string(b))
		}
	})
	g.Wait = 10 * time.Millisecond
	text := func(values ...any) kv {
		if len(values) == 0 || !enumerated {
			return kv{"type": "string"}
		}
		return kv{"type": "string", "enum": values}
	}
	opening := text("driver's window", "passenger's window", "rear left window", "rear right window", "roof")
	deeds := map[string]kv{
		"screen_show": {"app": text("calendar", "todo", "notes", "timers", "seats", "doors", "charging", "home")},
		"screen_fold": {}, "screen_size": {"larger": kv{"type": "boolean"}},
		"cabin_open": {"opening": opening}, "cabin_close": {"opening": opening},
		"radio_play": {"station": text()}, "radio_stop": {}, "radio_next": {}, "sound_stop": {}, "phone_call": {"name": text()},
	}
	for name, props := range deeds {
		props["act"] = kv{"type": "string", "enum": Forces}
		props[SaidTo] = kv{"type": "string", "enum": Addressees}
		props["evidence"] = kv{"type": "string"}
		g.Wrap(name, tool(ran))
		g.Declare(name, kv{"type": "object", "properties": props})
	}
	for _, name := range []string{"screen_now", "cabin_now", "radio_now", "radio_stations", "weather_now"} {
		g.Addressed(name, tool(ran))
	}
	return g, rows, ran
}

// WHICH WORDS NAME A DEED OF HERS: the test of a call's own words (TestStretch), made over what is declared of each
// deed. Two of the deed's words at least, one of them of its tool's name; the values a parameter enumerates stand
// where a call's arguments do. The turns are the car's SITL's of 2026-12-29 that were answered with a deed told and
// no call (linear-logic/01, 02 and its further examples), and turns that ask for nothing.
func TestWhichWordsNameADeedOfHers(t *testing.T) {
	for _, c := range []struct {
		words            string
		shipped, withAll []string // named as the car declares its tools; and with the windows and views enumerated
	}{
		{"Play Radio Paradise.", []string{"radio_play"}, []string{"radio_play"}},
		{"Stop the radio.", []string{"radio_stop"}, []string{"radio_stop"}},
		{"Show me the calendar.", nil, []string{"screen_show"}},
		{"Open the passenger's window and play some jazz.", nil, []string{"cabin_open"}},
		{"Close the rear left window and open the roof.", nil, []string{"cabin_close", "cabin_open"}},
		// not named, declared either way: the person's verb is no word of the tool's name (screen_show)
		{"Open Android Auto.", nil, nil},
		{"What is on my calendar tomorrow?", nil, nil},
		// turns that ask for nothing
		{"I had a long day at work.", nil, nil},
		{"What is a heat pump?", nil, nil},
		{"Thank you.", nil, nil},
		{"Stop.", nil, nil},
		{"Is the trunk open?", nil, nil},
		{"Is the roof open?", nil, []string{"cabin_open"}}, // asked again, and answered again: one round
		{"I will be home by ten, the doors are locked.", nil, nil},
		// the gate's own arguments are declared with each tool, and are no words of its deed
		{"Play it, that is a request to you.", nil, nil},
	} {
		for i, want := range [][]string{c.shipped, c.withAll} {
			g, _, _ := carGate(i == 1)
			if got := g.named(c.words); !slices.Equal(got, want) {
				t.Errorf("%q (enumerated %v): names %v, want %v", c.words, i == 1, got, want)
			}
		}
	}
}

// A person's turn that names a deed, answered by words alone: the interpreter is given one line, once, that says what
// is so and names the deed. The row counts it and holds no word of the person's, and no deed's name (their words
// again). CONTROL: a turn that names none is asked nothing and leaves no row.
func TestAPersonsTurnAnsweredByWordsAloneIsAskedOnce(t *testing.T) {
	g, rows, ran := carGate(false)
	turn(g, "u1", "Play Radio Paradise.", false)
	line := g.wordsAloneIn("Play Radio Paradise.", "It starts.")
	if !strings.HasPrefix(line, NoCallYet) || !strings.Contains(line, " name radio_play. ") {
		t.Fatalf("the line: %q", line)
	}
	if again := g.wordsAloneIn("Play Radio Paradise.", "It starts."); again != "" {
		t.Errorf("asked twice in one turn: %q", again)
	}
	g.Observe(map[string]any{"ev": "reply_done", "said": "Radio Paradise is playing."})
	if len(*rows) != 1 || (*rows)[0] != `1.u1 {"asked":true,"deeds":1,"n":1}` || *ran != 0 {
		t.Errorf("rows %q, %d carried out", *rows, *ran)
	}
	turn(g, "u2", "Thank you.", false)
	if line := g.wordsAloneIn("Thank you.", "You're welcome."); line != "" || len(*rows) != 1 {
		t.Errorf("CONTROL: thanks asked about: %q, rows %q", line, *rows)
	}
	turn(g, "u3", "Stop the radio.", false) // the count goes on
	if g.wordsAloneIn("Stop the radio.", "It is off.") == "" || len(*rows) != 2 || (*rows)[1] != `3.u3 {"asked":true,"deeds":1,"n":2}` {
		t.Errorf("rows %q", *rows)
	}
}

// The first call of a turn consumes what the turn is owed, whatever becomes of it: a deed carried out, one refused, a
// read, a call the gate does not stand before (her voice's own row), and a turn taken as the answer to her question.
// CONTROL: the same turn with no call is asked about.
func TestACallConsumesWhatTheTurnIsOwed(t *testing.T) {
	const words = "Play Radio Paradise."
	for name, first := range map[string]func(g *Gate, ran *int){
		"a deed carried out": func(g *Gate, ran *int) {
			call(g, g.Wrap("radio_play", tool(ran)), kv{"act": "request", "evidence": words, "station": "radio-paradise"})
		},
		"a deed refused": func(g *Gate, ran *int) {
			if r := call(g, g.Wrap("radio_play", tool(ran)), kv{"act": "request", "evidence": "never said", "station": "radio-paradise"}); r["status"] == "done" {
				panic(fmt.Sprint("not refused: ", r))
			}
		},
		"a read":               func(g *Gate, ran *int) { call(g, g.Addressed("radio_now", tool(ran)), kv{"said_to": "you"}) },
		"a read said to other": func(g *Gate, ran *int) { call(g, g.Addressed("radio_now", tool(ran)), kv{"said_to": "other"}) },
		"a call of her voice's own": func(g *Gate, _ *int) {
			g.Observe(map[string]any{"ev": "tool", "name": "volume", "args": kv{}, "result": kv{"status": "done"}})
		},
		"her question's answer": func(g *Gate, _ *int) { g.Spend("taken as yes") },
		"CONTROL: no call":      nil,
	} {
		g, rows, ran := carGate(false)
		turn(g, "u1", words, false)
		if first != nil {
			first(g, ran)
		}
		line := g.wordsAloneIn(words, "It starts.")
		g.Observe(map[string]any{"ev": "reply_done", "said": "It starts."})
		if asked := line != "" || len(*rows) != 0; asked != (first == nil) {
			t.Errorf("%s: the line %q, rows %q", name, line, *rows)
		}
	}
}

// A voice that has said its answer by the time the gate hears of it (her Live voice: "reply_done") is only counted:
// the row, asked false, and nothing goes to anyone. So is a gate that does not enforce. A reply that said nothing, and
// one after a call, are not counted.
func TestAVoiceThatHasSaidItIsOnlyCounted(t *testing.T) {
	g, rows, _ := carGate(false)
	turn(g, "u1", "Play Radio Paradise.", false)
	g.Observe(map[string]any{"ev": "reply_done", "said": ""})
	if len(*rows) != 0 {
		t.Fatalf("a reply that said nothing: %q", *rows)
	}
	g.Observe(map[string]any{"ev": "reply_done", "said": "It starts."})
	g.Observe(map[string]any{"ev": "reply_done", "said": "It starts."})
	if len(*rows) != 1 || (*rows)[0] != `1.u1 {"asked":false,"deeds":1,"n":1}` {
		t.Fatalf("rows %q", *rows)
	}
	if line := g.wordsAloneIn("Play Radio Paradise.", "It starts."); line != "" {
		t.Errorf("asked after it was said: %q", line)
	}
	turn(g, "u2", "Stop the radio.", false)
	call(g, g.Wrap("radio_stop", tool(new(int))), kv{"act": "request", "evidence": "Stop the radio."})
	g.Observe(map[string]any{"ev": "reply_done", "said": "It is off."})
	turn(g, "u3", "Thank you.", false)
	g.Observe(map[string]any{"ev": "reply_done", "said": "You're welcome."})
	if len(*rows) != 1 {
		t.Errorf("counted after a call, or for thanks: %q", *rows)
	}
	g, rows, _ = carGate(false)
	g.Enforce = false
	turn(g, "u1", "Play Radio Paradise.", false)
	if line := g.wordsAloneIn("Play Radio Paradise.", "It starts."); line != "" || len(*rows) != 1 || (*rows)[0] != `1.u1 {"asked":false,"deeds":1,"n":1}` {
		t.Errorf("a gate that does not enforce: %q, rows %q", line, *rows)
	}
}

// Only a person's own turn, and the one the mind answers: news to her is nobody's turn; a mind's round whose turn the
// gate has not, or has no more (another came), is asked nothing, and that turn keeps what it is owed.
func TestWordsAloneOfNoTurnOfAPersons(t *testing.T) {
	g, rows, _ := carGate(false)
	turn(g, "n1", "NOTE: play radio paradise is what the timer says", true)
	g.Observe(map[string]any{"ev": "reply_done", "said": "It starts."})
	if line := g.wordsAloneIn("NOTE: play radio paradise is what the timer says", "It starts."); line != "" || len(*rows) != 0 {
		t.Errorf("a note: %q, rows %q", line, *rows)
	}
	turn(g, "u2", "Stop the radio.", false)
	if line := g.wordsAloneIn("Play Radio Paradise.", "It starts."); line != "" || len(*rows) != 0 {
		t.Errorf("another turn's round: %q, rows %q", line, *rows)
	}
	if line := g.WordsAlone(context.Background(), "It is off."); line != "" || len(*rows) != 0 {
		t.Errorf("a round with no words of a person's: %q, rows %q", line, *rows)
	}
	if line := g.wordsAloneIn("Stop the radio.", "It is off."); line == "" {
		t.Error("the turn itself lost what it was owed")
	}
}
