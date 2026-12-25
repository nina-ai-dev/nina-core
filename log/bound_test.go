package log

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func opened(t *testing.T) *Log {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "nina.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// left: her log's rows as "stream/kind@at", in their order.
func left(t *testing.T, l *Log) []string {
	t.Helper()
	var out []string
	if err := l.Read(context.Background(), 0, func(e Event) error {
		out = append(out, fmt.Sprintf("%s/%s@%g", e.Stream, e.Kind, e.At))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// a log of three streams over ten days: tick and sys are a trace, timers is her state. Day d has, in this order, a
// tick/said, a sys/read and a timers/set. Before day 1 comes her log's first row (a sys/read like many after it), and
// days 2 and 3 have the only two sys/loaded: the newest of that kind is itself old.
func tenDays(t *testing.T, l *Log) {
	t.Helper()
	add := func(at float64, stream, kind string) {
		if _, err := l.Append(at, stream, kind, "", "", map[string]float64{"at": at}, 1); err != nil {
			t.Fatal(err)
		}
	}
	add(0.5, "sys", "read")
	for d := 1.0; d <= 10; d++ {
		add(d, "tick", "said")
		add(d, "sys", "read")
		add(d, "timers", "set")
		if d == 2 || d == 3 {
			add(d, "sys", "loaded")
		}
	}
}

// BY AGE: the named streams' rows older than the time are gone; the other stream is whole, old rows included; the rows
// from that time on are all there. KEPT WHATEVER THEIR AGE: the newest row of a kind (sys/loaded of day 3, and not the
// one of day 2: the latest of its kind still answers) and her log's first row, though many of its kind are newer. It says how many it deleted. CONTROL: with no stream named, or
// neither bound given, nothing is deleted.
func TestBoundTakesTheOldRowsOfTheNamedStreamsOnly(t *testing.T) {
	l := opened(t)
	tenDays(t, l)
	all := left(t, l)
	for _, c := range []struct {
		streams []string
		before  float64
		most    int64
	}{{nil, 8, 0}, {[]string{"tick", "sys"}, 0, 0}} {
		if n, err := l.Bound(c.streams, c.before, c.most); err != nil || n != 0 || len(left(t, l)) != len(all) {
			t.Fatalf("CONTROL %v: deleted %d (%v), %d rows left of %d", c, n, err, len(left(t, l)), len(all))
		}
	}
	n, err := l.Bound([]string{"tick", "sys"}, 8, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := left(t, l)
	want := []string{"sys/read@0.5"} // her log's first row
	for d := 1; d <= 10; d++ {
		if d >= 8 {
			want = append(want, fmt.Sprintf("tick/said@%d", d), fmt.Sprintf("sys/read@%d", d))
		}
		want = append(want, fmt.Sprintf("timers/set@%d", d))
		if d == 3 {
			want = append(want, "sys/loaded@3")
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("left:\n%v\nwant:\n%v", got, want)
	}
	if int(n) != len(all)-len(want) {
		t.Errorf("it says %d deleted; %d are gone", n, len(all)-len(want))
	}
	if e, ok, err := l.Latest(context.Background(), "sys", "loaded"); err != nil || !ok || e.At != 3 {
		t.Errorf("the latest sys/loaded: %v %v %v", e, ok, err)
	}
	if at, ok, err := l.FirstAt(context.Background()); err != nil || !ok || at != 0.5 {
		t.Errorf("her log's first time: %v %v %v", at, ok, err)
	}
	// the numbering goes on, and a row written after is read after
	e, err := l.Append(11, "tick", "said", "", "", nil, 1)
	if rows := left(t, l); err != nil || e.Seq != int64(len(all))+1 || rows[len(rows)-1] != "tick/said@11" {
		t.Errorf("a row after the bound: seq %d (%v), last %v; want seq %d", e.Seq, err, rows[len(rows)-1], len(all)+1)
	}
}

// BY NUMBER: of the named streams together the newest N rows stay (and what is kept whatever its age); the other
// stream is whole. And in batches smaller than what is to go, the same is left as in one.
func TestBoundKeepsTheNewestRowsByNumber(t *testing.T) {
	for _, batch := range []int{2000, 3} {
		was := boundBatch
		boundBatch = batch
		l := opened(t)
		tenDays(t, l)
		n, err := l.Bound([]string{"tick", "sys"}, 0, 4)
		boundBatch = was
		if err != nil {
			t.Fatal(err)
		}
		got := left(t, l)
		want := []string{"sys/read@0.5"}
		for d := 1; d <= 10; d++ {
			if d >= 9 { // the newest four of tick and sys together: days 9 and 10
				want = append(want, fmt.Sprintf("tick/said@%d", d), fmt.Sprintf("sys/read@%d", d))
			}
			want = append(want, fmt.Sprintf("timers/set@%d", d))
			if d == 3 {
				want = append(want, "sys/loaded@3")
			}
		}
		if strings.Join(got, " ") != strings.Join(want, " ") || n != 17 {
			t.Errorf("batches of %d: deleted %d, left:\n%v\nwant 17 deleted and:\n%v", batch, n, got, want)
		}
	}
}

// BOTH BOUNDS: a row goes when it is too old OR beyond the number.
func TestBoundByAgeAndByNumberTogether(t *testing.T) {
	l := opened(t)
	tenDays(t, l)
	if _, err := l.Bound([]string{"tick"}, 4, 3); err != nil { // older than day 4, or beyond tick's newest three (8, 9, 10)
		t.Fatal(err)
	}
	var ticks []string
	for _, r := range left(t, l) {
		if strings.HasPrefix(r, "tick/") {
			ticks = append(ticks, r)
		}
	}
	sort.Strings(ticks)
	if got := strings.Join(ticks, " "); got != "tick/said@10 tick/said@8 tick/said@9" {
		t.Errorf("tick's rows left: %s", got)
	}
	if n := len(left(t, l)); n != 3+13+10 { // sys (11 read, 2 loaded) and timers (10) whole
		t.Errorf("%d rows left, want 26: the streams not named are whole", n)
	}
}

// A LOG BOUNDED NOW AND THEN STOPS GROWING, with no vacuum: the pages freed are used by the rows that come. Ten
// rounds of two thousand rows, bounded to the newest thousand after each: the file after the tenth is no larger than
// after the third. CONTROL: not bounded, it is more than twice as large.
func TestALogBoundedNowAndThenStopsGrowing(t *testing.T) {
	pages := func(l *Log) (n int64) {
		if err := l.db.QueryRow(`PRAGMA page_count`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	grow := func(bound bool) (third, tenth int64) {
		l := opened(t)
		text := strings.Repeat("a tool's whole answer ", 25) // about half a kilobyte a row
		for round := 1; round <= 10; round++ {
			var es []Entry
			for i := 0; i < 2000; i++ {
				es = append(es, Entry{At: float64(round), Stream: "sys", Kind: "read", Data: map[string]string{"text": text}, V: 1})
			}
			if _, err := l.AppendAll(es); err != nil {
				t.Fatal(err)
			}
			if bound {
				if _, err := l.Bound([]string{"sys"}, 0, 1000); err != nil {
					t.Fatal(err)
				}
			}
			if round == 3 {
				third = pages(l)
			}
		}
		return third, pages(l)
	}
	third, tenth := grow(true)
	if tenth > third+third/10 {
		t.Errorf("bounded after every round: %d pages after the third, %d after the tenth: it still grows", third, tenth)
	}
	if third, tenth := grow(false); tenth < 2*third {
		t.Errorf("CONTROL, not bounded: %d pages after the third, %d after the tenth", third, tenth)
	}
}

// A STREAM THAT WAS REPLAYED IS HER STATE AND IS NEVER BOUNDED: named with others, the whole call is refused in words
// that name it, and no row of any stream goes. Replay gives the stream's rows from the first, as a read from 0 does.
// CONTROL: the same call without that stream deletes.
func TestAStreamThatWasReplayedIsNeverBounded(t *testing.T) {
	l := opened(t)
	tenDays(t, l)
	all := len(left(t, l))
	var seen []float64
	if err := l.Replay(context.Background(), func(e Event) error { seen = append(seen, e.At); return nil }, "timers"); err != nil || len(seen) != 10 || seen[0] != 1 || seen[9] != 10 {
		t.Fatalf("replayed: %v %v, want timers' ten rows from the first", seen, err)
	}
	if got := l.Replayed(); len(got) != 1 || got[0] != "timers" {
		t.Errorf("replayed through this log: %v", got)
	}
	n, err := l.Bound([]string{"tick", "timers", "sys"}, 8, 0)
	if err == nil || !strings.Contains(err.Error(), `"timers"`) || n != 0 || len(left(t, l)) != all {
		t.Fatalf("her state named with others: %d deleted, %v, %d rows left of %d; want it refused and nothing deleted", n, err, len(left(t, l)), all)
	}
	if n, err := l.Bound([]string{"tick", "sys"}, 8, 0); err != nil || n == 0 {
		t.Errorf("CONTROL: without her state: %d deleted, %v", n, err)
	}
}
