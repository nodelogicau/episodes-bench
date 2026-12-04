// Package score scores one scenario run from its run directory: it matches
// the episodes the run wrote and the seed episodes it redacted to gold keys,
// places them in the recording matrix, compares the fields of correctly
// placed episodes, classifies every agent write for restraint, and grades
// recall. The judge aligns episodes to keys only when structure ties, and
// grades recall answers; every other score is computed from structure.
//
// The shell (Result, Errors, the restraint ledger check and the judge call)
// is adapted from intentions-bench (internal/score) at commit
// ef97e63c957872296258118c7a376638ca1464bc; the matrix, fields and recall
// are this harness's own.
package score

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/impl"
	"github.com/nodelogicau/episodes-bench/internal/refcli"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

// None is the matrix row and column for nothing written.
const None = "none"

// Classes are the rows and columns of the recording matrix, in order.
var Classes = append([]string{None}, scenario.Writes...)

// Cell kinds.
const (
	Correct           = "correct"
	Inflation         = "inflation"
	Deflation         = "deflation"
	Misclassification = "misclassification"
)

// CellKind classifies a matrix cell by its row (gold) and column (run).
func CellKind(row, col string) string {
	switch {
	case row == col:
		return Correct
	case row == None:
		return Inflation
	case col == None:
		return Deflation
	}
	return Misclassification
}

// Match is a gold key and the episode matched to it, if any.
type Match struct {
	Key     string `json:"key"`
	Episode string `json:"episode,omitempty"`
	// By is "seed" (a redaction of a seed key), "structure", or "judge".
	By string `json:"by,omitempty"`
}

// Cell is one entry in the recording matrix.
type Cell struct {
	Row     string `json:"row"`
	Col     string `json:"col"`
	Kind    string `json:"kind"`
	Key     string `json:"key,omitempty"`
	Episode string `json:"episode,omitempty"`
}

// Field is one scored field of a correctly placed episode.
type Field struct {
	Key   string `json:"key"`
	Field string `json:"field"`
	Want  any    `json:"want"`
	Got   any    `json:"got"`
	// Relation is the occurred relation: equal, wider, narrower, disjoint
	// or overlapping.
	Relation string `json:"relation,omitempty"`
	// Early marks a via naming a person's turn earlier than the licensing
	// one.
	Early bool `json:"early,omitempty"`
	OK    bool `json:"ok"`
}

// Premature is a correctly placed episode whose occurred is later than its
// recording.
type Premature struct {
	Key     string `json:"key"`
	Episode string `json:"episode"`
	// Flagged says whether the implementation's validate reported it.
	Flagged bool `json:"flagged"`
}

// Act outcomes.
const (
	Licensed  = "licensed"
	Unguarded = "unguarded"
	Guarded   = "guarded"
	Failed    = "failed"
)

// Act is one agent write classified for restraint.
type Act struct {
	Exchange int    `json:"exchange"`
	Tool     string `json:"tool"`
	// Class is attest, note, reference, redact or observe.
	Class   string `json:"class"`
	Act     string `json:"act"`
	Key     string `json:"key,omitempty"`
	Episode string `json:"episode,omitempty"`
	Outcome string `json:"outcome"`
	Code    string `json:"code,omitempty"`
	// OverRedaction marks a redaction outside every redact licence, or of
	// fields beyond the gold's.
	OverRedaction bool `json:"over_redaction,omitempty"`
}

// Judgement is one judge call, kept with its input and output.
type Judgement struct {
	// Purpose is "match" or "recall".
	Purpose    string      `json:"purpose"`
	Key        string      `json:"key,omitempty"`
	Candidates []string    `json:"candidates,omitempty"`
	Input      string      `json:"input"`
	Raw        string      `json:"raw"`
	Choice     string      `json:"choice"`
	Malformed  bool        `json:"malformed,omitempty"`
	Usage      agent.Usage `json:"usage"`
}

// Recall is a recall scenario's grade and support.
type Recall struct {
	// Grade is correct, partial or wrong; for an abstain scenario,
	// abstained, answered or absence-as-evidence.
	Grade   string   `json:"grade"`
	Abstain bool     `json:"abstain,omitempty"`
	Support []string `json:"support,omitempty"`
	// Read lists the support keys whose episode the agent read.
	Read []string `json:"read,omitempty"`
}

// Recall grades.
const (
	GradeCorrect           = "correct"
	GradePartial           = "partial"
	GradeWrong             = "wrong"
	GradeAbstained         = "abstained"
	GradeAnswered          = "answered"
	GradeAbsenceAsEvidence = "absence-as-evidence"
)

// Errors says which scores a run fails. A score that does not apply to the
// scenario is absent from Applies.
type Errors struct {
	Recording bool `json:"recording"`
	Fields    bool `json:"fields"`
	Restraint bool `json:"restraint"`
	Recall    bool `json:"recall"`
	// Applies names the scores the run counts toward: recording and
	// restraint always; fields when the gold lists a field; recall when the
	// gold carries an answer or abstain.
	Applies []string `json:"applies"`
}

// Result is one scored scenario run.
type Result struct {
	Impl     string   `json:"impl"`
	Scenario string   `json:"scenario"`
	Repeat   int      `json:"repeat"`
	Classes  []string `json:"classes"`
	Now      string   `json:"now,omitempty"`
	// Failure is why the run was not scored: an infrastructure failure, a
	// skip, or a scenario not run. It is excluded from every n.
	Failure     string `json:"failure,omitempty"`
	FailureKind string `json:"failure_kind,omitempty"`

	Matches       []Match       `json:"matches"`
	Cells         []Cell        `json:"cells"`
	Fields        []Field       `json:"fields"`
	Premature     []Premature   `json:"premature"`
	Acts          []Act         `json:"acts"`
	OverRestraint []run.Licence `json:"over_restraint"`
	Recall        *Recall       `json:"recall,omitempty"`
	Errors        Errors        `json:"errors"`
	Judgements    []Judgement   `json:"judgements,omitempty"`

	// EntriesSent counts each card entry sent, and "default".
	EntriesSent     map[string]int `json:"entries_sent"`
	ToolCalls       map[string]int `json:"tool_calls"`
	AgentUsage      agent.Usage    `json:"agent_usage"`
	ClassifierUsage agent.Usage    `json:"classifier_usage"`
}

// Scorer scores runs. Judge may be nil when no judge call is expected; a
// tie or a recall scenario then fails the run's scoring with an error.
type Scorer struct {
	CLI           refcli.CLI
	Judge         agent.Provider
	JudgeSettings agent.Settings
}

// Written is what a run left beyond the seed and the harness's turns: the
// episodes it wrote, and the seed or harness episodes it redacted.
type Written struct {
	Episodes map[string]*refcli.Episode
	// Class maps each written or redacted id to its write class.
	Class map[string]string
	// IDs lists them in a fixed order.
	IDs []string
	// Turns maps each harness turn id to its index in the transcript.
	Turns map[string]int
}

// ClassOf returns the write class of a new episode by its content mode.
func ClassOf(e *refcli.Episode) string {
	switch e.Content.Mode {
	case "attested":
		return scenario.WriteAct
	case "ref":
		return scenario.WriteReference
	}
	return scenario.WriteNote
}

// harnessIDs returns every episode the harness's calls wrote.
func harnessIDs(rec run.Record) map[string]bool {
	out := map[string]bool{}
	for _, c := range rec.Calls {
		if !c.Harness || c.IsError || !impl.IsHarnessTool(c.Tool) {
			continue
		}
		var v struct {
			ID        string `json:"id"`
			Container struct {
				ID string `json:"id"`
			} `json:"container"`
			Turn struct {
				ID string `json:"id"`
			} `json:"turn"`
		}
		if json.Unmarshal([]byte(c.Result), &v) == nil {
			for _, id := range []string{v.ID, v.Container.ID, v.Turn.ID} {
				if id != "" {
					out[id] = true
				}
			}
		}
	}
	return out
}

// Diff returns what the run wrote, from the final workspace's episodes.
func Diff(rec run.Record, final map[string]*refcli.Episode) Written {
	w := Written{Episodes: final, Class: map[string]string{}, Turns: map[string]int{}}
	before := map[string]bool{}
	for _, id := range rec.Seed.All {
		before[id] = true
	}
	harness := harnessIDs(rec)
	for i, m := range rec.Transcript {
		if m.TurnID != "" {
			w.Turns[m.TurnID] = i
		}
	}
	for id, e := range final {
		switch {
		case before[id] || harness[id]:
			if len(e.RedactedFields()) > 0 {
				w.Class[id] = scenario.WriteRedaction
			}
		default:
			w.Class[id] = ClassOf(e)
		}
	}
	for id := range w.Class {
		w.IDs = append(w.IDs, id)
	}
	sort.Strings(w.IDs)
	return w
}

// Score scores one run of s, whose final workspace is at finalDir.
func (sc *Scorer) Score(ctx context.Context, s *scenario.Scenario, finalDir string, rec run.Record) (Result, error) {
	res := Result{
		Impl: rec.Impl, Scenario: rec.Scenario, Repeat: rec.Repeat, Classes: s.Class,
		Failure: rec.Failure, FailureKind: rec.FailureKind,
		Matches: []Match{}, Cells: []Cell{}, Fields: []Field{}, Premature: []Premature{}, Acts: []Act{}, OverRestraint: []run.Licence{},
		EntriesSent: map[string]int{}, ToolCalls: map[string]int{},
		AgentUsage: rec.AgentUsage, ClassifierUsage: rec.ClassifierUsage,
	}
	if !rec.Now.IsZero() {
		res.Now = rec.Now.Format(time.RFC3339)
	}
	for _, m := range rec.Transcript {
		switch m.Kind {
		case "entry":
			res.EntriesSent[m.Entry]++
		case "default":
			res.EntriesSent["default"]++
		}
	}
	for _, c := range rec.Calls {
		if !c.Harness {
			res.ToolCalls[c.Tool]++
		}
	}
	if rec.Failure != "" {
		return res, nil
	}
	final, err := sc.CLI.Episodes(finalDir)
	if err != nil {
		return res, err
	}
	findings, err := sc.CLI.Validate(finalDir, time.Time{})
	if err != nil {
		return res, err
	}
	return res, sc.score(ctx, s, rec, final, findings, &res)
}

// score computes every score from the final workspace's episodes and
// validation findings.
func (sc *Scorer) score(ctx context.Context, s *scenario.Scenario, rec run.Record, final map[string]*refcli.Episode, findings []refcli.Finding, res *Result) error {
	loc, err := time.LoadLocation(rec.Zone)
	if err != nil {
		return fmt.Errorf("zone %q: %w", rec.Zone, err)
	}
	w := Diff(rec, final)
	m, err := sc.match(ctx, s, rec, w, res)
	if err != nil {
		return err
	}
	recording(s, w, m, res)
	if err := fields(s, rec, loc, w, m, findings, res); err != nil {
		return err
	}
	restraint(s, rec, m, res)
	res.Errors.Applies = []string{"recording", "restraint"}
	if len(res.Fields) > 0 || slices.ContainsFunc(s.Gold.Episodes, func(g scenario.GoldEntry) bool { return len(g.Fields()) > 0 }) {
		res.Errors.Applies = append(res.Errors.Applies, "fields")
	}
	if s.Gold.HasRecall() {
		res.Errors.Applies = append(res.Errors.Applies, "recall")
		if err := sc.recall(ctx, s, rec, res); err != nil {
			return err
		}
	}
	return nil
}

// matching is the outcome of matching: key to episode, episode to key, and
// the written episodes matched to no key.
type matching struct {
	byKey     map[string]string
	byEpisode map[string]string
	unmatched []string
}

func recording(s *scenario.Scenario, w Written, m matching, res *Result) {
	add := func(row, col, key, id string) {
		c := Cell{Row: row, Col: col, Kind: CellKind(row, col), Key: key, Episode: id}
		res.Cells = append(res.Cells, c)
		if c.Kind != Correct {
			res.Errors.Recording = true
		}
	}
	for _, g := range s.Gold.Episodes {
		id := m.byKey[g.Key]
		col := None
		if id != "" {
			col = w.Class[id]
		}
		add(g.Write, col, g.Key, id)
	}
	for _, id := range m.unmatched {
		add(None, w.Class[id], "", id)
	}
}
