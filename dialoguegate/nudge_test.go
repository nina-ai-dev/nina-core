package dialoguegate

import "testing"

// nudge: her engine's own follow-up after a silent round (fsttm-live ToolSilent), the event naming the turn it goes on
// with ("" none: an older fsttm-live, or a note with nothing heard).
func nudge(g *Gate, id, continues string) {
	e := map[string]any{"ev": "turn", "turn": id, "text": "", "context": "(You called a tool but said nothing. …)"}
	if continues != "" {
		e["continues"] = continues
	}
	g.Observe(e)
}

func req(evidence string, more kv) kv {
	a := kv{"act": "request", "said_to": "you", "also": []any{}, "evidence": evidence}
	for k, v := range more {
		a[k] = v
	}
	return a
}

// THE THIRD WISH AFTER A SILENT ROUND (the car's SITL, 2026-12-29, ll-three-wishes): "Open the passenger's window, play
// some jazz and make it warmer." The window and the radio were called, nothing was said, her engine asked her to say
// what became of them, and in that round she called the climate: judged as a turn of its own with no words, it was
// refused, "not what was said". The follow-up continues the person's turn: the third wish is theirs.
// CONTROL: the same follow-up without "continues" (an older fsttm-live) is a turn of its own, as before.
func TestAFollowUpContinuesThePersonsTurn(t *testing.T) {
	const words = "Open the passenger's window, play some jazz and make it warmer."
	for _, continues := range []string{"7", ""} {
		g, s, n := setup(true)
		turn(g, "7", words, false)
		call(g, g.Wrap("cabin_open", tool(n)), req("Open the passenger's window", kv{"opening": "passenger's window"}))
		call(g, g.Wrap("radio_play", tool(n)), req("play some jazz", kv{"station": "swiss-jazz"}))
		nudge(g, "8", continues)
		call(g, g.Wrap("hvac_warmer", tool(n)), req("make it warmer", kv{"zone": "driver"}))
		v := s.verdicts[len(s.verdicts)-1]
		if continues != "" && (v["outcome"] != Committed || *n != 3) {
			t.Fatalf("continued: the third wish %v, %d carried out", v, *n)
		}
		if continues == "" && (v["outcome"] != Rejected || v["reason"] != "not what was said" || *n != 2) {
			t.Fatalf("CONTROL, no continues: %v, %d carried out", v, *n)
		}
	}
}

// The follow-up gives no new words: what the person's turn has already allowed stands. A deed done in it is judged
// again in the follow-up exactly as a second call in the same turn would be, and is not carried out twice.
func TestAFollowUpAllowsNoDeedASecondTime(t *testing.T) {
	const words = "Open the passenger's window and play some jazz."
	window := req("Open the passenger's window", kv{"opening": "passenger's window"})
	again := func(follow bool) (map[string]any, int) {
		g, s, n := setup(true)
		turn(g, "7", words, false)
		f := g.Wrap("cabin_open", tool(n))
		call(g, f, window)
		if follow {
			nudge(g, "8", "7")
		}
		call(g, f, window)
		return s.verdicts[len(s.verdicts)-1], *n
	}
	same, ranSame := again(false)
	followed, ranFollowed := again(true)
	if followed["outcome"] == Committed || ranFollowed != 1 {
		t.Fatalf("the follow-up let the window be opened again: %v, %d carried out", followed, ranFollowed)
	}
	if followed["outcome"] != same["outcome"] || followed["reason"] != same["reason"] || ranFollowed != ranSame {
		t.Fatalf("judged otherwise than in the same turn: %v (%d) and in the turn %v (%d)", followed, ranFollowed, same, ranSame)
	}
}

// Only the current turn is continued: once the person has spoken again, a follow-up that names the older turn
// inherits nothing; nor does one that follows a note (no person's words to go on with).
func TestAFollowUpOfAnOlderTurnOrANoteInheritsNothing(t *testing.T) {
	g, s, n := setup(true)
	turn(g, "7", "Open the passenger's window, play some jazz and make it warmer.", false)
	turn(g, "8", "Thanks, that's all.", false)
	nudge(g, "9", "7")
	call(g, g.Wrap("hvac_warmer", tool(n)), req("make it warmer", kv{"zone": "driver"}))
	if v := s.verdicts[len(s.verdicts)-1]; v["outcome"] != Rejected || *n != 0 {
		t.Fatalf("an older turn's words were inherited: %v", v)
	}
	g, s, n = setup(true)
	turn(g, "7", "NOTE (info): the trunk is open", true)
	nudge(g, "8", "7")
	call(g, g.Wrap("hvac_warmer", tool(n)), req("make it warmer", kv{"zone": "driver"}))
	if v := s.verdicts[len(s.verdicts)-1]; v["outcome"] == Committed || *n != 0 {
		t.Fatalf("a note's follow-up acted: %v", v)
	}
}
