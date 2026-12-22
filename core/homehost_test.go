package core

import (
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/nina-ai-dev/nina-home/homehost"
)

// The home core runs on in these tests is nina-home's host, registered by importing it, as nina-live does (nina-split
// step 8b: the toolchain registers no home of its own). Without it the members would run on flat weights and the
// devices member would not load. CONTROL: the registered packages are the home's, not none.
func TestTheTestsRunOnNinaHomesHost(t *testing.T) {
	got := metishome.DomainPackages()
	if len(got) == 0 || len(got) != len(homehost.Packages) {
		t.Fatalf("the domain's packages %v, want the home's %v: import nina-home's homehost", got, homehost.Packages)
	}
}
