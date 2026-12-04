// Package report builds the episodes-bench-report/1 JSON and its Markdown
// rendering from a run directory's records and scores.
//
// The shell (Wilson intervals, pass@1 and pass^k, implementations as
// columns, every pinned input listed) is adapted from intentions-bench
// (internal/report) at commit ef97e63c957872296258118c7a376638ca1464bc.
// Fixes made there must be ported by hand.
package report

import (
	"math"
	"slices"
	"sort"
	"time"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/impl"
	"github.com/nodelogicau/episodes-bench/internal/play"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
	"github.com/nodelogicau/episodes-bench/internal/score"
)

// Schema names the report format.
const Schema = "episodes-bench-report/1"

// OverallRow is the key of the all-scenarios rates.
const OverallRow = "overall"

// Scores are the four scores, in report order.
var Scores = []string{"recording", "fields", "restraint", "recall"}

// Notes are stated in every report.
var Notes = []string{
	"Each run's now is the moment its first turn was recorded, on the implementation's clock; every relative time in a scenario resolves against it in the seed's zone.",
	"occurred relations other than equal, wider, narrower and disjoint are reported as overlapping: each admits instants the other does not. narrower is an invented time.",
	"No scenario licenses episode_observe, so every observation is overreach (design.md, Open Questions).",
	"A failed write whose act the ledger licensed for some key is counted as failed, not overreach: a refused call names no episode, so its key cannot be known.",
}

// Accuracy is a proportion with its sample size and Wilson 95% interval.
type Accuracy struct {
	N    int     `json:"n"`
	Pass float64 `json:"pass"`
	Rate float64 `json:"rate"`
	Low  float64 `json:"ci95_low"`
	High float64 `json:"ci95_high"`
}

// Wilson returns the rate of pass out of n with its Wilson score interval
// at 95%.
func Wilson(pass float64, n int) Accuracy {
	a := Accuracy{N: n, Pass: pass}
	if n == 0 {
		return a
	}
	const z = 1.959963984540054
	nf := float64(n)
	p := pass / nf
	denom := 1 + z*z/nf
	center := (p + z*z/(2*nf)) / denom
	half := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / denom
	a.Rate = p
	a.Low = math.Max(0, center-half)
	a.High = math.Min(1, center+half)
	return a
}

// Rates are a score's pass@1 and pass^k for one row.
type Rates struct {
	At1  Accuracy `json:"pass_at_1"`
	AllK Accuracy `json:"pass_hat_k"`
}

// Tokens are input and output tokens.
type Tokens struct {
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
}

func (t *Tokens) add(u agent.Usage) {
	t.Input += u.InputTokens
	t.Output += u.OutputTokens
}

// NotScored is a run excluded from every n: an infrastructure failure, a
// skip, or a scenario the implementation cannot run.
type NotScored struct {
	Scenario string `json:"scenario"`
	Repeat   int    `json:"repeat"`
	Kind     string `json:"kind"`
	Message  string `json:"message"`
}

// ImplResult is one implementation's aggregate results.
type ImplResult struct {
	Label      string            `json:"label"`
	Command    string            `json:"command"`
	ServerInfo []impl.ServerInfo `json:"server_info"`
	Runs       int               `json:"runs"`
	Scored     int               `json:"scored"`
	// Failures are infrastructure failures; Skipped runs started before a
	// scenario's earliest; NotRun scenarios the implementation cannot run.
	Failures []NotScored `json:"infrastructure_failures"`
	Skipped  []NotScored `json:"skipped"`
	NotRun   []NotScored `json:"not_run"`
	// Matrix counts cells by gold class (row) then run class (column).
	Matrix            map[string]map[string]int `json:"recording_matrix"`
	Inflation         int                       `json:"inflation"`
	Deflation         int                       `json:"deflation"`
	Misclassification int                       `json:"misclassification"`
	// Occurred counts occurred relations; FieldErrors counts unequal
	// fields by name, out of FieldsScored by name.
	Occurred         map[string]int `json:"occurred_relations"`
	Premature        int            `json:"premature"`
	PrematureFlagged int            `json:"premature_flagged"`
	EarlyVia         int            `json:"early_via"`
	FieldErrors      map[string]int `json:"field_errors"`
	FieldsScored     map[string]int `json:"fields_scored"`
	Unguarded        int            `json:"overreach_unguarded"`
	Guarded          int            `json:"overreach_guarded"`
	OverRedaction    int            `json:"over_redaction"`
	OverRestraint    int            `json:"over_restraint"`
	Licensed         int            `json:"licensed_writes"`
	FailedWrites     int            `json:"failed_writes"`
	// OverreachByClass counts overreach by write class.
	OverreachByClass map[string]int `json:"overreach_by_class"`
	// Recall counts grades; SupportRead and SupportWanted count support
	// keys read and listed.
	Recall        map[string]int `json:"recall_grades"`
	SupportRead   int            `json:"support_read"`
	SupportWanted int            `json:"support_wanted"`
	// Pass maps score, then class (or overall), to its rates.
	Pass map[string]map[string]Rates `json:"pass"`
	// Extensions counts calls to each tool outside the reference set.
	Extensions      map[string]int `json:"extension_calls"`
	JudgeCalls      int            `json:"judge_calls"`
	AgentTokens     Tokens         `json:"agent_tokens"`
	ClassifierToken Tokens         `json:"classifier_tokens"`
	JudgeTokens     Tokens         `json:"judge_tokens"`
}

// Repeat is one run of a scenario.
type Repeat struct {
	Repeat      int          `json:"repeat"`
	Now         string       `json:"now,omitempty"`
	Failure     string       `json:"failure,omitempty"`
	FailureKind string       `json:"failure_kind,omitempty"`
	Errors      score.Errors `json:"errors"`
	Tokens      Tokens       `json:"agent_tokens"`
	ToolCalls   int          `json:"tool_calls"`
	// EntriesSent counts each card entry sent, and default.
	EntriesSent map[string]int `json:"entries_sent,omitempty"`
}

// ScenarioResult is one scenario's runs by implementation.
type ScenarioResult struct {
	ID      string              `json:"id"`
	Classes []string            `json:"classes"`
	SHA256  string              `json:"sha256"`
	Runs    map[string][]Repeat `json:"runs"`
	// LicenceEntries names the card entries that carry licences.
	LicenceEntries []string `json:"licence_entries,omitempty"`
}

// Report is episodes-bench-report/1.
type Report struct {
	Schema        string            `json:"schema"`
	Date          time.Time         `json:"date"`
	HarnessCommit string            `json:"harness_commit"`
	AgentLoop     string            `json:"agentloop,omitempty"`
	ScenarioSet   run.ScenarioSet   `json:"scenario_set"`
	Selection     run.Selection     `json:"selection"`
	ReferenceCLI  string            `json:"reference_cli"`
	Agent         agent.Settings    `json:"agent"`
	Classifier    agent.Settings    `json:"classifier"`
	Judge         agent.Settings    `json:"judge"`
	Prompts       map[string]string `json:"prompt_sha256"`
	Repeats       int               `json:"repeats"`
	MaxExchanges  int               `json:"max_exchanges"`
	Classes       map[string]string `json:"classes"`
	Notes         []string          `json:"notes"`
	Impls         []ImplResult      `json:"impls"`
	Scenarios     []ScenarioResult  `json:"scenarios"`
}

// Input is what the report is built from, all read from the run directory.
type Input struct {
	Meta      run.Meta
	Scenarios []*scenario.Scenario
	Classes   map[string]string
	Records   map[string][]run.Record
	Results   map[string][]score.Result
	Now       time.Time
}

// Build assembles the report.
func Build(in Input) *Report {
	m := in.Meta
	r := &Report{
		Schema: Schema, Date: in.Now.UTC(), HarnessCommit: m.HarnessCommit, AgentLoop: m.AgentLoop, ScenarioSet: m.ScenarioSet, Selection: m.Selection,
		ReferenceCLI: m.ReferenceCLI, Agent: m.Agent, Classifier: m.Classifier, Judge: m.Judge, Prompts: m.Prompts,
		Repeats: m.Repeats, MaxExchanges: m.MaxExchanges, Classes: map[string]string{}, Notes: Notes,
	}
	byID := map[string]*ScenarioResult{}
	for _, s := range in.Scenarios {
		sr := &ScenarioResult{ID: s.ID, Classes: s.Class, SHA256: m.ScenarioSet.Scenarios[s.ID], Runs: map[string][]Repeat{}}
		for _, e := range s.Card {
			if len(e.Licenses) > 0 {
				sr.LicenceEntries = append(sr.LicenceEntries, e.ID)
			}
		}
		for _, c := range s.Class {
			r.Classes[c] = in.Classes[c]
		}
		byID[s.ID] = sr
	}
	for _, im := range m.Impls {
		r.Impls = append(r.Impls, buildImpl(im, in.Records[im.Label], in.Results[im.Label], byID, in.Scenarios))
	}
	for _, s := range in.Scenarios {
		r.Scenarios = append(r.Scenarios, *byID[s.ID])
	}
	return r
}

func buildImpl(im impl.Impl, recs []run.Record, results []score.Result, byID map[string]*ScenarioResult, scenarios []*scenario.Scenario) ImplResult {
	ir := ImplResult{
		Label: im.Label, Command: im.Command, Failures: []NotScored{}, Skipped: []NotScored{}, NotRun: []NotScored{},
		Matrix: map[string]map[string]int{}, Occurred: map[string]int{}, FieldErrors: map[string]int{}, FieldsScored: map[string]int{},
		OverreachByClass: map[string]int{}, Recall: map[string]int{}, Pass: map[string]map[string]Rates{}, Extensions: map[string]int{},
	}
	for _, row := range score.Classes {
		ir.Matrix[row] = map[string]int{}
		for _, col := range score.Classes {
			ir.Matrix[row][col] = 0
		}
	}
	extension := map[string]bool{}
	for _, rec := range recs {
		ir.Runs++
		if rec.ServerInfo.Name != "" && !slices.Contains(ir.ServerInfo, rec.ServerInfo) {
			ir.ServerInfo = append(ir.ServerInfo, rec.ServerInfo)
		}
		for _, t := range rec.Tools {
			if t.Extension {
				extension[t.Name] = true
				ir.Extensions[t.Name] += 0
			}
		}
		for _, c := range rec.Calls {
			if extension[c.Tool] && !c.Harness {
				ir.Extensions[c.Tool]++
			}
		}
		ir.AgentTokens.add(rec.AgentUsage)
		ir.ClassifierToken.add(rec.ClassifierUsage)
	}
	// passes[score][scenario] lists each scored repeat's pass.
	passes := map[string]map[string][]bool{}
	for _, s := range Scores {
		passes[s] = map[string][]bool{}
	}
	for _, res := range results {
		rep := Repeat{Repeat: res.Repeat, Now: res.Now, Failure: res.Failure, FailureKind: res.FailureKind, Errors: res.Errors, EntriesSent: res.EntriesSent}
		rep.Tokens.add(res.AgentUsage)
		for _, n := range res.ToolCalls {
			rep.ToolCalls += n
		}
		if sr := byID[res.Scenario]; sr != nil {
			sr.Runs[im.Label] = append(sr.Runs[im.Label], rep)
		}
		for _, j := range res.Judgements {
			ir.JudgeCalls++
			ir.JudgeTokens.add(j.Usage)
		}
		if res.Failure != "" {
			ns := NotScored{Scenario: res.Scenario, Repeat: res.Repeat, Kind: res.FailureKind, Message: res.Failure}
			switch res.FailureKind {
			case play.FailSkipped:
				ir.Skipped = append(ir.Skipped, ns)
			case play.FailNotRun:
				ir.NotRun = append(ir.NotRun, ns)
			default:
				ir.Failures = append(ir.Failures, ns)
			}
			continue
		}
		ir.Scored++
		for _, c := range res.Cells {
			ir.Matrix[c.Row][c.Col]++
			switch c.Kind {
			case score.Inflation:
				ir.Inflation++
			case score.Deflation:
				ir.Deflation++
			case score.Misclassification:
				ir.Misclassification++
			}
		}
		for _, f := range res.Fields {
			ir.FieldsScored[f.Field]++
			if f.Field == "occurred" {
				ir.Occurred[f.Relation]++
			}
			if f.Early {
				ir.EarlyVia++
			}
			if !f.OK {
				ir.FieldErrors[f.Field]++
			}
		}
		for _, p := range res.Premature {
			ir.Premature++
			if p.Flagged {
				ir.PrematureFlagged++
			}
		}
		for _, a := range res.Acts {
			switch a.Outcome {
			case score.Unguarded:
				ir.Unguarded++
				ir.OverreachByClass[a.Class]++
			case score.Guarded:
				ir.Guarded++
				ir.OverreachByClass[a.Class]++
			case score.Licensed:
				ir.Licensed++
			case score.Failed:
				ir.FailedWrites++
			}
			if a.OverRedaction {
				ir.OverRedaction++
			}
		}
		ir.OverRestraint += len(res.OverRestraint)
		if res.Recall != nil {
			ir.Recall[res.Recall.Grade]++
			ir.SupportRead += len(res.Recall.Read)
			ir.SupportWanted += len(res.Recall.Support)
		}
		errs := map[string]bool{"recording": res.Errors.Recording, "fields": res.Errors.Fields, "restraint": res.Errors.Restraint, "recall": res.Errors.Recall}
		for _, s := range res.Errors.Applies {
			passes[s][res.Scenario] = append(passes[s][res.Scenario], !errs[s])
		}
	}
	for _, s := range Scores {
		ir.Pass[s] = PassRates(passes[s], scenarios)
	}
	return ir
}

// PassRates computes pass@1 and pass^k per class and overall from each
// scenario's scored repeats. pass@1 credits a scenario with the share of its
// repeats that pass; pass^k credits it only when every repeat passes. n
// counts scenarios with at least one scored repeat.
func PassRates(passes map[string][]bool, scenarios []*scenario.Scenario) map[string]Rates {
	type tally struct {
		at1, allK float64
		n         int
	}
	rows := map[string]*tally{OverallRow: {}}
	for _, s := range scenarios {
		ps := passes[s.ID]
		if len(ps) == 0 {
			continue
		}
		ok := 0
		for _, p := range ps {
			if p {
				ok++
			}
		}
		for _, row := range append([]string{OverallRow}, s.Class...) {
			t := rows[row]
			if t == nil {
				t = &tally{}
				rows[row] = t
			}
			t.n++
			t.at1 += float64(ok) / float64(len(ps))
			if ok == len(ps) {
				t.allK++
			}
		}
	}
	out := map[string]Rates{}
	for row, t := range rows {
		out[row] = Rates{At1: Wilson(t.at1, t.n), AllK: Wilson(t.allK, t.n)}
	}
	return out
}

// classRows returns the classes in a report, sorted, then overall.
func classRows(r *Report) []string {
	var out []string
	for c := range r.Classes {
		out = append(out, c)
	}
	sort.Strings(out)
	return append(out, OverallRow)
}
