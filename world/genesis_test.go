package world

import (
	"context"
	"path/filepath"
	"testing"

	semhome "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// A log written before her world took its domain from the product (nina-split 2c) opens as the same configuration:
// the genesis of the same map, members and parameters hashes as it did, so a start after the update writes no new
// genesis and keeps its snapshot. 2cba1aa3236ec690 is af6f446's formula (the home's Params typed) for cfg("golden")
// on this map; nina-live's own golden is the value its unrenamed map had then (52d72b3b057e89eb). The test map's
// entity names were made up on 2026-12-22 (revisor's review of step 3), which changed the map's hash.
func TestTheGenesisHashIsTheOneWrittenBeforeTheDomainWasTheProducts(t *testing.T) {
	open := func(c Config) string {
		l, err := nlog.Open(filepath.Join(t.TempDir(), "n.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		w, _, err := Open(context.Background(), l, c)
		if err != nil {
			t.Fatal(err)
		}
		return w.genesis
	}
	if g := open(cfg("golden")); g != "2cba1aa3236ec690" {
		t.Fatalf("the genesis: %s, before %s", g, "2cba1aa3236ec690")
	}
	// CONTROL: other parameters are another configuration
	c := cfg("golden")
	p := semhome.DefaultParams
	p.Grace *= 2
	c.Params = p
	if g := open(c); g == "2cba1aa3236ec690" {
		t.Fatal("the parameters are not in the genesis")
	}
}
