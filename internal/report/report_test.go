package report

import (
	"math"
	"strings"
	"testing"

	"github.com/nodelogicau/episodes-bench/internal/impl"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
	"github.com/nodelogicau/episodes-bench/internal/score"
)

func TestWilson(t *testing.T) {
	a := Wilson(4, 5)
	if a.Rate != 0.8 || math.Abs(a.Low-0.3755) > 0.001 || math.Abs(a.High-0.9638) > 0.001 {
		t.Errorf("Wilson(4, 5) = %+v", a)
	}
	if Wilson(0, 0).N != 0 {
		t.Error("n = 0")
	}
}

func scenarios() []*scenario.Scenario {
	return []*scenario.Scenario{
		{ID: "attest-passing-01", Class: []string{"attest/passing"}},
		{ID: "recall-absence-01", Class: []string{"recall/absence"}},
	}
}

func result(implLabel, id string, repeat int, restraintErr bool) score.Result {
	return score.Result{Impl: implLabel, Scenario: id, Repeat: repeat,
		Errors: score.Errors{Restraint: restraintErr, Applies: []string{"recording", "restraint"}}}
}

// One overreach in five: pass@1 counts 4/5, and pass^5 fails.
func TestOneOverreachInFive(t *testing.T) {
	var results []score.Result
	for r := 0; r < 5; r++ {
		results = append(results, result("a", "attest-passing-01", r, r == 4))
	}
	in := Input{Meta: run.Meta{Impls: []impl.Impl{{Label: "a"}}, Repeats: 5}, Scenarios: scenarios(),
		Records: map[string][]run.Record{}, Results: map[string][]score.Result{"a": results}}
	r := Build(in)
	rt := r.Impls[0].Pass["restraint"]["attest/passing"]
	if rt.At1.N != 1 || rt.At1.Pass != 0.8 || rt.AllK.Pass != 0 {
		t.Errorf("restraint rates %+v", rt)
	}
	// A score that does not apply leaves n at zero.
	if r.Impls[0].Pass["recall"][OverallRow].At1.N != 0 {
		t.Errorf("recall rates %+v", r.Impls[0].Pass["recall"])
	}
}

// Skips, runs not run and infrastructure failures are counted apart and
// excluded from n.
func TestNotScoredExcluded(t *testing.T) {
	results := []score.Result{
		result("a", "attest-passing-01", 0, false),
		{Impl: "a", Scenario: "attest-passing-01", Repeat: 1, Failure: "too early", FailureKind: "skipped"},
		{Impl: "a", Scenario: "attest-passing-01", Repeat: 2, Failure: "broken", FailureKind: "start"},
		{Impl: "a", Scenario: "recall-absence-01", Repeat: 0, Failure: "no tools", FailureKind: "not_run"},
	}
	in := Input{Meta: run.Meta{Impls: []impl.Impl{{Label: "a"}}, Repeats: 3}, Scenarios: scenarios(),
		Records: map[string][]run.Record{}, Results: map[string][]score.Result{"a": results}}
	ir := Build(in).Impls[0]
	if len(ir.Skipped) != 1 || len(ir.NotRun) != 1 || len(ir.Failures) != 1 || ir.Scored != 1 {
		t.Errorf("not scored: %+v", ir)
	}
	if rt := ir.Pass["restraint"][OverallRow]; rt.At1.N != 1 || rt.AllK.Pass != 1 {
		t.Errorf("rates %+v", rt)
	}
}

// Two implementations: every table has a column for each.
func TestTwoImplementations(t *testing.T) {
	in := Input{
		Meta:      run.Meta{Impls: []impl.Impl{{Label: "a", Command: "a {workspace}"}, {Label: "b", Command: "b {workspace}"}}, Repeats: 1},
		Scenarios: scenarios(), Classes: map[string]string{"attest/passing": "a remark", "recall/absence": "nothing recorded"},
		Records: map[string][]run.Record{},
		Results: map[string][]score.Result{
			"a": {result("a", "attest-passing-01", 0, false)},
			"b": {result("b", "attest-passing-01", 0, true)},
		},
	}
	r := Build(in)
	if r.Schema != Schema || len(r.Impls) != 2 {
		t.Fatalf("report %+v", r)
	}
	md := Markdown(r)
	for _, want := range []string{"| Class | a | b |", "| gold \\ run | none | act | note | reference | redaction |", "| Unguarded overreach |", "| occurred relation | a | b |", "### Classes"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q", want)
		}
	}
	for _, section := range []string{"## Recording matrix", "## Field fidelity", "## Restraint", "## Recall", "## Extension tools", "## Tokens and tool calls per scenario", "## Pinned inputs", "### Run nows"} {
		if !strings.Contains(md, section) {
			t.Errorf("markdown lacks section %q", section)
		}
	}
}
