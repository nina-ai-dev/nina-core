// Package seam names nina-core's packages: the common part of Nina, lifted out of nina-live (nina-split, s-06574e47;
// the user, 2026-12-22: "lift common parts in nina-core (new repo) and maintain two separate implementations, nina-car
// and nina-live"). nina-core is Apache-2.0: nina-car (Apache-2.0) builds on it, and nina-live (GPL-3.0) pins it. Its
// tests are the guards that keep it common:
//
//   - it is closed: every package of the module is in the set, and it imports neither product (nina-live, nina-car);
//   - it holds no home or Home Assistant types, plugin host, marketplace, HTTP panel or messaging: a product's world
//     comes to it as a domain (world.Domain), built by the product;
//   - its tests import only the set (they bring their own home: core's testHome);
//   - no module it is built from carries a GPL, LGPL or AGPL licence.
package seam

// Packages are the set's Go packages, as directories of the module.
var Packages = []string{
	"agenda",
	"cognition",
	"core",
	"dialoguegate",
	"display",
	"escalate",
	"explain",
	"glow",
	"habits",
	"held",
	"log",
	"music",
	"persona",
	"personas",
	"port",
	"prompts",
	"rigenv",
	"routines",
	"safehttp",
	"seam",
	"strain",
	"taste",
	"tasks",
	"timers",
	"view",
	"world",
}

// Data are the set's directories with no Go in them that go with it (prompts/ and personas/ hold their files
// beside their Go, and are packages).
var Data = []string{}
