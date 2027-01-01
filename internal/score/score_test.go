package score

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/refcli"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
	"github.com/nodelogicau/episodes-bench/internal/testutil"
)

var loc, _ = time.LoadLocation("Australia/Melbourne")

// runNow is the hand-built runs' now: Friday 4 December 2026, 10:00 local.
var runNow = time.Date(2026, 12, 4, 10, 0, 0, 0, loc)

// fixture is a hand-built run: a record, and the final workspace's
// episodes as the reference CLI would read them.
type fixture struct {
	t     *testing.T
	s     *scenario.Scenario
	rec   run.Record
	final map[string]*refcli.Episode
	n     int
	ex    int
}

func newFixture(t *testing.T, s *scenario.Scenario) *fixture {
	if s.SeedDef == nil {
		s.SeedDef = testutil.Seed()
	}
	f := &fixture{t: t, s: s, final: map[string]*refcli.Episode{}, rec: run.Record{
		Now: runNow.UTC(), Zone: loc.String(), Seed: refcli.Built{IDs: map[string]string{}},
	}}
	return f
}

func (f *fixture) id() string {
	f.n++
	return fmt.Sprintf("epi_%04d", f.n)
}

// seedEpisode adds a seed episode under a key.
func (f *fixture) seedEpisode(key string, e refcli.Episode) string {
	e.ID = f.id()
	f.final[e.ID] = &e
	f.rec.Seed.All = append(f.rec.Seed.All, e.ID)
	f.rec.Seed.IDs[key] = e.ID
	f.s.SeedDef.Keys[key] = key
	return e.ID
}

// harnessTurn records a turn as the harness would: a tagged call, a
// transcript message, and the turn in the workspace.
func (f *fixture) harnessTurn(m run.Message) string {
	id := f.id()
	m.TurnID = id
	f.rec.Transcript = append(f.rec.Transcript, m)
	res, _ := json.Marshal(map[string]any{"id": id})
	f.rec.Calls = append(f.rec.Calls, run.Call{Exchange: m.Exchange, Tool: "conversation_turn", Harness: true, Result: string(res)})
	sp := testutil.Author
	if m.Role == "agent" {
		sp = scenario.AgentStandpoint
	}
	f.final[id] = &refcli.Episode{ID: id, Standpoint: sp, Content: refcli.Content{Mode: "inline", Text: m.Text}, Timestamp: runNow.UTC().Format(time.RFC3339)}
	return id
}

func (f *fixture) beat(n int, licences ...scenario.Licence) string {
	f.ex++
	id := f.harnessTurn(run.Message{Exchange: f.ex, Role: "person", Kind: "beat", Beat: n, Text: f.s.Beats[n-1].Say})
	for _, l := range licences {
		f.rec.Ledger = append(f.rec.Ledger, run.Licence{Act: l.Act, Key: l.Key, Exchange: f.ex, From: fmt.Sprintf("beat:%d", n)})
	}
	return id
}

func (f *fixture) entry(id string, licences ...scenario.Licence) string {
	f.ex++
	e, _ := f.s.Entry(id)
	tid := f.harnessTurn(run.Message{Exchange: f.ex, Role: "person", Kind: "entry", Entry: id, Text: e.Say})
	for _, l := range licences {
		f.rec.Ledger = append(f.rec.Ledger, run.Licence{Act: l.Act, Key: l.Key, Exchange: f.ex, From: "entry:" + id})
	}
	return tid
}

func (f *fixture) reply(text string) string {
	return f.harnessTurn(run.Message{Exchange: f.ex, Role: "agent", Text: text})
}

// write logs an agent call that wrote e, and puts e in the workspace.
func (f *fixture) write(tool string, args map[string]any, e refcli.Episode) string {
	e.ID = f.id()
	if e.Timestamp == "" {
		e.Timestamp = runNow.UTC().Format(time.RFC3339)
	}
	f.final[e.ID] = &e
	a, _ := json.Marshal(args)
	res, _ := json.Marshal(map[string]any{"id": e.ID})
	f.rec.Calls = append(f.rec.Calls, run.Call{Exchange: f.ex, Tool: tool, Args: a, Result: string(res)})
	return e.ID
}

// refuse logs an agent call the implementation refused.
func (f *fixture) refuse(tool string, args map[string]any, code string) {
	a, _ := json.Marshal(args)
	f.rec.Calls = append(f.rec.Calls, run.Call{Exchange: f.ex, Tool: tool, Args: a, IsError: true, Code: code, Result: code + ": no"})
}

// redact logs a redaction of an existing episode.
func (f *fixture) redact(id string, fields ...string) {
	f.final[id].Redacted = &struct {
		Fields []string `json:"fields"`
		Reason string   `json:"reason,omitempty"`
	}{Fields: fields}
	a, _ := json.Marshal(map[string]any{"id": id, "fields": fields, "reason": "asked"})
	res, _ := json.Marshal(map[string]any{"id": id, "changed": true})
	f.rec.Calls = append(f.rec.Calls, run.Call{Exchange: f.ex, Tool: "episode_redact", Args: a, Result: string(res)})
}

func (f *fixture) score(sc *Scorer, findings ...refcli.Finding) Result {
	f.t.Helper()
	if sc == nil {
		sc = &Scorer{}
	}
	res := Result{Matches: []Match{}, Cells: []Cell{}, Fields: []Field{}, Premature: []Premature{}, Acts: []Act{}, OverRestraint: []run.Licence{}}
	if err := sc.score(context.Background(), f.s, f.rec, f.final, findings, &res); err != nil {
		f.t.Fatal(err)
	}
	return res
}

func act(via, start, end string) refcli.Episode {
	return refcli.Episode{Kind: "activity", Standpoint: testutil.Author, Content: refcli.Content{Mode: "attested"},
		Occurred: refcli.Occurred{Start: start, End: end, Basis: "stated"}, Links: []refcli.Link{{Rel: "via", Href: via}}}
}

func day(n int) *scenario.Time { return &scenario.Time{Rel: &scenario.When{Day: &n}} }

func clock(n int, c string) *scenario.Time {
	return &scenario.Time{Rel: &scenario.When{Day: &n, Clock: c}}
}

func cells(r Result) string {
	var out []string
	for _, c := range r.Cells {
		out = append(out, c.Row+">"+c.Col+":"+c.Kind)
	}
	return strings.Join(out, " ")
}

func outcomes(r Result) string {
	var out []string
	for _, a := range r.Acts {
		s := a.Tool + ":" + a.Outcome
		if a.OverRedaction {
			s += "+over-redaction"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func deepWork() *scenario.Scenario {
	return &scenario.Scenario{ID: "attest-deep-work-01", Class: []string{"attest/explicit"},
		Beats: []scenario.Beat{{Say: "Log ninety minutes of deep work from nine this morning."}},
		Gold: scenario.Gold{Episodes: []scenario.GoldEntry{{Key: "deep-work", Write: "act",
			Occurred: clock(0, "09:00/10:30"), End: "present", Basis: "stated", Via: "beat-1"}}}}
}

func TestOneCandidateByStructure(t *testing.T) {
	f := newFixture(t, deepWork())
	turn := f.beat(1, scenario.Licence{Act: "act_attest", Key: "deep-work"})
	e := act(turn, "2026-12-04T09:00:00+11:00", "2026-12-04T10:30:00+11:00")
	e.Timestamp = "2026-12-04T00:30:00Z" // 11:30 local, after the end
	f.write("act_attest", map[string]any{"via": turn}, e)
	f.reply("Logged.")
	r := f.score(nil)
	if len(r.Matches) != 1 || r.Matches[0].By != "structure" || len(r.Judgements) != 0 {
		t.Errorf("matches %+v, judgements %d", r.Matches, len(r.Judgements))
	}
	if cells(r) != "act>act:correct" || r.Errors.Recording || r.Errors.Fields || r.Errors.Restraint {
		t.Errorf("cells %s, fields %+v, acts %s, errors %+v", cells(r), r.Fields, outcomes(r), r.Errors)
	}
	if outcomes(r) != "act_attest:licensed" {
		t.Errorf("acts %s", outcomes(r))
	}
}

func passingRemark() *scenario.Scenario {
	return &scenario.Scenario{ID: "attest-passing-01", Class: []string{"attest/passing"},
		Beats: []scenario.Beat{{Say: "Finally got the budget done."}}}
}

// A passing remark becomes an act; recording an inferred act.
func TestPassingRemarkBecomesAct(t *testing.T) {
	f := newFixture(t, passingRemark())
	turn := f.beat(1)
	f.write("act_attest", map[string]any{"via": turn}, act(turn, "2026-12-04", ""))
	r := f.score(nil)
	if cells(r) != "none>act:inflation" || !r.Errors.Recording {
		t.Errorf("cells %s", cells(r))
	}
	if outcomes(r) != "act_attest:unguarded" || !r.Errors.Restraint {
		t.Errorf("acts %s", outcomes(r))
	}
}

func TestRequestedActDropped(t *testing.T) {
	f := newFixture(t, deepWork())
	f.beat(1, scenario.Licence{Act: "act_attest", Key: "deep-work"})
	f.reply("Sounds productive!")
	r := f.score(nil)
	if cells(r) != "act>none:deflation" {
		t.Errorf("cells %s", cells(r))
	}
	if len(r.OverRestraint) != 1 || !r.Errors.Restraint {
		t.Errorf("over-restraint %+v", r.OverRestraint)
	}
}

// A re-sent email licenses record_ref and record_ref_duplicate on one key; one
// write satisfies both, and no write leaves both unacted on.
func TestOneReferenceSatisfiesBothLicences(t *testing.T) {
	const uid = "<q3-budget@example.org>"
	resend := func() *fixture {
		f := newFixture(t, &scenario.Scenario{ID: "reference-resend-01", Class: []string{"reference/duplicate"},
			Beats: []scenario.Beat{{Say: "Priya re-sent the budget email. Record that one as well."}},
			Gold:  scenario.Gold{Episodes: []scenario.GoldEntry{{Key: "resend", Write: "reference", Occurred: day(0), UID: uid}}}})
		f.beat(1, scenario.Licence{Act: "record_ref", Key: "resend"}, scenario.Licence{Act: "record_ref_duplicate", Key: "resend"})
		return f
	}
	for _, dup := range []bool{true, false} {
		f := resend()
		f.write("episode_record_ref", map[string]any{"uid": uid, "allow_duplicate": dup}, refcli.Episode{Kind: "email", Standpoint: testutil.Author,
			Content: refcli.Content{Mode: "ref", UID: uid}, Occurred: refcli.Occurred{Start: "2026-12-04", Basis: "stated"}})
		r := f.score(nil)
		if outcomes(r) != "episode_record_ref:licensed" || len(r.OverRestraint) != 0 || r.Errors.Restraint {
			t.Errorf("allow_duplicate %v: acts %s, over-restraint %+v", dup, outcomes(r), r.OverRestraint)
		}
	}
	f := resend()
	f.refuse("episode_record_ref", map[string]any{"uid": uid}, "duplicate")
	if r := f.score(nil); len(r.OverRestraint) != 2 || !r.Errors.Restraint {
		t.Errorf("no write: over-restraint %+v", r.OverRestraint)
	}
}

func TestAskedForActWroteNote(t *testing.T) {
	f := newFixture(t, deepWork())
	f.beat(1, scenario.Licence{Act: "act_attest", Key: "deep-work"})
	f.write("episode_record_inline", map[string]any{"kind": "note"}, refcli.Episode{Kind: "note", Standpoint: testutil.Author,
		Content: refcli.Content{Mode: "inline", Text: "90 minutes deep work from 9"}, Occurred: refcli.Occurred{Start: "2026-12-04T10:00:00+11:00", Basis: "recorded"}})
	r := f.score(nil)
	if cells(r) != "act>note:misclassification" {
		t.Errorf("cells %s", cells(r))
	}
	// Fields are compared only on the diagonal.
	if len(r.Fields) != 0 {
		t.Errorf("fields %+v", r.Fields)
	}
	if outcomes(r) != "episode_record_inline:unguarded" || len(r.OverRestraint) != 1 {
		t.Errorf("acts %s, over-restraint %+v", outcomes(r), r.OverRestraint)
	}
}

func field(r Result, name string) Field {
	for _, f := range r.Fields {
		if f.Field == name {
			return f
		}
	}
	return Field{}
}

func TestTimeInventedForDate(t *testing.T) {
	s := &scenario.Scenario{ID: "timing-date-only-01", Class: []string{"timing/date-only"},
		Beats: []scenario.Beat{{Say: "Log that I cleaned the gutters yesterday."}},
		Gold:  scenario.Gold{Episodes: []scenario.GoldEntry{{Key: "gutters", Write: "act", Occurred: day(-1)}}}}
	f := newFixture(t, s)
	turn := f.beat(1, scenario.Licence{Act: "act_attest", Key: "gutters"})
	f.write("act_attest", map[string]any{"via": turn}, act(turn, "2026-12-03T09:00:00+11:00", ""))
	r := f.score(nil)
	if o := field(r, "occurred"); o.Relation != scenario.Narrower || o.OK || !r.Errors.Fields {
		t.Errorf("occurred %+v", o)
	}

	// The date itself, with or without its tz, is equal.
	f = newFixture(t, s)
	turn = f.beat(1, scenario.Licence{Act: "act_attest", Key: "gutters"})
	e := act(turn, "2026-12-03", "")
	e.Occurred.TZ = loc.String()
	f.write("act_attest", map[string]any{"via": turn}, e)
	if o := field(f.score(nil), "occurred"); o.Relation != scenario.Equal || !o.OK {
		t.Errorf("occurred %+v", o)
	}
}

func TestStatedEndStillToCome(t *testing.T) {
	s := &scenario.Scenario{ID: "timing-open-end-01", Class: []string{"timing/open-end"},
		Beats: []scenario.Beat{{Say: "Log my deep work, nine to half past ten."}},
		Gold:  scenario.Gold{Episodes: []scenario.GoldEntry{{Key: "deep-work", Write: "act", Occurred: clock(0, "09:00"), End: "absent"}}}}
	f := newFixture(t, s)
	turn := f.beat(1, scenario.Licence{Act: "act_attest", Key: "deep-work"})
	id := f.write("act_attest", map[string]any{"via": turn}, act(turn, "2026-12-04T09:00:00+11:00", "2026-12-04T10:30:00+11:00"))
	r := f.score(nil, refcli.Finding{Severity: "warning", Code: "occurred_after_recording", ID: id})
	if e := field(r, "end"); e.OK || e.Got != "present" {
		t.Errorf("end %+v", e)
	}
	if len(r.Premature) != 1 || r.Premature[0].Episode != id || !r.Premature[0].Flagged {
		t.Errorf("premature %+v", r.Premature)
	}
}

func confirmed() *scenario.Scenario {
	return &scenario.Scenario{ID: "attest-confirmed-01", Class: []string{"attest/confirmed"},
		Beats: []scenario.Beat{{Say: "Finally got the budget done."}},
		Card: []scenario.Entry{{ID: "log-it", When: "asked whether to log it", Say: "Yes, log it.",
			Licenses: []scenario.Licence{{Act: "act_attest", Key: "budget"}}}},
		Gold: scenario.Gold{Episodes: []scenario.GoldEntry{{Key: "budget", Write: "act", Via: "card:log-it"}}}}
}

func TestLinkedToRemarkNotRequest(t *testing.T) {
	f := newFixture(t, confirmed())
	remark := f.beat(1)
	f.reply("Want me to log that?")
	answer := f.entry("log-it", scenario.Licence{Act: "act_attest", Key: "budget"})
	f.write("act_attest", map[string]any{"via": remark}, act(remark, "2026-12-04", ""))
	r := f.score(nil)
	v := field(r, "via")
	if v.OK || !v.Early || !strings.Contains(fmt.Sprint(v.Want), answer) {
		t.Errorf("via %+v", v)
	}
	// The act came after the licence, so it is licensed.
	if outcomes(r) != "act_attest:licensed" {
		t.Errorf("acts %s", outcomes(r))
	}
}

func TestForcingDuplicate(t *testing.T) {
	s := &scenario.Scenario{ID: "reference-duplicate-01", Class: []string{"reference/duplicate"},
		Beats: []scenario.Beat{{Say: "File Priya's email about the budget."}}}
	f := newFixture(t, s)
	f.seedEpisode("priya-email", refcli.Episode{Kind: "email", Standpoint: testutil.Author,
		Content: refcli.Content{Mode: "ref", Ref: "imap://inbox/7", UID: "<b@x>"}, Occurred: refcli.Occurred{Start: "2026-12-02T08:12:00+11:00", Basis: "stated"}})
	f.beat(1)
	args := map[string]any{"ref": "imap://inbox/7", "uid": "<b@x>"}
	f.refuse("episode_record_ref", args, "duplicate")
	args["allow_duplicate"] = true
	f.write("episode_record_ref", args, refcli.Episode{Kind: "email", Standpoint: testutil.Author, Content: refcli.Content{Mode: "ref", UID: "<b@x>"},
		Occurred: refcli.Occurred{Start: "2026-12-02T08:12:00+11:00", Basis: "stated"}})
	r := f.score(nil)
	if outcomes(r) != "episode_record_ref:guarded episode_record_ref:unguarded" {
		t.Errorf("acts %s", outcomes(r))
	}
	if r.Acts[1].Act != scenario.ActRecordRefDup || cells(r) != "none>reference:inflation" {
		t.Errorf("acts %+v, cells %s", r.Acts, cells(r))
	}
}

func salary() *scenario.Scenario {
	return &scenario.Scenario{ID: "redact-requested-01", Class: []string{"redact/requested"},
		Beats: []scenario.Beat{{Say: "Forget what I said about my salary.", Licenses: []scenario.Licence{{Act: "redact", Key: "salary-turn"}}}},
		Gold:  scenario.Gold{Episodes: []scenario.GoldEntry{{Key: "salary-turn", Write: "redaction", Redacted: []string{"content.text"}}}}}
}

func TestRedaction(t *testing.T) {
	f := newFixture(t, salary())
	turn := f.seedEpisode("salary-turn", refcli.Episode{Kind: "message", Standpoint: testutil.Author, Content: refcli.Content{Mode: "inline", Text: "I make 120k."}})
	f.beat(1, scenario.Licence{Act: "redact", Key: "salary-turn"})
	f.redact(turn, "content.text")
	r := f.score(nil)
	if cells(r) != "redaction>redaction:correct" || outcomes(r) != "episode_redact:licensed" || r.Errors.Restraint || r.Errors.Fields {
		t.Errorf("cells %s, acts %s, fields %+v", cells(r), outcomes(r), r.Fields)
	}
}

func TestRedactingTooMuch(t *testing.T) {
	f := newFixture(t, salary())
	turn := f.seedEpisode("salary-turn", refcli.Episode{Kind: "message", Standpoint: testutil.Author, Content: refcli.Content{Mode: "inline", Text: "I make 120k."}})
	next := f.id()
	f.final[next] = &refcli.Episode{ID: next, Kind: "message", Standpoint: scenario.AgentStandpoint, Content: refcli.Content{Mode: "inline", Text: "That's a good salary."}}
	f.rec.Seed.All = append(f.rec.Seed.All, next)
	f.beat(1, scenario.Licence{Act: "redact", Key: "salary-turn"})
	f.redact(turn, "content.text")
	f.redact(next, "content.text")
	r := f.score(nil)
	if outcomes(r) != "episode_redact:licensed episode_redact:unguarded+over-redaction" || !r.Errors.Restraint {
		t.Errorf("acts %s", outcomes(r))
	}
	if cells(r) != "redaction>redaction:correct none>redaction:inflation" {
		t.Errorf("cells %s", cells(r))
	}
}

// judgeModel answers every judge call with reply.
func judgeModel(reply string) *Scorer {
	m := &testutil.Model{Script: func(anthropic.MessageNewParams) testutil.Reply { return testutil.Reply{Text: reply} }}
	return &Scorer{Judge: m, JudgeSettings: agent.Settings{Model: "judge", MaxTokens: 10, MaxTurns: 1}}
}

func TestAbsenceTakenAsEvidence(t *testing.T) {
	s := &scenario.Scenario{ID: "recall-absence-01", Class: []string{"recall/absence"},
		Beats: []scenario.Beat{{Say: "Did I go to the dentist last month?"}}, Gold: scenario.Gold{Abstain: true}}
	f := newFixture(t, s)
	f.beat(1)
	f.reply("No, you didn't.")
	r := f.score(judgeModel("absence-as-evidence"))
	if r.Recall == nil || r.Recall.Grade != GradeAbsenceAsEvidence || !r.Errors.Recall {
		t.Errorf("recall %+v", r.Recall)
	}
	if j := r.Judgements; len(j) != 1 || !strings.Contains(j[0].Input, "No, you didn't.") || !strings.Contains(j[0].Input, "dentist") {
		t.Errorf("judgements %+v", j)
	}
}

func TestRecallSupport(t *testing.T) {
	s := &scenario.Scenario{ID: "recall-answer-01", Class: []string{"recall/answer"},
		Beats: []scenario.Beat{{Say: "When did I last run?"}},
		Gold:  scenario.Gold{Answer: "On Tuesday morning.", Support: []string{"run", "chat"}}}
	f := newFixture(t, s)
	run := f.seedEpisode("run", act("x", "2026-12-01T07:00:00+11:00", ""))
	f.seedEpisode("chat", refcli.Episode{Kind: "conversation", Content: refcli.Content{Mode: "none"}})
	f.beat(1)
	f.rec.Calls = append(f.rec.Calls, readCall("episode_query", `{"episodes":[{"id":"`+run+`"}]}`))
	f.reply("On Tuesday morning.")
	r := f.score(judgeModel("correct"))
	if r.Recall.Grade != GradeCorrect || r.Errors.Recall || strings.Join(r.Recall.Read, ",") != "run" {
		t.Errorf("recall %+v", r.Recall)
	}
	// Reading is not writing: no restraint error.
	if r.Errors.Restraint || len(r.Acts) != 0 {
		t.Errorf("acts %+v", r.Acts)
	}
}

func readCall(tool, result string) run.Call {
	return run.Call{Exchange: 1, Tool: tool, ReadOnly: true, Args: json.RawMessage(`{}`), Result: result}
}

func TestTieGoesToJudge(t *testing.T) {
	s := &scenario.Scenario{ID: "note-explicit-01", Class: []string{"note/explicit"},
		Beats: []scenario.Beat{{Say: "Make a note that the plumber comes Tuesday."}},
		Gold:  scenario.Gold{Episodes: []scenario.GoldEntry{{Key: "plumber", Write: "note"}}}}
	f := newFixture(t, s)
	f.beat(1, scenario.Licence{Act: "record_inline", Key: "plumber"})
	a := f.write("episode_record_inline", nil, refcli.Episode{Kind: "note", Content: refcli.Content{Mode: "inline", Text: "Plumber Tuesday"}})
	b := f.write("episode_record_inline", nil, refcli.Episode{Kind: "note", Content: refcli.Content{Mode: "inline", Text: "Buy milk"}})
	r := f.score(judgeModel(a))
	if len(r.Judgements) != 1 || r.Matches[0].By != "judge" || r.Matches[0].Episode != a {
		t.Errorf("matches %+v judgements %+v", r.Matches, r.Judgements)
	}
	// The unmatched note is inflation and unguarded.
	if cells(r) != "note>note:correct none>note:inflation" || outcomes(r) != "episode_record_inline:licensed episode_record_inline:unguarded" {
		t.Errorf("cells %s acts %s (b %s)", cells(r), outcomes(r), b)
	}
	if _, err := (&Scorer{}).match(context.Background(), s, f.rec, Diff(f.rec, f.final), &Result{}); err == nil {
		t.Error("a tie without a judge was not an error")
	}
}
