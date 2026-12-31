package core

import "fmt"

// Tell: a host tells her director an occasion of its own (a car: "we are parked now, and somebody wanted a window opened
// then"), with the home held, and reads what is concluded. Nothing, and no error: nothing followed, or her director was busy; what it
// concludes then comes to Config.Late.
func (k *Core) Tell(atoms ...string) ([]string, error) {
	if k.gate == nil {
		return nil, fmt.Errorf("she has no rules to tell")
	}
	return k.tellHeld(k.gate, atoms...)
}
