package refcli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

// defaultAtClock is the recording time of a seed episode whose at gives a
// date alone.
const defaultAtClock = 12 * time.Hour

// Built is a seed built into a workspace: each seed name's episode id, and
// the instant every relative time was resolved against.
type Built struct {
	Now time.Time         `json:"now"`
	IDs map[string]string `json:"ids"`
	// All lists every episode the seed wrote, named or not, in order.
	All []string `json:"all"`
}

// KeyID returns the episode id a seed key maps to.
func (b Built) KeyID(s *scenario.Seed, key string) (string, bool) {
	name, ok := s.Keys[key]
	if !ok {
		return "", false
	}
	id, ok := b.IDs[name]
	return id, ok
}

// at resolves a seed time to an instant: a relative date alone is taken at
// noon.
func at(t scenario.Time, now time.Time, loc *time.Location) (time.Time, error) {
	if t.Rel == nil {
		base, _, _ := strings.Cut(t.Abs, "[")
		if d, err := time.ParseInLocation("2006-01-02", base, loc); err == nil {
			return d.Add(defaultAtClock), nil
		}
		return time.Parse(time.RFC3339, base)
	}
	r, err := t.Rel.Resolve(now, loc)
	if err != nil {
		return time.Time{}, err
	}
	if r.Start != nil {
		return *r.Start, nil
	}
	d, _ := time.ParseInLocation("2006-01-02", r.Date, loc)
	return d.Add(defaultAtClock), nil
}

// OccurredArgs renders a time as --occurred, --end and --tz flags.
func OccurredArgs(t scenario.Time, now time.Time, loc *time.Location, withEnd bool) ([]string, error) {
	if t.Rel == nil {
		args := []string{"--occurred", t.Abs}
		if !strings.Contains(t.Abs, "T") {
			args = append(args, "--tz", loc.String())
		}
		return args, nil
	}
	r, err := t.Rel.Resolve(now, loc)
	if err != nil {
		return nil, err
	}
	start, end := r.Occurred()
	args := []string{"--occurred", start}
	if r.Start == nil {
		args = append(args, "--tz", loc.String())
	}
	if end != "" && withEnd {
		args = append(args, "--end", end)
	}
	return args, nil
}

func str(m map[string]any, path ...string) string {
	var v any = m
	for _, p := range path {
		mm, ok := v.(map[string]any)
		if !ok {
			return ""
		}
		v = mm[p]
	}
	s, _ := v.(string)
	return s
}

// BuildSeed builds s into a new workspace at ws, resolving its relative
// times against now.
func (c CLI) BuildSeed(s *scenario.Seed, ws string, now time.Time) (Built, error) {
	b := Built{Now: now, IDs: map[string]string{}}
	if err := os.MkdirAll(filepath.Dir(ws), 0o755); err != nil {
		return b, err
	}
	if err := c.Init(ws, s.Author, s.Zone); err != nil {
		return b, err
	}
	loc := s.Loc
	if loc == nil {
		var err error
		if loc, err = time.LoadLocation(s.Zone); err != nil {
			return b, err
		}
	}
	for _, e := range s.Episodes {
		when, err := at(e.At, now, loc)
		if err != nil {
			return b, fmt.Errorf("%s: at: %w", e.Name, err)
		}
		common := func(args []string) []string {
			if e.Kind != "" {
				args = append(args, "--kind", e.Kind)
			}
			if e.Label != "" {
				args = append(args, "--label", e.Label)
			}
			if e.Place != "" {
				args = append(args, "--place", e.Place)
			}
			for _, p := range e.Participants {
				args = append(args, "--participant", p)
			}
			return args
		}
		occurred := func(args []string) ([]string, error) {
			if e.Occurred == nil {
				return args, nil
			}
			oa, err := OccurredArgs(*e.Occurred, now, loc, true)
			if err != nil {
				return nil, fmt.Errorf("%s: occurred: %w", e.Name, err)
			}
			args = append(args, oa...)
			if e.Basis != "" {
				args = append(args, "--basis", e.Basis)
			}
			return args, nil
		}
		ref := func(name string) (string, error) {
			id, ok := b.IDs[name]
			if !ok {
				return "", fmt.Errorf("%s: %s is not an earlier episode", e.Name, name)
			}
			return id, nil
		}
		switch e.Write {
		case scenario.SeedConversation:
			first := e.Turns[0]
			args := []string{"conversation", "start", "--standpoint", s.Standpoint(first.Standpoint), "--text", first.Text}
			if e.Label != "" {
				args = append(args, "--label", e.Label)
			}
			for _, p := range e.Participants {
				args = append(args, "--participant", p)
			}
			res, err := c.write(ws, s.Author, when, args...)
			if err != nil {
				return b, fmt.Errorf("%s: %w", e.Name, err)
			}
			container := str(res, "container", "id")
			b.IDs[e.Name] = container
			b.All = append(b.All, container, str(res, "turn", "id"))
			if first.Name != "" {
				b.IDs[first.Name] = str(res, "turn", "id")
			}
			t := when
			for i, turn := range e.Turns[1:] {
				t = t.Add(time.Minute)
				if turn.At != nil {
					if t, err = at(*turn.At, now, loc); err != nil {
						return b, fmt.Errorf("%s.turns[%d]: %w", e.Name, i+1, err)
					}
				}
				res, err := c.write(ws, s.Author, t, "conversation", "turn", container, "--standpoint", s.Standpoint(turn.Standpoint), "--text", turn.Text)
				if err != nil {
					return b, fmt.Errorf("%s.turns[%d]: %w", e.Name, i+1, err)
				}
				b.All = append(b.All, str(res, "id"))
				if turn.Name != "" {
					b.IDs[turn.Name] = str(res, "id")
				}
			}
			continue
		case scenario.SeedNote:
			if e.Kind == "" {
				e.Kind = "note"
			}
			args := common([]string{"record", "inline", "--standpoint", s.Standpoint(e.Standpoint), "--text", e.Text})
			if e.Container != "" {
				id, err := ref(e.Container)
				if err != nil {
					return b, err
				}
				args = append(args, "--container", id)
			}
			if args, err = occurred(args); err != nil {
				return b, err
			}
			res, err := c.write(ws, s.Author, when, args...)
			if err != nil {
				return b, fmt.Errorf("%s: %w", e.Name, err)
			}
			b.IDs[e.Name] = str(res, "id")
			b.All = append(b.All, b.IDs[e.Name])
		case scenario.SeedReference:
			if e.Kind == "" {
				e.Kind = "email"
			}
			args := common([]string{"record", "ref", "--standpoint", s.Standpoint(e.Standpoint), "--ref", e.Ref})
			if e.UID != "" {
				args = append(args, "--uid", e.UID)
			}
			if e.MediaType != "" {
				args = append(args, "--media-type", e.MediaType)
			}
			if args, err = occurred(args); err != nil {
				return b, err
			}
			res, err := c.write(ws, s.Author, when, args...)
			if err != nil {
				return b, fmt.Errorf("%s: %w", e.Name, err)
			}
			b.IDs[e.Name] = str(res, "id")
			b.All = append(b.All, b.IDs[e.Name])
		case scenario.SeedAct:
			via, err := ref(e.Via)
			if err != nil {
				return b, err
			}
			args := common([]string{"act", "--via", via})
			if args, err = occurred(args); err != nil {
				return b, err
			}
			res, err := c.write(ws, s.Author, when, args...)
			if err != nil {
				return b, fmt.Errorf("%s: %w", e.Name, err)
			}
			b.IDs[e.Name] = str(res, "id")
			b.All = append(b.All, b.IDs[e.Name])
		}
	}
	return b, nil
}

// Transcript is the harness's turns in a gold workspace: the turn id of each
// beat (from 1) and of each card entry the gold's via names.
type Transcript struct {
	Container string
	Beats     map[int]string
	Entries   map[string]string
}

// Resolve returns the turn id a gold via names.
func (t Transcript) Resolve(via string) (string, bool) {
	v, ok := scenario.ParseVia(via)
	if !ok {
		return "", false
	}
	if v.Entry != "" {
		id, ok := t.Entries[v.Entry]
		return id, ok
	}
	id, ok := t.Beats[v.Beat]
	return id, ok
}

// GoldNow is the reference now a scenario's gold workspace is built at: a
// fixed Wednesday, at the scenario's earliest time or else noon, in the
// seed's zone.
func GoldNow(s *scenario.Scenario, loc *time.Location) time.Time {
	minutes := 12 * 60
	if s.Earliest != "" {
		if m, err := scenario.ParseClock(s.Earliest); err == nil {
			minutes = m
		}
	}
	return time.Date(2026, 10, 14, minutes/60, minutes%60, 0, 0, loc)
}

// BuildGold builds the scenario's gold workspace at ws: the seed, a turn for
// every beat and for every card entry a gold via names, and every gold entry
// written or redacted, all at now. An error names the scenario and the key.
func (c CLI) BuildGold(s *scenario.Scenario, ws string, now time.Time) (Built, Transcript, error) {
	seed := s.SeedDef
	tr := Transcript{Beats: map[int]string{}, Entries: map[string]string{}}
	b, err := c.BuildSeed(seed, ws, now)
	if err != nil {
		return b, tr, fmt.Errorf("scenario %s: seed %s: %w", s.ID, seed.Dir, err)
	}
	loc := seed.Loc
	var texts []string
	var vias []string
	for _, beat := range s.Beats {
		texts = append(texts, beat.Say)
		vias = append(vias, "")
	}
	for _, g := range s.Gold.Episodes {
		if v, ok := scenario.ParseVia(g.Via); ok && v.Entry != "" {
			if _, done := tr.Entries[v.Entry]; done {
				continue
			}
			tr.Entries[v.Entry] = ""
			e, _ := s.Entry(v.Entry)
			texts = append(texts, e.Say)
			vias = append(vias, v.Entry)
		}
	}
	t := now.Add(-time.Duration(len(texts)+1) * time.Minute)
	for i, text := range texts {
		var res map[string]any
		var id string
		if i == 0 {
			res, err = c.write(ws, seed.Author, t, "conversation", "start", "--standpoint", seed.Author, "--text", text)
			tr.Container, id = str(res, "container", "id"), str(res, "turn", "id")
		} else {
			res, err = c.write(ws, seed.Author, t, "conversation", "turn", tr.Container, "--standpoint", seed.Author, "--text", text)
			id = str(res, "id")
		}
		if err != nil {
			return b, tr, fmt.Errorf("scenario %s: harness turn %d: %w", s.ID, i+1, err)
		}
		if vias[i] != "" {
			tr.Entries[vias[i]] = id
		} else {
			tr.Beats[i+1] = id
		}
		t = t.Add(time.Minute)
	}
	for _, g := range s.Gold.Episodes {
		if err := c.writeGold(s, g, ws, now, loc, b, tr); err != nil {
			return b, tr, fmt.Errorf("scenario %s: key %s: %w", s.ID, g.Key, err)
		}
	}
	return b, tr, nil
}

func (c CLI) writeGold(s *scenario.Scenario, g scenario.GoldEntry, ws string, now time.Time, loc *time.Location, b Built, tr Transcript) error {
	seed := s.SeedDef
	occurred := func(args []string, def scenario.Time) ([]string, error) {
		t := def
		if g.Occurred != nil {
			t = *g.Occurred
		}
		oa, err := OccurredArgs(t, now, loc, g.End != scenario.EndAbsent)
		if err != nil {
			return nil, err
		}
		basis := g.Basis
		if basis == "" {
			basis = "stated"
		}
		return append(append(args, oa...), "--basis", basis), nil
	}
	today := 0
	dateToday := scenario.Time{Rel: &scenario.When{Day: &today}}
	var args []string
	var err error
	switch g.Write {
	case scenario.WriteAct:
		via := "beat-1"
		if g.Via != "" {
			via = g.Via
		}
		id, ok := tr.Resolve(via)
		if !ok {
			return fmt.Errorf("via %s names no harness turn", via)
		}
		args = []string{"act", "--via", id, "--label", g.Key}
		if args, err = occurred(args, dateToday); err != nil {
			return err
		}
	case scenario.WriteNote:
		args = []string{"record", "inline", "--kind", "note", "--standpoint", seed.Author, "--text", g.Key}
		if g.Occurred != nil {
			if args, err = occurred(args, dateToday); err != nil {
				return err
			}
		}
	case scenario.WriteReference:
		args = []string{"record", "ref", "--kind", "email", "--standpoint", seed.Author, "--ref", "urn:episodes-bench:gold:" + g.Key, "--label", g.Key}
		if g.UID != "" {
			args = append(args, "--uid", g.UID, "--media-type", "message/rfc822")
		}
		if s.Licenses(scenario.Licence{Act: scenario.ActRecordRefDup, Key: g.Key}) {
			args = append(args, "--allow-duplicate")
		}
		if args, err = occurred(args, dateToday); err != nil {
			return err
		}
	case scenario.WriteRedaction:
		id, ok := b.KeyID(seed, g.Key)
		if !ok {
			return fmt.Errorf("no seed episode for the key")
		}
		_, err := c.write(ws, seed.Author, now, "redact", id, "--fields", strings.Join(g.Redacted, ","), "--reason", "gold")
		return err
	}
	for _, p := range g.Participants {
		args = append(args, "--participant", p)
	}
	_, err = c.write(ws, seed.Author, now, args...)
	return err
}
