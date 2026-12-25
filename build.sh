#!/usr/bin/env bash
# Build and test nina-core (cgo: metis-lang's libmetis_rt runs the rules).
#   METIS_LANG_DIR  the metis-lang checkout (default ../perotheia-packages/metis-lang), its runtime built there
#                   (cmake) when missing
#   ./build.sh              → the test catalog's composition image (testdata/catalog/domains: nina-narratives
#                             devices/, its sibling), checked against image.golden, and the packages compile
#   ./build.sh test|vet [pkgs...]
#   ./build.sh shards PKG N OUT [FLAG...] → PKG's tests dealt out to N processes at once, their JSON in OUT; each FLAG
#                                 to the build of its test binary, -race in CI (ci/shards.sh)
set -euo pipefail
cd "$(dirname "$0")"
METIS_LANG_DIR="${METIS_LANG_DIR:-$(cd .. && pwd)/perotheia-packages/metis-lang}"
[ -f "$METIS_LANG_DIR/runtime/c/metis_rt.h" ] || { echo "no metis-lang runtime at $METIS_LANG_DIR (set METIS_LANG_DIR)" >&2; exit 1; }
RTLIB="$METIS_LANG_DIR/runtime/build"
[ -f "$RTLIB/CMakeCache.txt" ] || cmake -S "$METIS_LANG_DIR/runtime" -B "$RTLIB" > /dev/null
cmake --build "$RTLIB" --target metis_rt -j4 > /dev/null
export CGO_CFLAGS="-I$METIS_LANG_DIR/runtime/c"
export CGO_LDFLAGS="-L$RTLIB -Wl,-rpath,$RTLIB"
export METISC="${METISC:-$METIS_LANG_DIR/src/metisc}"   # core's rigs run the rules
if [ "${1:-}" = "shards" ]; then shift; exec ci/shards.sh "$@"; fi   # one package's tests in N processes at once
if [ "${1:-}" = "test" ] || [ "${1:-}" = "vet" ]; then
  verb=$1; shift
  exec go "$verb" "${@:-./...}"
fi
cat=testdata/catalog/domains
[ -d "$cat/" ] || { echo "no $cat: nina-narratives is its sibling (../nina-narratives)" >&2; exit 1; }
# the composition's image (build/ is not committed: image.golden pins its hash)
out=$(cd "$cat" && "$METISC" build .)
grep -E '^(image|result)' <<<"$out"
built=$(grep -o '^image home v-[0-9a-f]*' <<<"$out" | grep -o 'v-[0-9a-f]*' | head -1)
[ "$built" = "v-$(cat "$cat/image.golden")" ] || {
  rm -rf "$cat/build/home.image.$built"
  echo "the composition's image ($built) is not image.golden's (nina-narratives devices/)" >&2; exit 1; }
for d in "$cat"/build/home.image.v-*; do [ "$d" = "$cat/build/home.image.$built" ] || rm -rf "$d"; done   # one image: a start refuses two
# her planner's sandbox (the ontology beside the catalog's domains: core/plan.go)
ont="$(cd "$cat" && cd -P . && cd .. && pwd)/ontology"
plan="$ont/plan"; [ -f "$plan/domain.yaml" ] || plan=$(dirname "$(ls "$ont"/*/plan/domain.yaml 2>/dev/null | head -1)")
if [ -f "$plan/domain.yaml" ]; then
  rm -rf "$plan/build"
  (cd "$plan" && "$METISC" --link . -o build --serve sandbox.llp) | grep -E '^(image|result)'
fi
go build ./...
echo "built: the test catalog's image, the packages"
