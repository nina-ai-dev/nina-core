// Package view is the one view port (the redesign's dataflow streamlining, channel B: docs/design/
// channel-streamlining.md): what the home's rules say, the world's changed lines, the services'
// observations and what she is to say on her own reach both LLMs through it, each delivered by its
// consumer's state:
//
//   - the voice: silent context (keyed: a later line of the same key replaces it), or a NOTE by level
//     (info, important, urgent), the voice deciding by its floor and whether she is awake;
//   - the tasks: a rules line to the tasks that used its package (Steer mid-run, FollowUp at its end),
//     a world or service line to the tasks that named what it is about.
//
// One place decides, and logs what each consumer got (stream "view"), so the lines that reached
// the voice and the tasks can be compared from the log.
//
// A NOTE HAS WORDS FOR THE PERSON TOO. Its text is written for her model ("... Tell them in a sentence."), which
// says it in her own words; when her model cannot be reached (no key in a car, no network) the text is of no use to
// anybody, and what she had to tell was lost: a ring with no key was said by nobody (ivx-image's guest, 24 December
// 2026). So who makes a note gives the same as a sentence of hers a person can read (Line.Words), and the port
// says which notes her voice did not say (Unsaid): there is no voice; or her voice took the note and her mind is
// not reached when its time is over (Reached, Within). Her host shows those words. A note her voice refused by its
// level is not one of them: that silence is her settings'. Words "" are a decision too: nothing is lost with the
// note (a greeting), or a screen has it already.
package view

import (
	"regexp"
	"strings"
	"sync"
	"time"
)

// Sources of a line.
const (
	Rules   = "rules"   // a package's reply (Domain, Kind)
	World   = "world"   // the world's projection (Key; Env: an environment line)
	Service = "service" // an integration's observation (Key)
	Note    = "note"    // something she is to say on her own (Domain: who asks; Level)
)

// Line is one line through the port.
type Line struct {
	Source string
	Domain string // rules: the package; note: who asks (timers, tasks, surprise, cognition, photos)
	Kind   string // rules: result | event | surprise | error
	Key    string // world, service: the voice's context key; a note: its key (SayKey, Withdraw)
	Env    bool   // world: an environment line (the tasks' too, keyed in the voice's words)
	Level  string // note: info | important | urgent
	Text   string
	Words  string // note: the same for the person, a sentence of hers as it is read ("": nothing for them)
}

// Why a note was not said (Unsaid).
const (
	NoVoice   = "no voice"  // there is no voice to say it
	Unreached = "unreached" // her voice took it, and her mind is not reached
)

// Within: how long her voice has to say a note before the port asks whether her mind is reached (Port.Within 0).
// An urgent note has a third of it.
const Within = 30 * time.Second

// Voice is the dialogue as the port reaches it.
type Voice interface {
	Context(key, line string)
	Note(level, text string) error
}

// KeyedVoice: a voice whose notes have keys (fsttm-live Dialogue.NoteKey, Withdraw): one said under a key can be taken
// back while it waits, would be retried, or was filtered to a silent line.
type KeyedVoice interface {
	NoteKey(key, level, text string) error
	Withdraw(key string)
}

// Tasks is the task runner as the port reaches it.
type Tasks interface {
	Reasoning(domain, kind, line string)
	World(line string)
}

// Port is the one view port.
type Port struct {
	Voice func() Voice // nil, or a nil result: no voice yet
	Tasks func() Tasks // nil, or a nil result: no task runner
	// Levels: a rules line's kind → drop | context (or "") | info | important | urgent
	Levels map[string]string
	// Skip: rules lines of these packages reach neither LLM (the cognition's bookkeeping: what it
	// has to say comes as a note)
	Skip func(domain string) bool
	// Log: each line and what the voice and the tasks got (nil: not logged)
	Log func(l Line, voice, tasks string)
	// Reached: whether her voice's mind is reached now (nil: taken as reached: a voice that cannot say is not known)
	Reached func() bool
	// Unsaid: a note with words for the person that her voice did not say, and why (NoVoice, Unreached); once for a
	// note. nil: nobody is told.
	Unsaid func(l Line, why string)
	// Withdrawn: a key was taken back (Withdraw), whatever became of its note before (nil: nobody is told): whoever
	// keeps or shows an unsaid note under that key takes it back too.
	Withdrawn func(key string)
	// Within: see the constant. After: how a wait is kept (nil: time.AfterFunc; a test's clock), its stop returned.
	Within time.Duration
	After  func(d time.Duration, f func()) (stop func())

	mu      sync.Mutex
	waiting map[string]*wait // a keyed note's wait, by its key: Withdraw ends it
}

type wait struct{ stop func() }

// Deliver puts L through to the consumers. It holds no lock of its own: a voice's note may wait on
// its engine, which may be in a tool call that delivers a line.
func (p *Port) Deliver(l Line) {
	var v Voice
	if p.Voice != nil {
		v = p.Voice()
	}
	var t Tasks
	if p.Tasks != nil {
		t = p.Tasks()
	}
	vd, td := "", ""
	switch l.Source {
	case Rules:
		if p.Skip != nil && p.Skip(l.Domain) {
			vd, td = "skip", "skip"
			break
		}
		if t != nil {
			t.Reasoning(l.Domain, l.Kind, l.Text)
			td = "reasoning"
		}
		vd = deliverVoice(v, "", l.Text, p.Levels[l.Kind], nil)
	case World:
		text := l.Text
		if l.Env && l.Key != "" {
			if t != nil {
				t.World(text)
				td = "world"
			}
			text = l.Key + ": " + text
		}
		vd = deliverVoice(v, l.Key, text, "context", nil)
	case Service:
		if t != nil {
			t.World(l.Text)
			td = "world"
		}
		vd = deliverVoice(v, l.Key, l.Text, "context", nil)
	case Note:
		text := l.Text
		if l.Domain == "tasks" { // her task's answer: for her voice, framed (her log and screens keep it as it is)
			text = TaskAnswer(text)
		}
		var note func(level, text string) error
		if kv, ok := v.(KeyedVoice); ok && l.Key != "" { // under its key: Withdraw takes it back
			note = func(level, text string) error { return kv.NoteKey(l.Key, level, text) }
		}
		vd = deliverVoice(v, l.Key, text, l.Level, note)
		p.unsaid(l, v == nil, strings.HasPrefix(vd, "note:"))
	}
	if p.Log != nil {
		p.Log(l, vd, td)
	}
}

// unsaid: a note with words, after her voice was given it: with no voice it is unsaid at once; taken as a note, it
// is unsaid if her mind is not reached when its time is over (a note taken as silent context was her level's
// choice: not unsaid).
func (p *Port) unsaid(l Line, noVoice, taken bool) {
	if p.Unsaid == nil || strings.TrimSpace(l.Words) == "" {
		return
	}
	if noVoice {
		p.Unsaid(l, NoVoice)
		return
	}
	if !taken || p.Reached == nil {
		return
	}
	within := p.Within
	if within <= 0 {
		within = Within
	}
	if strings.HasPrefix(strings.TrimSpace(l.Level), "urgent") {
		within /= 3
	}
	after := p.After
	if after == nil {
		after = func(d time.Duration, f func()) func() { t := time.AfterFunc(d, f); return func() { t.Stop() } }
	}
	if l.Key == "" {
		after(within, func() {
			if !p.Reached() {
				p.Unsaid(l, Unreached)
			}
		})
		return
	}
	w := &wait{}
	p.mu.Lock()
	if old := p.waiting[l.Key]; old != nil && old.stop != nil { // a newer note under the key: the older one's wait ends
		old.stop()
	}
	if p.waiting == nil {
		p.waiting = map[string]*wait{}
	}
	p.waiting[l.Key] = w
	p.mu.Unlock()
	stop := after(within, func() {
		p.mu.Lock()
		mine := p.waiting[l.Key] == w // not withdrawn, not replaced
		if mine {
			delete(p.waiting, l.Key)
		}
		p.mu.Unlock()
		if mine && !p.Reached() {
			p.Unsaid(l, Unreached)
		}
	})
	p.mu.Lock()
	w.stop = stop
	p.mu.Unlock()
}

// Say is something she is to say on her own (a ring, a late outcome, a surprise, what she keeps): text for her
// model, words the same for the person ("": nothing for them; the package's words on it).
func (p *Port) Say(domain, level, text, words string) {
	p.Deliver(Line{Source: Note, Domain: domain, Level: level, Text: text, Words: words})
}

// SayKey is Say under a key: Withdraw(key) takes it back (a question the person answered another way, or that lapsed:
// never said or known after; claudia's addendum 2: a held step's question reached her voice after it was answered).
func (p *Port) SayKey(domain, level, key, text, words string) {
	p.Deliver(Line{Source: Note, Domain: domain, Level: level, Key: key, Text: text, Words: words})
}

// Withdraw takes back what was said under key: the voice's note (KeyedVoice), and its silent line.
func (p *Port) Withdraw(key string) {
	if p == nil || key == "" {
		return
	}
	p.mu.Lock()
	if w := p.waiting[key]; w != nil { // taken back: it is not unsaid, it is no longer hers to say
		delete(p.waiting, key)
		if w.stop != nil {
			w.stop()
		}
	}
	p.mu.Unlock()
	if p.Withdrawn != nil {
		p.Withdrawn(key)
	}
	if p.Voice == nil {
		return
	}
	v := p.Voice()
	if v == nil {
		return
	}
	if kv, ok := v.(KeyedVoice); ok {
		kv.Withdraw(key)
	}
	v.Context(key, "") // a note the voice took as context instead
}

// TaskAnswer: her task's answer as her voice is given it, to say in her own words: each statement in it keeps whose
// it is, as the answer names it (the ontology tells a statement with its source: a story with its publisher, a mail
// with its sender, a document with its author; nina-controller, 2026-12-13: the task's "From BBC News: …" was said
// with no publisher). The same for every class.
func TaskAnswer(text string) string {
	return "Your task's answer: " + unmarked(text) + " (" + KeepSources + ")"
}

// unmarked: a task's answer without its markdown, for her voice (a reasoning model writes **names**, `addresses` and
// headings for a screen; her voice reads the marks as words or says them oddly): emphasis and code marks, heading
// hashes and list bullets at a line's start, and a link as its words. What is written stays: an address with an
// underscore or a star inside a word is not a mark (only a mark that opens and closes around text is taken).
func unmarked(s string) string {
	s = mdCode.ReplaceAllString(s, "$1")
	s = mdStrong.ReplaceAllString(s, "$2")
	s = mdEm.ReplaceAllString(s, "$1$2$3")
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdLead.ReplaceAllString(s, "")
	return s
}

var (
	mdCode   = regexp.MustCompile("`+([^`\n]+?)`+")
	mdStrong = regexp.MustCompile(`(\*\*|__)([^*_\n]+?)(\*\*|__)`)
	mdEm     = regexp.MustCompile(`(^|[\s(])\*([^*\s][^*\n]*?)\*([\s.,;:!?)]|$)`)
	mdLink   = regexp.MustCompile(`\[([^\]\n]+)\]\([^)\s]+\)`)
	mdLead   = regexp.MustCompile(`(?m)^[ \t]*(#{1,6}[ \t]+|[-*+][ \t]+)`)
)

// KeepSources is the framing's instruction to her voice.
const KeepSources = "Tell the person in your own words, and keep whose each thing is as the answer names it: " +
	"who published, sent, wrote or said it. Never drop a source the answer gives."

// deliverVoice: context, a note (context when the voice refuses it), or nothing; what was done. note: how the note is
// given (nil: the voice's Note).
func deliverVoice(v Voice, key, text, level string, note func(level, text string) error) string {
	if v == nil {
		return ""
	}
	if note == nil {
		note = v.Note
	}
	switch strings.TrimSpace(level) {
	case "drop":
		return "drop"
	case "", "context":
		v.Context(key, text)
		return "context"
	}
	if note(level, text) != nil {
		v.Context(key, text)
		return "context"
	}
	return "note:" + level
}
