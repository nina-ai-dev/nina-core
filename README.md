# nina-core

The common part of Nina, the home and car companion: her loop and dialogue gate, her world kept by an event log,
her tasks, timers, routines, agenda, music and taste, her persona, and the explainer. Two products build on it, and
each keeps its own transport:

- **nina-live** (GPL-3.0, Android first): the plugin host, the marketplace and the HTTP panel; her home is its domain.
- **nina-car** (Apache-2.0): the Qt view, gRPC, and the cabin's world and ontology.

nina-core names no product's domain. A product builds its world's domain (`world.Domain`: a semantic-world domain
with its beliefs, board, lines and snapshot) and gives it to her core (`core.Config.Domain`). Her core reads that
domain through two faces, `world.Self` and `world.Places`.

## Layout

One directory per package. `seam/` names them all (`seam.Packages`) and guards them. Its tests refuse:
- an import of a product;
- a home or Home Assistant type;
- the plugin host or messaging;
- a test that imports outside the set;
- a module under the GPL.

`prompts/` holds her prompts. `testdata/catalog/` is the test catalog: her persona, her character, a test home's map,
and `domains`, a link to nina-narratives' `devices/` beside this repository.

## Build and test

Check these out beside nina-core:
- nina-narratives, together with the plugin repositories its `devices/` links into (nina-household-plugin,
  nina-ha-plugin, nina-google-plugin and nina-personality-plugin);
- metis-lang, at `../perotheia-packages/metis-lang` or wherever `METIS_LANG_DIR` points.

Then:

```
./build.sh                       # the test catalog's composition image, checked against image.golden; the packages compile
./build.sh vet ./...
./build.sh test -count=1 ./...
```

CI (`.github/workflows/ci.yml`) checks the same repositories out and runs those three steps.

## One look

What is judged and what is logged come from one value. Whatever her rules are told of a live source (the car's state,
who asks and from where, a reading) is read once, into a variable, and that variable is what is judged, what is acted
on and what her log says: a second look at the source may read something else, and then her log explains a decision
that was not the one taken. This fault was found three times in one day (the judging step's role and seat; a reading
at need; `CarChanged`), each time where a constant in a test had hidden it: test it with a source that answers
differently at each look.

## History

nina-core was lifted from nina-live with its history: the commits that touched these packages, on 2026-12-22.
Host and person names in that history are replaced by pseudonyms (Hestia, atrium), and the author's address by
the GitHub noreply form.

## Licence

Apache-2.0 (LICENSE).
