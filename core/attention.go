package core

// A touch on her cards (the maintainer, 2026-12-13, docs/design/card-gestures.md, case C): a person touching a thing on
// one of her screens, asking for nothing, has put it before them. It is a turn without words: it never passes her voice
// model or the conversation. The card sends the item's reference, never its text, and her host reads the entry again
// from whoever provides it (a card is a plugin's web code: its words can be stale or wrong). What is touched is then:
//   - kept in her semantic world as what is before them (who touched it, until when: World.Tell, as a statement
//     lifted from a turn is), and in her log (stream "gesture");
//   - her voice's silent context (keyed "pointing"): the entry, its addresses and its id, so that what the person says
//     next ("send her the message", "invite him") is about that entry and names its id, not a name heard again. She says
//     nothing by it: a touched contact is silent (the maintainer: "no need to ask aloud for the contacts").
// It allows nothing and does nothing: a message goes only by the person's request and, where her rules ask, their yes.
// One at a time: a newer touch replaces it; ten minutes end it. Whether it is told of, and what words with no thing
// in them mean, are her rules' (nina-narratives ontology/attention), fed by the host once they are composed.

import (
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// Item is what a card marks as a thing: whose skill, which class, the provider's id, and which part of it was touched
// (a person's mail or WhatsApp).
type Item struct {
	Skill string `json:"skill"`
	Class string `json:"class"`
	ID    string `json:"id"`
	Part  string `json:"part,omitempty"`
}

// Entry is an item as its provider reads it now: what she knows it by.
type Entry struct {
	Item
	Name  string // "Erin Cooper"
	Words string // all she is to know of it: "Erin Cooper: WhatsApp …1234 (in Choir), send with to: wa-1a2b"
	// Address: what a deed names it by, as the part touched says (a mail address in full; a WhatsApp entry's id; a
	// room's name; a timer's number): what her host fills a task's "it" with. Never shown on her screens.
	Address string
	// Reach: what part of it Address is, as its reader says (a contact's "mail" address or "whatsapp" entry): which of
	// her skills' deeds can reach it (app/ontology.yaml reaches). "" unknown.
	Reach string
	// There: whether it is still there, asked of whoever made the entry (a timer: still set). nil: its provider is
	// read again (Cfg.ReadItem); one that cannot tell keeps it (adhoc-to-rules T6).
	There func() bool
}

// ErrGone: what a provider says of an item it no longer has (a contact deleted, a room her model knows nothing of): a
// touch on it ends. Any other error is a provider that cannot tell now.
var ErrGone = errors.New("no longer there")

// stillThere: whether what is before them is still there, as its provider says (adhoc-to-rules T6: no skill named).
func (k *Core) stillThere(e Entry) bool {
	if e.There != nil {
		return e.There()
	}
	if k.Cfg.ReadItem == nil || e.Skill == "" || e.ID == "" {
		return true
	}
	// bounded: a provider that does not answer in time cannot tell, and keeps it (an alarm's ring is not held up
	// behind a contacts call that hangs: claudia, step 7's review)
	ctx, cancel := context.WithTimeout(context.Background(), stillThereFor)
	defer cancel()
	gone := make(chan bool, 1)
	go func() {
		_, err := k.Cfg.ReadItem(ctx, e.Item)
		gone <- errors.Is(err, ErrGone)
	}()
	select {
	case g := <-gone:
		return !g
	case <-ctx.Done():
		return true
	}
}

// stillThereFor: how long a provider is given to say whether a thing is still there.
var stillThereFor = 2 * time.Second

// pointingFor: how long a touched thing stays before them with nothing else touched (seconds); Attention, the world's
// entry for what is before them.
const (
	pointingFor = 600.0
	Attention   = "attention"
)

type pointing struct {
	mu    sync.Mutex
	n     int
	entry *Entry
	at    float64 // when it was drawn
	how   string  // how it was drawn (touched, rang, shown)
	via   string
	until float64
	told  map[string]float64 // id → when she last told of it (anew: not a moment ago)
	// beside: what waits beside what is before them (the rules' beside, and what a press or a page took the place of),
	// the newest last: the first of them that is still there comes back when what is before them is over (Over)
	beside []waiting
	// drawing: one thing is drawn at a time while a press or a page is weighed (decided)
	drawing sync.Mutex
	decided atomic.Pointer[string]
}

// waiting is a thing that waits beside, as it was drawn.
type waiting struct {
	entry     Entry
	how, via  string
	at, until float64
}

// besideMost: how many things wait beside at most; the oldest is let go.
const besideMost = 4

// Point: a person at one of her screens touched an item (via: where the touch came from, ViaRoom for her screens). →
// the entry as read again, or why nothing was put before them.
func (k *Core) Point(ctx context.Context, it Item, via string) (Entry, error) {
	e, err := k.readAgain(ctx, it, via)
	if err != nil {
		return Entry{}, err
	}
	// awake first: what her rules tell of it is said to her awake, not dropped as said to her asleep
	if k.Cfg.Heed != nil {
		k.Cfg.Heed()
	}
	k.attendTo(e, "touched", via)
	return e, nil
}

// readAgain: the item as its provider has it now, and never as a card said it.
func (k *Core) readAgain(ctx context.Context, it Item, via string) (Entry, error) {
	if it.Skill == "tasks" && it.Class == "task" && it.ID != "" && k.Tasks != nil {
		live := func() bool { id, _ := k.Tasks.Target(it.ID, ""); return id == it.ID }
		if !live() {
			return Entry{}, ErrGone
		}
		return Entry{Item: it, Name: it.ID, Words: "The running task " + it.ID, There: live}, nil
	}
	if k.Cfg.ReadItem == nil {
		return Entry{}, fmt.Errorf("nothing here reads what was touched")
	}
	if it.Skill == "" || it.Class == "" || it.ID == "" {
		return Entry{}, fmt.Errorf("an item is its skill, class and id")
	}
	e, err := k.Cfg.ReadItem(ctx, it)
	if err != nil {
		k.gestureLog("unread", it, via, err.Error())
		return Entry{}, err
	}
	e.Item = it // what was touched, whatever the reader filled in
	return e, nil
}

// Press: a person pressed an ACTION of an item (an intent: an action on a subject, in one press). The press names its
// subject, so nothing before them may take its place: it is touched, and in the contest with what was before them its
// weight is all (w_attend is a weighted draw: no weight under that makes it certain). What it takes the place of
// waits beside, a ringing timer too, and comes back when the pressed thing is over. The deed itself is the caller's:
// it is not bare (ItFor is not asked), and what it may do is her rules' and her gate's as for any request.
func (k *Core) Press(ctx context.Context, it Item, via string) (Entry, error) {
	e, err := k.readAgain(ctx, it, via)
	if err != nil {
		return Entry{}, err
	}
	if !k.attendSurely(e, "touched", via) {
		return Entry{}, fmt.Errorf("her rules did not put it before them")
	}
	return e, nil
}

// Shown: a page a person opened stands in front of them, showing this item: it is what is before them for as long as
// the page is there (Over ends it), with no word of hers. It takes the place of what they touched, or saw, before;
// what rang by itself is weighed against it as ever.
func (k *Core) Shown(ctx context.Context, it Item, via string) (Entry, error) {
	e, err := k.readAgain(ctx, it, via)
	if err != nil {
		return Entry{}, err
	}
	k.endGone()
	k.pointing.mu.Lock()
	rang := k.pointing.entry != nil && k.pointing.how == "rang" && k.Cfg.Now() <= k.pointing.until
	k.pointing.mu.Unlock()
	if rang {
		k.attendTo(e, "shown", via)
	} else {
		k.attendSurely(e, "shown", via)
	}
	return e, nil
}

// Over: whatever of this skill is before them, or waits beside, is over (its page was closed; what was asked of it is
// done). What waited beside comes back, if it is still there and its time is not over.
func (k *Core) Over(skill string) {
	k.pointing.mu.Lock()
	k.pointing.beside = slices.DeleteFunc(k.pointing.beside, func(w waiting) bool { return w.entry.Skill == skill })
	mine := k.pointing.entry != nil && k.pointing.entry.Skill == skill
	n := k.pointing.n
	k.pointing.mu.Unlock()
	if mine {
		k.endPointing(n)
		k.comeBack()
	}
}

// comeBack: with nothing before them, the newest of what waits beside is before them again, as it was drawn.
func (k *Core) comeBack() {
	for {
		k.pointing.mu.Lock()
		last := len(k.pointing.beside) - 1
		if k.pointing.entry != nil || last < 0 {
			k.pointing.mu.Unlock()
			return
		}
		w := k.pointing.beside[last]
		k.pointing.beside = k.pointing.beside[:last]
		k.pointing.mu.Unlock()
		if k.Cfg.Now() > w.until || !k.stillThere(w.entry) {
			continue
		}
		k.gestureLog("back", w.entry.Item, w.via, w.how)
		if k.attend(w.entry, w.how, w.via, false) && w.how != "shown" { // since when: as it was
			k.pointing.mu.Lock()
			if e := k.pointing.entry; e != nil && e.Item == w.entry.Item {
				k.pointing.at, k.pointing.until = w.at, w.until
			}
			k.pointing.mu.Unlock()
		}
		return
	}
}

// wait keeps a thing beside, with mu held: one of the same item and draw is that one, anew.
func (p *pointing) wait(w waiting) {
	p.beside = slices.DeleteFunc(p.beside, func(o waiting) bool { return o.entry.Item == w.entry.Item && o.how == w.how })
	if p.beside = append(p.beside, w); len(p.beside) > besideMost {
		p.beside = p.beside[1:]
	}
}

// attendSurely: attendTo with the weight of the thing drawn 1 and of every other 0, for this one contest.
func (k *Core) attendSurely(e Entry, how, via string) bool {
	k.pointing.drawing.Lock()
	defer k.pointing.drawing.Unlock()
	key := e.Class + " " + how
	k.pointing.decided.Store(&key)
	defer k.pointing.decided.Store(nil)
	return k.attendTo(e, how, via)
}

// attendTo: a thing drawn to their attention (how: touched, rang; via: by whom or what), as her rules say: before
// them now (false: it waits beside what is), the voice's and her task's context, and told of when it has levels.
func (k *Core) attendTo(e Entry, how, via string) bool { return k.attend(e, how, via, true) }

// attend is attendTo; mayTell false: a thing that comes back is not told of again.
func (k *Core) attend(e Entry, how, via string, mayTell bool) bool {
	k.endGone()
	it := e.Item
	now := k.Cfg.Now()
	until := now + pointingFor
	if how == "shown" { // a page is before them for as long as it is in front (Over)
		until = math.Inf(1)
	}
	attend, tell := k.drawnTo(e, how)
	tell = tell && mayTell
	if !attend { // her rules keep what is before them (what rang): this one waits beside it
		k.gestureLog("beside", it, via, e.Name)
		k.pointing.mu.Lock()
		k.pointing.wait(waiting{e, how, via, now, until})
		k.pointing.mu.Unlock()
		return false
	}
	k.pointing.mu.Lock()
	k.pointing.n++
	n := k.pointing.n
	if p := k.pointing.entry; p != nil && now <= k.pointing.until && (p.Item != it || k.pointing.how != how) {
		k.pointing.wait(waiting{*p, k.pointing.how, k.pointing.via, k.pointing.at, k.pointing.until})
	}
	k.pointing.entry, k.pointing.at, k.pointing.how, k.pointing.via, k.pointing.until = &e, now, how, via, until
	k.pointing.mu.Unlock()
	if k.World != nil {
		ev := sw.Event{At: now, Kind: "tell", Person: drawer(how, via), ID: Attention, Var: "before",
			Value: it.Class + " " + it.Skill + ":" + it.ID, Until: now + pointingFor} // a page's too: her world forgets, her host does not
		if _, err := k.World.Apply(ev); err != nil && k.Log != nil {
			k.Log.Diagnostic(now, "core", "attention: what was touched", err.Error())
		}
	}
	if v := k.Voice(); v != nil {
		v.Context("pointing", pointingLine(e, how, tell))
	}
	k.gestureLog("pointed", it, via, e.Name)
	if tell { // a thing with levels of its own: how it is, and whether that is right (ontology/attention tell)
		k.pointing.mu.Lock()
		if k.pointing.told == nil {
			k.pointing.told = map[string]float64{}
		}
		k.pointing.told[it.ID] = now
		k.pointing.mu.Unlock()
		if k.View != nil {
			// important: the person asked by their touch, so it is not hers to bring up by herself, which her
			// narration level filters (Hestia, 2026-12-14: at "important", an info note was dropped). Quiet is
			// her rules' to weigh: while it is asked, they say say_later and nothing is told here.
			k.View.Say("attention", "important", tellOfLine(e), onHerScreens) // what they touched shows how it is
		}
		k.gestureLog("told", it, via, e.Name)
	}
	if how != "shown" {
		time.AfterFunc(time.Duration(pointingFor)*time.Second, func() {
			if k.endPointing(n) {
				k.comeBack()
			}
		})
	}
	return true
}

// drawer: who drew the attention, for her world's entry.
func drawer(how, via string) string {
	if how == "touched" {
		return "a person at her screen (" + via + ")"
	}
	return via
}

// drawnTo: her rules asked what becomes of a thing drawn to their attention (ontology/attention): whether it is before
// them now (attend; false: it waits beside what is), and whether she tells how it is (tell_of, said now: agency tell_now;
// quiet asked keeps it for later, and later is not built: it is then not said). The readings are her host's: what is
// before them now and how it was drawn, and whether she told of this one a moment ago. With no rules that know
// attention (an image without the member) it is before them, and nothing is said.
func (k *Core) drawnTo(e Entry, how string) (attend, tell bool) {
	K := e.Class
	if k.gate == nil || !k.knows("drawn(") || !k.gate.L.T.Classes[K] || !atomName(K) {
		return true, false
	}
	now := k.Cfg.Now()
	atoms := []string{fmt.Sprintf("drawn(%s,%s)", K, how)}
	k.pointing.mu.Lock()
	if p := k.pointing.entry; p != nil && now <= k.pointing.until && k.gate.L.T.Classes[p.Class] && atomName(p.Class) {
		atoms = append(atoms, fmt.Sprintf("attending(%s)", p.Class), fmt.Sprintf("held_by(%s)", heldBy(k.pointing.how)))
	} else {
		atoms = append(atoms, "unattended")
	}
	if at, ok := k.pointing.told[e.ID]; !ok || now-at > pointingFor {
		atoms = append(atoms, fmt.Sprintf("anew(%s)", K))
	}
	k.pointing.mu.Unlock()
	out, err := k.tellHeld(k.gate, atoms...)
	if err != nil {
		if k.Log != nil {
			k.Log.Diagnostic(now, "core", "attention: her rules on a touch", err.Error())
		}
		return true, false
	}
	k.gestureLog("rules", e.Item, "", strings.Join(out, " "))
	attend = concluded(out, fmt.Sprintf("attend(%s,%s)", K, how))
	tell = concluded(out, fmt.Sprintf("tell_of(%s)", K)) && concluded(out, fmt.Sprintf("say_now(%s)", K))
	return attend, tell
}

// heldBy: how what is before them was drawn, as her rules name it (a touch, when nothing says).
func heldBy(how string) string {
	if how == "" {
		return "touched"
	}
	return how
}

// Rang: a timer, an alarm or a reminder rang (its slot, what it was for): it draws their attention by itself, so
// "stop", "cancel it" is about it (ontology/attention: drawn(timer, rang)). Its ring is said by its own note.
func (k *Core) Rang(slot, subject string) {
	if subject == "" {
		subject = "the timer"
	}
	number := strings.TrimPrefix(slot, "k")
	e := Entry{Item: Item{Skill: "timers", Class: "timer", ID: slot}, Name: subject, Address: number,
		Words: fmt.Sprintf("the timer %q (#%s), which has just rung", subject, number),
		There: func() bool { return k.Timers != nil && k.Timers.IsSet(slot) }}
	k.attendTo(e, "rang", "the timer itself")
}

// concluded: the atom among her rules' conclusions (written with or without spaces).
func concluded(out []string, atom string) bool {
	return slices.ContainsFunc(out, func(a string) bool { return strings.ReplaceAll(a, " ", "") == atom })
}

func atomName(s string) bool {
	for i, r := range s {
		if !(r >= 'a' && r <= 'z' || r == '_' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return s != ""
}

// tellOfLine: what her voice is to say of a touched thing with levels: how it is now, as its reader read it, and
// whether that is right for them (the maintainer, 2026-12-13: "narrate the current value and ask if it's comfortable").
func tellOfLine(e Entry) string {
	return "The person touched this on her screen: " + e.Words + ". Tell them in a sentence how it is now, from these " +
		"readings only, and ask whether that is comfortable for them. Change nothing: the touch asks for nothing."
}

// pointingLine: the voice's silent context for what is before them.
func pointingLine(e Entry, how string, told bool) string {
	own := "Say nothing about it on your own."
	if told {
		own = "You were asked to say how it is, once; nothing more on your own."
	}
	first := "The person touched this on her screen, so it is before you both: "
	if how == "rang" {
		first, own = "This rang by itself, so it is before you both: ", "Its ring is said by its own note."
	}
	if how == "shown" {
		first = "This stands on the screen in front of the person, so it is before you both: "
	}
	return first + e.Words + ". " + own + " When the person's next words name no one or nothing (\"send the message\", \"invite her\", \"what " +
		"about him\"), they mean this " + e.Class + ": hand it to your task as they said it, with \"it\" where the " +
		e.Class + " goes (\"send it the message: …\"); her host knows what is before them, fills it in or has your task " +
		"ask first. Never a name heard again in its place. Aloud, say of an address only what comes before the @ and of a number only its last " +
		"four digits. The touch itself asks for nothing."
}

// Pointing: what is before them now (false: nothing, or its time is over).
func (k *Core) Pointing() (Entry, bool) {
	k.pointing.mu.Lock()
	defer k.pointing.mu.Unlock()
	if k.pointing.entry == nil || k.Cfg.Now() > k.pointing.until {
		return Entry{}, false
	}
	return *k.pointing.entry, true
}

// nothingBeforeLine: her voice's pointing context while nothing is before them: a bare deed is asked of, never handed
// on with a name from before (Hestia, 2026-12-13, the controller's case 11: "send the message", nothing touched for
// ten minutes, went to her task, which drafted to a name from the earlier turns).
const nothingBeforeLine = "Nothing is before you both now. When the person's words name a deed and no one or nothing " +
	"(\"send the message\", \"invite her\", \"share it\"), ask them whom or what they mean before anything: do not " +
	"hand it to your task without it, and never take a name from earlier turns in its place."

// endGone: what is no longer there (an alarm cancelled, a contact deleted) is not before them any more: what is
// drawn next is weighed against nothing (Hestia, 2026-12-13: a cancelled alarm kept a room's touch beside it for ten
// minutes). Its provider says so (stillThere), whatever skill it is of.
func (k *Core) endGone() {
	k.pointing.mu.Lock()
	e, n := k.pointing.entry, k.pointing.n
	k.pointing.mu.Unlock()
	if e != nil && !k.stillThere(*e) {
		k.endPointing(n)
	}
}

// endPointing: the touch n is over (a newer one has replaced it: nothing to do).
func (k *Core) endPointing(n int) bool {
	k.pointing.mu.Lock()
	if k.pointing.n != n || k.pointing.entry == nil {
		k.pointing.mu.Unlock()
		return false
	}
	it := k.pointing.entry.Item
	k.pointing.entry = nil
	k.pointing.mu.Unlock()
	if v := k.Voice(); v != nil {
		v.Context("pointing", nothingBeforeLine)
	}
	k.gestureLog("over", it, "", "")
	return true
}

func (k *Core) gestureLog(kind string, it Item, via, detail string) {
	if k.Log == nil {
		return
	}
	d := map[string]any{"skill": it.Skill, "class": it.Class, "id": it.ID, "part": it.Part, "via": via}
	if detail != "" {
		d["detail"] = strings.TrimSpace(detail)
	}
	k.Log.Append(k.Cfg.Now(), "gesture", kind, "", "", d, 1)
}

// ReadPlace: a place her screens show (a room of her home's model, by its name there) as a touch reads it: what her
// home's model and her rules have of it now, in the words home_read gives. Nothing known of it: an error (a touch on
// it is not put before them: there is nothing to tell or to act on).
func (k *Core) ReadPlace(id string) (Entry, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Entry{}, fmt.Errorf("a place is its name")
	}
	text := k.homeRead(id)
	_, lines, ok := strings.Cut(text, ":\n")
	if !ok || !strings.HasPrefix(text, "The home now") {
		return Entry{}, fmt.Errorf("%w: her home's model has nothing of %s now", ErrGone, id)
	}
	return Entry{Name: id, Address: id, Words: "the " + id + ", now: " + strings.ReplaceAll(lines, "\n", "; ")}, nil
}

// ── words that name a deed and no thing (the maintainer, 2026-12-13): her reasoning task writes "it" where the thing
// goes, and her host fills it from what is before them, as her rules say (ontology/attention: it, it_then, it_which,
// it_nothing). Drawn less than two minutes ago it is meant; up to ten (then the line is dropped) she asks first;
// nothing before them, she says so. The task raises what is to be asked to her voice. ──

// It is the value her task writes for the thing the person's words did not name.
const It = "it"

// lately: how long a thing drawn is meant without asking (seconds).
const lately = 120.0

// ItFor: what "it" is for a deed (deed: the ontology's, of the tool called) → the entry to fill it with, or what the
// task is to ask the person first (refusal non-empty; with the entry asked of when it was before them a while ago).
func (k *Core) ItFor(deed string) (Entry, string) {
	now := k.Cfg.Now()
	k.pointing.mu.Lock()
	var e *Entry
	at, how := 0.0, ""
	if k.pointing.entry != nil && now <= k.pointing.until {
		c := *k.pointing.entry
		e, at, how = &c, k.pointing.at, k.pointing.how
	}
	k.pointing.mu.Unlock()
	outcome := "no_thing"
	// drawn a moment ago; and a page that still stands in front of them is being drawn now
	recent := now-at <= lately || how == "shown"
	if e != nil {
		outcome = "meant"
		if !recent {
			outcome = "ask_meant"
		}
	}
	if e != nil && k.gate != nil && k.knows("bare(") && k.gate.L.T.Classes[e.Class] && atomName(e.Class) && atomName(deed) {
		atoms := []string{fmt.Sprintf("bare(%s)", deed), fmt.Sprintf("attending(%s)", e.Class), fmt.Sprintf("held_by(%s)", heldBy(how)), "single"}
		if recent {
			atoms = append(atoms, "lately")
		} else {
			atoms = append(atoms, "long_ago")
		}
		out, err := k.considerHeld(k.gate, atoms...)
		switch {
		case err == nil && len(out) == 0: // owed (her director busy): her host's own reading of the same
		case err != nil:
			if k.Log != nil {
				k.Log.Diagnostic(now, "core", "attention: her rules on a bare deed", err.Error())
			}
		case concluded(out, fmt.Sprintf("meant(%s,%s)", deed, e.Class)):
			outcome = "meant"
		case concluded(out, fmt.Sprintf("ask_meant(%s,%s)", deed, e.Class)):
			outcome = "ask_meant"
		case concluded(out, fmt.Sprintf("which(%s,%s)", deed, e.Class)):
			outcome = "which"
		default:
			outcome = "no_thing"
		}
	}
	item := Item{}
	if e != nil {
		item = e.Item
	}
	k.gestureLog("it", item, "", deed+": "+outcome)
	switch outcome {
	case "meant":
		return *e, ""
	case "ask_meant", "which":
		// the entry asked of comes with the question: her host holds the call for the person's yes (app/gesture.go
		// holdMeant); a caller that cannot hold refuses, as the question says
		return *e, "Not done: the person's words named no one, and " + e.Name + " was before them a while ago. Ask " +
			"them first whether they mean " + e.Name + " (escalate it to your voice); on their yes, call again with \"it\"."
	}
	return Entry{}, "Not done: the person's words named no one and nothing, and nothing is before them now. Ask them " +
		"whom or what they mean (escalate it to your voice); then call again with what they say."
}

// itLine: what her task is told of what is before them (WorldLines), while it is.
func (k *Core) itLine() string {
	now := k.Cfg.Now()
	k.pointing.mu.Lock()
	defer k.pointing.mu.Unlock()
	e := k.pointing.entry
	if e == nil || now > k.pointing.until {
		return ""
	}
	// its name is not given: a task that knows it writes it in place of "it" (Hestia, 2026-12-13, case 10: the name
	// to chat_send, so the host's "do you mean …?" after two minutes was never asked); the host names it when it asks
	return fmt.Sprintf("before them: a %s, %s on her screen %d s ago (her host knows which). When the person's words "+
		"name a deed and no one or nothing (\"send the message\", \"invite her\", \"cancel it\"), write \"it\" where it "+
		"goes, and on her home's tools it: true: the host fills it in, or tells you what to ask first. Never look it "+
		"up or name it yourself.", e.Class, heldBy(k.pointing.how), int(now-k.pointing.at))
}

// ── w_attend: how much a thing deserves to be before them (ontology/attention's weight port): the person's
// preferences (her settings' attention), else its plugin's weight (plugin.yaml's attention), else the runtime's base.
// Keys are "class draw" ("timer rang"). ──

var attendCore atomic.Pointer[Core]

func init() {
	dagent.AttendWeight = func(class, draw string) (float64, bool) {
		if k := attendCore.Load(); k != nil {
			return k.attendWeight(class, draw)
		}
		return 0, false
	}
}

func (k *Core) attendWeight(class, draw string) (float64, bool) {
	key := class + " " + draw
	if d := k.pointing.decided.Load(); d != nil { // a press names its thing, a page is opened by a person: no contest
		if key == *d {
			return 1, true
		}
		return 0, true
	}
	if m := k.attendPrefs.Load(); m != nil {
		if w, ok := (*m)[key]; ok {
			return w, true
		}
	}
	if f := k.Cfg.AttendWeights; f != nil {
		if w, ok := f()[key]; ok {
			return w, true
		}
	}
	return 0, false
}

// attentionArg reads the attention setting: {"class draw": weight, …}, each weight 0..1; "" none.
func attentionArg(arg string) (map[string]float64, error) {
	if strings.TrimSpace(arg) == "" {
		return nil, nil
	}
	var m map[string]float64
	if err := json.Unmarshal([]byte(arg), &m); err != nil {
		return nil, fmt.Errorf("attention: {\"class draw\": weight}: %w", err)
	}
	for key, w := range m {
		f := strings.Fields(key)
		if len(f) != 2 || !atomName(f[0]) || !atomName(f[1]) {
			return nil, fmt.Errorf("attention: %q: a class and how it was drawn (\"timer rang\")", key)
		}
		if w < 0 || w > 1 {
			return nil, fmt.Errorf("attention: %q: a weight from 0 to 1", key)
		}
	}
	return m, nil
}

// homeIt: a home tool's call with it (the person's words named the deed and no thing): its slots filled from what is
// before them, as her rules say for the verb's deed (the gate's bridge: its offer's deed and class), or what the task
// is to say or ask instead. A call without it is as it was.
func (k *Core) homeIt(domain string, args map[string]any) (map[string]any, string) {
	v, has := args["it"]
	if !has {
		return args, ""
	}
	args = maps.Clone(args)
	delete(args, "it")
	if b, ok := v.(bool); ok && !b {
		return args, ""
	}
	verb, _ := args["intent"].(string)
	deed, class := "", ""
	if k.gate != nil {
		if p := k.gate.L.Plugins[domain]; p != nil && p.Bridge != nil {
			deed, class = p.Bridge.Offers[verb].Deed, p.Bridge.Offers[verb].Class
		}
	}
	if deed == "" {
		return nil, "Not done: " + verb + " is done on no thing here, so it cannot be \"it\". Call it without it."
	}
	// a deed whose doer fills "it" by a deed of its own (a goal for her task: a message sent, an invitation): "it"
	// stays in the words handed on, as her rules say (attention carry, carries_it(task)); the hand-over itself is done
	// on no thing (Hestia, 2026-12-13: "send her a message" after a touch was refused here as "nothing is before them")
	if k.itCarried(deed, class) {
		return args, ""
	}
	e, ask := k.ItFor(deed)
	if ask != "" {
		return nil, ask
	}
	if e.Skill != domain {
		return nil, "Not done: what is before them (" + e.Name + ") is not one of these. Ask the person what they mean."
	}
	if !k.stillThere(e) {
		return nil, "Not done: " + e.Name + " is over (it rang and nothing of it is set any more): there is nothing of it " +
			"left to " + strings.ToLower(verb) + ". Tell the person so, in a few words."
	}
	slots, ok := k.homeSlots(domain, verb, e)
	if !ok {
		return nil, "Not done: what is before them (" + e.Name + ") is not one " + strings.ToLower(verb) +
			" names here. Ask the person what they mean."
	}
	for s, x := range slots {
		args[s] = x
	}
	return args, ""
}

// itCarried: whether her rules hand "it" on with a deed on class (adhoc-to-rules T4: ontology/behavior/attention
// carry: bare(D) and called_on(K) asked alone conclude it_carried(D, K) for a K that carries_it). The answer is the
// image's fact, so the first one is kept; an owed answer (her director busy) is not kept, and is no.
func (k *Core) itCarried(deed, class string) bool {
	if k.gate == nil || !k.knows("it_carried(") || !atomName(deed) || !atomName(class) {
		return false
	}
	key := deed + " " + class
	if v, ok := k.carried.Load(key); ok {
		return v.(bool)
	}
	out, err := k.considerHeld(k.gate, fmt.Sprintf("bare(%s)", deed), fmt.Sprintf("called_on(%s)", class))
	if err != nil {
		if k.Log != nil {
			k.Log.Diagnostic(k.Cfg.Now(), "core", "attention: her rules on a deed handed on", err.Error())
		}
		return false
	}
	if len(out) == 0 {
		return false
	}
	yes := concluded(out, fmt.Sprintf("it_carried(%s,%s)", deed, class))
	k.carried.Store(key, yes)
	return yes
}

// homeSlots: how the card's verb names the thing before them, as declared (adhoc-to-rules T5): the slot is its
// bridge offer's one "where" key (timers' CANCEL: number), the value the entry's Address, typed as the card's tool
// takes it (intent.yaml: number). false: the offer names no one slot, or the entry has no address.
func (k *Core) homeSlots(domain, verb string, e Entry) (map[string]any, bool) {
	if k.gate == nil || strings.TrimSpace(e.Address) == "" {
		return nil, false
	}
	p := k.gate.L.Plugins[domain]
	if p == nil || p.Bridge == nil {
		return nil, false
	}
	where := p.Bridge.Offers[verb].Where
	if len(where) != 1 {
		return nil, false
	}
	var slot string
	for s := range where {
		slot = s
	}
	v, ok := k.slotValue("home_"+domain, slot, strings.TrimSpace(e.Address))
	if !ok {
		return nil, false
	}
	return map[string]any{slot: v}, true
}

// slotValue: an address as tool's slot takes it, by the slot's type in the tool's schema (a number: 3, not "3").
func (k *Core) slotValue(tool, slot, address string) (any, bool) {
	typ := "string"
	if k.Home != nil {
		for _, t := range k.Home.Tools() {
			if t.Function.Name != tool {
				continue
			}
			props, _ := t.Function.Parameters["properties"].(map[string]any)
			sp, _ := props[slot].(map[string]any)
			if ty, _ := sp["type"].(string); ty != "" {
				typ = ty
			}
		}
	}
	switch typ {
	case "integer":
		n, err := strconv.Atoi(address)
		return n, err == nil
	case "number":
		f, err := strconv.ParseFloat(address, 64)
		if err != nil {
			return nil, false
		}
		if f == float64(int(f)) {
			return int(f), true
		}
		return f, true
	}
	return address, true
}

// withIt: a home tool's parameters with it, for words that name the deed and no thing.
func withIt(params map[string]any) map[string]any {
	props, ok := params["properties"].(map[string]any)
	if !ok {
		return params
	}
	out := maps.Clone(params)
	p := maps.Clone(props)
	// its meaning told once, in each mind's own prompt (prompts/voice.md, Acts; the task runner's charter), not on
	// each tool (the user, 2026-12-14: "please check tokens they occupy")
	p["it"] = map[string]any{"type": "boolean", "description": "true only for a thing before them (a touched card, a ringing timer): see `it` in your instructions"}
	out["properties"] = p
	return out
}

// goalWithIt: the voice's goal for her task, with "it" back where the voice put the name of what is before them in
// place of the person's bare words (Hestia, 2026-12-13: "send her a message" after a touch on a contact became "send
// Mara L. a message"; her task then took the name to another channel, and the touched address was never filled). Only
// while something is before them and the person's own words do not name it; their words unknown, the goal stays.
func (k *Core) goalWithIt(goal, words string) string {
	e, ok := k.Pointing()
	words = strings.ToLower(strings.TrimSpace(words))
	if !ok || words == "" || strings.TrimSpace(e.Name) == "" {
		return goal
	}
	named := func(name string) bool {
		for _, w := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if len([]rune(w)) >= 3 && slices.Contains(strings.FieldsFunc(words, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), w) {
				return true
			}
		}
		return false
	}
	// what a deed to it names (its address, its id), in the goal: her host's to fill, so "it" (a voice that knew it
	// from elsewhere; Hestia, 2026-12-13, case 10: "send Mara L. at <address> this mail")
	if a := strings.TrimSpace(e.Address); a != "" && !strings.Contains(words, strings.ToLower(a)) {
		q := regexp.QuoteMeta(a)
		goal = regexp.MustCompile(`(?i)\s*(\(\s*`+q+`\s*\)|\b(at|on|via)\s+`+q+`)`).ReplaceAllLiteralString(goal, "")
		goal = regexp.MustCompile(`(?i)`+q).ReplaceAllLiteralString(goal, It)
	}
	if named(e.Name) { // the person said the name: theirs, not the voice's
		return goal
	}
	word := func(name string) *regexp.Regexp { // the name as a whole: a boundary only where it begins or ends a word
		p := regexp.QuoteMeta(name)
		if r, _ := utf8.DecodeRuneInString(name); unicode.IsLetter(r) || unicode.IsDigit(r) {
			p = `\b` + p
		}
		if r, _ := utf8.DecodeLastRuneInString(name); unicode.IsLetter(r) || unicode.IsDigit(r) {
			p += `\b`
		}
		return regexp.MustCompile(`(?i)` + p)
	}
	re := word(strings.TrimSpace(e.Name))
	if !re.MatchString(goal) { // the voice put the first name only ("send Mara a message")
		first := strings.Fields(strings.TrimSpace(e.Name))[0]
		if len([]rune(first)) < 3 {
			return goal
		}
		re = word(first)
	}
	return re.ReplaceAllLiteralString(goal, It)
}

// PackageDeed: what a verb of a plugin's own rules is, as her link has it offered: its deed and its class (false: her
// director is not there, or has no such verb). For a host that asks what a bare deed is about (ItFor).
func (k *Core) PackageDeed(pkg, verb string, args map[string]any) (deed, class string, ok bool) {
	if !k.judges() {
		return "", "", false
	}
	k.hold(func() { deed, class, ok = k.gate.L.Offered(pkg, verb, personsFrame(args)) })
	return deed, class, ok
}
