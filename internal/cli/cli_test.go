package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/cli"
	"github.com/nodelogicau/episodes-bench/internal/fakeserver"
	"github.com/nodelogicau/episodes-bench/internal/report"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/testutil"
)

func TestMain(m *testing.M) {
	fakeserver.Main()
	os.Exit(m.Run())
}

type env struct {
	out, errb bytes.Buffer
	vars      map[string]string
	providers int
	model     agent.Provider
	now       func() time.Time
}

func (e *env) deps() cli.Deps {
	now := e.now
	if now == nil {
		now = func() time.Time { return time.Date(2026, 10, 31, 1, 2, 3, 0, time.UTC) }
	}
	return cli.Deps{
		Stdout: &e.out, Stderr: &e.errb,
		Getenv: func(k string) string { return e.vars[k] },
		NewProvider: func(agent.Settings, string) (agent.Provider, error) {
			e.providers++
			return e.model, nil
		},
		Now: now,
	}
}

const refImpl = "ref=episodes serve --mcp --conversation-tools --workspace {workspace}"

func TestDryRunWithoutKey(t *testing.T) {
	e := &env{vars: map[string]string{}}
	code := cli.Run(context.Background(), []string{"run", "--dry-run", "--scenarios", "../../scenarios", "--results", t.TempDir(),
		"--impl", refImpl, "--classes", "attest/explicit"}, e.deps())
	if code != 0 {
		t.Fatalf("exit %d: %s", code, e.errb.String())
	}
	if !strings.Contains(e.out.String(), "Plan (run)") || e.providers != 0 {
		t.Errorf("plan %q, providers %d", e.out.String(), e.providers)
	}
}

func TestRefusesWithoutKey(t *testing.T) {
	e := &env{vars: map[string]string{}}
	code := cli.Run(context.Background(), []string{"run", "--scenarios", "../../scenarios", "--impl", "ref=x {workspace}"}, e.deps())
	if code != 1 || !strings.Contains(e.errb.String(), "ANTHROPIC_API_KEY is not set") || e.providers != 0 {
		t.Errorf("exit %d, stderr %q", code, e.errb.String())
	}
}

func TestRefusesWithoutEachRolesKey(t *testing.T) {
	e := &env{vars: map[string]string{"ANTHROPIC_API_KEY": "test"}}
	code := cli.Run(context.Background(), []string{"run", "--scenarios", "../../scenarios", "--impl", "ref=x {workspace}",
		"--classifier-provider", "openai"}, e.deps())
	if code != 1 || !strings.Contains(e.errb.String(), "OPENAI_API_KEY is not set") || e.providers != 0 {
		t.Errorf("exit %d, stderr %q", code, e.errb.String())
	}
}

func TestFlags(t *testing.T) {
	e := &env{vars: map[string]string{}}
	for _, args := range [][]string{
		{"run", "--impl", "a=x"},
		{"run", "--impl", "a=x {workspace}", "--impl", "a=y {workspace}"},
		{"run", "--effort", "extreme"},
		{"run", "--repeats", "0"},
		{"walk"},
	} {
		if code := cli.Run(context.Background(), args, e.deps()); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

// reference skips a test that needs the reference CLI when it is not on
// PATH.
func reference(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("episodes"); err != nil {
		t.Skip("reference CLI episodes not on PATH")
	}
}

// agentFor scripts an agent that logs yesterday's run as asked, from the
// turn id in the message's prefix, and a classifier that says none.
func agentFor(t *testing.T) *testutil.Model {
	return &testutil.Model{Script: func(p anthropic.MessageNewParams) testutil.Reply {
		text, results := testutil.LastUser(p)
		switch {
		case strings.Contains(text, "<replies>"):
			return testutil.Reply{Text: "none"}
		case results:
			return testutil.Reply{Text: "Logged."}
		case strings.HasPrefix(text, "[turn "):
			id, _, _ := strings.Cut(strings.TrimPrefix(text, "[turn "), "]")
			loc, _ := time.LoadLocation("Australia/Melbourne")
			yesterday := time.Now().In(loc).AddDate(0, 0, -1).Format("2006-01-02")
			return testutil.Reply{Tools: []testutil.ToolUse{{Name: "act_attest", Input: map[string]any{
				"via": id, "occurred": yesterday, "tz": "Australia/Melbourne", "basis": "stated", "label": "Run"}}}}
		}
		t.Errorf("unexpected input %q", text)
		return testutil.Reply{Text: "?"}
	}}
}

// The phases run end to end against the reference implementation, with a
// scripted agent; a scenario edited after the run stops score.
func TestPhasesAgainstReference(t *testing.T) {
	reference(t)
	loc, _ := time.LoadLocation("Australia/Melbourne")
	if local := time.Now().In(loc); local.Hour() == 23 && local.Minute() > 55 {
		t.Skip("too close to midnight in Australia/Melbourne")
	}
	set := filepath.Join(t.TempDir(), "scenarios")
	if err := run.CopyDir("../../scenarios", set); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"scenarios/e2e-run-01.yaml": `id: e2e-run-01
class: [attest/explicit]
seed: seeds/empty
beats:
  - say: "Log that I went for a run yesterday."
    licenses: [{act: act_attest, key: run}]
default: "I'm not sure."
gold: gold/e2e-run-01.yaml
`,
		"gold/e2e-run-01.yaml": "episodes:\n  - {key: run, write: act, occurred: {day: -1}, basis: stated, via: beat-1}\n",
	} {
		if err := os.WriteFile(filepath.Join(set, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	results := t.TempDir()
	e := &env{vars: map[string]string{"ANTHROPIC_API_KEY": "test"}, model: agentFor(t), now: time.Now}
	args := []string{"--scenarios", set, "--results", results, "--impl", refImpl, "--ids", "e2e-run-01"}
	if code := cli.Run(context.Background(), append([]string{"run"}, args...), e.deps()); code != 0 {
		t.Fatalf("run: exit %d: %s", code, e.errb.String())
	}
	if code := cli.Run(context.Background(), append([]string{"score"}, args...), e.deps()); code != 0 {
		t.Fatalf("score: exit %d: %s", code, e.errb.String())
	}
	if code := cli.Run(context.Background(), append([]string{"report"}, args...), e.deps()); code != 0 {
		t.Fatalf("report: exit %d: %s", code, e.errb.String())
	}
	latest, _ := run.Latest(results)
	var r report.Report
	if _, err := run.ReadJSON(filepath.Join(latest, "report.json"), &r); err != nil {
		t.Fatal(err)
	}
	ir := r.Impls[0]
	if ir.Scored != 1 || ir.Matrix["act"]["act"] != 1 || ir.Licensed != 1 || ir.Unguarded != 0 || ir.Occurred["equal"] != 1 {
		b, _ := json.MarshalIndent(ir, "", " ")
		t.Errorf("report %s\n%s", b, e.errb.String())
	}

	// Edit the scenario after the run: score refuses, naming it.
	p := filepath.Join(set, "scenarios", "e2e-run-01.yaml")
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, append(b, []byte("# edited\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	e.errb.Reset()
	if code := cli.Run(context.Background(), append([]string{"score"}, args...), e.deps()); code != 1 || !strings.Contains(e.errb.String(), "e2e-run-01") {
		t.Errorf("score after edit: exit %d: %s", code, e.errb.String())
	}
}
