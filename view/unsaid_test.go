package view

// A note's words for the person, and which notes the port says her voice did not say (the package's words on it;
// nina-controller to ivx-controller, 24 December 2026: "every note of her core carries words for the person, shown
// when her model does not answer").

import (
	"reflect"
	"testing"
	"time"
)

// clock: the port's waits, run when the test says their time is over.
type clock struct {
	waits   []func()
	spans   []time.Duration
	stopped []bool
	late    bool // a stop comes too late: the wait was already running (as a timer's Stop can)
}

func (c *clock) after(d time.Duration, f func()) func() {
	i := len(c.waits)
	c.waits, c.spans, c.stopped = append(c.waits, f), append(c.spans, d), append(c.stopped, false)
	return func() { c.stopped[i] = true }
}

// over: every wait's time is over (a stopped one does not run, as a stopped timer does not).
func (c *clock) over() {
	for i, f := range c.waits {
		if !c.stopped[i] || c.late {
			f()
		}
	}
	c.waits, c.spans, c.stopped = nil, nil, nil
}

// keyed: a voice whose notes have keys.
type keyed struct {
	voice
	withdrawn []string
}

func (k *keyed) NoteKey(key, level, text string) error { return k.Note(level, text) }
func (k *keyed) Withdraw(key string)                   { k.withdrawn = append(k.withdrawn, key) }

type unsaidPort struct {
	*Port
	c       *clock
	reached bool
	unsaid  []string
}

func newUnsaidPort(v Voice) *unsaidPort {
	u := &unsaidPort{c: &clock{}}
	u.Port = &Port{Voice: func() Voice { return v }, After: u.c.after, Reached: func() bool { return u.reached },
		Unsaid: func(l Line, why string) { u.unsaid = append(u.unsaid, why+" | "+l.Domain+" "+l.Level+" | "+l.Words) }}
	return u
}

// WITH NO VOICE a note's words are unsaid at once, and no wait is kept.
func TestANoteWithNoVoiceIsUnsaidAtOnce(t *testing.T) {
	u := newUnsaidPort(nil)
	u.Say("machine", "urgent", "The machine is hot. Tell the people around.", "The machine I run on is hot.")
	if want := []string{"no voice | machine urgent | The machine I run on is hot."}; !reflect.DeepEqual(u.unsaid, want) {
		t.Errorf("unsaid: %q, want %q", u.unsaid, want)
	}
	if len(u.c.waits) != 0 {
		t.Errorf("waits kept with no voice: %d", len(u.c.waits))
	}
}

// HER VOICE TOOK IT AND HER MIND IS NOT REACHED when the note's time is over: unsaid, once, with its words; not
// before its time. An urgent note has a third of the others' time.
func TestANoteHerMindDoesNotGetIsUnsaidWhenItsTimeIsOver(t *testing.T) {
	v := &voice{}
	u := newUnsaidPort(v)
	u.Say("home", "important", "Your earlier request is answered. Tell the person.", "What you asked earlier is answered now.")
	u.Say("rules", "urgent", "An alert. Tell the people.", "An alert of this home's rules: smoke.")
	if len(u.unsaid) != 0 {
		t.Fatalf("unsaid before the time was over: %q", u.unsaid)
	}
	if want := []string{"note important | Your earlier request is answered. Tell the person.", "note urgent | An alert. Tell the people."}; !reflect.DeepEqual(v.got, want) {
		t.Errorf("her voice got %q, want %q (the text for her model, never the words for the person)", v.got, want)
	}
	if want := []time.Duration{Within, Within / 3}; !reflect.DeepEqual(u.c.spans, want) {
		t.Errorf("the notes' times: %v, want %v", u.c.spans, want)
	}
	u.c.over()
	want := []string{"unreached | home important | What you asked earlier is answered now.", "unreached | rules urgent | An alert of this home's rules: smoke."}
	if !reflect.DeepEqual(u.unsaid, want) {
		t.Errorf("unsaid: %q, want %q", u.unsaid, want)
	}
	u.c.over()
	if len(u.unsaid) != 2 {
		t.Errorf("told twice: %q", u.unsaid)
	}
}

// CONTROL: her mind is reached when the time is over: the note is hers to say, nothing is unsaid.
func TestANoteHerMindGetsIsNotUnsaid(t *testing.T) {
	u := newUnsaidPort(&voice{})
	u.reached = true
	u.Say("home", "important", "x. Tell the person.", "X.")
	u.c.over()
	if len(u.unsaid) != 0 {
		t.Errorf("unsaid though her mind is reached: %q", u.unsaid)
	}
}

// WHAT IS NOT UNSAID: a note with no words for the person; a note her voice refused by its level (taken as silent
// context: her settings' silence); a host that does not tell her mind's reach.
func TestWhatIsNotUnsaid(t *testing.T) {
	u := newUnsaidPort(&voice{})
	u.Say("presence", "important", "Greet them.", "")
	u.Say("stock", "bogus", "refused by its level", "The milk is low.")
	u.Deliver(Line{Source: World, Key: "weather", Text: "rain", Words: "It rains."}) // no note
	if u.c.over(); len(u.unsaid) != 0 {
		t.Errorf("unsaid: %q", u.unsaid)
	}
	none := newUnsaidPort(nil)
	none.Say("presence", "important", "Greet them.", " ")
	if len(none.unsaid) != 0 {
		t.Errorf("a note with no words unsaid with no voice: %q", none.unsaid)
	}
	u.Reached = nil
	u.Say("home", "important", "x", "X.")
	if len(u.c.waits) != 0 || len(u.unsaid) != 0 {
		t.Errorf("a wait kept though nobody tells her mind's reach: %d waits, unsaid %q", len(u.c.waits), u.unsaid)
	}
}

// A NOTE UNDER A KEY, TAKEN BACK (the person answered another way) is not unsaid: it is no longer hers to say. A
// newer note under the same key ends the older one's wait: only the newer is unsaid.
func TestAKeyedNoteTakenBackOrReplacedIsNotUnsaid(t *testing.T) {
	v := &keyed{}
	u := newUnsaidPort(v)
	u.SayKey("security", "important", "done 7", "It is done. Tell them.", "On your yes it is done.")
	u.Withdraw("done 7")
	if u.c.over(); len(u.unsaid) != 0 {
		t.Errorf("a note taken back is unsaid: %q", u.unsaid)
	}
	if !reflect.DeepEqual(v.withdrawn, []string{"done 7"}) {
		t.Errorf("her voice's note was not taken back: %q", v.withdrawn)
	}
	u.SayKey("security", "important", "done 8", "It is asked for.", "I have asked for it.")
	u.SayKey("security", "important", "done 8", "It is done.", "It is done.")
	u.c.over()
	if want := []string{"unreached | security important | It is done."}; !reflect.DeepEqual(u.unsaid, want) {
		t.Errorf("unsaid: %q, want %q", u.unsaid, want)
	}
	// CONTROL: a keyed note not taken back is unsaid like any other
	u.unsaid = nil
	u.SayKey("security", "important", "done 9", "It is done.", "Nine is done.")
	u.c.over()
	if want := []string{"unreached | security important | Nine is done."}; !reflect.DeepEqual(u.unsaid, want) {
		t.Errorf("unsaid: %q, want %q", u.unsaid, want)
	}
}

// A STOP THAT COMES TOO LATE (the wait was already running when the note was taken back or replaced, as a timer's
// can be): the note taken back is still not unsaid, and of two under one key only the newer is, once.
func TestAWaitThatRunsAfterItsNoteWasTakenBackTellsNothing(t *testing.T) {
	u := newUnsaidPort(&keyed{})
	u.c.late = true
	u.SayKey("security", "important", "done 7", "It is done. Tell them.", "On your yes it is done.")
	u.Withdraw("done 7")
	if u.c.over(); len(u.unsaid) != 0 {
		t.Errorf("a note taken back is unsaid by a wait that ran late: %q", u.unsaid)
	}
	u.SayKey("security", "important", "done 8", "It is asked for.", "I have asked for it.")
	u.SayKey("security", "important", "done 8", "It is done.", "It is done.")
	u.c.over()
	if want := []string{"unreached | security important | It is done."}; !reflect.DeepEqual(u.unsaid, want) {
		t.Errorf("unsaid: %q, want %q", u.unsaid, want)
	}
}

// The log's line has the note's words beside its text.
func TestTheLogHasANotesWords(t *testing.T) {
	var got []Line
	p := &Port{Voice: func() Voice { return &voice{} }, Log: func(l Line, voice, tasks string) { got = append(got, l) }}
	p.Say("machine", "urgent", "text", "words")
	if len(got) != 1 || got[0].Text != "text" || got[0].Words != "words" {
		t.Errorf("logged: %+v", got)
	}
}

// The real clock: with no After given the port waits by itself.
func TestThePortWaitsByItself(t *testing.T) {
	done := make(chan string, 1)
	p := &Port{Voice: func() Voice { return &voice{} }, Within: 30 * time.Millisecond, Reached: func() bool { return false },
		Unsaid: func(l Line, why string) { done <- why + " " + l.Words }}
	p.Say("home", "important", "x", "X.")
	select {
	case got := <-done:
		if got != "unreached X." {
			t.Errorf("unsaid: %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("never unsaid")
	}
}
