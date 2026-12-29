package core

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
	"github.com/nina-ai-dev/nina-core/view"
)

// the model's note apart from the text her screens show (the user, 2026-11-30: the popup showed it)
func TestToolResultKeepsTheNoteFromTheScreens(t *testing.T) {
	r := ToolResult("done", "I turn the floor lamp on. ("+SentNote+")")
	if r["text"] != "I turn the floor lamp on." || r["note"] != SentNote || r["status"] != "done" {
		t.Fatalf("%q", r)
	}
	if r := ToolResult("done", "Playing jazz."); r["text"] != "Playing jazz." || r["note"] != nil {
		t.Fatalf("no note: %q", r)
	}
}

func TestProtocolDiagnosticStaysOutsideReasoning(t *testing.T) {
	const raw = "fixture-provider-response-body"
	L, err := nlog.Open(filepath.Join(t.TempDir(), "nina.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer L.Close()
	var visible string
	k := &Core{Log: L, Cfg: Config{Now: func() float64 { return 100 }}, View: &view.Port{
		Log: func(line view.Line, _, _ string) { visible = line.Text },
	}}
	k.reasoning(metishome.Reasoning{Domain: "agenda", Kind: "error", Line: "agenda error: " + raw})
	if visible == "" || strings.Contains(visible, raw) {
		t.Fatal("the voice's reasoning contained the diagnostic")
	}
	ctx := context.Background()
	if ev, ok, err := L.Latest(ctx, "reasoning", "error"); err != nil || !ok || strings.Contains(string(ev.Data), raw) {
		t.Fatal("the narration source contained the diagnostic")
	}
	if ev, ok, err := L.Latest(ctx, nlog.DiagnosticStream, "error"); err != nil || !ok || !strings.Contains(string(ev.Data), raw) {
		t.Fatal("the raw error was missing from the local diagnostics log")
	}
}

// A result that waits on the person says beside its words that nothing is done yet (case 9: "I have drafted the
// email" for a call that waited on the which-address card); one refused or failed says it did not happen (F7); a
// done one says nothing of it.
func TestAResultWaitingOnThePersonSaysNothingIsDoneYet(t *testing.T) {
	if r := ToolResult("pending", "Not done yet: which address?"); r[WaitingField] != WaitingWords || r["text"] != "Not done yet: which address?" {
		t.Fatalf("waiting: %v", r)
	}
	for _, status := range []string{"refused", "error", "failed"} { // F7: did not happen
		if r := ToolResult(status, "I have drafted the email."); r[WaitingField] != NotDoneWords {
			t.Fatalf("%s says %v", status, r[WaitingField])
		}
	}
	if r := ToolResult("done", "Drafted."); r[WaitingField] != nil {
		t.Fatalf("CONTROL: done says %v", r[WaitingField])
	}
}

// A call sent back to be put right owes the person nothing: beside its text it says to call again first and to say
// nothing before (the car's SITL, 2026-12-29: told to say what the text said, a local model made up a reason and never
// called again). The gate's "no act", whole, as the model reads it. CONTROL: another refusal of the gate, and the same
// words on a tool's result without the mark, keep the words of a call that did not happen; a done one has none.
func TestACallToBePutRightSaysCallAgain(t *testing.T) {
	g := dialoguegate.New(true, nil)
	f := g.Wrap("vehicle_trunk", func(context.Context, map[string]any) map[string]any { return map[string]any{"status": "done"} })
	g.Observe(map[string]any{"ev": "turn", "turn": "1", "text": "Open the trunk."})
	b, err := json.Marshal(SaysWhatBecame(f(context.Background(), map[string]any{"intent": "OPEN", "act": "command"})))
	const want = `{"done":"nothing yet: the call was not complete. Call the same tool again now, put right as its text says, and say ` +
		`nothing to the person about it before that. Never say or imply that it is done","gate":"clarify","status":"refused",` +
		`"text":"act is request when the person gave an order or a wish: a wish (I would like, I want it warmer) is a request. ` +
		`The act given, \"command\", is none of them: it is what the person's turn was, request, question, supposition, condition, ` +
		`withdrawal, report, farewell or statement. Keep everything else as it was. Call it again now with that put right."}`
	if err != nil || string(b) != want {
		t.Fatalf("no act: %v\n%s\nwant\n%s", err, b, want)
	}
	r := SaysWhatBecame(f(context.Background(), map[string]any{"intent": "OPEN", "act": "request", "evidence": "play some jazz"}))
	if r["status"] != "refused" || r[WaitingField] != NotDoneWords {
		t.Fatalf("CONTROL: not what was said: %v", r)
	}
	for status, words := range map[string]any{"refused": RepairWords, "error": RepairWords, "failed": RepairWords, "done": nil} {
		if r := ToolResult(status, dialoguegate.Repair("want: the state to bring about")); r[WaitingField] != words {
			t.Errorf("%s, to be put right: %v", status, r[WaitingField])
		}
	}
	if r := ToolResult("error", "want: the state to bring about"); r[WaitingField] != NotDoneWords {
		t.Errorf("CONTROL: the same with no mark: %v", r[WaitingField])
	}
}

// Which of her tools' refusals are the call's own to put right: a value outside consider's words, a repeat whose time
// the person said. CONTROL: a time that may be the person's to say asks them, as before.
func TestHerToolsSendBackWhatIsTheCallsOwn(t *testing.T) {
	r := newRig(t, tasks.All)
	ctx := context.Background()
	consider, ok := r.k.ConsiderTool()
	if !ok {
		t.Fatal("no consider")
	}
	if st, text := consider.Call(ctx, map[string]any{"what": "nonsense"}); st != "error" || !dialoguegate.ToRepair(text) {
		t.Errorf("consider: %s %q", st, text)
	}
	if st, text := r.k.Recall().Call(ctx, nil); st != "error" || !dialoguegate.ToRepair(text) {
		t.Errorf("recall: %s %q", st, text)
	}
	for _, c := range []struct {
		said string
		args map[string]any
		back bool
	}{
		{"wake me up every weekday at seven", map[string]any{"intent": "REPEAT"}, true},
		{"remind me now and then", map[string]any{"intent": "REPEAT", "at": "9:00", "every": "blue moons"}, true},
		{"remind me now and then", map[string]any{"intent": "REPEAT"}, false},
		{"set an alarm", map[string]any{"intent": "ALARM"}, false},
	} {
		if _, err := r.k.Log.Append(r.k.Cfg.Now(), "dialog", "turn", "", "", map[string]any{"text": c.said}, 1); err != nil {
			t.Fatal(err)
		}
		if o := r.k.Call(ctx, "home_timers", c.args); o.Status != "error" || dialoguegate.ToRepair(o.Text) != c.back {
			t.Errorf("%q %v: %s %q, sent back wanted %v", c.said, c.args, o.Status, o.Text, c.back)
		}
	}
}
