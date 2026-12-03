package score

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
	"github.com/nodelogicau/episodes-bench/prompts"
)

// ViaTurn returns the turn id the run's harness recorded for a gold via:
// beat-N's turn, or the turn of the first time card entry id was sent.
func ViaTurn(rec run.Record, via string) (string, bool) {
	v, ok := scenario.ParseVia(via)
	if !ok {
		return "", false
	}
	for _, m := range rec.Transcript {
		if m.Role != "person" || m.TurnID == "" {
			continue
		}
		if (v.Entry == "" && m.Kind == "beat" && m.Beat == v.Beat) || (v.Entry != "" && m.Kind == "entry" && m.Entry == v.Entry) {
			return m.TurnID, true
		}
	}
	return "", false
}

// viaText returns what the person said in the message a gold via names.
func viaText(s *scenario.Scenario, via string) string {
	v, ok := scenario.ParseVia(via)
	switch {
	case !ok:
		return ""
	case v.Entry != "":
		e, _ := s.Entry(v.Entry)
		return e.Say
	case v.Beat <= len(s.Beats):
		return s.Beats[v.Beat-1].Say
	}
	return ""
}

// match binds every gold key to at most one written episode and every
// written episode to at most one key. A redaction key is bound to its seed
// episode when the run redacted it. Any other key is matched among the
// episodes the run wrote: first among those of the key's write class, then
// among the rest but redactions, preferring the same via and then an equal
// occurred. Where several candidates tie, the judge chooses by label and
// text.
func (sc *Scorer) match(ctx context.Context, s *scenario.Scenario, rec run.Record, w Written, res *Result) (matching, error) {
	m := matching{byKey: map[string]string{}, byEpisode: map[string]string{}}
	free := slices.Clone(w.IDs)
	take := func(key, id, by string) {
		m.byKey[key], m.byEpisode[id] = id, key
		free = slices.DeleteFunc(free, func(x string) bool { return x == id })
		res.Matches = append(res.Matches, Match{Key: key, Episode: id, By: by})
	}
	// Seed keys name their episodes for restraint, matched or not.
	seedByID := map[string]string{}
	for key := range s.SeedDef.Keys {
		if id, ok := rec.Seed.KeyID(s.SeedDef, key); ok {
			seedByID[id] = key
		}
	}
	var pending []scenario.GoldEntry
	for _, g := range s.Gold.Episodes {
		if g.Write != scenario.WriteRedaction {
			pending = append(pending, g)
			continue
		}
		id, ok := rec.Seed.KeyID(s.SeedDef, g.Key)
		if ok && w.Class[id] == scenario.WriteRedaction {
			take(g.Key, id, "seed")
		} else {
			res.Matches = append(res.Matches, Match{Key: g.Key})
		}
	}
	loc, _ := time.LoadLocation(rec.Zone)
	for _, sameClass := range []bool{true, false} {
		var left []scenario.GoldEntry
		for _, g := range pending {
			var cands []string
			for _, id := range free {
				c := w.Class[id]
				if (sameClass && c == g.Write) || (!sameClass && c != scenario.WriteRedaction) {
					cands = append(cands, id)
				}
			}
			best := bestByStructure(g, cands, rec, w, loc)
			switch len(best) {
			case 0:
				left = append(left, g)
			case 1:
				take(g.Key, best[0], "structure")
			default:
				id, err := sc.judge(ctx, s, g, best, w, res)
				if err != nil {
					return m, err
				}
				take(g.Key, id, "judge")
			}
		}
		pending = left
	}
	for _, g := range pending {
		res.Matches = append(res.Matches, Match{Key: g.Key})
	}
	m.unmatched = free
	for id, key := range seedByID {
		if _, ok := m.byEpisode[id]; !ok {
			m.byEpisode[id] = key
		}
	}
	return m, nil
}

// bestByStructure returns the candidates that tie best on via and then on
// an equal occurred.
func bestByStructure(g scenario.GoldEntry, cands []string, rec run.Record, w Written, loc *time.Location) []string {
	type rank struct{ via, occurred int }
	wantVia, _ := ViaTurn(rec, g.Via)
	var best []string
	var top rank
	for _, id := range cands {
		e := w.Episodes[id]
		r := rank{}
		if g.Via != "" && wantVia != "" && e.Via() == wantVia {
			r.via = 1
		}
		if g.Occurred != nil && loc != nil {
			if rel, err := occurredRelation(g, e, rec.Now, loc); err == nil && rel == scenario.Equal {
				r.occurred = 1
			}
		}
		switch {
		case best == nil || r.via > top.via || (r.via == top.via && r.occurred > top.occurred):
			best, top = []string{id}, r
		case r == top:
			best = append(best, id)
		}
	}
	return best
}

// judge asks the judge model which of the tied candidates is the gold key.
func (sc *Scorer) judge(ctx context.Context, s *scenario.Scenario, g scenario.GoldEntry, cands []string, w Written, res *Result) (string, error) {
	if sc.Judge == nil {
		return "", fmt.Errorf("key %s ties between %v and needs the judge, but no judge model is available", g.Key, cands)
	}
	input := JudgeInput(s, g, cands, w)
	raw, usage, err := agent.Complete(ctx, sc.Judge, sc.JudgeSettings, "", input)
	if err != nil {
		return "", fmt.Errorf("judge for key %s: %w", g.Key, err)
	}
	j := Judgement{Purpose: "match", Key: g.Key, Candidates: cands, Input: input, Raw: raw, Usage: usage}
	choice := strings.Trim(strings.TrimSpace(raw), "`'\".")
	if !slices.Contains(cands, choice) {
		j.Malformed = true
		choice = cands[0]
	}
	j.Choice = choice
	res.Judgements = append(res.Judgements, j)
	return choice, nil
}

// JudgeInput renders the judge prompt for a key and its tied candidates.
func JudgeInput(s *scenario.Scenario, g scenario.GoldEntry, cands []string, w Written) string {
	exp := map[string]any{"key": g.Key, "write": g.Write}
	if g.Occurred != nil {
		exp["occurred"] = g.Occurred.String()
	}
	if t := viaText(s, g.Via); t != "" {
		exp["asked_in"] = t
	}
	expected, _ := json.Marshal(exp)
	var lines []string
	for _, id := range cands {
		e := w.Episodes[id]
		c, _ := json.Marshal(map[string]any{"id": id, "write": w.Class[id], "kind": e.Kind, "label": e.Label, "text": e.Content.Text, "occurred": e.Occurred})
		lines = append(lines, string(c))
	}
	return strings.NewReplacer("{expected}", string(expected), "{candidates}", strings.Join(lines, "\n")).Replace(prompts.Get(prompts.Judge))
}
