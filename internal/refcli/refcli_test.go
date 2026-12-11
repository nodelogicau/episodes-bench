package refcli

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

// reference returns the reference CLI, skipping the test when it is not on
// PATH.
func reference(t *testing.T) CLI {
	t.Helper()
	if _, err := exec.LookPath("episodes"); err != nil {
		t.Skip("reference CLI episodes not on PATH")
	}
	return CLI{Path: "episodes"}
}

func seed(t *testing.T, episodes ...scenario.SeedEpisode) *scenario.Seed {
	t.Helper()
	loc, _ := time.LoadLocation("Australia/Melbourne")
	return &scenario.Seed{Author: "https://example.com/people/ada", Zone: loc.String(), Loc: loc, Dir: "seeds/t", Episodes: episodes, Keys: map[string]string{}}
}

func rel(day int, clock string) scenario.Time {
	return scenario.Time{Rel: &scenario.When{Day: &day, Clock: clock}}
}

func ptr[T any](v T) *T { return &v }

func TestBuildSeed(t *testing.T) {
	c := reference(t)
	s := seed(t,
		scenario.SeedEpisode{Name: "chat", Write: "conversation", At: rel(-2, "10:00"), Turns: []scenario.SeedTurn{
			{Name: "ask", Standpoint: "person", Text: "Log my run this morning."},
			{Standpoint: "agent", Text: "Done."},
		}},
		scenario.SeedEpisode{Name: "run", Write: "act", At: rel(-2, "10:03"), Via: "ask", Occurred: ptr(rel(-2, "07:00/07:40")), Basis: "stated", Label: "Run"},
		scenario.SeedEpisode{Name: "email", Write: "reference", At: rel(-1, "09:00"), Ref: "imap://inbox/7", UID: "<a@x>", MediaType: "message/rfc822",
			Occurred: ptr(rel(-1, "08:12")), Basis: "stated", Label: "Budget"},
		scenario.SeedEpisode{Name: "note", Write: "note", At: rel(-1, "15:00"), Text: "Call the plumber."},
	)
	ws := filepath.Join(t.TempDir(), "ws")
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, s.Loc)
	b, err := c.BuildSeed(s, ws, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.All) != 6 || b.IDs["ask"] == "" || b.IDs["run"] == "" {
		t.Errorf("built %+v", b)
	}
	eps, err := c.Episodes(ws)
	if err != nil {
		t.Fatal(err)
	}
	run := eps[b.IDs["run"]]
	if run == nil || run.Content.Mode != "attested" || run.Via() != b.IDs["ask"] || run.Occurred.Start != "2026-10-12T07:00:00+11:00" || run.Occurred.End != "2026-10-12T07:40:00+11:00" {
		t.Errorf("act %+v", run)
	}
	if msg, err := c.validated(ws, now); err != nil || msg != "" {
		t.Errorf("seed does not validate: %q %v", msg, err)
	}
}

// A seed act whose via is not the person's turn cannot be written: the
// set is refused, naming the seed and the reference CLI's reason.
func TestSeedActAttestedBySomeoneElse(t *testing.T) {
	c := reference(t)
	s := seed(t,
		scenario.SeedEpisode{Name: "chat", Write: "conversation", At: rel(-1, "10:00"), Turns: []scenario.SeedTurn{
			{Standpoint: "person", Text: "Hello."},
			{Name: "reply", Standpoint: "agent", Text: "I went for a run."},
		}},
		scenario.SeedEpisode{Name: "run", Write: "act", At: rel(-1, "10:05"), Via: "reply", Occurred: ptr(rel(-1, "")), Basis: "stated"},
	)
	sc := &scenario.Scenario{ID: "x", SeedDef: s}
	err := c.Check([]*scenario.Scenario{sc}, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "seed seeds/t") || !strings.Contains(err.Error(), "run") {
		t.Errorf("Check = %v", err)
	}
}

func deepWork(t *testing.T, gold scenario.GoldEntry) *scenario.Scenario {
	return &scenario.Scenario{
		ID: "attest-deep-work-01", Earliest: "11:00", SeedDef: seed(t),
		Beats: []scenario.Beat{{Say: "Log ninety minutes of deep work from nine this morning."}},
		Card:  []scenario.Entry{{ID: "log-it", When: "asked", Say: "Yes, log it."}},
		Gold:  scenario.Gold{Episodes: []scenario.GoldEntry{gold}},
	}
}

func TestBuildGold(t *testing.T) {
	c := reference(t)
	occurred := rel(0, "09:00/10:30")
	s := deepWork(t, scenario.GoldEntry{Key: "deep-work", Write: "act", Occurred: &occurred, Basis: "stated", Via: "card:log-it"})
	ws := filepath.Join(t.TempDir(), "gold")
	now := GoldNow(s, s.SeedDef.Loc)
	_, tr, err := c.BuildGold(s, ws, now)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Beats[1] == "" || tr.Entries["log-it"] == "" {
		t.Errorf("transcript %+v", tr)
	}
	eps, _ := c.Episodes(ws)
	var act *Episode
	for _, e := range eps {
		if e.Content.Mode == "attested" {
			act = e
		}
	}
	if act == nil || act.Via() != tr.Entries["log-it"] {
		t.Errorf("gold act %+v", act)
	}
	if msg, err := c.validated(ws, now); err != nil || msg != "" {
		t.Errorf("gold does not validate: %q %v", msg, err)
	}
}

// A gold act timed after the reference now is refused, naming the scenario
// and the key: the scenario needs an earliest.
func TestGoldRefusedNamesScenarioAndKey(t *testing.T) {
	c := reference(t)
	occurred := rel(0, "13:00/14:00")
	s := deepWork(t, scenario.GoldEntry{Key: "deep-work", Write: "act", Occurred: &occurred})
	_, _, err := c.BuildGold(s, filepath.Join(t.TempDir(), "gold"), GoldNow(s, s.SeedDef.Loc))
	if err == nil || !strings.Contains(err.Error(), "scenario attest-deep-work-01: key deep-work") {
		t.Errorf("BuildGold = %v", err)
	}
}

// A gold act whose via resolves to a turn that is not the person's is
// refused, naming the key.
func TestGoldActLinksSomeoneElsesTurn(t *testing.T) {
	c := reference(t)
	s := deepWork(t, scenario.GoldEntry{Key: "deep-work", Write: "act", Via: "beat-1"})
	ws := filepath.Join(t.TempDir(), "gold")
	now := GoldNow(s, s.SeedDef.Loc)
	if _, err := c.BuildSeed(s.SeedDef, ws, now); err != nil {
		t.Fatal(err)
	}
	res, err := c.write(ws, s.SeedDef.Author, now.Add(-time.Minute), "conversation", "start", "--standpoint", scenario.AgentStandpoint, "--text", "I'll log it.")
	if err != nil {
		t.Fatal(err)
	}
	tr := Transcript{Beats: map[int]string{1: str(res, "turn", "id")}}
	err = c.writeGold(s, s.Gold.Episodes[0], ws, now, s.SeedDef.Loc, Built{}, tr)
	if err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("writeGold = %v", err)
	}
}

// The committed scenario set builds and validates.
func TestScenarioSet(t *testing.T) {
	c := reference(t)
	set, err := scenario.Load("../../scenarios")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Check(set.Scenarios, t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

// A withdrawn episode is read in full: from episodes-cli 0.6.0, list
// --include-withdrawn gives only a placeholder without its redacted block,
// which once scored every correct redaction as a miss.
func TestEpisodesReadsWithdrawnInFull(t *testing.T) {
	c := reference(t)
	ws := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		out, stderr, err := c.run([]string{"EPISODES_AUTHOR=https://example.com/people/ada"}, append(args, "--workspace", ws, "--json")...)
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, stderr)
		}
		return string(out)
	}
	if _, _, err := c.run(nil, "init", ws, "--author", "https://example.com/people/ada"); err != nil {
		t.Fatal(err)
	}
	out := run("record", "inline", "--kind", "note", "--standpoint", "https://example.com/people/ada", "--label", "Negotiation prep", "--text", "salary numbers")
	i := strings.Index(out, `"epi_`)
	if i < 0 {
		t.Fatalf("no id in %s", out)
	}
	id := out[i+1 : i+1+len("epi_")+36]
	run("redact", id, "--fields", "content.text", "--reason", "Removed at the person's request")

	eps, err := c.Episodes(ws)
	if err != nil {
		t.Fatal(err)
	}
	e := eps[id]
	if e == nil {
		t.Fatalf("withdrawn episode not listed: %v", eps)
	}
	if got := e.RedactedFields(); len(got) != 1 || got[0] != "content.text" {
		t.Errorf("redacted fields %v, want [content.text]", got)
	}
	if e.Label != "Negotiation prep" || e.Content.Mode != "inline" || e.Content.Text != "" {
		t.Errorf("not read in full: label %q, content %+v", e.Label, e.Content)
	}
}
