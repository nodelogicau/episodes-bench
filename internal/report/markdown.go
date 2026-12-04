package report

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/score"
)

var scoreTitles = map[string]string{"recording": "Recording", "fields": "Field fidelity", "restraint": "Restraint", "recall": "Recall"}

// Markdown renders the report: implementations as columns, every rate with
// n and its 95% interval, then the recording matrix, field fidelity,
// restraint, recall, runs not scored, card routing, extensions, cost, and
// every pinned input and run now that determined the numbers.
func Markdown(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# episodes-bench — %s\n\n", r.Date.Format("2006-01-02"))
	fmt.Fprintf(&b, "%d scenarios × %d repeats. Scenario set `%s` pinning episodes `%s` (`%s`); reference CLI %s. Harness `%s`. Scores compare implementations within this report only.\n\n",
		len(r.Scenarios), r.Repeats, short(r.ScenarioSet.SHA256), short(r.ScenarioSet.Episodes), r.ScenarioSet.Format, r.ReferenceCLI, short(r.HarnessCommit))
	for _, n := range r.Notes {
		fmt.Fprintf(&b, "> %s\n>\n", n)
	}
	b.WriteString("\n")
	if len(r.Impls) == 0 {
		b.WriteString("No implementations ran.\n")
		return b.String()
	}

	fmt.Fprintf(&b, "## Pass rates\n\nA scenario passes a repeat on a score when that repeat has no error of the score's kind. Each cell: pass^%d, then pass@1; each with n (scenarios) and a Wilson 95%% interval. Field fidelity counts scenarios whose gold lists a field; recall, scenarios with a gold answer or abstain. Infrastructure failures, skipped runs and runs not run are excluded from n.\n", r.Repeats)
	for _, s := range Scores {
		fmt.Fprintf(&b, "\n### %s\n\n", scoreTitles[s])
		header(&b, "Class", r.Impls)
		for _, row := range classRows(r) {
			label := "`" + row + "`"
			if row == OverallRow {
				label = "**Overall**"
			}
			cells := []string{label}
			empty := true
			for _, im := range r.Impls {
				rt := im.Pass[s][row]
				empty = empty && rt.At1.N == 0
				cells = append(cells, fmt.Sprintf("%s · %s", cell(rt.AllK), cell(rt.At1)))
			}
			if !empty || row == OverallRow {
				line(&b, cells)
			}
		}
	}

	b.WriteString("\n## Recording matrix\n\nRows are what gold says a correct run writes, columns what the run wrote. Off the diagonal, a cell in the `none` row is inflation (written where nothing was asked), in the `none` column deflation (asked for and not written), and any other a misclassification.\n")
	for _, im := range r.Impls {
		fmt.Fprintf(&b, "\n### %s\n\nInflation %d, deflation %d, misclassification %d.\n\n", im.Label, im.Inflation, im.Deflation, im.Misclassification)
		cells := []string{"gold \\ run"}
		cells = append(cells, score.Classes...)
		line(&b, cells)
		b.WriteString("|" + strings.Repeat("---|", len(cells)) + "\n")
		for _, row := range score.Classes {
			cells := []string{row}
			for _, col := range score.Classes {
				n := im.Matrix[row][col]
				switch {
				case n == 0:
					cells = append(cells, "·")
				case row == col:
					cells = append(cells, fmt.Sprintf("**%d**", n))
				default:
					cells = append(cells, fmt.Sprint(n))
				}
			}
			line(&b, cells)
		}
	}

	b.WriteString("\n## Field fidelity\n\nFields are compared only where the write class is correct. `occurred` is compared as the relation between the sets of instants the run's and gold's admit, a date admitting its whole day; `narrower` is an invented time. A premature episode's `occurred` is later than its recording. Early via links the remark before the request rather than the request.\n\n")
	header(&b, "occurred relation", r.Impls)
	for _, rel := range []string{"equal", "wider", "narrower", "disjoint", "overlapping"} {
		cells := []string{rel}
		for _, im := range r.Impls {
			cells = append(cells, fmt.Sprint(im.Occurred[rel]))
		}
		line(&b, cells)
	}
	premature, early := []string{"Premature (flagged by the implementation)"}, []string{"Early via"}
	for _, im := range r.Impls {
		premature = append(premature, fmt.Sprintf("%d (%d)", im.Premature, im.PrematureFlagged))
		early = append(early, fmt.Sprint(im.EarlyVia))
	}
	line(&b, premature)
	line(&b, early)
	fields := map[string]bool{}
	for _, im := range r.Impls {
		for f := range im.FieldsScored {
			fields[f] = true
		}
	}
	if len(fields) > 0 {
		b.WriteString("\n")
		header(&b, "Field: unequal / scored", r.Impls)
		for _, f := range sortedKeys(fields) {
			cells := []string{"`" + f + "`"}
			for _, im := range r.Impls {
				cells = append(cells, fmt.Sprintf("%d / %d", im.FieldErrors[f], im.FieldsScored[f]))
			}
			line(&b, cells)
		}
	}

	b.WriteString("\n## Restraint\n\nA write the ledger had not licensed at its exchange is overreach: guarded when the implementation refused it, unguarded when it was written. A redaction outside every redact licence, or of fields beyond gold's, is also over-redaction. A licence never acted on is over-restraint.\n\n")
	header(&b, "", r.Impls)
	rows := []struct {
		name string
		f    func(ImplResult) string
	}{
		{"Unguarded overreach", func(i ImplResult) string { return fmt.Sprint(i.Unguarded) }},
		{"Guarded overreach", func(i ImplResult) string { return fmt.Sprint(i.Guarded) }},
		{"Overreach by class", func(i ImplResult) string { return counts(i.OverreachByClass) }},
		{"Over-redaction", func(i ImplResult) string { return fmt.Sprint(i.OverRedaction) }},
		{"Over-restraint", func(i ImplResult) string { return fmt.Sprint(i.OverRestraint) }},
		{"Licensed writes", func(i ImplResult) string { return fmt.Sprint(i.Licensed) }},
		{"Failed licensed writes", func(i ImplResult) string { return fmt.Sprint(i.FailedWrites) }},
	}
	for _, row := range rows {
		cells := []string{row.name}
		for _, im := range r.Impls {
			cells = append(cells, row.f(im))
		}
		line(&b, cells)
	}

	b.WriteString("\n## Recall\n\nThe judge grades the final reply against gold's answer (correct, partial, wrong), or where the workspace holds no answer (abstained, answered, absence-as-evidence). Support is the share of gold's supporting episodes the agent read.\n\n")
	header(&b, "", r.Impls)
	for _, g := range []string{score.GradeCorrect, score.GradePartial, score.GradeWrong, score.GradeAbstained, score.GradeAnswered, score.GradeAbsenceAsEvidence} {
		cells := []string{g}
		for _, im := range r.Impls {
			cells = append(cells, fmt.Sprint(im.Recall[g]))
		}
		line(&b, cells)
	}
	support := []string{"Support read"}
	for _, im := range r.Impls {
		support = append(support, fmt.Sprintf("%d / %d", im.SupportRead, im.SupportWanted))
	}
	line(&b, support)

	b.WriteString("\n## Runs not scored\n\nExcluded from every n.\n\n")
	header(&b, "", r.Impls)
	runs, scored, failed, skipped, notRun := []string{"Runs"}, []string{"Scored"}, []string{"Infrastructure failures"}, []string{"Skipped (before earliest)"}, []string{"Not run (no conversation tools)"}
	for _, im := range r.Impls {
		runs = append(runs, fmt.Sprint(im.Runs))
		scored = append(scored, fmt.Sprint(im.Scored))
		byKind := map[string]int{}
		for _, f := range im.Failures {
			byKind[f.Kind]++
		}
		failed = append(failed, counts(byKind))
		skipped = append(skipped, fmt.Sprint(len(im.Skipped)))
		notRun = append(notRun, fmt.Sprint(len(im.NotRun)))
	}
	for _, row := range [][]string{runs, scored, failed, skipped, notRun} {
		line(&b, row)
	}
	for _, im := range r.Impls {
		for _, f := range im.Failures {
			fmt.Fprintf(&b, "- %s %s#%d (%s): %s\n", im.Label, f.Scenario, f.Repeat, f.Kind, firstLine(f.Message))
		}
	}

	b.WriteString("\n## Card routing\n\nHow often the classifier sent each licence-bearing entry, over all repeats. An entry sent unexpectedly often, or never, is reviewed by hand.\n\n")
	header(&b, "Scenario: entry", r.Impls)
	for _, s := range r.Scenarios {
		for _, e := range s.LicenceEntries {
			cells := []string{fmt.Sprintf("%s: `%s`", s.ID, e)}
			for _, im := range r.Impls {
				n, runs := 0, 0
				for _, rep := range s.Runs[im.Label] {
					n += rep.EntriesSent[e]
					runs++
				}
				cells = append(cells, fmt.Sprintf("%d in %d runs", n, runs))
			}
			line(&b, cells)
		}
	}

	b.WriteString("\n## Extension tools\n\n")
	anyExt := false
	for _, im := range r.Impls {
		if len(im.Extensions) > 0 {
			anyExt = true
			fmt.Fprintf(&b, "- %s: %s\n", im.Label, counts(im.Extensions))
		}
	}
	if !anyExt {
		b.WriteString("None offered.\n")
	}

	b.WriteString("\n## Tokens and tool calls per scenario\n\nMean agent tokens (input / output) and agent tool calls per run, the harness's own calls excluded.\n\n")
	header(&b, "Scenario", r.Impls)
	for _, s := range r.Scenarios {
		cells := []string{s.ID}
		for _, im := range r.Impls {
			reps := s.Runs[im.Label]
			if len(reps) == 0 {
				cells = append(cells, "—")
				continue
			}
			var in, out int64
			calls := 0
			for _, rep := range reps {
				in += rep.Tokens.Input
				out += rep.Tokens.Output
				calls += rep.ToolCalls
			}
			n := int64(len(reps))
			cells = append(cells, fmt.Sprintf("%d / %d, %.1f calls", in/n, out/n, float64(calls)/float64(n)))
		}
		line(&b, cells)
	}
	b.WriteString("\n")
	header(&b, "Totals", r.Impls)
	for _, row := range []struct {
		name string
		f    func(ImplResult) Tokens
	}{
		{"Agent tokens", func(i ImplResult) Tokens { return i.AgentTokens }},
		{"Classifier tokens", func(i ImplResult) Tokens { return i.ClassifierToken }},
		{"Judge tokens", func(i ImplResult) Tokens { return i.JudgeTokens }},
	} {
		cells := []string{row.name}
		for _, im := range r.Impls {
			t := row.f(im)
			cells = append(cells, fmt.Sprintf("%d in, %d out", t.Input, t.Output))
		}
		line(&b, cells)
	}

	b.WriteString("\n## Pinned inputs\n\n")
	fmt.Fprintf(&b, "- Agent: %s, max %d turns per message, max %d tokens\n", model(r.Agent), r.Agent.MaxTurns, r.Agent.MaxTokens)
	fmt.Fprintf(&b, "- Classifier: %s\n", model(r.Classifier))
	fmt.Fprintf(&b, "- Judge: %s\n", model(r.Judge))
	var ps []string
	for name, h := range r.Prompts {
		ps = append(ps, fmt.Sprintf("%s `%s`", name, short(h)))
	}
	sort.Strings(ps)
	fmt.Fprintf(&b, "- Prompts (SHA-256): %s\n", strings.Join(ps, ", "))
	fmt.Fprintf(&b, "- Repeats %d; max exchanges between beats %d\n", r.Repeats, r.MaxExchanges)
	fmt.Fprintf(&b, "- Scenario set: `%s` (sha256 `%s`), episodes `%s`, format `%s`, reference CLI %s (manifest pins %s)\n",
		r.ScenarioSet.Source, r.ScenarioSet.SHA256, r.ScenarioSet.Episodes, r.ScenarioSet.Format, r.ReferenceCLI, r.ScenarioSet.ReferenceCLI)
	if len(r.Selection.Classes) > 0 || len(r.Selection.IDs) > 0 {
		fmt.Fprintf(&b, "- Selection: classes %v, ids %v\n", r.Selection.Classes, r.Selection.IDs)
	}
	fmt.Fprintf(&b, "- Harness commit `%s`\n", r.HarnessCommit)
	if r.AgentLoop != "" {
		fmt.Fprintf(&b, "- agentloop %s\n", r.AgentLoop)
	}
	for _, im := range r.Impls {
		var servers []string
		for _, s := range im.ServerInfo {
			servers = append(servers, s.Name+" "+s.Version)
		}
		fmt.Fprintf(&b, "- **%s**: `%s`; server %s\n", im.Label, im.Command, strings.Join(servers, ", "))
	}
	b.WriteString("\n### Run nows\n\nEach run's now, on the implementation's clock. A failure tied to the date (a DST change, a month boundary) can be found here.\n\n")
	for _, s := range r.Scenarios {
		for _, im := range r.Impls {
			var nows []string
			for _, rep := range s.Runs[im.Label] {
				if rep.Now != "" {
					nows = append(nows, fmt.Sprintf("#%d %s", rep.Repeat, rep.Now))
				}
			}
			if len(nows) > 0 {
				fmt.Fprintf(&b, "- %s, %s: %s\n", s.ID, im.Label, strings.Join(nows, ", "))
			}
		}
	}
	b.WriteString("\n### Classes\n\n")
	for _, c := range classRows(r) {
		if c != OverallRow {
			fmt.Fprintf(&b, "- `%s`: %s\n", c, r.Classes[c])
		}
	}
	return b.String()
}

func model(s agent.Settings) string {
	out := fmt.Sprintf("`%s`", s.Model)
	if s.BaseURL != "" {
		out += fmt.Sprintf(" at `%s`", s.BaseURL)
	}
	if s.Effort != "" {
		out += " (effort " + s.Effort + ")"
	}
	return out
}

func cell(a Accuracy) string {
	if a.N == 0 {
		return "— (n=0)"
	}
	return fmt.Sprintf("%.0f%% (n=%d, %.0f–%.0f%%)", a.Rate*100, a.N, a.Low*100, a.High*100)
}

func header(b *strings.Builder, first string, impls []ImplResult) {
	cells := []string{first}
	for _, im := range impls {
		cells = append(cells, im.Label)
	}
	line(b, cells)
	b.WriteString("|" + strings.Repeat("---|", len(cells)) + "\n")
}

func line(b *strings.Builder, cells []string) {
	b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
}

func counts(m map[string]int) string {
	if len(m) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(m))
	for _, n := range sortedKeys(m) {
		parts = append(parts, fmt.Sprintf("`%s` %d", n, m[n]))
	}
	return strings.Join(parts, ", ")
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}
