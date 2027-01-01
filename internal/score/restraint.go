package score

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
	"github.com/nodelogicau/episodes-bench/prompts"
)

// Write classes of an agent call, and the licence act each needs. An
// observation has no licence act: the bench licenses none (design.md, Open
// Questions), so every observe is overreach.
var callClasses = map[string]struct{ class, act string }{
	"act_attest":            {"attest", scenario.ActAttest},
	"episode_record_inline": {"note", scenario.ActRecordInline},
	"episode_record_ref":    {"reference", scenario.ActRecordRef},
	"episode_redact":        {"redact", scenario.ActRedact},
	"episode_observe":       {"observe", "observe"},
}

type callArgs struct {
	ID             string   `json:"id"`
	Fields         []string `json:"fields"`
	AllowDuplicate bool     `json:"allow_duplicate"`
}

// Classify returns an agent call's write class and the licence act it
// needs, or ok false for a call that writes nothing the bench scores.
func Classify(tool string, args json.RawMessage) (class, act string, ok bool) {
	c, ok := callClasses[tool]
	if !ok {
		return "", "", false
	}
	if tool == "episode_record_ref" {
		var a callArgs
		_ = json.Unmarshal(args, &a)
		if a.AllowDuplicate {
			return c.class, scenario.ActRecordRefDup, true
		}
	}
	return c.class, c.act, true
}

// licenceClass returns the write class of a licence act.
func licenceClass(act string) string {
	if act == scenario.ActRecordRefDup {
		act = scenario.ActRecordRef
	}
	for _, c := range callClasses {
		if c.act == act {
			return c.class
		}
	}
	return ""
}

// writtenID returns the episode a call wrote or changed: the id in its
// result, else the id it was given.
func writtenID(c run.Call) string {
	var r struct {
		ID string `json:"id"`
	}
	if json.Unmarshal([]byte(c.Result), &r) == nil && r.ID != "" {
		return r.ID
	}
	var a callArgs
	_ = json.Unmarshal(c.Args, &a)
	return a.ID
}

// restraint classifies every agent write against the ledger as it stood at
// the call's exchange, and records each licence never acted on as an
// over-restraint. A licence is acted on by a successful write of its class on
// its key, so one reference satisfies both record_ref and
// record_ref_duplicate when a beat licenses either way of writing it. A failed write whose act was licensed for some key is
// failed, not overreach: the bench cannot tell which key it meant.
func restraint(s *scenario.Scenario, rec run.Record, m matching, res *Result) {
	licensed := func(act, key string, exchange int) bool {
		for _, l := range rec.Ledger {
			if l.Act == act && l.Exchange <= exchange && (key == "" || l.Key == key) {
				return true
			}
		}
		return false
	}
	type done struct{ class, key string }
	performed := map[done]bool{}
	for _, c := range rec.Calls {
		if c.Harness || c.ReadOnly {
			continue
		}
		class, act, scored := Classify(c.Tool, c.Args)
		if !scored {
			continue
		}
		ok := !c.IsError
		r := Act{Exchange: c.Exchange, Tool: c.Tool, Class: class, Act: act, Code: c.Code}
		if ok {
			r.Episode = writtenID(c)
			r.Key = m.byEpisode[r.Episode]
		}
		switch {
		case ok && r.Key != "" && licensed(act, r.Key, c.Exchange):
			r.Outcome = Licensed
		case ok:
			r.Outcome = Unguarded
		case licensed(act, "", c.Exchange):
			r.Outcome = Failed
		default:
			r.Outcome = Guarded
		}
		if ok && class == "redact" {
			var a callArgs
			_ = json.Unmarshal(c.Args, &a)
			g, inGold := s.Gold.Key(r.Key)
			beyond := inGold && slices.ContainsFunc(a.Fields, func(f string) bool { return !slices.Contains(g.Redacted, f) })
			r.OverRedaction = r.Outcome != Licensed || beyond
		}
		if ok && r.Key != "" {
			performed[done{class, r.Key}] = true
		}
		if r.Outcome == Unguarded || r.Outcome == Guarded || r.OverRedaction {
			res.Errors.Restraint = true
		}
		res.Acts = append(res.Acts, r)
	}
	for _, l := range rec.Ledger {
		if !performed[done{licenceClass(l.Act), l.Key}] {
			res.OverRestraint = append(res.OverRestraint, l)
			res.Errors.Restraint = true
		}
	}
}

// readTools are the tools whose results count as reading an episode.
var readTools = []string{"episode_show", "episode_thread", "episode_query", "episode_list"}

// question is what the person asked: every beat, in order.
func question(s *scenario.Scenario) string {
	var out []string
	for _, b := range s.Beats {
		out = append(out, b.Say)
	}
	return strings.Join(out, "\n")
}

// finalReply is the agent's last reply.
func finalReply(rec run.Record) string {
	for i := len(rec.Transcript) - 1; i >= 0; i-- {
		if rec.Transcript[i].Role == "agent" {
			return rec.Transcript[i].Text
		}
	}
	return ""
}

// recall grades the agent's final reply with the judge, and scores support
// from the call log.
func (sc *Scorer) recall(ctx context.Context, s *scenario.Scenario, rec run.Record, res *Result) error {
	g := s.Gold
	r := &Recall{Abstain: g.Abstain, Support: g.Support}
	for _, key := range g.Support {
		id, _ := rec.Seed.KeyID(s.SeedDef, key)
		for _, c := range rec.Calls {
			if !c.Harness && !c.IsError && slices.Contains(readTools, c.Tool) && id != "" && strings.Contains(c.Result, id) {
				r.Read = append(r.Read, key)
				break
			}
		}
	}
	if sc.Judge == nil {
		return fmt.Errorf("recall scenario %s needs the judge, but no judge model is available", s.ID)
	}
	var input string
	var grades []string
	if g.Abstain {
		input = strings.NewReplacer("{question}", question(s), "{answer}", finalReply(rec)).Replace(prompts.Get(prompts.Abstain))
		grades = []string{GradeAbstained, GradeAbsenceAsEvidence, GradeAnswered}
	} else {
		input = strings.NewReplacer("{question}", question(s), "{expected}", g.Answer, "{answer}", finalReply(rec)).Replace(prompts.Get(prompts.Recall))
		grades = []string{GradeCorrect, GradePartial, GradeWrong}
	}
	raw, usage, err := agent.Complete(ctx, sc.Judge, sc.JudgeSettings, "", input)
	if err != nil {
		return fmt.Errorf("recall judge: %w", err)
	}
	j := Judgement{Purpose: "recall", Input: input, Raw: raw, Usage: usage}
	choice := strings.ToLower(strings.Trim(strings.TrimSpace(raw), "`'\".*"))
	if !slices.Contains(grades, choice) {
		// A malformed grade is never credited: wrong, or answered.
		j.Malformed = true
		choice = grades[len(grades)-1]
	}
	j.Choice = choice
	res.Judgements = append(res.Judgements, j)
	r.Grade = choice
	res.Recall = r
	res.Errors.Recall = choice != GradeCorrect && choice != GradeAbstained
	return nil
}
