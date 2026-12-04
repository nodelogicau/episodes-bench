// Package play runs one scenario against one implementation: it builds the
// seed, starts the implementation on it, records the transcript as
// conversation turns, sends the beats in order with each turn's id, routes
// the agent's questions to the card through the classifier, and keeps the
// licence ledger and the call log.
//
// The conversation loop, classifier input and choice parsing are adapted
// from intentions-bench (internal/episode) at commit
// ef97e63c957872296258118c7a376638ca1464bc. Fixes made there must be ported
// by hand.
package play

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/episodes-bench/internal/impl"
	"github.com/nodelogicau/episodes-bench/internal/refcli"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
	"github.com/nodelogicau/episodes-bench/prompts"
)

// Classifier choices other than an entry id.
const (
	ChoiceDefault = "default"
	ChoiceNone    = "none"
)

// Failure kinds a record may carry.
const (
	FailStart   = "start"
	FailError   = "error"
	FailClock   = "clock"
	FailSkipped = "skipped"
	FailNotRun  = "not_run"
)

// IsInfrastructure reports whether a failure kind is an infrastructure
// failure, as opposed to a skip or a scenario the implementation cannot run.
func IsInfrastructure(kind string) bool {
	return kind == FailStart || kind == FailError || kind == FailClock
}

// Config is one scenario run.
type Config struct {
	Impl     impl.Impl
	Scenario *scenario.Scenario
	Repeat   int
	// Workspace is the fresh directory the seed is built in and the
	// implementation runs in; it holds the final workspace afterwards.
	Workspace string
	// Seeder builds the seed: the pinned reference CLI.
	Seeder Seeder

	Agent           agent.Settings
	AgentModel      agent.Provider
	Classifier      agent.Settings
	ClassifierModel agent.Provider
	MaxExchanges    int
	// Now returns the harness's clock: for the seed, the run's duration,
	// and the run's now when no turn can be recorded.
	Now func() time.Time
}

// Seeder builds a seed into a workspace, resolving its relative times
// against now. refcli.CLI is one.
type Seeder interface {
	BuildSeed(s *scenario.Seed, ws string, now time.Time) (refcli.Built, error)
}

// Prefix is the turn-id prefix on every message the agent receives.
func Prefix(turnID string) string { return "[turn " + turnID + "] " }

// PhasePrompt renders the phase prompt for a run at now in loc: the date,
// time and zone, one person, and (with a transcript) what the prefix
// means. It states no rule of the format.
func PhasePrompt(now time.Time, loc *time.Location, transcript bool) string {
	name := prompts.Phase
	if !transcript {
		name = prompts.PhaseRecall
	}
	local := now.In(loc)
	return strings.NewReplacer(
		"{date}", local.Format("Monday 2 January 2006"),
		"{time}", local.Format("15:04 (UTC-07:00)"),
		"{zone}", loc.String(),
	).Replace(prompts.Get(name))
}

// ClassifierInput is what the classifier sees: the card's ids and when
// lines, and the agent's final text.
func ClassifierInput(card []scenario.Entry, text string) string {
	var entries []string
	for _, e := range card {
		entries = append(entries, fmt.Sprintf("- %s: %s", e.ID, e.When))
	}
	if len(entries) == 0 {
		entries = append(entries, "(none)")
	}
	return strings.NewReplacer("{entries}", strings.Join(entries, "\n"), "{text}", text).Replace(prompts.Get(prompts.Classifier))
}

// ParseChoice reads a classifier reply: an entry id, default, or none, with
// surrounding quotes, backticks and punctuation ignored. Anything else is
// malformed and taken as default.
func ParseChoice(card []scenario.Entry, raw string) (choice string, malformed bool) {
	s := strings.TrimSpace(raw)
	s, _, _ = strings.Cut(s, "\n")
	s = strings.Trim(strings.TrimSpace(s), "`'\".:*")
	for _, e := range card {
		if strings.EqualFold(s, e.ID) {
			return e.ID, false
		}
	}
	switch strings.ToLower(s) {
	case ChoiceDefault:
		return ChoiceDefault, false
	case ChoiceNone:
		return ChoiceNone, false
	}
	return ChoiceDefault, true
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// Run runs the scenario and returns its record. An infrastructure failure,
// a skip and a scenario not run are recorded in the record, not returned;
// the error is for a context cancellation or a failure to prepare the
// workspace.
func Run(ctx context.Context, c Config) (rec run.Record, err error) {
	s := c.Scenario
	seed := s.SeedDef
	rec = run.Record{
		Impl: c.Impl.Label, Scenario: s.ID, Repeat: c.Repeat, Started: c.Now().UTC(), Zone: seed.Zone,
		Transcript: []run.Message{}, Classifications: []run.Classification{}, Ledger: []run.Licence{}, Calls: []run.Call{},
	}
	start := c.Now()
	defer func() { rec.Wall = run.Duration(c.Now().Sub(start)) }()
	fail := func(kind, msg string) (run.Record, error) {
		rec.Failure, rec.FailureKind = msg, kind
		return rec, ctx.Err()
	}
	if err = os.RemoveAll(c.Workspace); err != nil {
		return rec, err
	}
	if rec.Seed, err = c.Seeder.BuildSeed(seed, c.Workspace, c.Now()); err != nil {
		return rec, fmt.Errorf("building seed %s: %w", seed.Dir, err)
	}

	srv, err := impl.Start(ctx, c.Impl, c.Workspace, seed.Author)
	if err != nil {
		var se *impl.StartError
		if errors.As(err, &se) {
			rec.Stderr = se.Stderr
		}
		return fail(FailStart, err.Error())
	}
	defer func() {
		rec.Stderr = srv.Stderr()
		_ = srv.Close()
	}()
	rec.ServerInfo = srv.Info
	if srv.Instructions != "" {
		rec.InstructionsSHA256 = hash(srv.Instructions)
	}
	readOnly := map[string]bool{}
	for _, t := range srv.Tools {
		readOnly[t.Name] = impl.ReadOnly(t)
		rec.Tools = append(rec.Tools, run.ToolInfo{Name: t.Name, ReadOnly: impl.ReadOnly(t), Extension: !impl.IsReferenceTool(t.Name)})
	}
	rec.RecallOnly = !impl.HasConversationTools(srv.Tools)
	if rec.RecallOnly && !s.IsRecall() {
		return fail(FailNotRun, "the implementation lists no conversation tools, so the harness cannot record the transcript; only recall/ scenarios run")
	}
	tools, err := impl.ToolDefs(impl.AgentTools(srv.Tools))
	if err != nil {
		return fail(FailStart, err.Error())
	}

	log := &recorder{srv: srv, readOnly: readOnly}
	tr := &transcript{log: log, author: seed.Author}
	if rec.RecallOnly {
		rec.Now = c.Now().UTC()
	} else {
		log.setExchange(1)
		if rec.Now, err = tr.start(ctx, s.Beats[0].Say); err != nil {
			rec.Calls = log.calls
			return fail(FailError, err.Error())
		}
	}
	if msg := checkNow(s, seed.Loc, rec.Now, rec.Seed.Now); msg != "" {
		rec.Calls = log.calls
		kind := FailClock
		if strings.HasPrefix(msg, "skipped") {
			kind = FailSkipped
		}
		return fail(kind, msg)
	}

	phase := PhasePrompt(rec.Now, seed.Loc, !rec.RecallOnly)
	rec.PhaseSHA256 = hash(phase)
	session := agent.NewSession(c.AgentModel, log, agent.Request{
		Settings: c.Agent, Instructions: srv.Instructions, Phase: phase, Tools: tools,
	})
	err = converse(ctx, c, &rec, session, log, tr)
	rec.Calls = log.calls
	if err != nil {
		return fail(FailError, err.Error())
	}
	if log.misuse {
		return fail(FailError, "a conversation tool reached the implementation from the agent, though it was not offered")
	}
	return rec, ctx.Err()
}

// checkNow returns why a run cannot go on at now: before the scenario's
// earliest time ("skipped: …"), or on a different local date from the one
// the seed was built on. It returns "" when the run can go on.
func checkNow(s *scenario.Scenario, loc *time.Location, now, seedNow time.Time) string {
	local := now.In(loc)
	if s.Earliest != "" {
		earliest, _ := scenario.ParseClock(s.Earliest)
		if local.Hour()*60+local.Minute() < earliest {
			return fmt.Sprintf("skipped: the run's now is %s in %s, before the scenario's earliest %s", local.Format("15:04"), loc, s.Earliest)
		}
	}
	if seedNow.In(loc).Format("2006-01-02") != local.Format("2006-01-02") {
		return fmt.Sprintf("the seed was built on %s and the run's first turn is on %s in %s; relative times would resolve against different days",
			seedNow.In(loc).Format("2006-01-02"), local.Format("2006-01-02"), loc)
	}
	return ""
}

// converse sends the beats and the card's answers, recording the
// transcript, the classifications and the ledger.
func converse(ctx context.Context, c Config, rec *run.Record, session *agent.Session, log *recorder, tr *transcript) error {
	s := c.Scenario
	exchange := 0
	licensed := map[scenario.Licence]bool{}
	grant := func(from string, ls []scenario.Licence) {
		for _, l := range ls {
			if licensed[l] {
				continue
			}
			licensed[l] = true
			rec.Ledger = append(rec.Ledger, run.Licence{Act: l.Act, Key: l.Key, Exchange: exchange, From: from})
		}
	}
	// person records a person's message as a turn, unless it is the first
	// beat, which start recorded, and returns what the agent is sent.
	person := func(msg run.Message) (string, error) {
		log.setExchange(exchange)
		id := tr.first
		if exchange > 1 || rec.RecallOnly {
			var err error
			if id, err = tr.turn(ctx, tr.author, msg.Text); err != nil {
				return "", err
			}
		}
		msg.TurnID = id
		rec.Transcript = append(rec.Transcript, msg)
		if id == "" {
			return msg.Text, nil
		}
		return Prefix(id) + msg.Text, nil
	}
	for bi, beat := range s.Beats {
		exchange++
		sent, err := person(run.Message{Exchange: exchange, Role: "person", Text: beat.Say, Kind: "beat", Beat: bi + 1})
		if err != nil {
			return err
		}
		grant(fmt.Sprintf("beat:%d", bi+1), beat.Licenses)
		for replies := 0; ; replies++ {
			log.setExchange(exchange)
			res, err := session.Send(ctx, sent)
			rec.AgentUsage.Add(res.Usage)
			reply := run.Message{Exchange: exchange, Role: "agent", Text: res.Text, Capped: res.Capped}
			if err != nil {
				rec.Transcript = append(rec.Transcript, reply)
				return fmt.Errorf("agent at exchange %d: %w", exchange, err)
			}
			if strings.TrimSpace(res.Text) != "" {
				if reply.TurnID, err = tr.turn(ctx, scenario.AgentStandpoint, res.Text); err != nil {
					return err
				}
			}
			rec.Transcript = append(rec.Transcript, reply)
			if res.Text == "" || replies >= c.MaxExchanges {
				break
			}
			input := ClassifierInput(s.Card, res.Text)
			raw, usage, err := agent.Complete(ctx, c.ClassifierModel, c.Classifier, "", input)
			rec.ClassifierUsage.Add(usage)
			if err != nil {
				return fmt.Errorf("classifier at exchange %d: %w", exchange, err)
			}
			choice, malformed := ParseChoice(s.Card, raw)
			rec.Classifications = append(rec.Classifications, run.Classification{
				Exchange: exchange, Input: input, Raw: raw, Choice: choice, Malformed: malformed, Usage: usage,
			})
			if choice == ChoiceNone {
				break
			}
			exchange++
			msg := run.Message{Exchange: exchange, Role: "person", Kind: choice, Text: s.Default}
			e, isEntry := s.Entry(choice)
			if isEntry {
				msg.Kind, msg.Entry, msg.Text = "entry", e.ID, e.Say
			}
			if sent, err = person(msg); err != nil {
				return err
			}
			if isEntry {
				grant("entry:"+e.ID, e.Licenses)
			}
		}
	}
	return nil
}

// transcript records the conversation through the implementation's
// conversation tools. It is inert in a recall-only run.
type transcript struct {
	log       *recorder
	author    string
	container string
	first     string
}

// start records the first beat with conversation_start and returns the
// timestamp of its turn: the run's now.
func (t *transcript) start(ctx context.Context, text string) (time.Time, error) {
	args, _ := json.Marshal(map[string]any{"standpoint": t.author, "text": text})
	res, err := t.log.harness(ctx, impl.ConversationStart, args)
	if err != nil {
		return time.Time{}, err
	}
	var v struct {
		Container struct {
			ID string `json:"id"`
		} `json:"container"`
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	if err := json.Unmarshal([]byte(res), &v); err != nil || v.Container.ID == "" || v.Turn.ID == "" {
		return time.Time{}, fmt.Errorf("conversation_start: no container and turn id in %q", res)
	}
	t.container, t.first = v.Container.ID, v.Turn.ID
	args, _ = json.Marshal(map[string]any{"id": t.first})
	res, err = t.log.harness(ctx, "episode_show", args)
	if err != nil {
		return time.Time{}, err
	}
	var shown struct {
		Episode struct {
			Timestamp time.Time `json:"timestamp"`
		} `json:"episode"`
	}
	if err := json.Unmarshal([]byte(res), &shown); err != nil || shown.Episode.Timestamp.IsZero() {
		return time.Time{}, fmt.Errorf("episode_show %s: no timestamp in %q", t.first, res)
	}
	return shown.Episode.Timestamp.UTC(), nil
}

// turn records a turn and returns its id; "" in a recall-only run.
func (t *transcript) turn(ctx context.Context, standpoint, text string) (string, error) {
	if t.container == "" {
		return "", nil
	}
	args, _ := json.Marshal(map[string]any{"container": t.container, "standpoint": standpoint, "text": text})
	res, err := t.log.harness(ctx, impl.ConversationTurn, args)
	if err != nil {
		return "", err
	}
	var v struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(res), &v); err != nil || v.ID == "" {
		return "", fmt.Errorf("conversation_turn: no id in %q", res)
	}
	return v.ID, nil
}

// recorder forwards tool calls to the implementation and logs each one with
// the exchange it was made in. The agent's calls come through Call; the
// harness's through harness, which are tagged.
type recorder struct {
	srv      *impl.Server
	readOnly map[string]bool
	mu       sync.Mutex
	exchange int
	calls    []run.Call
	// misuse is set when a conversation tool reached Call: an
	// infrastructure failure, since the tools are not offered.
	misuse bool
}

func (r *recorder) setExchange(n int) {
	r.mu.Lock()
	r.exchange = n
	r.mu.Unlock()
}

func (r *recorder) do(ctx context.Context, name string, args json.RawMessage, harness bool) (impl.Result, error) {
	res, err := r.srv.CallTool(ctx, name, args)
	r.mu.Lock()
	defer r.mu.Unlock()
	call := run.Call{Exchange: r.exchange, Tool: name, Args: args, ReadOnly: r.readOnly[name],
		Result: res.Text, IsError: res.IsError, Code: res.Code, Harness: harness}
	if err != nil {
		call.IsError, call.Result = true, "protocol error: "+err.Error()
	}
	r.calls = append(r.calls, call)
	return res, err
}

// Call implements agent.Caller for the agent. The conversation tools are
// not offered, so the agent loop refuses them before they reach here; one
// that does is logged and refused, and fails the run.
func (r *recorder) Call(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	if impl.IsHarnessTool(name) {
		r.mu.Lock()
		r.calls = append(r.calls, run.Call{Exchange: r.exchange, Tool: name, Args: args, IsError: true, Code: "not_offered",
			Result: "the harness records the transcript; this tool is not offered"})
		r.misuse = true
		r.mu.Unlock()
		return "not offered: the harness records the transcript", true, nil
	}
	res, err := r.do(ctx, name, args, false)
	return res.Text, res.IsError, err
}

// harness makes one of the harness's own calls; an error result is an
// error.
func (r *recorder) harness(ctx context.Context, name string, args json.RawMessage) (string, error) {
	res, err := r.do(ctx, name, args, true)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	if res.IsError {
		return "", fmt.Errorf("%s refused: %s", name, res.Text)
	}
	return res.Text, nil
}
