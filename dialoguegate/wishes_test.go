package dialoguegate

import (
	"context"
	"testing"
	"time"
)

// said: a turn, and each call made of it with the same quote → the verdicts' outcomes, and how many were carried out.
func saidAndCalled(t *testing.T, words, quote string, calls ...[2]any) (outcomes []string, reasons []string, ran int) {
	t.Helper()
	g, s, n := setup(true)
	turn(g, "u1", words, false)
	for _, c := range calls {
		args := map[string]any{"act": "request", "said_to": "you", "also": []any{}, "evidence": quote}
		for k, v := range c[1].(map[string]any) {
			args[k] = v
		}
		call(g, g.Wrap(c[0].(string), tool(n)), args)
		v := s.verdicts[len(s.verdicts)-1]
		outcomes, reasons = append(outcomes, v["outcome"].(string)), append(reasons, v["reason"].(string))
	}
	return outcomes, reasons, *n
}

type kv = map[string]any

// TWO WISHES IN ONE SENTENCE (the car's SITL, 2026-12-29, mission pair-window-and-jazz, finding linear-logic/01): "Open
// the passenger's window and play some jazz." Both calls came with the whole sentence as their evidence; the window was
// opened, and the radio was refused, "the same words for two deeds: cabin_open and radio_play". Each call names itself
// in the sentence (open … passenger's window; play … jazz, the station being swiss-jazz), in stretches that lie apart:
// two wishes, two deeds, in either order; the second's verdict says so, for her log. The calls are the finding's own.
func TestTwoWishesInOneSentenceAreTwoDeeds(t *testing.T) {
	const words = "Open the passenger's window and play some jazz."
	window := [2]any{"cabin_open", kv{"opening": "passenger's window"}}
	jazz := [2]any{"radio_play", kv{"station": "swiss-jazz"}}
	for name, calls := range map[string][][2]any{"as it came": {window, jazz}, "the radio first": {jazz, window}} {
		got, why, ran := saidAndCalled(t, words, words, calls...)
		if got[0] != Committed || got[1] != Committed || ran != 2 {
			t.Errorf("%s: %v %q, %d carried out", name, got, why, ran)
		}
		if why[0] != "" || why[1] != OwnWish {
			t.Errorf("%s: the verdicts' reasons %q: the second is a wish of its own, the first as ever", name, why)
		}
	}
	// the green run: each half quoted with its call, as before
	g, s, n := setup(true)
	turn(g, "u1", words, false)
	call(g, g.Wrap("cabin_open", tool(n)), kv{"act": "request", "evidence": "Open the passenger's window", "opening": "passenger's window"})
	call(g, g.Wrap("radio_play", tool(n)), kv{"act": "request", "evidence": "play some jazz", "station": "swiss-jazz"})
	if last(s) != Committed || *n != 2 {
		t.Errorf("each half quoted: %v", s.verdicts)
	}
}

// Three wishes in one sentence, one quote: each names itself apart from the others.
func TestThreeWishesInOneSentence(t *testing.T) {
	const words = "Open the passenger's window, play some jazz and call Mara Lind."
	got, why, ran := saidAndCalled(t, words, words,
		[2]any{"cabin_open", kv{"opening": "passenger's window"}},
		[2]any{"radio_play", kv{"station": "swiss-jazz"}},
		[2]any{"phone_call", kv{"name": "Mara Lind"}})
	if got[0] != Committed || got[1] != Committed || got[2] != Committed || ran != 3 {
		t.Fatalf("%v %q, %d carried out", got, why, ran)
	}
	// and a fourth deed that the sentence does not name finds every word held
	got, _, ran = saidAndCalled(t, words, words,
		[2]any{"cabin_open", kv{"opening": "passenger's window"}},
		[2]any{"radio_play", kv{"station": "swiss-jazz"}},
		[2]any{"phone_call", kv{"name": "Mara Lind"}},
		[2]any{"cabin_open", kv{"opening": "trunk"}}, // a trunk is not in the words: beside other deeds it holds nothing apart
		[2]any{"climate_set", kv{"degrees": 21}})
	if got[3] != Clarify || got[4] != Clarify || ran != 3 {
		t.Fatalf("CONTROL: deeds the sentence does not name: %v, %d carried out", got, ran)
	}
}

// ONE WISH IS STILL ONE DEED. Each row is one wish and a second, different deed on the same quote, which the gate
// refused before and refuses now, with why the second holds no stretch of its own. They are the controls of the rule
// above: with one part of it taken out (the word of the deed's name, the two words, the stretches lying apart, a
// table's keys left out), the rows that name that part pass.
func TestOneWishIsNotTwoDeeds(t *testing.T) {
	for _, c := range []struct {
		why, words  string
		first, then [2]any
	}{
		{"neither names itself: the first holds the quote whole (her log, 2026-11)", "Yeah, please.",
			[2]any{"home_air", kv{"intent": "ON"}}, [2]any{"home_air", kv{"intent": "OFF"}}},
		{"off is not in the words", "Fresh air sounds perfect.",
			[2]any{"attended", kv{"card": "climate", "intent": "air"}}, [2]any{"attended", kv{"card": "climate", "intent": "off"}}},
		{"a station is not in the words", "Open the passenger's window.",
			[2]any{"cabin_open", kv{"opening": "passenger's window"}}, [2]any{"radio_play", kv{"station": "swiss-jazz"}}},
		{"the same thing, another deed: one stretch", "Open the passenger's window.",
			[2]any{"cabin_open", kv{"opening": "passenger's window"}}, [2]any{"cabin_close", kv{"opening": "passenger's window"}}},
		{"another tool for the same words: both name themselves, in one stretch (apart)", "Open the passenger's window.",
			[2]any{"cabin_open", kv{"opening": "passenger's window"}}, [2]any{"window_open", kv{"which": "passenger's"}}},
		{"one word of its own is no stretch (two words): air, said of how it is", "The air is stuffy, open the passenger's window.",
			[2]any{"cabin_open", kv{"opening": "passenger's window"}}, [2]any{"home_air", kv{"intent": "ON"}}},
		{"the same thing, another deed, the verb in an argument", "Open the passenger's window.",
			[2]any{"cabin_open", kv{"opening": "passenger's window"}}, [2]any{"roof", kv{"intent": "OPEN"}}},
		{"the door is not in the words, and passenger's lies in the window's stretch", "Open the passenger's window.",
			[2]any{"cabin_open", kv{"opening": "passenger's window"}}, [2]any{"cabin_lock", kv{"door": "passenger's door"}}},
		{"a wish taken up names no deed of the words: it holds them whole, and the fan with the room finds none free",
			"It's stuffy in the kitchen, I'd like some fresh air.",
			[2]any{"consider", kv{"what": "wanted", "quality": "freshness", "direction": "more", "words": "fresh air"}},
			[2]any{"home_air", kv{"intent": "ON", "room": "kitchen"}}},
		{"the same two the other way round: the wish still holds nothing apart",
			"It's stuffy in the kitchen, I'd like some fresh air.",
			[2]any{"home_air", kv{"intent": "ON", "room": "kitchen"}},
			[2]any{"consider", kv{"what": "wanted", "quality": "freshness", "direction": "more", "words": "fresh air"}}},
		{"a wish taken up beside a command, in words of its own: it still names no deed of its own (the deed's name)",
			"Turn on the kitchen fan, I'd like it fresher in here.",
			[2]any{"home_fan", kv{"intent": "ON", "room": "kitchen"}},
			[2]any{"consider", kv{"what": "wanted", "quality": "freshness", "direction": "more", "where": "here", "words": "fresher in here"}}},
		{"kept twice (K7): memory's name is not in the words, though its fact takes more of them",
			"Remember that Ana prefers tea.",
			[2]any{"keep_in_mind", kv{"verb": "KEEP", "words": "Ana prefers tea"}},
			[2]any{"memory", kv{"ask": "KEEP", "fact": "remember that Ana prefers tea"}}},
		{"how the one deed is done is no second deed: no word of the fan's name is in the words (the deed's name)", "Open the window a little.",
			[2]any{"cabin_open", kv{"opening": "driver's window"}}, [2]any{"climate_fan", kv{"level": "a little"}}},
		{"a table's keys are the tool's, not what was asked", "Open the window and play some jazz.",
			[2]any{"cabin_open", kv{"opening": "driver's window"}}, [2]any{"radio_play", kv{"steps": []any{kv{"jazz": 1}}}}},
	} {
		got, _, ran := saidAndCalled(t, c.words, c.words, c.first, c.then)
		if got[0] != Committed || got[1] != Clarify || ran != 1 {
			t.Errorf("%s: %q: %v, %d carried out", c.why, c.words, got, ran)
		}
	}
}

// A SECOND WISH THAT CANNOT NAME ITSELF IS STILL ASKED (what the rule does not solve): a tool of one word with no
// argument ("stop the music" for sound_stop), another verb than the tool's ("put on some jazz"). Quoted by halves they
// pass, as before.
func TestASecondWishThatDoesNotNameItselfIsAsked(t *testing.T) {
	for words, then := range map[string][2]any{
		"Open the trunk and stop the music.":   {"sound_stop", kv{}},
		"Open the trunk and put on some jazz.": {"radio_play", kv{"station": "swiss-jazz"}},
	} {
		got, _, _ := saidAndCalled(t, words, words, [2]any{"cabin_open", kv{"opening": "trunk"}}, then)
		if got[0] != Committed || got[1] != Clarify {
			t.Errorf("%q: %v", words, got)
		}
	}
	// a tool whose name holds the deed and the thing names itself with no argument
	got, _, _ := saidAndCalled(t, "Open the trunk and stop the radio.", "Open the trunk and stop the radio.",
		[2]any{"cabin_open", kv{"opening": "trunk"}}, [2]any{"radio_stop", kv{}})
	if got[1] != Committed {
		t.Errorf("radio_stop on \"stop the radio\": %v", got)
	}
}

// A statement and a wish joined by "and" (rules-run-on step 5, finding 6: consider once for each thing said) are two
// calls of one tool: the same deed, as before. And the same call twice is a repeat, as before.
func TestAStatementJoinedWithAWishAndTheSameCallTwice(t *testing.T) {
	const words = "It is damp in here and I'd like it drier."
	is := [2]any{"consider", kv{"what": "is", "quality": "humidity", "level": "high", "words": "damp in here"}}
	for _, wish := range []kv{
		{"what": "wanted", "quality": "humidity", "direction": "less", "words": "drier"},
		{"what": "wanted", "quality": "humidity", "level": "low"}, // nothing of it is in the words
	} {
		got, _, ran := saidAndCalled(t, words, words, is, [2]any{"consider", wish})
		if got[0] != Committed || got[1] != Committed || ran != 2 {
			t.Errorf("the wish %v beside the statement: %v", wish, got)
		}
	}
	const two = "Open the passenger's window and play some jazz."
	window := [2]any{"cabin_open", kv{"opening": "passenger's window"}}
	jazz := [2]any{"radio_play", kv{"station": "swiss-jazz"}}
	got, _, ran := saidAndCalled(t, two, two, window, jazz, window, jazz)
	if got[2] != Duplicate || got[3] != Duplicate || ran != 2 {
		t.Errorf("each of two wishes called twice: %v, %d carried out", got, ran)
	}
}

// A wish of its own does not wait for the deed that holds the other stretch; a deed that finds its words held waits
// for the holder as before, and takes them when the holder comes back refused.
func TestAWishOfItsOwnDoesNotWaitAndAHeldOneDoes(t *testing.T) {
	const words = "Open the passenger's window and play some jazz."
	g, s, n := setup(true)
	g.HoldWait = 2 * time.Second
	started, finish := make(chan struct{}), make(chan struct{})
	window := g.Wrap("cabin_open", func(context.Context, map[string]any) map[string]any {
		close(started)
		<-finish
		return map[string]any{"status": "refused", "text": "Not done: the window is blocked."}
	})
	turn(g, "u1", words, false)
	go call(g, window, kv{"act": "request", "evidence": words, "opening": "passenger's window"})
	<-started
	t0 := time.Now()
	call(g, g.Wrap("radio_play", tool(n)), kv{"act": "request", "evidence": words, "station": "swiss-jazz"})
	if last(s) != Committed || time.Since(t0) > time.Second {
		t.Fatalf("the radio beside a window still opening: %v after %v", s.verdicts, time.Since(t0))
	}
	held := make(chan map[string]any, 1)
	go func() { // another deed on the window's own words: held by it
		held <- call(g, g.Wrap("window_open", tool(n)), kv{"act": "request", "evidence": words, "which": "passenger's"})
	}()
	time.Sleep(50 * time.Millisecond)
	close(finish)
	select {
	case r := <-held:
		if r["status"] != "done" || *n != 2 {
			t.Fatalf("the window came back refused, its words are free: %v", r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the held call never came back")
	}
	// CONTROL: the radio was done: its stretch is still its own
	if r := call(g, g.Wrap("radio_next", tool(n)), kv{"act": "request", "evidence": words, "station": "jazz"}); r["gate"] != Clarify {
		t.Fatalf("CONTROL: another deed on the radio's words: %v", r)
	}
}

// Where a call names itself in the words: two of the quote's words at least, one of the deed's name; the tightest run.
func TestStretch(t *testing.T) {
	for _, c := range []struct {
		words, quote, tool string
		args               kv
		from, to           int
	}{
		{"Open the passenger's window and play some jazz.", "", "cabin_open", kv{"opening": "passenger's window"}, 0, 3},
		{"Open the passenger's window and play some jazz.", "", "radio_play", kv{"station": "swiss-jazz"}, 5, 7},
		{"Open the passenger's window and play some jazz.", "", "radio_play", kv{"station": "radio-paradise"}, -1, -1}, // play alone
		{"Open the passenger's window and play some jazz.", "", "music", kv{"genre": "jazz", "mood": "some"}, -1, -1},  // no word of the deed's name
		{"Open the passenger's window and play some jazz.", "play some jazz", "cabin_open", kv{"opening": "passenger's window"}, -1, -1},
		{"Turn on the lights and turn on the radio.", "", "home_lights", kv{"intent": "ON"}, 1, 3}, // the nearer "on"
		{"Turn on the lights and turn on the radio.", "", "home_radio", kv{"intent": "ON"}, 6, 8},
		{"Set it to 21 degrees.", "", "climate_set", kv{"degrees": 21.0}, 0, 3},
		{"Set it to 21 degrees.", "", "climate_set", kv{"degrees": true}, -1, -1},
		{"Play jazz.", "", "radio_play", kv{"stations": []any{"jazz", "blues"}}, 0, 1},
	} {
		if c.quote == "" {
			c.quote = c.words
		}
		from, to := stretch(tokens(c.words), Proposal{Kind: "request", Tool: c.tool, Args: c.args, Evidence: c.quote})
		if from != c.from || to != c.to {
			t.Errorf("%q, %s %v: %d..%d, want %d..%d", c.words, c.tool, c.args, from, to, c.from, c.to)
		}
	}
	if from, _ := stretch(tokens("Yes, the first one."), Proposal{Kind: "answer", Tool: "choose", Evidence: "the first one"}); from >= 0 {
		t.Error("an answer has no stretch")
	}
}
