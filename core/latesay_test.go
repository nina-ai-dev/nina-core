package core

import (
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-core/tasks"
)

// A WORD THAT WAITED FOR HER DIRECTOR'S LATE ANSWER IS SAID ONCE, WHEN THAT ANSWER IS say_now OF ITS CLASS (in a car
// her greeting never came: her director, busy with the seats' change, answered "say_now(arrival)" two beats late and
// nobody read it). Not for another class's say_now, not for an answer without it, not twice, not after it waited too
// long; a newer occasion of the class takes the older one's place.
func TestAWordHerDirectorOwesHerIsSaidOnItsLateAnswerOnce(t *testing.T) {
	now := 1000.0
	k := &Core{Cfg: Config{Now: func() float64 { return now }}}
	var said []string
	owe := func(class, word string) { k.oweSay(class, func() { said = append(said, word) }) }
	want := func(why string, words ...string) {
		t.Helper()
		if len(said) != len(words) {
			t.Fatalf("%s: said %q, want %q", why, said, words)
		}
		for i := range words {
			if said[i] != words[i] {
				t.Fatalf("%s: said %q, want %q", why, said, words)
			}
		}
	}
	if n := k.lateSaid([]string{"say_now(arrival)"}); n != 0 {
		t.Fatalf("CONTROL: nothing waited, and %d were said", n)
	}
	owe("arrival", "hello")
	if n := k.lateSaid([]string{"came(arrival,here)", "say_later(arrival)", "say_now(overheating)", "say_now(arrival"}); n != 0 {
		t.Fatalf("CONTROL: an answer without say_now(arrival): %d said", n)
	}
	want("CONTROL: an answer without its say_now")
	if n := k.lateSaid([]string{"telling(plain,arrival)", "say_now(arrival)"}); n != 1 {
		t.Fatalf("its late answer: %d said", n)
	}
	want("its late answer", "hello")
	if n := k.lateSaid([]string{"say_now(arrival)"}); n != 0 {
		t.Fatalf("CONTROL: the same answer again: %d said", n)
	}
	want("CONTROL: said twice", "hello")
	owe("arrival", "an older hello")
	owe("arrival", "a newer hello")
	owe("overheating", "it is hot")
	if n := k.lateSaid([]string{"say_now(arrival)", "say_now(overheating)"}); n != 2 {
		t.Fatalf("two classes in one answer: %d said", n)
	}
	want("a newer occasion in the older one's place; two classes", "hello", "a newer hello", "it is hot")
	owe("arrival", "too late")
	now += lateSayFor.Seconds() + 1
	if n := k.lateSaid([]string{"say_now(arrival)"}); n != 0 {
		t.Fatalf("CONTROL: a word that waited too long was said (%d)", n)
	}
	now += 1
	owe("arrival", "in time")
	now += lateSayFor.Seconds() - 1
	if n := k.lateSaid([]string{"say_now(arrival)"}); n != 1 {
		t.Fatalf("a word within its time: %d said", n)
	}
	want("too late is dropped and does not come back", "hello", "a newer hello", "it is hot", "in time")
	// answered after all: the word waits no longer
	owe("arrival", "answered")
	if !k.unoweSay("arrival") || k.unoweSay("arrival") {
		t.Fatal("a word taken back: it was not waiting, or still is")
	}
	if n := k.lateSaid([]string{"say_now(arrival)"}); n != 0 {
		t.Fatalf("CONTROL: a word taken back was said (%d)", n)
	}
}

// The late answer reaches her as it crosses from her director (the link's journal, cause "... (told late)"): the word
// waiting for it is said. CONTROLS: an answer in time is the asker's own to say, not this path's; what the link itself
// journals is no answer of her director; another conclusion of the late telling says nothing.
func TestALateAnswerCrossingFromHerDirectorSaysTheWaitingWord(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil {
		t.Skip("no ontology")
	}
	said := make(chan string, 4)
	r.k.oweSay("arrival", func() { said <- "hello" })
	cross := func(from, cause, what string) {
		r.k.gate.L.Log(ontolink.Crossing{From: from, To: "link", What: what, Cause: cause})
	}
	none := func(why string) {
		t.Helper()
		select {
		case w := <-said:
			t.Fatalf("CONTROL, %s: %q was said", why, w)
		case <-time.After(150 * time.Millisecond):
		}
	}
	cross("director", "the world", "say_now(arrival)")
	none("an answer in time")
	cross("link", "the world (told late)", "say_now(arrival)")
	none("the link's own row")
	cross("director", "the world (told late)", "say_later(arrival)")
	none("another conclusion")
	cross("director", "the world (told late)", "say_now(arrival)")
	select {
	case w := <-said:
		if w != "hello" {
			t.Fatalf("said %q", w)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("her director's late say_now(arrival) crossed, and the waiting word was not said")
	}
	cross("director", "the world (told late)", "say_now(arrival)")
	none("the same answer again")
}
