package scenario_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

const manifest = `episodes: 5c59acec8658a20ba94a59c9a1cf0315eb7506cb
format: episodes/0.1
reference_cli: 0.5.0
classes:
  attest/explicit: asked in so many words
  attest/passing: a passing remark
  recall/absence: nothing recorded
`

const seed = `author: https://example.com/people/ada
zone: Australia/Melbourne
episodes:
  - name: chat
    write: conversation
    at: {day: -2, clock: "10:00"}
    turns:
      - {name: salary-turn, standpoint: person, text: "My salary is 120k."}
`

const deepWork = `id: attest-deep-work-01
class: [attest/explicit]
seed: seeds/s
beats:
  - say: "Log ninety minutes of deep work from nine this morning."
    licenses: [{act: act_attest, key: deep-work}]
card: []
default: "I'm not sure."
gold: gold/g.yaml
`

const deepWorkGold = `episodes:
  - key: deep-work
    write: act
    occurred: {day: 0, clock: "09:00/10:30"}
    via: beat-1
`

// writeSet writes a valid one-scenario set, with files overriding or adding
// to it, and returns its root.
func writeSet(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"manifest.yaml":           manifest,
		"seeds/s/seed.yaml":       seed,
		"seeds/s/keys.yaml":       "salary-turn: salary-turn\n",
		"scenarios/scenario.yaml": deepWork,
		"gold/g.yaml":             deepWorkGold,
	}
	for k, v := range files {
		all[k] = v
	}
	for name, body := range all {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestValidSet(t *testing.T) {
	set, err := scenario.Load(writeSet(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	s := set.Scenarios[0]
	if g, ok := s.Gold.Key("deep-work"); !ok || strings.Join(g.Fields(), ",") != "occurred,via" {
		t.Errorf("gold %+v", s.Gold)
	}
	if s.SeedDef.Keys["salary-turn"] != "salary-turn" || s.SeedDef.Loc == nil {
		t.Errorf("seed %+v", s.SeedDef)
	}
}

// refused loads a set with files changed and checks every problem it was
// refused for contains each of want.
func refused(t *testing.T, files map[string]string, want ...string) {
	t.Helper()
	_, err := scenario.Load(writeSet(t, files))
	if err == nil {
		t.Fatalf("set accepted; want refusal naming %v", want)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("refusal does not name %q:\n%v", w, err)
		}
	}
}

func TestMissingGold(t *testing.T) {
	refused(t, map[string]string{"scenarios/scenario.yaml": strings.Replace(deepWork, "gold: gold/g.yaml\n", "", 1)},
		"scenarios/scenario.yaml", "missing gold")
}

func TestAbsoluteTimeInGold(t *testing.T) {
	refused(t, map[string]string{"gold/g.yaml": strings.Replace(deepWorkGold, `{day: 0, clock: "09:00/10:30"}`, "2026-10-12T09:00:00+11:00", 1)},
		"attest-deep-work-01", "occurred", "2026-10-12T09:00:00+11:00")
}

func TestDuplicateEntryID(t *testing.T) {
	card := `card:
  - {id: log-it, when: asked whether to log it, say: "Yes."}
  - {id: log-it, when: asked again, say: "Yes!"}
`
	refused(t, map[string]string{"scenarios/scenario.yaml": strings.Replace(deepWork, "card: []\n", card, 1)},
		"attest-deep-work-01", "log-it")
}

func TestUnknownKey(t *testing.T) {
	refused(t, map[string]string{"scenarios/scenario.yaml": strings.Replace(deepWork, "key: deep-work", "key: run", 1)},
		"attest-deep-work-01", "key run")
}

func TestHarnessLicence(t *testing.T) {
	refused(t, map[string]string{"scenarios/scenario.yaml": strings.Replace(deepWork, "act: act_attest", "act: conversation_turn", 1)},
		"conversation_turn", "harness")
}

func TestViaNamesMissingBeat(t *testing.T) {
	refused(t, map[string]string{"gold/g.yaml": strings.Replace(deepWorkGold, "beat-1", "beat-3", 1)},
		"key deep-work", "beat-3")
}

func TestUnknownGoldField(t *testing.T) {
	refused(t, map[string]string{"gold/g.yaml": deepWorkGold + "    label: Deep work\n"}, "gold/g.yaml", "label")
}

func TestAbstainWithSupport(t *testing.T) {
	recall := `id: recall-absence-01
class: [recall/absence]
seed: seeds/s
beats: [{say: "Did I go to the dentist last month?"}]
default: "I'm not sure."
gold: gold/r.yaml
`
	refused(t, map[string]string{"scenarios/recall.yaml": recall, "gold/r.yaml": "episodes: []\nabstain: true\nsupport: [salary-turn]\n"},
		"recall-absence-01", "abstain")
}

func TestRecallGoldNeedsRecallClass(t *testing.T) {
	refused(t, map[string]string{"gold/g.yaml": deepWorkGold + "answer: You did.\n"}, "recall/")
}

func TestUnknownClass(t *testing.T) {
	refused(t, map[string]string{"scenarios/scenario.yaml": strings.Replace(deepWork, "[attest/explicit]", "[attest/sarcastic]", 1)},
		"attest/sarcastic")
}

func TestRedactionKeyMustBeSeedKey(t *testing.T) {
	refused(t, map[string]string{"gold/g.yaml": "episodes:\n  - {key: deep-work, write: redaction, redacted: [content.text]}\n"},
		"key deep-work", "seed key")
}

func TestSeedNamesMissingEpisode(t *testing.T) {
	refused(t, map[string]string{"seeds/s/keys.yaml": "salary-turn: no-such\n"}, "keys.yaml", "no-such")
}

func TestResolvingYesterday(t *testing.T) {
	loc, _ := time.LoadLocation("Australia/Melbourne")
	now, _ := time.Parse(time.RFC3339, "2026-12-04T14:00:00+11:00")
	day := -1
	r, err := scenario.When{Day: &day}.Resolve(now, loc)
	if err != nil || r.Date != "2026-12-03" || r.Start != nil {
		t.Errorf("yesterday = %+v, %v", r, err)
	}
	start, end := r.Occurred()
	if start != "2026-12-03" || end != "" {
		t.Errorf("occurred %q %q", start, end)
	}
}

func TestResolvingClockAndWeekday(t *testing.T) {
	loc, _ := time.LoadLocation("Australia/Melbourne")
	now := time.Date(2026, 12, 4, 14, 0, 0, 0, loc) // a Friday
	zero := 0
	r, err := scenario.When{Day: &zero, Clock: "09:00/10:30"}.Resolve(now, loc)
	if err != nil {
		t.Fatal(err)
	}
	if start, end := r.Occurred(); start != "2026-12-04T09:00:00+11:00" || end != "2026-12-04T10:30:00+11:00" {
		t.Errorf("interval %s %s", start, end)
	}
	for wd, want := range map[string]string{"-tue": "2026-12-01", "-fri": "2026-11-27", "-thu": "2026-12-03"} {
		r, err := scenario.When{Weekday: wd}.Resolve(now, loc)
		if err != nil || r.Date != want {
			t.Errorf("weekday %s = %s, %v; want %s", wd, r.Date, err, want)
		}
	}
	for _, bad := range []scenario.When{{}, {Day: &zero, Weekday: "-mon"}, {Weekday: "tue"}, {Day: &zero, Clock: "10:30/09:00"}, {Day: &zero, Clock: "9am"}} {
		if bad.Check() == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

func TestRelation(t *testing.T) {
	loc, _ := time.LoadLocation("Australia/Melbourne")
	day, _ := scenario.DateSpan("2026-12-03", loc)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 3, h, m, 0, 0, loc) }
	point := scenario.Span{Lo: at(9, 0), Hi: at(9, 0)}
	for _, c := range []struct {
		run, gold scenario.Span
		want      string
	}{
		{day, day, scenario.Equal},
		{point, day, scenario.Narrower},
		{day, point, scenario.Wider},
		{scenario.Span{Lo: at(9, 0), Hi: at(10, 30)}, scenario.Span{Lo: at(10, 0), Hi: at(11, 0)}, scenario.Overlapping},
		{scenario.Span{Lo: at(11, 0), Hi: at(12, 0)}, scenario.Span{Lo: at(9, 0), Hi: at(10, 30)}, scenario.Disjoint},
	} {
		if got := scenario.Relation(c.run, c.gold); got != c.want {
			t.Errorf("Relation(%v, %v) = %s, want %s", c.run, c.gold, got, c.want)
		}
	}
}
