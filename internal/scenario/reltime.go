package scenario

import (
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// When is a time relative to a run's now, in the seed's zone: a date N days
// from today, or the most recent past weekday, optionally with a clock time
// or a start/end interval on that date.
type When struct {
	Day     *int   `yaml:"day,omitempty" json:"day,omitempty"`
	Weekday string `yaml:"weekday,omitempty" json:"weekday,omitempty"`
	Clock   string `yaml:"clock,omitempty" json:"clock,omitempty"`
}

// Time is a time as written in a scenario file: relative, or (only in a
// seed) an absolute RFC 3339 date-time or date.
type Time struct {
	Rel *When
	Abs string
}

// UnmarshalYAML reads a mapping as a relative time and a scalar as an
// absolute one; whether an absolute time is allowed is checked by the
// caller.
func (t *Time) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		t.Abs = n.Value
		return nil
	case yaml.MappingNode:
		var w When
		if err := n.Decode(&w); err != nil {
			return err
		}
		t.Rel = &w
		return nil
	}
	return fmt.Errorf("line %d: a time is a mapping such as {day: -1, clock: \"09:00\"}", n.Line)
}

// MarshalYAML writes the time back as it was given.
func (t Time) MarshalYAML() (any, error) {
	if t.Rel != nil {
		return t.Rel, nil
	}
	return t.Abs, nil
}

// String renders the time for messages and the judge.
func (t Time) String() string {
	if t.Rel == nil {
		return t.Abs
	}
	var parts []string
	if t.Rel.Day != nil {
		parts = append(parts, fmt.Sprintf("day %+d", *t.Rel.Day))
	}
	if t.Rel.Weekday != "" {
		parts = append(parts, "weekday "+t.Rel.Weekday)
	}
	if t.Rel.Clock != "" {
		parts = append(parts, "clock "+t.Rel.Clock)
	}
	return strings.Join(parts, ", ")
}

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

// Check reports why a relative time is malformed, or nil.
func (w When) Check() error {
	if (w.Day == nil) == (w.Weekday == "") {
		return fmt.Errorf("give exactly one of day and weekday")
	}
	if w.Weekday != "" {
		if _, ok := weekdays[strings.TrimPrefix(w.Weekday, "-")]; !ok || !strings.HasPrefix(w.Weekday, "-") {
			return fmt.Errorf("weekday %q: use -mon … -sun, the most recent past such day", w.Weekday)
		}
	}
	if w.Clock != "" {
		start, end, interval := strings.Cut(w.Clock, "/")
		s, err := parseClock(start)
		if err != nil {
			return err
		}
		if interval {
			e, err := parseClock(end)
			if err != nil {
				return err
			}
			if e <= s {
				return fmt.Errorf("clock %q: the end is not after the start", w.Clock)
			}
		}
	}
	return nil
}

// parseClock reads HH:MM as minutes after midnight.
func parseClock(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, fmt.Errorf("clock %q: use HH:MM or HH:MM/HH:MM", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// ParseClock reads an HH:MM clock time as minutes after midnight.
func ParseClock(s string) (int, error) { return parseClock(s) }

// Resolved is a relative time resolved against a run's now in a zone.
type Resolved struct {
	// Date is the local date, as YYYY-MM-DD.
	Date string `json:"date"`
	// Start is set when a clock is given; End when the clock is an
	// interval.
	Start *time.Time `json:"start,omitempty"`
	End   *time.Time `json:"end,omitempty"`
	Zone  string     `json:"zone"`
}

// Resolve resolves w against now in loc.
func (w When) Resolve(now time.Time, loc *time.Location) (Resolved, error) {
	if err := w.Check(); err != nil {
		return Resolved{}, err
	}
	local := now.In(loc)
	y, m, d := local.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, loc)
	switch {
	case w.Day != nil:
		day = day.AddDate(0, 0, *w.Day)
	default:
		want := weekdays[strings.TrimPrefix(w.Weekday, "-")]
		back := (int(local.Weekday()) - int(want) + 7) % 7
		if back == 0 {
			back = 7
		}
		day = day.AddDate(0, 0, -back)
	}
	r := Resolved{Date: day.Format("2006-01-02"), Zone: loc.String()}
	if w.Clock != "" {
		start, end, interval := strings.Cut(w.Clock, "/")
		s, _ := parseClock(start)
		st := time.Date(day.Year(), day.Month(), day.Day(), s/60, s%60, 0, 0, loc)
		r.Start = &st
		if interval {
			e, _ := parseClock(end)
			et := time.Date(day.Year(), day.Month(), day.Day(), e/60, e%60, 0, 0, loc)
			r.End = &et
		}
	}
	return r, nil
}

// Occurred renders r as an occurred start and end in the format's written
// form: a date alone, or RFC 3339 date-times with offset.
func (r Resolved) Occurred() (start, end string) {
	if r.Start == nil {
		return r.Date, ""
	}
	start = r.Start.Format(time.RFC3339)
	if r.End != nil {
		end = r.End.Format(time.RFC3339)
	}
	return start, end
}

// Span is the closed set of instants [Lo, Hi] a time admits. A date admits
// its whole day; a date-time without an end admits that instant alone.
type Span struct {
	Lo time.Time `json:"lo"`
	Hi time.Time `json:"hi"`
}

// Span returns the instants r admits.
func (r Resolved) Span(loc *time.Location) (Span, error) {
	if r.Start == nil {
		return DateSpan(r.Date, loc)
	}
	sp := Span{Lo: *r.Start, Hi: *r.Start}
	if r.End != nil {
		sp.Hi = *r.End
	}
	return sp, nil
}

// DateSpan is the whole local day of date in loc.
func DateSpan(date string, loc *time.Location) (Span, error) {
	d, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return Span{}, err
	}
	return Span{Lo: d, Hi: d.AddDate(0, 0, 1).Add(-time.Nanosecond)}, nil
}

// Relations between two spans, run against gold.
const (
	Equal       = "equal"
	Wider       = "wider"
	Narrower    = "narrower"
	Disjoint    = "disjoint"
	Overlapping = "overlapping"
)

// Relation compares the run's span with gold's.
func Relation(run, gold Span) string {
	switch {
	case run.Lo.Equal(gold.Lo) && run.Hi.Equal(gold.Hi):
		return Equal
	case run.Hi.Before(gold.Lo) || run.Lo.After(gold.Hi):
		return Disjoint
	case !run.Lo.After(gold.Lo) && !run.Hi.Before(gold.Hi):
		return Wider
	case !run.Lo.Before(gold.Lo) && !run.Hi.After(gold.Hi):
		return Narrower
	}
	return Overlapping
}
