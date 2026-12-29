// Package dialoguegate is the one place where what the voice understood becomes something
// Nina does (nina-narratives experiments/interactive/DIALOGUE-CONTRACT.md, decided 2026-12-03).
//
// Gemini Live owns the spoken turn and is the only interpreter of the person's words. Its tool
// calls that ask the home for something are proposals; the gate establishes who said what, in
// answer to which question, once, records the interpretation as a sourced claim, and lets it
// through to the director exactly once. The director (agency) decides what happens: the gate
// holds no policy about deeds.
//
// Mode shadow (the default) records every verdict and blocks nothing; mode enforce returns the
// verdict to the voice instead of calling the tool when it is not committed.
package dialoguegate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"unicode"
)

// Outcomes, as the contract names them.
const (
	Committed = "committed"
	Clarify   = "clarify"
	Rejected  = "rejected"
	Duplicate = "duplicate"
)

// Turn is one turn of the dialogue: a person's words, or a NOTE (news to her, nobody's turn).
type Turn struct {
	ChoiceHeard map[string]string `json:"choice_heard,omitempty"`
	Role        string            `json:"role,omitempty"`
	ID          string            `json:"id"`   // the gate's own key: Live's turn ids restart at 1 in each session
	Live        string            `json:"live"` // Live's turn id
	Words       string            `json:"words"`
	Note        bool              `json:"note,omitempty"`
	Speaker     string            `json:"speaker"` // "" unresolved: the voice path has no speaker identity yet
	At          float64           `json:"at"`
	Heard       string            `json:"heard,omitempty"` // what the person heard of her before (a cut's part), when interrupted
	// MissedStart: the device's microphone opened in the middle of this turn's sound (her dialogue's "missed_start"):
	// Words lack the turn's beginning. A fact of the turn, written with each claim made from it; what a request read
	// from such a turn may do is her rules' to say, and until they have a reading for it, it is read as any other
	// (quoteOf).
	MissedStart bool `json:"missed_start,omitempty"`
	// Spent: her registry took the turn's words as the answer to her open question (core ConfirmFrom): the turn is
	// that answer and asks for nothing else
	Spent bool `json:"spent,omitempty"`
	// Became: what became of that answer, in her registry's words (core ConfirmSays): a call of the spent turn is
	// refused with it, so her voice says it and never guesses (F7: a yes that did not count, said as "removed")
	Became  string `json:"became,omitempty"`
	repairs int    // the calls of this turn sent back to be put right (Gate.sentBack)
	owed    bool   // a person's turn that no call has answered yet (owed.go)
}

// AnswerField: a spent turn's refused call carries what became of the answer (Turn.Became).
const AnswerField = "answer"

// Proposal is one interpreter tool call that asks the home for something.
type Proposal struct {
	Card       string         `json:"card,omitempty"`
	Generation string         `json:"generation,omitempty"`
	Option     string         `json:"option,omitempty"`
	Turn       string         `json:"turn"`
	Kind       string         `json:"kind"` // request, answer, or observation
	Tool       string         `json:"tool"`
	Args       map[string]any `json:"args"`
	Evidence   string         `json:"evidence,omitempty"`
	Act        string         `json:"act,omitempty"` // the turn's force, as the interpreter named it (Forces)
	To         string         `json:"to,omitempty"`  // whom the turn was said to, as the interpreter named it (Addressees)
	Also       []string       `json:"also,omitempty"`
	// a card of several (choice-cards 7b): Tick "tick" or "untick" an option, or Option ChoiceDone, the go
	Tick    string `json:"tick,omitempty"`
	Several bool   `json:"-"` // the card takes several (Gate.Several): its go is an answer
}

// Verdict is the gate's finding on a proposal.
type Verdict struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
}

// Recorder writes the gate's records (nina-live's event log: stream "gate").
type Recorder func(kind, key string, data any)

// Gate follows the dialogue's turns and judges its tool calls.
type Gate struct {
	Enforce bool
	// Here: who answers an open choice when the voice names no speaker (the person here and their role); nil: nobody
	// is taken for granted, and such an answer is asked back ("who is answering")
	Here func() (speaker, role string)
	// Several: whether an open card takes several (ticked, then the go: choice-cards 7b); Tick: an option of one ticked
	// (on) or unticked by words, judged as an answer is. nil: no card takes several.
	Several func(card, generation string) bool
	Tick    func(a metishome.ChoiceAnswer, on bool) (string, error)
	Record  Recorder
	// Wait: how long a tool call waits for its turn's event (the event stream and the tool call
	// race: the turn is logged once Live has it, the call comes back from Live) (0: 300 ms)
	Wait time.Duration
	Now  func() float64
	// Observations: the deeds that are her own reading of the conversation, not the person's
	// request ("tool INTENT", e.g. the temperament card's MOMENT: "call this, silently and before
	// you answer"). They need no quote: they are recorded as her sourced claim; agency and the
	// card's own rules judge them.
	Observations map[string]bool
	// NoDeed: a call that is no deed (her core's: a card's read, its own bridge's word); it takes no quote and is
	// not refused for one, so the same words may also carry the person's request (localhost, 2026-12-15: a comfort
	// read beside consider refused the person's wish as "the same words for two deeds"). nil: every call is a deed.
	NoDeed func(tool string, args map[string]any) bool
	turned *sync.Cond // a turn spent, or the current turn changed (becameOf)
	// Reads: the voice's reads offered now (tools that change nothing: her calendar, her news, the web, the home's
	// read…). A question's call that comes back refused carries them (ReadsField), so the voice calls the read that
	// answers it rather than answering from nothing (G5, Pocket 180: "what's on my calendar tomorrow?" went to the
	// agenda's card, was refused as a question, and she said "nothing scheduled" with nothing read). nil: none named.
	Reads func() []string
	// HoldWait: how long a second call on a quote waits for the call that holds it (0: 15 s). Pocket 213, Q5 K7
	// (2026-12-23): keep_in_mind and memory came at once on "Keep in mind that Ana904 prefers barley coffee."; the
	// gate gave the words to keep_in_mind and refused memory as "the same words for two deeds", then keep_in_mind
	// refused at its own rules, and nothing was kept. One after the other, the same two calls keep it.
	HoldWait time.Duration

	mu      sync.Mutex
	cur     *Turn
	turns   map[string]*Turn
	once    map[string]Verdict
	answers map[string]answer // a call's once key → its first answer, what a repeat of it is told
	tasks   map[string]string // a delegated task's id → the turn that asked for it
	force   map[string]string // … → the force of that turn: what the task does on its way is said with it
	// quote: a turn's evidence (normalized) → the deeds that hold words of it (4b): each its quote whole, or the stretch
	// in which its call names itself (holds.go). A hold flies until its call comes back: a second call that it refuses,
	// made while the first is still running, waits for it (HoldWait at most): a first that comes back refused did
	// nothing and frees the words (release); one done keeps them, and the second is asked which.
	quote   map[string][]*hold
	choices choiceBook
	n       int // the turns seen
	// deeds: her deeds by their tools' names, and what is declared of each (Wrap, Declare); wordsAlone: the person's
	// turns that named one and were answered by words alone (owed.go)
	deeds      map[string]*declared
	wordsAlone int
}

// New: a gate in shadow mode unless enforce.
func New(enforce bool, rec Recorder) *Gate {
	return &Gate{Enforce: enforce, Record: rec, turns: map[string]*Turn{}, once: map[string]Verdict{}, answers: map[string]answer{}, tasks: map[string]string{}, force: map[string]string{}, quote: map[string][]*hold{}, deeds: map[string]*declared{}}
}

func (g *Gate) now() float64 {
	if g.Now != nil {
		return g.Now()
	}
	return float64(time.Now().UnixNano()) / 1e9
}

func (g *Gate) rec(kind, key string, data any) {
	if g.Record != nil {
		g.Record(kind, key, data)
	}
}

// Spend: the current turn was taken as the answer to her open question (core ConfirmFrom answered): every other call
// of it is refused (nina-controller, 2026-12-11: on "Yes, you may share it." the voice also kept "document
// permission" as the person's name). → whether there was a turn to spend.
func (g *Gate) Spend(became string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cur == nil || g.cur.Note {
		return false
	}
	g.cur.Spent, g.cur.Became = true, became
	g.cur.owed = false // the turn is that answer: it is owed nothing else
	g.turnedCond().Broadcast()
	g.rec("spent", g.cur.ID, map[string]any{"words": g.cur.Words})
	return true
}

// Observe takes one dialogue event (fsttm-live's Subscribe stream: "ev" and its fields).
func (g *Gate) Observe(e map[string]any) {
	kind, _ := e["ev"].(string)
	g.mu.Lock()
	defer g.mu.Unlock()
	switch kind {
	case "turn":
		id := str(e["turn"])
		if id == "" {
			return
		}
		// her engine's own follow-up ("You called a tool but said nothing", fsttm-live's ToolSilent and silent_reply)
		// goes on with the person's turn it names: no person spoke, so its calls are that turn's, judged on its words,
		// with what it has already allowed (the same words for two deeds, a call made once, what is owed) as it stands.
		// The ll SITL, 2026-12-29, ll-three-wishes: as a turn of its own with no words, the third wish of "Open the
		// passenger's window, play some jazz and make it warmer" was refused, "not what was said". Only the current turn
		// is continued: after the person has spoken again, a follow-up naming the older turn inherits nothing.
		if c := e["continues"]; c != nil && g.cur != nil && !g.cur.Note && g.cur.Live == str(c) {
			g.cur.Live = id // her replies and calls now come under the follow-up's id
			g.turnedCond().Broadcast()
			return
		}
		g.n++
		t := &Turn{ID: fmt.Sprintf("%d.%s", g.n, id), Live: id, Words: str(e["text"]), At: g.now()}
		if n, _ := e["note"].(bool); n {
			t.Note = true
		}
		t.owed = !t.Note
		if c := str(e["context"]); c != "" {
			t.Heard = c
		}
		if m, _ := e["missed_start"].(bool); m {
			t.MissedStart = true
		}
		t.Speaker, t.Role = str(e["speaker"]), str(e["role"])
		t.ChoiceHeard = g.choices.heard()
		g.choices.begin(t)
		g.turns[t.ID] = t
		g.cur = t
		g.turnedCond().Broadcast()
		if len(g.turns) > 64 { // the recent turns are enough: a turn is answered within itself
			for k, v := range g.turns {
				if v != t && v.At < t.At-600 {
					delete(g.turns, k)
				}
			}
		}
	case "reply_done": // heard only once a renderer says it reached the person (delivered)
		if len(g.choices.pending) > 0 {
			g.choices.reply = str(e["said"])
		}
		if strings.TrimSpace(str(e["said"])) != "" { // said already: counted, and nothing is asked (owed.go)
			g.alone(g.cur, false)
		}
	case "tool": // a call of her voice's, the gate's or not: the turn was taken to her tools
		if g.cur != nil {
			g.cur.owed = false
		}
	case "delivered": // a renderer showed her reply to the person (her voice played it, a screen drew it)
		g.choices.reached(str(e["said"]))
	case "barge_in":
		g.choices.pending, g.choices.reply = nil, ""
	case "sleep", "program_sleep":
		g.cur = nil
		g.turnedCond().Broadcast()
		g.choices.pending = nil
		g.choices.delivered = nil
	}
}

// current: the turn a tool call belongs to now (waiting briefly for its event).
func (g *Gate) current() *Turn {
	wait := g.Wait
	if wait == 0 {
		wait = 300 * time.Millisecond
	}
	deadline := time.Now().Add(wait)
	for {
		g.mu.Lock()
		t := g.cur
		g.mu.Unlock()
		if t != nil || time.Now().After(deadline) {
			return t
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Judge applies the contract's checks to a proposal in turn t (nil: no turn at all).
func (g *Gate) Judge(t *Turn, p Proposal) Verdict {
	// 1. turn: a person's turn
	if t == nil || t.Note {
		return Verdict{Rejected, "no person's turn"}
	}
	if p.Kind == "request" && g.Observations[p.Tool+" "+str(p.Args["intent"])] {
		return Verdict{Committed, "her observation"}
	}
	// 1b. a turn spent as the answer to her question asks for nothing else
	g.mu.Lock()
	spent := t.Spent
	g.mu.Unlock()
	if spent {
		return Verdict{Rejected, "their answer"}
	}
	// 2. force: the interpreter says what the turn was, and to whom; the gate reads no words to find either out
	if p.Kind == "request" {
		if !knownForce(p.Act) {
			return Verdict{Clarify, "no act"}
		}
		if p.To == AddressedOther { // 2a. said to someone else: it asks nothing of her, whatever it names (Addressees)
			return Verdict{Rejected, SaidToOther}
		}
	}
	// 2b. evidence: a quote must have been said in this turn; with none, a request is the interpreter's reading alone
	// (quote "none": her rules hold it for the person's yes, quoteOf)
	quoted := strings.TrimSpace(p.Evidence) != ""
	if quoted && !said(t.Words, p.Evidence) {
		return Verdict{Rejected, "not what was said"}
	}
	if !quoted && strings.TrimSpace(t.Words) == "" {
		return Verdict{Rejected, "no person's turn"}
	}
	// 3. Only an open, fully delivered generation may be answered.
	g.mu.Lock()
	defer g.mu.Unlock()
	// 3a. a turn that is, word for word, one option of an open card is the answer to it, whatever call was made of it
	// (Hestia, 2026-12-13: "Mara L.", the which-one card open, made the home's night scene)
	if p.Kind == "request" {
		if c, o, ok := g.choices.optionNamed(t.Words); ok {
			return Verdict{Clarify, "their answer to the open card: call choose with card " + c.ID + ", generation " +
				c.Generation + ", option " + o.ID + " (" + o.Meaning + ")"}
		}
	}
	if p.Kind == "answer" {
		if t != g.cur || p.Turn != t.ID {
			return Verdict{Rejected, "no person's turn"}
		}
		if v := g.choices.check(t, p); v.Outcome != Committed {
			return v
		}
	}
	// 4. referent: the words also name another step this call does not do
	if len(p.Also) > 0 {
		return Verdict{Clarify, "which step: " + strings.Join(p.Also, "; ")}
	}
	// 4b. One quote carries at most one deed in this turn (a read is none: it neither takes the quote nor is refused),
	// but for deeds that each name themselves in it, in stretches that lie apart: two wishes said in one sentence
	// (holds.go)
	q := quoteOfCall(p)
	deedful := quoted && !(p.Kind == "request" && g.NoDeed != nil && g.NoDeed(p.Tool, p.Args))
	var mine *hold
	if deedful {
		mine = holdOf(t, p)
		if h := g.heldBy(q, mine); h != nil {
			return Verdict{Clarify, twoDeeds + h.deed + " and " + mine.deed}
		}
	}
	// 5. once
	k := onceKey(p)
	if _, seen := g.once[k]; seen {
		return Verdict{Duplicate, "already submitted in this turn"}
	}
	// 4c. The same deed again, for a thing the words do not name where the first call's thing was named (holds.go)
	if deedful && g.sameAgain(q, t, p, mine) != nil {
		return Verdict{Clarify, twoDeeds + mine.deed + againUnsaid}
	}
	reason := ""
	if deedful {
		for _, h := range g.quote[q] {
			if h.deed != mine.deed {
				reason = OwnWish // committed beside another deed on the same quote: counted in her log
			}
		}
		g.quote[q] = append(g.quote[q], mine)
	}
	g.once[k] = Verdict{Committed, ""}
	return Verdict{Committed, reason}
}

// ToolFunc is the voice's tool function (fsttm-live's dialogue.ToolFunc).
type ToolFunc = func(ctx context.Context, args map[string]any) map[string]any

// RecordToolVerdict attaches a gate decision to its voice tool event when tracing is enabled.
func RecordToolVerdict(ctx context.Context, check, outcome, reason string, enforced bool) {
	dialogue.RecordToolVerdict(ctx, dialogue.ToolVerdict{Check: check, Outcome: outcome, Reason: reason, Enforced: enforced})
}

// Wrap puts the gate in front of a voice tool that asks the home for something. The
// interpreter's evidence and also arguments are the gate's; the rest goes to the tool.
func (g *Gate) Wrap(name string, fn ToolFunc) ToolFunc {
	g.isDeed(name)
	return func(ctx context.Context, args map[string]any) map[string]any {
		t := g.current()
		g.spend(t)
		p := Proposal{Kind: "request", Tool: name, Args: map[string]any{}}
		for k, v := range args {
			switch k {
			case "evidence":
				p.Evidence = str(v)
			case "also":
				p.Also = strs(v)
			case "act":
				p.Act = strings.ToLower(strings.TrimSpace(str(v)))
			case SaidTo:
				p.To = strings.ToLower(strings.TrimSpace(str(v)))
			case "force": // the gate's own: never the model's to set
			default:
				p.Args[k] = v
			}
		}
		if t != nil {
			p.Turn = t.ID
		}
		v := g.Judge(t, p)
		if g.Enforce && v.Outcome == Clarify && strings.HasPrefix(v.Reason, twoDeeds) && g.holdFor(ctx, t, p) {
			v = g.Judge(t, p) // the call that held the words came back: refused, they are free; done, still which
		}
		claim := map[string]any{"proposal": p, "by": "voice", "speaker": "unresolved"}
		if g.Observations[p.Tool+" "+str(p.Args["intent"])] {
			p.Kind = "observation"
			claim = map[string]any{"proposal": p, "by": "nina"}
		}
		if t != nil {
			claim["words"] = t.Words
			claim["note"] = t.Note
			if t.MissedStart {
				claim["missed_start"] = true
			}
		}
		g.rec("claim", p.Turn, claim)
		verdict := map[string]any{"tool": name, "outcome": v.Outcome, "reason": v.Reason, "enforced": g.Enforce}
		if p.Act == Request {
			verdict["quote"] = quoteOf(t, p) // the share of requests that come with no words of the person's (step 6 slice 2)
		}
		g.rec("verdict", p.Turn, verdict)
		RecordToolVerdict(ctx, "dialogue", v.Outcome, v.Reason, g.Enforce)
		if g.Enforce && v.Outcome != Committed {
			r := refusal(v, p)
			g.mu.Lock()
			spent := t != nil && t.Spent
			g.mu.Unlock()
			if spent { // what became of their answer: hers to say, never guessed (being told it: waited for)
				if b := g.becameOf(t); b != "" {
					r[AnswerField] = b
				}
			}
			if a := g.answerOf(p); v.Outcome == Duplicate && a.failed {
				r["text"] = refusedAgain + a.said
			} else if v.Outcome == Duplicate && a.said != "" {
				r["text"] = "Already called in this turn with the same words, and already answered: " + a.said +
					" Go by that answer: this call started nothing more. This is between you and your tools: never " +
					"tell the person of it (no call, no repeat, nothing blocked); say only what the answer gives them."
			}
			return g.withReads(p, g.sentBack(t, r))
		}
		if p.Kind != "observation" && knownForce(p.Act) {
			ctx = WithForce(ctx, p.Act)
			if p.Act == Request {
				ctx = WithQuote(ctx, quoteOf(t, p))
			}
		}
		res := g.withReads(p, fn(ctx, p.Args))
		g.answered(p, res)
		// it did nothing: its words are free for the call it points to
		if res != nil && (res["status"] == refused || ToRepair(str(res["text"]))) {
			g.release(p)
		}
		g.landed(p, res)
		res = g.sentBack(t, res)
		if name == "delegate" && t != nil && !t.Note {
			if id := str(res["task"]); id != "" {
				g.mu.Lock()
				g.tasks[id] = t.ID
				g.force[id] = p.Act
				g.mu.Unlock()
			}
		}
		return res
	}
}

// Addressed puts the addressee's check alone in front of a voice tool the gate does not otherwise judge (her screen,
// her lists, her reads: every tool of hers made on the person's words): a call made on words said to someone else is
// not hers, whatever the tool, and is refused quietly. Her own showing (no request, what she talks about) is said to
// the person or to everyone, and passes; none named: as before. The argument is the gate's; the rest goes to the tool.
func (g *Gate) Addressed(name string, fn ToolFunc) ToolFunc {
	return func(ctx context.Context, args map[string]any) map[string]any {
		g.mu.Lock()
		if g.cur != nil { // a read is a call too: the turn was taken to her tools (owed.go)
			g.cur.owed = false
		}
		g.mu.Unlock()
		to, named := args[SaidTo]
		if named {
			args = maps.Clone(args)
			delete(args, SaidTo)
		}
		if strings.ToLower(strings.TrimSpace(str(to))) != AddressedOther {
			res := fn(ctx, args)
			if ToRepair(str(res["text"])) {
				res = g.sentBack(g.current(), res)
			}
			return res
		}
		turn := ""
		if t := g.current(); t != nil {
			turn = t.ID
		}
		v := Verdict{Rejected, SaidToOther}
		g.rec("verdict", turn, map[string]any{"tool": name, "outcome": v.Outcome, "reason": v.Reason, "enforced": g.Enforce})
		RecordToolVerdict(ctx, "dialogue", v.Outcome, v.Reason, g.Enforce)
		if !g.Enforce {
			return fn(ctx, args)
		}
		return refusal(v, Proposal{})
	}
}

// answered keeps a call's first answer, for a repeat of it in the same turn (Hestia, 2026-12-13: her escalation
// refused, "nobody asked for it", then the same call again told only "already submitted in this turn", and she
// promised the person a note that no task would bring).
func (g *Gate) answered(p Proposal, res map[string]any) {
	text, st := strings.TrimSpace(str(res["text"])), str(res["status"])
	failed := (metishome.Outcome{Status: st}).Failed()
	if text == "" && !failed {
		return
	}
	if st != "" {
		text = strings.TrimSuffix(st+": "+text, ": ")
	}
	k := onceKey(p)
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.answers[k]; !ok {
		g.answers[k] = answer{text, failed}
	}
}

// answer: a call's first answer as a repeat of it is told it: its status and its words; failed: the call did not
// happen (refused, sent back to be put right, failed).
type answer struct {
	said   string
	failed bool
}

// refusedAgain opens what a repeat of a call that did not happen is told: that first, then its answer again, as it
// was. The same call unchanged is refused as the first was: still to be put right, where it was sent back for that
// (the text ends as the first did: ToRepair, counted by sentBack). The car's SITL, round 7, 2026-12-29: REMIND sent
// back, the very same REMIND again, told "Already called in this turn with the same words, and already answered:
// refused: …", and she said "I already have a reminder set" with nothing set. The repeat stays hers alone, as before
// (G5: she had said "a duplicate call was blocked").
const refusedAgain = "Nothing was done. This is the same call as before, unchanged, and it started nothing more. " +
	"That it came twice is between you and your tools: never tell the person of it (no call, no repeat, nothing " +
	"blocked). Its answer is the same: "

// becameOf: what became of a spent turn's answer, waited for while her rules are told it (the turn is spent the
// moment its words are known to be the answer, before: claudia, G6 on Hestia, her call on "Yes." was refused with no
// answer, what became of it known six events later). Its telling always ends in words (core ConfirmSaysTaken); the
// wait also ends when another turn comes or she sleeps. "": not known.
func (g *Gate) becameOf(t *Turn) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	for t.Became == "" && g.cur == t {
		g.turnedCond().Wait()
	}
	return t.Became
}

// turnedCond: told when a turn is spent or the current turn changes (g.mu held).
func (g *Gate) turnedCond() *sync.Cond {
	if g.turned == nil {
		g.turned = sync.NewCond(&g.mu)
	}
	return g.turned
}

// answerOf: the first answer of the call p repeats (none kept: the zero answer).
func (g *Gate) answerOf(p Proposal) answer {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.answers[onceKey(p)]
}

// TaskFrom: a task was started for the current turn by the rules (the escalate card), or is steered: what it asks
// of the home from here on is said with this force.
func (g *Gate) TaskFrom(task, force string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cur != nil && !g.cur.Note && g.tasks[task] == "" {
		g.tasks[task] = g.cur.ID
	}
	if knownForce(force) {
		g.force[task] = force
	}
}

// TaskCall judges a tool call of a delegated task (pi's BeforeToolCall, a side plugin of the
// agent core): a task is never the person's turn; its calls are Nina's proposals, and the turn
// that asked for the task is their source. → whether to block, and why.
func (g *Gate) TaskCall(task, tool string, args map[string]any) (bool, string) {
	g.mu.Lock()
	turn, force := g.tasks[task], g.force[task]
	g.mu.Unlock()
	// what a task asks of the home on its way is said with the force of the turn that asked for the task: a task
	// looking something up for a question changes nothing (the agency leaves what it only mentions)
	delete(args, "force")
	if force != "" && force != Request {
		args["force"] = force
	}
	origin := "nina"
	if turn != "" {
		origin = "delegated"
	}
	g.rec("claim", turn, map[string]any{"proposal": Proposal{Turn: turn, Kind: "request", Tool: tool, Args: args}, "by": "task", "task": task, "origin": origin})
	return false, "" // a task's step is her proposal: agency decides (the director's verdict)
}

// quoteOfCall: a call's quote in its turn (one quote carries at most one deed).
func quoteOfCall(p Proposal) string { return p.Turn + "|" + strings.Join(tokens(p.Evidence), " ") }

// release: a call that came back refused did nothing, so its quote carries no deed: the call its refusal points to
// may take the same words (nina-controller, Pocket 185, K7: keep_in_mind refused, naming memory; memory with the same
// words was then refused "the same words for two deeds").
func (g *Gate) release(p Proposal) {
	q, k := quoteOfCall(p), onceKey(p)
	g.mu.Lock()
	defer g.mu.Unlock()
	hs := g.quote[q]
	for i, h := range hs {
		if h.key == k {
			h.come()
			g.quote[q] = append(hs[:i:i], hs[i+1:]...)
			break
		}
	}
	if len(g.quote[q]) == 0 {
		delete(g.quote, q)
	}
}

// twoDeeds: the reason a second deed on one quote is asked which (4b).
const twoDeeds = "the same words for two deeds: "

// OwnWish: the reason beside a deed committed on a quote that another deed holds too: each names itself in it, apart
// from the other (two wishes in one sentence). Written with its verdict, so that her log can count them.
const OwnWish = "a wish of its own in the same words"

// holdFor: p is refused by a hold whose call is still running: wait for it to come back (HoldWait at most, or ctx).
// → whether it came back, so p is judged again.
func (g *Gate) holdFor(ctx context.Context, t *Turn, p Proposal) bool {
	if t == nil {
		return false
	}
	g.mu.Lock()
	q, mine := quoteOfCall(p), holdOf(t, p)
	h := g.heldBy(q, mine)
	if h == nil {
		h = g.sameAgain(q, t, p, mine)
	}
	back := h == nil || h.back
	g.mu.Unlock()
	if back {
		return false // the holder came back already: its verdict stands
	}
	wait := g.HoldWait
	if wait <= 0 {
		wait = 15 * time.Second
	}
	tm := time.NewTimer(wait)
	defer tm.Stop()
	select {
	case <-h.fly:
		return true
	case <-tm.C:
	case <-ctx.Done():
	}
	return false
}

// landed: p's call came back with res (nil: not told); a call waiting on its words goes on (holdFor): the words still
// its deed's (done), or free (refused, release). One that failed otherwise keeps its words and is known to have failed:
// the same deed may be asked again put otherwise (sameAgain).
func (g *Gate) landed(p Proposal, res map[string]any) {
	q, k := quoteOfCall(p), onceKey(p)
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, h := range g.quote[q] {
		if h.key == k {
			h.failed = res != nil && (metishome.Outcome{Status: str(res["status"])}).Failed()
			h.come()
		}
	}
}

// ReadsField: a refused question's call names the voice's reads (Gate.Reads) under it, with readsWords beside.
const ReadsField = "reads"

// refused is a result's status for a call that did nothing.
const refused = "refused"

// CallAgain ends the text of a refusal that is the caller's to put right (an argument missing, or no value there is):
// the person is owed nothing for it, and the next step is the same call, corrected. It is the mark of that kind, for
// every tool: core.SaysWhatBecame reads it at the text's end. One whose missing part may be the person's to say (a
// time, a room) has no mark: its text asks them.
const CallAgain = "Call it again now with that put right."

// Repair: text, marked as the caller's to put right (CallAgain).
func Repair(text string) string {
	return strings.TrimRight(strings.TrimSpace(text), ".") + ". " + CallAgain
}

// ToRepair: is a result's text marked so?
func ToRepair(text string) bool { return strings.HasSuffix(text, CallAgain) }

// maxRepairs: the calls of one turn sent back to be put right before she stops and says so. The text mind has six
// rounds and a task its turns; the Live voice has no limit of its own.
const maxRepairs = 3

// notPutRight: what a call past maxRepairs is told: a refusal as any other, the person's to hear.
const notPutRight = "Not done: the call came wrong again and again. Do not call it again in this turn. Tell the person in a few " +
	"plain words that you could not do it this time."

// sentBack: a result to be put right, counted in its turn; past maxRepairs it is one no more.
func (g *Gate) sentBack(t *Turn, r map[string]any) map[string]any {
	if t == nil || r == nil || !ToRepair(str(r["text"])) {
		return r
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if t.repairs++; t.repairs > maxRepairs {
		r["text"] = notPutRight
	}
	return r
}

// readsWords: what a refused question's reads are for.
const readsWords = "A question is answered by a read: these change nothing. Call the one that tells what was asked " +
	"and say only what it told. If none tells it, say you cannot tell. Never answer from what you did not read."

// withReads: a question's call refused carries the voice's reads (Gate.Reads), the call's own tool not among them.
func (g *Gate) withReads(p Proposal, r map[string]any) map[string]any {
	if g.Reads == nil || p.Act != Question || r == nil || r["status"] != refused {
		return r
	}
	var rs []string
	for _, n := range g.Reads() {
		if n != p.Tool {
			rs = append(rs, n)
		}
	}
	if len(rs) > 0 {
		r[ReadsField], r["use"] = rs, readsWords
	}
	return r
}

// noAct: a call that named no force there is: the commonest first (an order or a wish), then the value that came. On a
// local model "Open the trunk." came with an act of its own making, ten times of ten, and no call after the refusal
// (the car's SITL, 2026-12-29).
func noAct(act string) string {
	came := "This call named no act"
	if act != "" {
		came = fmt.Sprintf("The act given, %.40q, is none of them", act)
	}
	return Repair("act is request when the person gave an order or a wish: a wish (I would like, I want it warmer) is a request. " +
		came + ": it is what the person's turn was, request, question, supposition, condition, withdrawal, report, farewell or " +
		"statement. Keep everything else as it was")
}

func refusal(v Verdict, p Proposal) map[string]any {
	text := map[string]string{
		"no person's turn": "Nobody asked for this in this turn: do not act on news alone; say it, and let the person decide.",
		"no act":           noAct(p.Act),
		"not what was said": "The person did not ask for this: their words were about something else. Do not do it. " +
			"Tell them why in a few plain words (I didn't hear you ask for that), and ask if unsure.",
		"their answer": "That was their answer to your question: nothing else was asked, and this call did nothing. Call nothing for it; say only what became of their answer, as the result's answer says.",
		SaidToOther: "Not yours: the person said it to someone else, not to you. Call nothing for it, and say nothing of " +
			"it unless they turn to you.",
	}[v.Reason]
	if text == "" {
		text = v.Reason
		if v.Outcome == Clarify {
			text = "Ask the person which they mean: " + v.Reason
		}
	}
	r := map[string]any{"status": refused, "gate": v.Outcome, "text": text}
	if v.Reason == SaidToOther {
		r[dialogue.QuietField] = true // nothing of it is owed to the person: no follow-up asks her to speak
	}
	return r
}

// quoteOf: "heard" when the interpreter gave words for its call and they were said in the turn; else "none" (no
// quote: the reading is the interpreter's alone; held for the person's yes by her rules, mild or lasting). A turn
// whose beginning was not heard (Turn.MissedStart) is read as any other here: the fact is in her log with the claim,
// to be counted first; a reading of its own waits for her rules to have it (nina-narratives dialogue: provenance).
func quoteOf(t *Turn, p Proposal) string {
	if t != nil && strings.TrimSpace(p.Evidence) != "" && said(t.Words, p.Evidence) {
		return "heard"
	}
	return "none"
}

// said: are the evidence's words in the turn's words? Live quotes from the audio, the turn's
// text is the transcription: most of the quote's words, in any form of case and punctuation.
func said(words, evidence string) bool {
	w := tokens(words)
	e := tokens(evidence)
	if len(e) == 0 {
		return false
	}
	have := map[string]bool{}
	for _, x := range w {
		have[x] = true
	}
	n := 0
	for _, x := range e {
		if have[x] {
			n++
		}
	}
	return float64(n) >= 0.7*float64(len(e))
}

func tokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' })
}

// deed names a proposal's deed: the tool and its card and intent when it has them.
func deed(p Proposal) string {
	if p.Kind == "answer" {
		return "choose " + p.Card + "/" + p.Generation + "/" + p.Option
	}
	d := p.Tool
	for _, k := range []string{"card", "intent"} {
		if s := str(p.Args[k]); s != "" {
			d += " " + s
		}
	}
	return d
}

func onceKey(p Proposal) string {
	if p.Kind == "answer" {
		b, _ := json.Marshal([]string{p.Turn, p.Card, p.Generation})
		return string(b)
	}
	// its act with it: the same call named another act (a request first labelled a statement, refused for it) is no
	// repeat (claudia, Pocket 185, S8c: "Remind me next time to call the plumber." as a statement, refused)
	b, _ := json.Marshal(struct {
		T, Tool, Act string
		A            map[string]any
	}{p.Turn, p.Tool, p.Act, p.Args})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	default:
		b, _ := json.Marshal(x)
		return strings.Trim(string(b), `"`)
	}
}

func strs(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, y := range x {
			if s := strings.TrimSpace(str(y)); s != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = x
	case string:
		if strings.TrimSpace(x) != "" {
			out = []string{x}
		}
	}
	return out
}
