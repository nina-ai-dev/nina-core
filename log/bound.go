package log

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// A bound for the streams of her log that are a trace of what she did (which rules fired, what a tool answered),
// where nothing ever took a row away: in a machine that runs for years (a car) they fill her partition.
//
// It is for streams that NOTHING REBUILDS FROM. A stream her state is replayed from at her start (her timers, what she
// holds, her settings) must never be named: a row taken from it changes what she is after a restart. Whoever names the
// streams answers for that (core.HistoryStreams).

// Replay reads a stream from its first row, for whoever rebuilds from it what she is (her timers, what she holds,
// her settings), and marks the stream as her state: Bound refuses a stream that was replayed through this log.
// Whoever needs a stream's rows however old they are reads it so, and not with Read from 0.
func (l *Log) Replay(ctx context.Context, f func(Event) error, stream string) error {
	l.mu.Lock()
	if l.state == nil {
		l.state = map[string]bool{}
	}
	l.state[stream] = true
	l.mu.Unlock()
	return l.Read(ctx, 0, f, stream)
}

// Replayed: the streams replayed through this log so far, in order of their names.
func (l *Log) Replayed() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, 0, len(l.state))
	for s := range l.state {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

// boundBatch: how many rows one statement deletes: a write of hers waits for one batch at most.
var boundBatch = 2000

// Bound deletes the rows of the named streams that are older than before (a time; 0: no bound by age) or beyond the
// newest most rows of those streams together (0: no bound by number). → how many it deleted.
//
// Kept whatever their age: the newest row of each kind of each named stream, so that every "the latest of this kind"
// (Latest, LastAt) answers as before; and her log's first row (FirstAt: since when she is there). The last row of her
// log is the newest of its kind, so the numbering goes on from where it was.
//
// A stream that was replayed through this log (Replay) is her state: named here, nothing at all is deleted and the
// error says which stream it was.
//
// The file does not shrink by it (that is Vacuum, which rewrites the whole file); the pages freed are used by the rows
// that come, so a log bounded now and then stops growing.
func (l *Log) Bound(streams []string, before float64, most int64) (deleted int64, err error) {
	if len(streams) == 0 || before <= 0 && most <= 0 {
		return 0, nil
	}
	in := "?" + repeat(",?", len(streams)-1)
	named := make([]any, len(streams))
	l.mu.Lock()
	for i, s := range streams {
		named[i] = s
		if l.state[s] {
			l.mu.Unlock()
			return 0, fmt.Errorf("log: the stream %q is replayed at her start: it is her state, and nothing was bounded", s)
		}
	}
	l.mu.Unlock()
	var cut int64 // a row at or before it is beyond the newest most
	if most > 0 {
		err = l.db.QueryRow(`SELECT seq FROM events WHERE stream IN (`+in+`) ORDER BY seq DESC LIMIT 1 OFFSET ?`, append(named[:len(named):len(named)], most)...).Scan(&cut)
		if err == sql.ErrNoRows {
			cut, err = 0, nil
		}
		if err != nil {
			return 0, err
		}
	}
	keep := []string{"0"}
	rows, err := l.db.Query(`SELECT MAX(seq) FROM events WHERE stream IN (`+in+`) GROUP BY stream, kind UNION SELECT MIN(seq) FROM events`, named...)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var seq sql.NullInt64
		if err = rows.Scan(&seq); err != nil {
			rows.Close()
			return 0, err
		}
		if seq.Valid {
			keep = append(keep, strconv.FormatInt(seq.Int64, 10))
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, err
	}
	q := `DELETE FROM events WHERE seq IN (SELECT seq FROM events WHERE stream IN (` + in + `) AND (at < ? OR seq <= ?)` +
		` AND seq NOT IN (` + strings.Join(keep, ",") + `) LIMIT ?)`
	args := append(named[:len(named):len(named)], before, cut, boundBatch)
	for {
		r, err := l.db.Exec(q, args...)
		if err != nil {
			return deleted, err
		}
		n, err := r.RowsAffected()
		deleted += n
		if err != nil || n < int64(boundBatch) {
			return deleted, err
		}
	}
}
