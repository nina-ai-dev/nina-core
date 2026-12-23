package core

// webRadioFiles: the car's radio on her ontology, the worked example of s-9421bfa0 (3.2): play, next and stop, each a
// call of its plugin. It is a test's copy: the plugin ships its own.
var webRadioFiles = map[string]string{
	"domain.yaml": `display: the radio
line: "radio: the car's internet radio"
voice: line
program: web_radio.llp
clock: {beats: 1}
world: {in: [], out: [cmd, sounding, quiet]}
`,
	"host.yaml": `readings:
  tool: radio_readings
  verbs:
    RADIO_STOP: [[sounding], [quiet]]
`,
	"intent.yaml": `verbs:
  - {verb: RADIO_PLAY, meaning: "play a station (station)"}
  - {verb: RADIO_NEXT, meaning: "another station"}
  - {verb: RADIO_STOP, meaning: "stop the radio"}
slots:
  station: string
map:
  - {verb: RADIO_PLAY, atom: "cmd(play)", act: play}
  - {verb: RADIO_NEXT, atom: "cmd(next)", act: next}
  - {verb: RADIO_STOP, atom: "cmd(stop)", act: stop}
`,
	"port.llp": `catalog web_radio_port 1.
include "ontology/port/terms.llp".
type radio_player < individual open.
is_a(X, music) :- X : radio_player.
type radio_verb < offered {radio_play radio_next radio_stop}.
does(radio_play, begin, X) :- X : radio_player.
does(radio_next, begin, X) :- X : radio_player.
does(radio_stop, end, X) :- X : radio_player.
usual(radio_play).
persons(radio_next).                  % a person's only: her own idea of music is a play
type radio_command < command {play next stop}.
runs(radio_play, play).
runs(radio_next, next).
runs(radio_stop, stop).
`,
	"web_radio.llp": `catalog web_radio 1.
provenance text "design: the car's radio on Nina's ontology (s-9421bfa0); a test" "2026-12-23".
layers (dyn).
stages (serve).
namespace web_radio produce (dyn).
type verb {play next stop}.
pred cmd(verb) : web_radio.
pred sounding : web_radio.               % readings, one of the two, before a stop
pred quiet : web_radio.
pred done(verb) : web_radio.
pred refused(verb) : web_radio.
stage serve {
  %% The radio plays what was asked.
  play [dyn] : cmd(play) -o done(play).
  %% Another station.
  next [dyn] : cmd(next) -o done(next).
  %% The radio stops.
  stop [dyn] : cmd(stop) * $sounding -o done(stop).
  %% The radio is not playing.
  stop_none [dyn] : cmd(stop) * $quiet -o refused(stop).
}
`,
}
