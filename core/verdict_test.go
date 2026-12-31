package core

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"
)

// THE PORT'S VERDICT IS THE EDGE (s-c1be9513 step C; revisor's table, steps/stepC-plan-2-answer.md A). A deed a plugin
// only took ("sent") is told to her rules when its port settles it, by what the port saw: confirmed -> done(D,K) at
// once (a person's: called(D,K) first); a hand against it -> overtaken(D,K); nothing changed -> not_seen(D,K); refused
// or failed -> unreachable(D,K). Each drops the deed's receipt, so the span tells nothing more of it. Before, a sent
// deed's end reached her director's link alone, and her rules heard done only when the span was over. CONTROL: an end
// the port cannot name (still under way, never known) tells no edge: the span stays its fallback.
func TestThePortsVerdictIsTheEdge(t *testing.T) {
	for _, c := range []struct {
		name   string
		end    Carried
		edge   string // the verdict's edge ("": none)
		told   string // the atom her rules are told (her ontology knows it; "": not looked at)
		seeded bool   // a receipt of hers out before the play (her deed's)
	}{
		{"confirmed", Carried{Status: "confirmed"}, "done", "done(begin,music)", false},
		{"overtaken", Carried{Status: "unknown", Verdict: VerdictOvertaken}, "overtaken", "", true},
		{"not seen", Carried{Status: "unknown", Verdict: VerdictNotSeen}, "not_seen", "", true},
		{"failed", Carried{Status: "failed", Text: "no sound"}, "unreachable", "unreachable(begin,music)", true},
		{"CONTROL: under way, no verdict", Carried{Status: "unknown", Text: "still under way"}, "", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := wishOpen(t, wishCatalog(t))
			later := make(chan Carried, 1)
			radio(t, r.k, &radioNode{reads: "sounding", say: func(context.Context) (Carried, error) {
				return Carried{Status: "sent", Text: "starting", Later: later}, nil
			}})
			if c.seeded {
				r.k.loopTellAs(herRules, receiptRel("begin", "music"), strconv.FormatFloat(r.k.Cfg.Now(), 'f', 0, 64), receiptStands)
			}
			if st, text := askRadio(r.k, "RADIO_PLAY"); st != "sent" {
				t.Fatalf("the voice's answer: %s %q", st, text)
			}
			later <- c.end
			close(later)
			verdict := func() []string {
				var out []string
				for _, row := range rows(r, "member") {
					if row["how"] == "verdict" && row["deed"] == "begin" && row["class"] == "music" {
						out = append(out, row["edge"].(string))
					}
				}
				return out
			}
			if c.edge == "" {
				time.Sleep(1500 * time.Millisecond)
				if v := verdict(); len(v) != 0 {
					t.Fatalf("CONTROL: a verdict told for an end the port could not name: %v", v)
				}
				if u, d := toldHer(r, "unreachable("), toldHer(r, "done("); len(u)+len(d) != 0 {
					t.Fatalf("CONTROL: told %v %v for an end the port could not name", u, d)
				}
				return
			}
			waitFor(t, "the verdict "+c.edge, func() bool { return slices.Equal(verdict(), []string{c.edge}) })
			if c.told != "" {
				waitFor(t, "her rules told "+c.told, func() bool { return slices.Contains(toldHer(r, c.told[:len(c.edge)+1]), c.told) })
			}
			if c.edge == "done" && !slices.Contains(toldHer(r, "called("), "called(begin,music)") {
				t.Error("a person's confirmed deed: called not told before done")
			}
			// the verdict's row is written just before its receipt is dropped (memberVerdict)
			waitFor(t, "the receipt dropped after the port's verdict, else the span would tell it again", func() bool {
				_, ok := r.k.receipts()["begin,music"]
				return !ok
			})
			if c.edge != "done" {
				if d := toldHer(r, "done("); len(d) != 0 {
					t.Errorf("done told after %s: %v", c.edge, d)
				}
			}
		})
	}
}
