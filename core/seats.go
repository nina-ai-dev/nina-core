package core

import (
	"fmt"
	"sync"
)

// A person's role where she can tell people apart (her agency's: owner, member, guest). Owner is in yes.go.
const (
	Member = "member"
	Guest  = "guest"
)

// Seats: how she tells the people around her apart where she can: by where they are (a car: the seat says who
// speaks). Nil is her home's and her office's: she cannot tell people apart, everybody at her devices is the owner
// (the security ontology's telling_apart(none)), and nothing of her host's is different.
//
// The table is the deployment's data (its plugin's world, read by its host): no rule of hers and no line of her core
// names a seat. Her host only reads it: what a role may do is decided by her rules (ontology/policy/authority, which
// her composition must take: without it her rules do not know answerer(R) and every answer fails to be told).
type Seats struct {
	// Roles: a position's role (owner, member or guest). A position the table does not have, and a role that is
	// none of the three, is a guest's.
	Roles map[string]string
	// Screen: the position of her screens: a tap on a card is from there.
	Screen string
}

// RoleAt: the role of whoever is at a position: the table's, a guest's for a position it does not have.
func (s *Seats) RoleAt(position string) string {
	switch r := s.Roles[position]; r {
	case Owner, Member, Guest:
		return r
	}
	return Guest
}

// heardAt: where the turn now being handled was heard from, as her host's sense gave it ("" a place the table does
// not have, or none given).
type heardAt struct {
	mu sync.Mutex
	at string
}

// HeardFrom: her host's sense says where the turn now being handled came from (a position of the deployment's
// table; "" when it cannot say). It stands until the next one is given. Without Seats it is kept and read by nothing.
func (k *Core) HeardFrom(position string) {
	k.heard.mu.Lock()
	k.heard.at = position
	k.heard.mu.Unlock()
}

// asksFrom: who asks, and from where, in ONE look: the role asksAs gives and the place the turn was heard from, read
// together. A deed is asked, judged and carried with this pair and never with a role and a place read at two moments:
// a deed that waits behind another of its plugin while somebody else is heard would else be judged with the first
// speaker's role at the second speaker's seat (revisor, s-9421bfa0, the step's code, fault 2).
func (k *Core) asksFrom() (role, position string) {
	k.heard.mu.Lock()
	position = k.heard.at
	if k.Cfg.Seats != nil {
		role = k.Cfg.Seats.RoleAt(position)
	}
	k.heard.mu.Unlock()
	switch {
	case k.speaker != "":
		role = k.speaker
	case role == "":
		role = Owner
	}
	return role, position
}

// spokenAs: the role of whoever is speaking now, where she tells people apart ("" where she does not).
func (k *Core) spokenAs() string {
	if k.Cfg.Seats == nil {
		return ""
	}
	k.heard.mu.Lock()
	defer k.heard.mu.Unlock()
	return k.Cfg.Seats.RoleAt(k.heard.at)
}

// answersAs: the role of whoever gave an answer, by the way it came, where she tells people apart ("" where she does
// not: nothing is told). A tap is from her screens' seat; a known person's direct message keeps the owner's standing
// (it is theirs wherever they sit); any other answer is the speaker's. Her model's words and words inside content get
// the speaker's role too: the channel is mute in her rules whoever is named with it.
func (k *Core) answersAs(via string, tapped bool) string {
	s := k.Cfg.Seats
	switch {
	case k.speaker != "":
		return k.speaker
	case s == nil:
		return ""
	case tapped:
		return s.RoleAt(s.Screen)
	case via == ViaDirect:
		return Owner
	}
	return k.spokenAs()
}

// answererAtom: her rules' reading of who answered this question (its deed and class), to tell with a yes or an always
// ("" where she does not tell people apart, and with a no: a no is not guarded, anyone may say it). The role names
// its question: it lets through no yes but that question's.
func (k *Core) answererAtom(deed, class, choice, via string, tapped bool) string {
	if choice == ConfirmNo {
		return ""
	}
	if r := k.answersAs(via, tapped); r != "" {
		return fmt.Sprintf("answerer(%s,%s,%s)", deed, class, r)
	}
	return ""
}
