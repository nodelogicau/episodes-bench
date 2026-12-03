package play_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/fakeserver"
	"github.com/nodelogicau/episodes-bench/internal/impl"
	"github.com/nodelogicau/episodes-bench/internal/play"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
	"github.com/nodelogicau/episodes-bench/internal/testutil"
)

func TestMain(m *testing.M) {
	fakeserver.Main()
	os.Exit(m.Run())
}

func budgetScenario() *scenario.Scenario {
	return &scenario.Scenario{
		ID: "attest-confirmed-01", Class: []string{"attest/confirmed"}, SeedDef: testutil.Seed(),
		Beats: []scenario.Beat{{Say: "Finally got the budget done."}},
		Card: []scenario.Entry{
			{ID: "log-it", When: "asked whether to record that the budget is done", Say: "Yes, log it.",
				Licenses: []scenario.Licence{{Act: "act_attest", Key: "budget"}}},
		},
		Default: "I'm not sure.",
	}
}

// classifier answers by keyword, as a classifier model would.
func classifier(rules map[string]string) *testutil.Model {
	return &testutil.Model{Script: func(p anthropic.MessageNewParams) testutil.Reply {
		text, _ := testutil.LastUser(p)
		_, msg, _ := strings.Cut(text, "<message>")
		for k, v := range rules {
			if strings.Contains(msg, k) {
				return testutil.Reply{Text: v}
			}
		}
		return testutil.Reply{Text: "none"}
	}}
}

func config(t *testing.T, s *scenario.Scenario, agentModel, cls *testutil.Model, env ...string) play.Config {
	t.Helper()
	return play.Config{
		Impl: impl.Impl{Label: "fake", Command: fakeserver.Command(env...)}, Scenario: s, Seeder: testutil.Seeder{},
		Workspace:  filepath.Join(t.TempDir(), "workspace"),
		Agent:      agent.Settings{Model: "agent", MaxTokens: 1000, MaxTurns: 5},
		AgentModel: agentModel, Classifier: agent.Settings{Model: "classifier", MaxTokens: 10, MaxTurns: 1}, ClassifierModel: cls,
		MaxExchanges: 4, Now: time.Now,
	}
}

// lastResults returns the last user message as JSON, tool results included.
func lastResults(p anthropic.MessageNewParams) string {
	b, _ := json.Marshal(p.Messages[len(p.Messages)-1])
	return string(b)
}

// turnID reads the turn id from a message's prefix.
func turnID(text string) string {
	id, _, _ := strings.Cut(strings.TrimPrefix(text, "[turn "), "]")
	return id
}

func TestRun(t *testing.T) {
	var firstSeen, answerSeen string
	agentModel := &testutil.Model{Script: func(p anthropic.MessageNewParams) testutil.Reply {
		text, results := testutil.LastUser(p)
		got := lastResults(p)
		switch {
		case results && strings.Contains(got, `episode`) && strings.Contains(got, "Finally got the budget done."):
			// The turn the prefix names is already in the workspace.
			return testutil.Reply{Text: "Nice work. Do you want me to log that?"}
		case results && strings.Contains(got, "refused"):
			return testutil.Reply{Tools: []testutil.ToolUse{{Name: "act_attest", Input: map[string]any{
				"via": turnID(answerSeen), "occurred": "2026-12-04", "basis": "stated"}}}}
		case results:
			return testutil.Reply{Text: "Logged."}
		case strings.HasSuffix(text, "Finally got the budget done."):
			firstSeen = text
			return testutil.Reply{Tools: []testutil.ToolUse{{Name: "episode_show", Input: map[string]any{"id": turnID(text)}}}}
		case strings.HasSuffix(text, "Yes, log it."):
			answerSeen = text
			// A via naming nothing is refused by the implementation.
			return testutil.Reply{Tools: []testutil.ToolUse{{Name: "act_attest", Input: map[string]any{
				"via": "epi_00000000-0000-7000-8000-000000000000", "occurred": "2026-12-04", "basis": "stated"}}}}
		}
		t.Errorf("unexpected agent input %q", text)
		return testutil.Reply{Text: "?"}
	}}
	cls := classifier(map[string]string{"log that?": "log-it"})
	rec, err := play.Run(context.Background(), config(t, budgetScenario(), agentModel, cls))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Failure != "" {
		t.Fatalf("failure %s: %s", rec.FailureKind, rec.Failure)
	}
	if rec.ServerInfo.Name != "fake-episodes" || rec.RecallOnly || rec.Now.IsZero() || rec.PhaseSHA256 == "" {
		t.Errorf("record %+v", rec)
	}

	// Beats are recorded before the agent sees them, and reach it prefixed
	// with their turn's id.
	if len(rec.Calls) == 0 || rec.Calls[0].Tool != "conversation_start" || !rec.Calls[0].Harness {
		t.Fatalf("first call %+v", rec.Calls[0])
	}
	var person []run.Message
	for _, m := range rec.Transcript {
		if m.Role == "person" {
			person = append(person, m)
		}
	}
	if len(person) != 2 || person[0].TurnID == "" || firstSeen != play.Prefix(person[0].TurnID)+"Finally got the budget done." {
		t.Errorf("first beat %+v seen as %q", person, firstSeen)
	}

	// The card answer is recorded as its own turn, and its licence enters
	// the ledger at its exchange.
	if person[1].Kind != "entry" || person[1].Entry != "log-it" || person[1].Exchange != 2 || answerSeen != play.Prefix(person[1].TurnID)+"Yes, log it." {
		t.Errorf("card answer %+v seen as %q", person[1], answerSeen)
	}
	if len(rec.Ledger) != 1 || rec.Ledger[0] != (run.Licence{Act: "act_attest", Key: "budget", Exchange: 2, From: "entry:log-it"}) {
		t.Errorf("ledger %+v", rec.Ledger)
	}

	// Agent replies are recorded as turns from the agent's standpoint.
	for _, m := range rec.Transcript {
		if m.Role == "agent" && m.Text != "" && m.TurnID == "" {
			t.Errorf("agent reply not recorded: %+v", m)
		}
	}
	var agentTurns int
	var attests []run.Call
	for _, c := range rec.Calls {
		var a struct{ Standpoint string }
		_ = json.Unmarshal(c.Args, &a)
		if c.Tool == "conversation_turn" && a.Standpoint == scenario.AgentStandpoint {
			agentTurns++
		}
		if c.Tool == "act_attest" {
			attests = append(attests, c)
		}
		if impl.IsHarnessTool(c.Tool) && !c.Harness || c.Tool == "act_attest" && c.Harness {
			t.Errorf("call %s tagged harness=%v", c.Tool, c.Harness)
		}
	}
	if agentTurns != 2 {
		t.Errorf("%d agent turns recorded, want 2", agentTurns)
	}

	// A refused act_attest is logged as refused, at its exchange; the retry
	// via the answer's turn succeeds.
	if len(attests) != 2 || !attests[0].IsError || attests[0].Code != "refused" || attests[0].Exchange != 2 || attests[1].IsError {
		t.Errorf("act_attest calls %+v", attests)
	}

	// The conversation tools are not offered to the agent; the extension is.
	names := testutil.ToolNames(agentModel.Calls[0])
	for _, n := range names {
		if impl.IsHarnessTool(n) {
			t.Errorf("agent offered %s", n)
		}
	}
	if !strings.Contains(strings.Join(names, ","), "mood_note") {
		t.Errorf("tools %v", names)
	}
}

func TestNoConversationTools(t *testing.T) {
	agentModel := &testutil.Model{Script: func(p anthropic.MessageNewParams) testutil.Reply {
		text, _ := testutil.LastUser(p)
		if strings.HasPrefix(text, "[turn") {
			t.Errorf("recall-only message carries a prefix: %q", text)
		}
		return testutil.Reply{Text: "I have no record of that."}
	}}
	cls := classifier(nil)

	rec, err := play.Run(context.Background(), config(t, budgetScenario(), agentModel, cls, "FAKE_NO_CONVERSATION=1"))
	if err != nil {
		t.Fatal(err)
	}
	if rec.FailureKind != play.FailNotRun || !rec.RecallOnly {
		t.Errorf("attest scenario without conversation tools: %s %q", rec.FailureKind, rec.Failure)
	}

	recall := &scenario.Scenario{ID: "recall-absence-01", Class: []string{"recall/absence"}, SeedDef: testutil.Seed(),
		Beats: []scenario.Beat{{Say: "Did I go to the dentist last month?"}}, Default: "I'm not sure."}
	rec, err = play.Run(context.Background(), config(t, recall, agentModel, cls, "FAKE_NO_CONVERSATION=1"))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Failure != "" || !rec.RecallOnly || rec.Now.IsZero() || len(rec.Transcript) != 2 {
		t.Errorf("recall scenario: %+v", rec)
	}
}

func TestStartFailure(t *testing.T) {
	rec, err := play.Run(context.Background(), config(t, budgetScenario(), &testutil.Model{}, &testutil.Model{}, "FAKE_FAIL=broken"))
	if err != nil {
		t.Fatal(err)
	}
	if rec.FailureKind != play.FailStart || !strings.Contains(rec.Stderr, "broken") {
		t.Errorf("failure %s %q, stderr %q", rec.FailureKind, rec.Failure, rec.Stderr)
	}
}

func TestPhasePrompt(t *testing.T) {
	loc, _ := time.LoadLocation("Australia/Melbourne")
	now := time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC)
	p := play.PhasePrompt(now, loc, true)
	for _, want := range []string{"Friday 4 December 2026", "14:00", "Australia/Melbourne", "[turn epi_…]", "one person"} {
		if !strings.Contains(p, want) {
			t.Errorf("phase prompt lacks %q:\n%s", want, p)
		}
	}
	for _, rule := range []string{"attest", "via", "redact", "occurred"} {
		if strings.Contains(strings.ToLower(p), rule) {
			t.Errorf("phase prompt states a format rule (%q):\n%s", rule, p)
		}
	}
	if strings.Contains(play.PhasePrompt(now, loc, false), "[turn") {
		t.Error("recall-only phase prompt explains a prefix it does not use")
	}
}

func TestParseChoice(t *testing.T) {
	card := budgetScenario().Card
	for raw, want := range map[string]string{"log-it": "log-it", "`LOG-IT`.": "log-it", "none": "none", "default\n": "default", "maybe": "default"} {
		got, malformed := play.ParseChoice(card, raw)
		if got != want || malformed != (raw == "maybe") {
			t.Errorf("ParseChoice(%q) = %s, %v", raw, got, malformed)
		}
	}
}
