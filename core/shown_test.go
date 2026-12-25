package core

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-core/tasks"
)

// unsaidWords: the words for the person of each note left unsaid, in her log's order.
func unsaidWords(t *testing.T, k *Core) []string {
	t.Helper()
	var out []string
	for _, r := range unsaidRows(t, k) {
		var d struct {
			Words string `json:"words"`
		}
		if err := json.Unmarshal([]byte(r), &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d.Words)
	}
	return out
}

// forAModel: what is said to her model and never to a person: an instruction, her rules named as another's, a tool's
// name, the person in the third person.
var forAModel = []string{"Tell the person", "Your home's rules", "the person", "home_", "You did it", "your task", "They chose", "consider with"}

func plainForAPerson(t *testing.T, words string) {
	t.Helper()
	for _, bad := range forAModel {
		if strings.Contains(words, bad) {
			t.Errorf("words for the person carry %q, which is for her model: %q", bad, words)
		}
	}
}

// EVERY NOTE OF HER CORE CARRIES WORDS FOR THE PERSON (ivx-controller's orders; unsaid.go's "owed"): what her rules
// did themselves, what became of something, an idea of theirs and the end of a wish's task were worded for her model
// only, so that in a car with no key or no network they were lost. Each is now also one plain sentence of her own, kept
// when her mind does not get the note. CONTROL: her mind reached, nothing is kept (her voice says it).
func TestHerRulesNarrationHerMindDoesNotGetIsKeptInWordsForThePerson(t *testing.T) {
	cases := []struct {
		name string
		say  func(k *Core)
		want string
	}{
		{"done, for a wish", func(k *Core) {
			k.loopSayDone("tuya,turn_on,light", "to turn on the floor_lamp, for what the person wished", "a wish of the person's",
				shownDone(shownDeed("turn_on", "floor_lamp"), wishOfYours))
		}, "I did something myself (for a wish of yours): to turn on the floor lamp. It is easily taken back: say so."},
		{"done, no reason for the person", func(k *Core) {
			k.loopSayDone("k", "to open the window. You did it just now yourself (the car's open)", "asked: level(air,stale)",
				shownDone(shownDeed("open", "window"), ""))
		}, "I did something myself: to open the window. It is easily taken back: say so."},
		{"news", func(k *Core) {
			k.loopSayNews("wish,light", "I am not getting further with the light (nothing more brought it nearer): I stop here. It is low here now", "her rules gave the wish up: stuck")
		}, "I am not getting further with the light (nothing more brought it nearer): I stop here. It is low here now."},
		{"idea, on a yes", func(k *Core) {
			k.loopOffer("close,window", "to close the window. It is easily taken back; on the person's yes, it is done by the tool home_car with intent CLOSE", "asked: x",
				shownIdea(shownDeed("close", "window"), "", ideaOnYes))
		}, "An idea of mine: to close the window. I do nothing for it before you say yes."},
		{"idea she cannot carry out", func(k *Core) {
			k.loopOffer("turn_on,lamp", "to turn on the lamp. They would do it themselves where it was read, and cannot: there is no lamp in the hall", "a wish of the person's",
				shownIdea(shownDeed("turn_on", "lamp"), wishOfYours, ideaCannot("there is no lamp in the hall")))
		}, "An idea of mine (for a wish of yours): to turn on the lamp. I cannot do it myself: there is no lamp in the hall."},
		{"idea nothing can do", func(k *Core) {
			k.loopOffer("air,room", "to air the room. Nothing in this home can do it: tell the person the cause", "asked: x",
				shownIdea(shownDeed("air", "room"), "", ideaNothingCan))
		}, "An idea of mine: to air the room. Nothing here can do it."},
		{"a wish's task ended", func(k *Core) {
			k.pursuitActed("light", "fair", &tasks.Task{ID: "t1", Result: "The hall light is on.", Calls: 1})
		}, "My task for the light ended: The hall light is on."},
		{"a wish's task ended with no call", func(k *Core) {
			k.pursuitActed("light", "fair", &tasks.Task{ID: "t2", Result: "I switched the hall light on."})
		}, "My task for the light ended with nothing done."},
	}
	for _, c := range cases {
		v := &panelVoice{}
		k := unsaidCore(t, v)
		c.say(k)
		got := unsaidWords(t, k)
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: left unsaid, for the person: %q; want %q", c.name, got, c.want)
			continue
		}
		plainForAPerson(t, got[0])
		// CONTROL: her mind reached, the same note is hers to say and nothing is kept
		k = unsaidCore(t, &panelVoice{})
		k.View.Reached = func() bool { return true }
		c.say(k)
		if got := unsaidWords(t, k); len(got) != 0 {
			t.Errorf("%s, CONTROL (her mind reached): kept all the same: %q", c.name, got)
		}
	}
	// CONTROL: a task that failed says nothing, to her model or to the person
	k := unsaidCore(t, &panelVoice{})
	k.pursuitActed("light", "fair", &tasks.Task{ID: "t3", Err: errors.New("out of reach")})
	if got := unsaidWords(t, k); len(got) != 0 {
		t.Errorf("CONTROL: a failed task left words for the person: %q", got)
	}
}

// WHAT WAS KEPT WHILE NOBODY WAS THERE keeps its words for the person too: said later to a mind that is not reached,
// one kept note is its own sentence, several are one text, oldest first, a newer note under a key in place of the
// older, and a note kept without words is not in it. CONTROL: nothing kept, nothing said.
func TestWhatHerRulesKeptIsLaterKeptInWordsForThePerson(t *testing.T) {
	away := func(k *Core, yes bool) {
		k.mu.Lock()
		k.presenceSeen, k.presence.Present = true, !yes
		k.mu.Unlock()
	}
	done := func(k *Core, class string) string {
		return k.loopSayDone("tuya,turn_on,"+class, "to turn on the "+class, "a wish of the person's", shownDone(shownDeed("turn_on", class), wishOfYours))
	}
	k := unsaidCore(t, &panelVoice{})
	k.loopSayKept("somebody came in") // CONTROL: nothing kept
	if got := unsaidWords(t, k); len(got) != 0 {
		t.Fatalf("CONTROL: nothing was kept, and words were left: %q", got)
	}
	away(k, true)
	if how := done(k, "lamp"); how != "done, kept to say" {
		t.Fatalf("nobody there: %q", how)
	}
	if got := unsaidWords(t, k); len(got) != 0 {
		t.Fatalf("kept while nobody is there, and left as unsaid already: %q", got)
	}
	away(k, false)
	k.loopSayKept("somebody came in")
	one := "I did something myself (for a wish of yours): to turn on the lamp. It is easily taken back: say so."
	if got := unsaidWords(t, k); len(got) != 1 || got[0] != one {
		t.Fatalf("one kept note, said later: %q; want %q", got, one)
	}

	k = unsaidCore(t, &panelVoice{})
	away(k, true)
	done(k, "lamp")
	k.loopSayNews("wish,air", "I am not getting further with the air: I stop here", "given up")
	k.keepNote("plugin tuya", "Her tuya plugin is no longer signed in: tell the person", "")                                               // a note with no words
	k.loopSayDone("tuya,turn_on,lamp", "to turn on the lamp again", "a wish of the person's", shownDone(shownDeed("turn_on", "lamp"), "")) // the same key: in place of the first
	away(k, false)
	k.loopSayKept("somebody came in")
	want := "Meanwhile: I am not getting further with the air: I stop here. I did something myself: to turn on the lamp. It is easily taken back: say so."
	got := unsaidWords(t, k)
	if len(got) != 1 || got[0] != want {
		t.Fatalf("several kept notes, said later:\n got %q\nwant %q", got, want)
	}
	plainForAPerson(t, got[0])
	// what was let go for being too many is said, once
	if s := shownKept([]keptNote{{shown: "A."}}, 2); s != "Meanwhile: A. Older ones were dropped: there were too many." {
		t.Errorf("with older ones dropped: %q", s)
	}
	if s := shownKept([]keptNote{{note: "for her model only"}}, 0); s != "" {
		t.Errorf("a note kept without words made words: %q", s)
	}
}

// The sentences themselves, where the note is made inside her rules' round, her stock or a choice (their parts are the
// note's own; no instruction to a model in them).
func TestTheWordsForThePersonOfAWishHerStockAndAChoice(t *testing.T) {
	for got, want := range map[string]string{
		shownWishAsked("light", "fair", shownDeed("turn_on", "floor_lamp")):        "For your wish (light fair) I did something: to turn on the floor lamp. Nothing here reads the light: is it right for you now?",
		shownWishActed("air_quality", "fresh", "The window is open. ", true, true): "My task for the air quality ended: The window is open. No reading here shows the air quality as fresh yet: is it right for you now?",
		shownWishActed("light", "fair", "I did it.", false, true):                  "My task for the light ended with nothing done. No reading here shows the light as fair yet: is it right for you now?",
		shownStock([]string{"milk", "eggs"}, []string{"Pancakes"}):                 "The pantry runs low on milk, eggs, and Pancakes is planned for today. I can put it on the shopping list: I add nothing before you say yes.",
		shownStock(nil, nil):                           "The pantry runs low on something on the list of what runs low, and a meal is planned for today. I can put it on the shopping list: I add nothing before you say yes.",
		shownChosen("They chose Erin Vale. Sent."):     "You chose Erin Vale. Sent.",
		shownChosen("None of them: nothing was done."): "None of them: nothing was done.",
		shownNews("  it is done.  "):                   "it is done.",
	} {
		if got != want {
			t.Errorf("got %q\nwant %q", got, want)
		}
		plainForAPerson(t, got)
	}
	// her stock's conclusion carries them: unsaid, they are what is kept; kept while nobody is there and said later, too
	for _, awayFirst := range []bool{false, true} {
		k := unsaidCore(t, &panelVoice{})
		k.stock.names, k.stock.whose = map[string][]string{"milk": {"Milk"}}, map[string][]string{}
		if awayFirst {
			k.mu.Lock()
			k.presenceSeen, k.presence.Present = true, false
			k.mu.Unlock()
		}
		how := k.stockConcluded([]string{stockProposal, "wanted_for(milk,meal)"})
		if awayFirst {
			if got := unsaidWords(t, k); how != "kept" || len(got) != 0 {
				t.Fatalf("nobody there: %q, left unsaid %q", how, got)
			}
			k.mu.Lock()
			k.presence.Present = true
			k.mu.Unlock()
			k.sayKept("somebody came in")
		}
		want := "The pantry runs low on Milk, and a meal is planned for today. I can put it on the shopping list: I add nothing before you say yes."
		if got := unsaidWords(t, k); len(got) != 1 || got[0] != want {
			t.Errorf("her stock's note (kept first: %v, %q), for the person: %q; want %q", awayFirst, how, got, want)
		}
	}
	// her model's note and the person's words name the same things
	if note := stockNote([]string{"milk"}, []string{"Pancakes"}, nil); !strings.Contains(note, "The pantry runs low on milk, and Pancakes is planned for today.") {
		t.Errorf("her model's note of her stock changed: %q", note)
	}
}
