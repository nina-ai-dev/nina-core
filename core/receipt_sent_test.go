package core

import (
	"context"
	"slices"
	"testing"
	"time"
)

// EVERY DEED A PORT CARRIES LEAVES A RECEIPT (s-c1be9513 step C, A.3: before the car keeps between beats). A person's
// play that a plugin's delegate confirms is her doing, as a home device's is (memberCalled): its receipt is written and
// her rules are told called(begin, music), so her member never carries it a second time (a delegate's carry is one
// call, never made again). Confirmed at once, or only taken ("sent") and confirmed when the port settles it: the same.
// Before (claudia, 30 Dec 2026): no deed of a plugin's package left a receipt, whatever became of it. CONTROLs: a sent
// play that is never confirmed, one that failed, and
// her own play (not a person's call) leave none and tell nothing.
func TestEveryDeedAPortCarriesLeavesAReceipt(t *testing.T) {
	for _, c := range []struct {
		name    string
		say     func(n *radioNode) func(context.Context) (Carried, error)
		end     func(later chan Carried) // what the port says later ("": nothing)
		status  string                   // the voice's answer
		receipt bool
		from    string // who calls ("": the voice)
	}{
		{"confirmed at once", func(*radioNode) func(context.Context) (Carried, error) { return says("confirmed", "Radio Paradise") }, nil, "done", true, ""},
		{"sent, confirmed when the port settles it", nil, func(l chan Carried) { l <- Carried{Status: "confirmed"}; close(l) }, "sent", true, ""},
		{"CONTROL: sent, never known", nil, func(l chan Carried) { close(l) }, "sent", false, ""},
		{"CONTROL: sent, failed", nil, func(l chan Carried) { l <- Carried{Status: "failed", Text: "no sound"}; close(l) }, "sent", false, ""},
		{"CONTROL: failed at once", func(*radioNode) func(context.Context) (Carried, error) { return says("failed", "no such station") }, nil, "failed", false, ""},
		{"CONTROL: her own play, confirmed", func(*radioNode) func(context.Context) (Carried, error) { return says("confirmed", "Radio Paradise") }, nil, "done", false, FromHerTask},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := wishOpen(t, wishCatalog(t))
			later := make(chan Carried, 1)
			n := &radioNode{reads: "sounding"}
			if c.say != nil {
				n.say = c.say(n)
			} else {
				n.say = func(context.Context) (Carried, error) {
					return Carried{Status: "sent", Text: "starting", Later: later}, nil
				}
			}
			radio(t, r.k, n)
			from := c.from
			if from == "" {
				from = FromVoice
			}
			if st, text := r.k.callPackage(context.Background(), from, "web_radio", map[string]any{"intent": "RADIO_PLAY", "station": "Radio Paradise"}); st != c.status {
				t.Fatalf("the voice's answer: %s %q", st, text)
			}
			if c.end != nil {
				time.Sleep(100 * time.Millisecond) // the voice has had its answer: this end is the port's settling
				c.end(later)
			}
			// its receipt's row (memberCalled: "carried: the person's call") and called told; the receipt itself is
			// dropped at the next beat, its done told, when no wish waits on the deed
			has := func() bool {
				return len(carried(r, "begin", "music")) > 0 && slices.Contains(toldHer(r, "called("), "called(begin,music)")
			}
			end := time.Now().Add(3 * time.Second)
			for !has() && time.Now().Before(end) && c.receipt {
				time.Sleep(20 * time.Millisecond)
			}
			if !c.receipt {
				time.Sleep(time.Second) // and nothing comes
			}
			if got := has(); got != c.receipt {
				t.Fatalf("receipt and called: %v, want %v (carried %v, told %v)", got, c.receipt, carried(r, "begin", "music"), toldHer(r, "called("))
			}
			if c.receipt {
				if got := carried(r, "begin", "music"); len(got) != 1 {
					t.Errorf("carried %v, want once (the person's call)", got)
				}
			}
		})
	}
}
