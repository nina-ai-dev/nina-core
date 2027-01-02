package tasks

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// These keys never go to a prompt or log. A different target, even on the
// very same card, cannot turn a refusal into a successful retry.
type receipts struct {
	refused map[string]string
	done    bool
	read    bool
}

func (r *receipts) record(name string, args map[string]any, status, words string) {
	b, err := jsonMarshal(args)
	key := name + string(b)
	switch status {
	case statusDone:
		r.done = true
		if err == nil {
			delete(r.refused, key)
		}
	case "refused", "error", "failed":
		if r.refused == nil {
			r.refused = make(map[string]string)
		}
		if strings.TrimSpace(words) == "" {
			words = heldNote
		}
		r.refused[key] = words
	}
}

// A plain negative can stand. For any other account of a refused action
// prefer its actual receipt; when something else was done, beside the
// answer and not in its place. The
// accounting question is an opportunity to correct the answer, not proof.
var negativeAccount = regexp.MustCompile(`(?i)^(nothing (was |has been )?[a-z]+|no [a-z]+ (was )?[a-z]+|i (did not|could not|couldn't|didn't) [a-z]+( the [a-z]+)?)\.?$`)
var completion = regexp.MustCompile(`(?i)\b((i |i have |i've )?(done|completed|cancelled|canceled|opened|closed|booked|sent|switched|turned (on|off))|timer (is )?set|i (have )?set)\b`)

func (r receipts) hold(answer string, account bool) string {
	if negativeAccount.MatchString(strings.TrimSpace(answer)) {
		return ""
	}
	if len(r.refused) > 0 {
		not := strings.Join(slices.Sorted(maps.Values(r.refused)), " ")
		if r.done && strings.TrimSpace(answer) != "" { // a part of it was done: what is said of that stays
			return strings.TrimSpace(answer) + " But not done: " + not
		}
		return "Not done. " + not
	}
	if account && !r.done && !r.read && completion.MatchString(answer) {
		return heldNote
	}
	return ""
}
