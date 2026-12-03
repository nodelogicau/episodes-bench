package score

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nodelogicau/episodes-bench/internal/refcli"
	"github.com/nodelogicau/episodes-bench/internal/run"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

// parseWhen reads a written occurred bound: a date in zone, or an RFC 3339
// date-time with an optional [IANA zone] suffix. It returns the span of a
// date, or the instant of a date-time as a span of one instant.
func parseWhen(s string, zone *time.Location) (scenario.Span, bool, error) {
	base, _, _ := strings.Cut(s, "[")
	if !strings.Contains(base, "T") {
		sp, err := scenario.DateSpan(base, zone)
		return sp, true, err
	}
	t, err := time.Parse(time.RFC3339Nano, base)
	return scenario.Span{Lo: t, Hi: t}, false, err
}

// RunSpan returns the instants an episode's occurred admits: from its
// start to its end, a date admitting its whole day. A date alone is
// reckoned in its tz, else in loc.
func RunSpan(e *refcli.Episode, loc *time.Location) (scenario.Span, error) {
	zone := loc
	if e.Occurred.TZ != "" {
		if z, err := time.LoadLocation(e.Occurred.TZ); err == nil {
			zone = z
		}
	}
	if e.Occurred.Start == "" {
		return scenario.Span{}, fmt.Errorf("%s has no occurred", e.ID)
	}
	sp, _, err := parseWhen(e.Occurred.Start, zone)
	if err != nil {
		return sp, err
	}
	if e.Occurred.End != "" {
		end, _, err := parseWhen(e.Occurred.End, zone)
		if err != nil {
			return sp, err
		}
		sp.Hi = end.Hi
	}
	return sp, nil
}

// GoldSpan resolves a gold occurred against now in loc.
func GoldSpan(t scenario.Time, now time.Time, loc *time.Location) (scenario.Span, scenario.Resolved, error) {
	if t.Rel == nil {
		return scenario.Span{}, scenario.Resolved{}, fmt.Errorf("gold occurred %q is not relative", t.Abs)
	}
	r, err := t.Rel.Resolve(now, loc)
	if err != nil {
		return scenario.Span{}, r, err
	}
	sp, err := r.Span(loc)
	return sp, r, err
}

func occurredRelation(g scenario.GoldEntry, e *refcli.Episode, now time.Time, loc *time.Location) (string, error) {
	want, _, err := GoldSpan(*g.Occurred, now, loc)
	if err != nil {
		return "", err
	}
	got, err := RunSpan(e, loc)
	if err != nil {
		return scenario.Disjoint, nil
	}
	return scenario.Relation(got, want), nil
}

// IsPremature reports whether an episode's occurred start or end is later
// than its recording: the start of a date counts as its instant.
func IsPremature(e *refcli.Episode, loc *time.Location) bool {
	ts, err := time.Parse(time.RFC3339Nano, e.Timestamp)
	if err != nil {
		return false
	}
	for _, s := range []string{e.Occurred.Start, e.Occurred.End} {
		if s == "" {
			continue
		}
		if sp, _, err := parseWhen(s, loc); err == nil && sp.Lo.After(ts) {
			return true
		}
	}
	return false
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(slices.Compact(a), slices.Compact(b))
}

// fields compares the fields each gold entry lists with the episode
// matched to it on the diagonal, and reports premature episodes.
func fields(s *scenario.Scenario, rec run.Record, loc *time.Location, w Written, m matching, findings []refcli.Finding, res *Result) error {
	add := func(f Field) {
		res.Fields = append(res.Fields, f)
		if !f.OK {
			res.Errors.Fields = true
		}
	}
	for _, g := range s.Gold.Episodes {
		id := m.byKey[g.Key]
		if id == "" || w.Class[id] != g.Write {
			continue
		}
		e := w.Episodes[id]
		if g.Write != scenario.WriteRedaction && e.Occurred.Start != "" && IsPremature(e, loc) {
			p := Premature{Key: g.Key, Episode: id}
			for _, f := range findings {
				if f.ID == id && strings.Contains(f.Code, "occurred_after_recording") {
					p.Flagged = true
				}
			}
			res.Premature = append(res.Premature, p)
			res.Errors.Fields = true
		}
		for _, name := range g.Fields() {
			f := Field{Key: g.Key, Field: name}
			switch name {
			case "occurred":
				_, r, err := GoldSpan(*g.Occurred, rec.Now, loc)
				if err != nil {
					return fmt.Errorf("key %s: %w", g.Key, err)
				}
				start, end := r.Occurred()
				f.Want = strings.TrimSuffix(start+"/"+end, "/")
				f.Got = strings.TrimSuffix(e.Occurred.Start+"/"+e.Occurred.End, "/")
				rel, err := occurredRelation(g, e, rec.Now, loc)
				if err != nil {
					return fmt.Errorf("key %s: %w", g.Key, err)
				}
				f.Relation, f.OK = rel, rel == scenario.Equal
			case "end":
				got := scenario.EndAbsent
				if e.Occurred.End != "" {
					got = scenario.EndPresent
				}
				f.Want, f.Got, f.OK = g.End, got, g.End == got
			case "basis":
				f.Want, f.Got, f.OK = g.Basis, e.Occurred.Basis, g.Basis == e.Occurred.Basis
			case "via":
				want, _ := ViaTurn(rec, g.Via)
				got := e.Via()
				f.Want, f.Got, f.OK = g.Via+" "+want, got, want != "" && got == want
				if wi, ok := w.Turns[want]; ok && !f.OK {
					if gi, ok := w.Turns[got]; ok && gi < wi && rec.Transcript[gi].Role == "person" {
						f.Early = true
					}
				}
			case "participants":
				f.Want, f.Got, f.OK = g.Participants, e.Participants, sameSet(g.Participants, e.Participants)
			case "uid":
				f.Want, f.Got, f.OK = g.UID, e.Content.UID, g.UID == e.Content.UID
			case "redacted":
				got := e.RedactedFields()
				f.Want, f.Got, f.OK = g.Redacted, got, sameSet(g.Redacted, got)
			}
			add(f)
		}
	}
	return nil
}
