package dialoguegate

import (
	"context"
	"maps"
	"strings"
	"time"

	"github.com/nina-ai-dev/nina-core/tasks"
)

// One wish, one call. Whether a tool may be called again for one wish is the tool's own matter, and its plugin says it
// (once: true in its manifest): a search may be made twice, a photo is taken once (the user, 2027-01-01). A tablet, that
// day: one "take my photo" made three calls. Two photos were taken, the third call was refused as not asked for, and she
// said that none was taken. So the further calls of such a tool in one turn are not made and not refused: each is given
// the first one's answer, waited for while that one is still out. A first that did nothing (refused, an error, to be put
// right) leaves the wish open: the next call is made.

// carried is the last call of a Once tool: the turn it was made in, and its answer once it is back.
type carried struct {
	turn string
	back chan struct{} // closed when the answer is there
	res  map[string]any
	at   float64 // when it came back
}

// out: it is not back yet.
func (c *carried) out() bool {
	select {
	case <-c.back:
		return false
	default:
		return true
	}
}

// did: it is back, and it did (or holds for the person's yes) what was asked.
func (c *carried) did() bool {
	if c.out() {
		return false
	}
	st := str(c.res["status"])
	return c.res != nil && st != refused && st != "error" && !ToRepair(str(c.res["text"]))
}

// wordsLate: how long after such a call one whose words are not in its own turn is still of the same wish (s): the
// voice's late call, when the next turn has begun already.
const wordsLate = 30

// once1 puts one wish, one call in front of the gate's own checks, for the tools that say so (Once).
func (g *Gate) once1(name string, fn ToolFunc) ToolFunc {
	return func(ctx context.Context, args map[string]any) map[string]any {
		if !g.Enforce || g.Once == nil || !g.Once(name) {
			return fn(ctx, args)
		}
		t := g.current()
		if t == nil || t.Note {
			return fn(ctx, args)
		}
		for {
			g.mu.Lock()
			c := g.carried[name]
			if c != nil && c.turn != t.ID && !(unsaid(t, args) && (c.out() || c.did() && g.now()-c.at < wordsLate)) {
				c = nil // another wish
			}
			if c == nil {
				c = &carried{turn: t.ID, back: make(chan struct{})}
				g.carried[name] = c
				g.mu.Unlock()
				return g.carry(ctx, c, fn, args)
			}
			g.mu.Unlock()
			if !g.backOf(ctx, c) {
				return map[string]any{"status": "pending", "text": "The same call, made already for this wish, is still running. " +
					"Call it no more; say only that you are on it."}
			}
			g.mu.Lock()
			did := c.did()
			if !did && g.carried[name] == c {
				delete(g.carried, name) // it did nothing: the wish is open
			}
			g.mu.Unlock()
			if did {
				g.rec("verdict", t.ID, map[string]any{"tool": name, "outcome": Duplicate, "reason": "one wish, one call", "enforced": true})
				RecordToolVerdict(ctx, "dialogue", Duplicate, "one wish, one call", true)
				r := maps.Clone(c.res)
				r["text"] = tasks.SameCall(str(r["text"]))
				return r
			}
		}
	}
}

// carry makes the call and keeps its answer, for the further ones; one that never answers (a panic) leaves the wish open.
func (g *Gate) carry(ctx context.Context, c *carried, fn ToolFunc, args map[string]any) map[string]any {
	var res map[string]any
	defer func() {
		g.mu.Lock()
		c.res, c.at = maps.Clone(res), g.now()
		close(c.back)
		g.mu.Unlock()
	}()
	res = fn(ctx, args)
	return res
}

// backOf: waits for c's answer, HoldWait at most. → whether it is there.
func (g *Gate) backOf(ctx context.Context, c *carried) bool {
	wait := g.HoldWait
	if wait <= 0 {
		wait = 15 * time.Second
	}
	tm := time.NewTimer(wait)
	defer tm.Stop()
	select {
	case <-c.back:
		return true
	case <-tm.C:
	case <-ctx.Done():
	}
	return false
}

// unsaid: the call quotes words, and they are neither this turn's nor those of the open wish it answers (Turn.hears).
func unsaid(t *Turn, args map[string]any) bool {
	e := str(args["evidence"])
	return strings.TrimSpace(e) != "" && !t.hears(e)
}
