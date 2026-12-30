package core

import (
	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
)

// The port's verdict is the edge (s-c1be9513 step C; revisor's table, steps/stepC-plan-2-answer.md A). What a
// plugin's port saw of a deed of its package is told to her rules when it settles: confirmed -> done(D,K) (a person's
// deed hers first: called(D,K), memberCalled); a hand against it -> overtaken(D,K); nothing changed in its window ->
// not_seen(D,K); refused or failed after it was taken -> unreachable(D,K). The deed's receipt goes with it: the span
// (memberDue) tells nothing more of that deed, and stays the fallback of an end the port cannot name. Only under the
// switch (member), and only of a deed her ontology names (its ticket's deed and class); an edge that finds nothing of
// hers out is harmless (revisor).

// portVerdict: c, what became of the deed of ticket t that from called, told as its edge. Never under the service's
// lock: in a goroutine of its own, called then the edge, in that order.
func (k *Core) portVerdict(from string, t ontolink.Ticket, c Carried) {
	if t.Read || t.Deed == "" || t.Class == "" || !k.member() {
		return
	}
	edge := ""
	switch {
	case c.Status == "confirmed":
		edge = "done"
	case c.Status == "failed":
		edge = "unreachable"
	case c.Verdict == VerdictOvertaken || c.Verdict == VerdictNotSeen:
		edge = c.Verdict
	default: // still under way, never known: the span's
		return
	}
	go func() {
		if edge == "done" && personsCall(from) {
			k.memberCalled(t.Deed, t.Class, metishome.Outcome{Status: "done", Text: c.Text})
		}
		k.memberVerdict(t.Deed, t.Class, edge)
	}()
}

// memberVerdict: the edge of deed d on class c, told one after a reading's edges, never with them (edgeMu), its
// receipt dropped.
func (k *Core) memberVerdict(d, c, edge string) {
	key := d + "," + c
	k.mbr.edgeMu.Lock()
	defer k.mbr.edgeMu.Unlock()
	_, out := k.receipts()[key]
	k.loopLog("member", map[string]any{"deed": d, "class": c, "how": "verdict", "edge": edge, "out": out})
	switch edge {
	case "done":
		k.memberDone([]string{key}) // its receipt dropped, done told, as at the end of its span
	case "unreachable":
		k.dropReceipt(d, c)
		k.memberUnreachable(d, c, "its port: it was taken and did not happen")
	default:
		k.dropReceipt(d, c)
		k.memberTold(edge + "(" + key + ")")
	}
}

// dropReceipt: the receipt of deed d on class c taken away, whoever holds the deed (its port has said its end).
func (k *Core) dropReceipt(d, c string) {
	k.mbr.callMu.Lock()
	defer k.mbr.callMu.Unlock()
	k.loopTellAs(herRules, receiptRel(d, c), "", 0)
}
