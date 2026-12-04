package scenario

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// SeedFile is the builder file in a seed directory.
const SeedFile = "seed.yaml"

// KeysFile maps scoring keys to the seed's episodes.
const KeysFile = "keys.yaml"

// Seed writes, the kinds of seed episode.
const (
	SeedConversation = "conversation"
	SeedNote         = "note"
	SeedReference    = "reference"
	SeedAct          = "act"
)

// Seed is a seed's builder file: the person, the zone, and the episodes the
// harness writes, in order, through the pinned reference CLI at the start
// of each run. Relative times are resolved then.
type Seed struct {
	// Author is the person: defaults.source.author and the bound author.
	Author string `yaml:"author"`
	// Zone is the IANA zone every relative time is resolved in, and
	// defaults.zone.
	Zone     string        `yaml:"zone"`
	Episodes []SeedEpisode `yaml:"episodes"`

	// Dir is the seed's path relative to the set root.
	Dir string `yaml:"-"`
	// Keys maps each scoring key to an episode name.
	Keys map[string]string `yaml:"-"`
	// Loc is Zone loaded.
	Loc *time.Location `yaml:"-"`
}

// SeedEpisode is one seed episode. Name identifies it within the seed;
// standpoint "person" is the seed's author and "agent" the harness's agent.
type SeedEpisode struct {
	Name  string `yaml:"name"`
	Write string `yaml:"write"`
	// At is when it was recorded: the reference CLI's --now.
	At           Time       `yaml:"at"`
	Kind         string     `yaml:"kind,omitempty"`
	Standpoint   string     `yaml:"standpoint,omitempty"`
	Label        string     `yaml:"label,omitempty"`
	Text         string     `yaml:"text,omitempty"`
	Occurred     *Time      `yaml:"occurred,omitempty"`
	Basis        string     `yaml:"basis,omitempty"`
	Participants []string   `yaml:"participants,omitempty"`
	Place        string     `yaml:"place,omitempty"`
	Ref          string     `yaml:"ref,omitempty"`
	UID          string     `yaml:"uid,omitempty"`
	MediaType    string     `yaml:"media_type,omitempty"`
	Via          string     `yaml:"via,omitempty"`
	Container    string     `yaml:"container,omitempty"`
	Turns        []SeedTurn `yaml:"turns,omitempty"`
}

// SeedTurn is one turn of a seed conversation; the first is written with
// the container.
type SeedTurn struct {
	Name       string `yaml:"name,omitempty"`
	Standpoint string `yaml:"standpoint"`
	Text       string `yaml:"text"`
	// At defaults to one minute after the previous turn.
	At *Time `yaml:"at,omitempty"`
}

// Standpoint resolves "person" and "agent" to the URIs they stand for.
func (s *Seed) Standpoint(sp string) string {
	switch sp {
	case "", "person":
		return s.Author
	case "agent":
		return AgentStandpoint
	}
	return sp
}

// AgentStandpoint is the standpoint of the agent's turns.
const AgentStandpoint = "episodes-bench:agent"

// Names lists every episode name in the seed: episodes and named turns.
func (s *Seed) Names() map[string]bool {
	out := map[string]bool{}
	for _, e := range s.Episodes {
		out[e.Name] = true
		for _, t := range e.Turns {
			if t.Name != "" {
				out[t.Name] = true
			}
		}
	}
	return out
}

// check reports a seed's structural problems.
func (s *Seed) check(ps *Problems) {
	f := filepath.Join(s.Dir, SeedFile)
	if s.Author == "" {
		ps.add("%s: missing author", f)
	}
	if s.Zone == "" {
		ps.add("%s: missing zone", f)
	} else if loc, err := time.LoadLocation(s.Zone); err != nil {
		ps.add("%s: zone %q: %v", f, s.Zone, err)
	} else {
		s.Loc = loc
	}
	names := map[string]bool{}
	name := func(n, where string) {
		switch {
		case n == "":
			ps.add("%s: %s has no name", f, where)
		case names[n]:
			ps.add("%s: name %s is used twice", f, n)
		}
		names[n] = true
	}
	checkTime := func(where string, t *Time) {
		if t == nil {
			return
		}
		if t.Rel != nil {
			if err := t.Rel.Check(); err != nil {
				ps.add("%s: %s: %v", f, where, err)
			}
		} else if !absTime(t.Abs) {
			ps.add("%s: %s %q is neither a relative time nor an RFC 3339 date-time or date", f, where, t.Abs)
		}
	}
	for i, e := range s.Episodes {
		where := fmt.Sprintf("episodes[%d]", i)
		name(e.Name, where)
		if e.Name != "" {
			where = e.Name
		}
		if e.At.Rel == nil && e.At.Abs == "" {
			ps.add("%s: %s has no at", f, where)
		}
		checkTime(where+".at", &e.At)
		checkTime(where+".occurred", e.Occurred)
		switch e.Write {
		case SeedConversation:
			if len(e.Turns) == 0 {
				ps.add("%s: %s: a conversation needs at least one turn", f, where)
			}
			for j, t := range e.Turns {
				if t.Name != "" {
					name(t.Name, fmt.Sprintf("%s.turns[%d]", where, j))
				}
				if strings.TrimSpace(t.Text) == "" {
					ps.add("%s: %s.turns[%d] has no text", f, where, j)
				}
				checkTime(fmt.Sprintf("%s.turns[%d].at", where, j), t.At)
			}
		case SeedNote:
			if strings.TrimSpace(e.Text) == "" {
				ps.add("%s: %s: a note needs text", f, where)
			}
		case SeedReference:
			if e.Ref == "" || e.Occurred == nil || e.Basis == "" {
				ps.add("%s: %s: a reference needs ref, occurred and basis", f, where)
			}
		case SeedAct:
			if e.Via == "" || e.Occurred == nil || e.Basis == "" {
				ps.add("%s: %s: an act needs via, occurred and basis", f, where)
			}
		default:
			ps.add("%s: %s: write %q is not one of conversation, note, reference, act", f, where, e.Write)
		}
	}
	// References to names must point backwards: the builder writes in order.
	seen := map[string]bool{}
	for _, e := range s.Episodes {
		if e.Via != "" && !seen[e.Via] {
			ps.add("%s: %s: via %s does not name an earlier episode", f, e.Name, e.Via)
		}
		if e.Container != "" && !seen[e.Container] {
			ps.add("%s: %s: container %s does not name an earlier episode", f, e.Name, e.Container)
		}
		seen[e.Name] = true
		for _, t := range e.Turns {
			if t.Name != "" {
				seen[t.Name] = true
			}
		}
	}
	keys := slices.Sorted(maps.Keys(s.Keys))
	for _, k := range keys {
		if !names[s.Keys[k]] {
			ps.add("%s: key %s names %s, which %s does not define", filepath.Join(s.Dir, KeysFile), k, s.Keys[k], SeedFile)
		}
	}
}

func absTime(s string) bool {
	if _, err := time.Parse("2006-01-02", s); err == nil {
		return true
	}
	base, _, _ := strings.Cut(s, "[")
	_, err := time.Parse(time.RFC3339, base)
	return err == nil
}
