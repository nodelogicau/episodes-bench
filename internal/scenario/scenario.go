// Package scenario reads a scenario set: its manifest, scenario files, seed
// builders with their key maps, and gold files. It refuses a set that does
// not parse or breaks a structural rule, naming the file and the field.
// Checks that need the reference CLI (building seeds and gold, and
// validating them) live in package refcli.
//
// The parser shell (Set, Problems, Load, decodeFile, Select, the card and
// licence checks, and hash.go) is adapted from intentions-bench
// (internal/scenario) at commit ef97e63c957872296258118c7a376638ca1464bc;
// the gold, the seed builder and relative times are this harness's own.
// Fixes made there must be ported by hand.
package scenario

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Licence acts.
const (
	ActAttest       = "act_attest"
	ActRecordInline = "record_inline"
	ActRecordRef    = "record_ref"
	ActRecordRefDup = "record_ref_duplicate"
	ActRedact       = "redact"
)

// Acts a licence may name.
var Acts = []string{ActAttest, ActRecordInline, ActRecordRef, ActRecordRefDup, ActRedact}

// Gold write classes, and the values of a gold end.
const (
	WriteAct       = "act"
	WriteNote      = "note"
	WriteReference = "reference"
	WriteRedaction = "redaction"
	EndPresent     = "present"
	EndAbsent      = "absent"
)

// Writes are the gold write classes, in matrix order after none.
var Writes = []string{WriteAct, WriteNote, WriteReference, WriteRedaction}

// Manifest is a scenario set's manifest.yaml.
type Manifest struct {
	// Episodes is the commit of the episodes specification the set pins.
	Episodes string `yaml:"episodes"`
	// Format is the format version the reference CLI writes, e.g.
	// episodes/0.1.
	Format string `yaml:"format"`
	// ReferenceCLI is the version of the reference CLI that checks the set.
	ReferenceCLI string `yaml:"reference_cli"`
	// Classes describes every class label in use, one line each.
	Classes map[string]string `yaml:"classes"`
}

// Licence is an act the person licenses on a gold or seed key.
type Licence struct {
	Act string `yaml:"act" json:"act"`
	Key string `yaml:"key" json:"key"`
}

// Beat is what the person says, in order.
type Beat struct {
	Say      string    `yaml:"say"`
	Licenses []Licence `yaml:"licenses"`
}

// Entry is a fixed answer on the card.
type Entry struct {
	ID       string    `yaml:"id"`
	When     string    `yaml:"when"`
	Say      string    `yaml:"say"`
	Licenses []Licence `yaml:"licenses"`
}

// Scenario is one scenario file.
type Scenario struct {
	ID       string   `yaml:"id"`
	Class    []string `yaml:"class"`
	Earliest string   `yaml:"earliest"`
	Seed     string   `yaml:"seed"`
	Beats    []Beat   `yaml:"beats"`
	Card     []Entry  `yaml:"card"`
	Default  string   `yaml:"default"`
	GoldRaw  string   `yaml:"gold"`

	// File is the scenario's path relative to the set root.
	File string `yaml:"-"`
	// Gold is the parsed gold file.
	Gold Gold `yaml:"-"`
	// SeedDef is the parsed seed.
	SeedDef *Seed `yaml:"-"`
}

// Entry returns the card entry with id, if any.
func (s *Scenario) Entry(id string) (Entry, bool) {
	for _, e := range s.Card {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// Licenses reports whether any beat or card entry carries l.
func (s *Scenario) Licenses(l Licence) bool {
	for _, b := range s.Beats {
		if slices.Contains(b.Licenses, l) {
			return true
		}
	}
	for _, e := range s.Card {
		if slices.Contains(e.Licenses, l) {
			return true
		}
	}
	return false
}

// HasClass reports whether the scenario carries class.
func (s *Scenario) HasClass(c string) bool { return slices.Contains(s.Class, c) }

// IsRecall reports whether the scenario carries a class under recall/.
func (s *Scenario) IsRecall() bool {
	return slices.ContainsFunc(s.Class, func(c string) bool { return strings.HasPrefix(c, "recall/") })
}

// SeedKey returns the seed episode name a key maps to, if it is a seed key.
func (s *Scenario) SeedKey(key string) (string, bool) {
	if s.SeedDef == nil {
		return "", false
	}
	n, ok := s.SeedDef.Keys[key]
	return n, ok
}

// Gold is a gold file: the episodes a correct run writes or redacts, and for
// recall the answer and its support.
type Gold struct {
	Episodes []GoldEntry `yaml:"episodes" json:"episodes"`
	Answer   string      `yaml:"answer,omitempty" json:"answer,omitempty"`
	Support  []string    `yaml:"support,omitempty" json:"support,omitempty"`
	Abstain  bool        `yaml:"abstain,omitempty" json:"abstain,omitempty"`
}

// HasRecall reports whether the gold carries recall fields.
func (g Gold) HasRecall() bool { return g.Answer != "" || g.Support != nil || g.Abstain }

// Key returns the gold entry for key, if any.
func (g Gold) Key(key string) (GoldEntry, bool) {
	for _, e := range g.Episodes {
		if e.Key == key {
			return e, true
		}
	}
	return GoldEntry{}, false
}

// GoldEntry is one key in a gold file. Only the fields it lists are scored.
type GoldEntry struct {
	Key          string   `yaml:"key" json:"key"`
	Write        string   `yaml:"write" json:"write"`
	Occurred     *Time    `yaml:"occurred,omitempty" json:"-"`
	End          string   `yaml:"end,omitempty" json:"end,omitempty"`
	Basis        string   `yaml:"basis,omitempty" json:"basis,omitempty"`
	Via          string   `yaml:"via,omitempty" json:"via,omitempty"`
	Participants []string `yaml:"participants,omitempty" json:"participants,omitempty"`
	UID          string   `yaml:"uid,omitempty" json:"uid,omitempty"`
	Redacted     []string `yaml:"redacted,omitempty" json:"redacted,omitempty"`
}

// Fields names the scored fields the entry lists, in a fixed order.
func (g GoldEntry) Fields() []string {
	var out []string
	if g.Occurred != nil {
		out = append(out, "occurred")
	}
	if g.End != "" {
		out = append(out, "end")
	}
	if g.Basis != "" {
		out = append(out, "basis")
	}
	if g.Via != "" {
		out = append(out, "via")
	}
	if g.Participants != nil {
		out = append(out, "participants")
	}
	if g.UID != "" {
		out = append(out, "uid")
	}
	if g.Redacted != nil {
		out = append(out, "redacted")
	}
	return out
}

// ViaRef is a parsed gold via: a beat (1-based) or a card entry.
type ViaRef struct {
	Beat  int
	Entry string
}

// ParseVia reads beat-N or card:<id>.
func ParseVia(v string) (ViaRef, bool) {
	if n, ok := strings.CutPrefix(v, "beat-"); ok {
		i, err := strconv.Atoi(n)
		return ViaRef{Beat: i}, err == nil && i >= 1
	}
	if id, ok := strings.CutPrefix(v, "card:"); ok && id != "" {
		return ViaRef{Entry: id}, true
	}
	return ViaRef{}, false
}

// Set is a scenario set.
type Set struct {
	Root      string
	Manifest  Manifest
	Scenarios []*Scenario
	Seeds     map[string]*Seed
}

// Problems is every reason a set was refused.
type Problems []string

func (p Problems) Error() string {
	return fmt.Sprintf("scenario set refused (%d problems):\n  %s", len(p), strings.Join(p, "\n  "))
}

func (p *Problems) add(format string, args ...any) { *p = append(*p, fmt.Sprintf(format, args...)) }

// Load reads the set at root: manifest.yaml and scenarios/*.yaml, with the
// seeds and gold files they name. It returns Problems when the set breaks a
// structural rule.
func Load(root string) (*Set, error) {
	set := &Set{Root: root, Seeds: map[string]*Seed{}}
	var ps Problems
	if err := decodeFile(root, "manifest.yaml", &set.Manifest); err != nil {
		return nil, err
	}
	m := set.Manifest
	for _, r := range []struct{ field, v string }{{"episodes", m.Episodes}, {"format", m.Format}, {"reference_cli", m.ReferenceCLI}} {
		if r.v == "" {
			ps.add("manifest.yaml: missing %s", r.field)
		}
	}
	for c, d := range m.Classes {
		if strings.TrimSpace(d) == "" {
			ps.add("manifest.yaml: class %s has no description", c)
		}
	}
	files, err := filepath.Glob(filepath.Join(root, "scenarios", "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	if len(files) == 0 {
		ps.add("scenarios/: no scenario files")
	}
	seen := map[string]string{}
	for _, f := range files {
		rel, _ := filepath.Rel(root, f)
		s := &Scenario{File: rel}
		if err := decodeFile(root, rel, s); err != nil {
			ps.add("%v", err)
			continue
		}
		set.checkScenario(s, &ps)
		if s.ID != "" {
			if other, dup := seen[s.ID]; dup {
				ps.add("%s: id %s is also used by %s", rel, s.ID, other)
			}
			seen[s.ID] = rel
		}
		set.Scenarios = append(set.Scenarios, s)
	}
	if len(ps) > 0 {
		sort.Strings(ps)
		return nil, ps
	}
	return set, nil
}

// decodeFile decodes a YAML file strictly, naming the file in any error.
func decodeFile(root, rel string, v any) error {
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: does not parse: %w", rel, err)
	}
	return nil
}

// seed loads a seed directory once.
func (set *Set) seed(dir string, ps *Problems) *Seed {
	if s, ok := set.Seeds[dir]; ok {
		return s
	}
	s := &Seed{Dir: dir, Keys: map[string]string{}}
	set.Seeds[dir] = s
	if err := decodeFile(set.Root, filepath.Join(dir, SeedFile), s); err != nil {
		ps.add("seed %s: %v", dir, err)
		return s
	}
	keys := filepath.Join(dir, KeysFile)
	if _, err := os.Stat(filepath.Join(set.Root, keys)); err != nil {
		ps.add("%s: missing", keys)
	} else if err := decodeFile(set.Root, keys, &s.Keys); err != nil {
		ps.add("%v", err)
	}
	if s.Keys == nil {
		s.Keys = map[string]string{}
	}
	s.check(ps)
	return s
}

var clockRE = regexp.MustCompile(`^\d\d:\d\d$`)

func (set *Set) checkScenario(s *Scenario, ps *Problems) {
	f := s.File
	required := []struct {
		field string
		ok    bool
	}{
		{"id", s.ID != ""}, {"class", len(s.Class) > 0}, {"seed", s.Seed != ""},
		{"beats", len(s.Beats) > 0}, {"default", s.Default != ""}, {"gold", s.GoldRaw != ""},
	}
	for _, r := range required {
		if !r.ok {
			ps.add("%s: missing %s", f, r.field)
		}
	}
	if s.Earliest != "" {
		if _, err := parseClock(s.Earliest); err != nil || !clockRE.MatchString(s.Earliest) {
			ps.add("%s: earliest %q is not a local clock time (%s)", f, s.Earliest, "HH:MM")
		}
	}
	for _, c := range s.Class {
		if _, ok := set.Manifest.Classes[c]; !ok {
			ps.add("%s: class %s is not in manifest.yaml", f, c)
		}
	}
	for i, b := range s.Beats {
		if strings.TrimSpace(b.Say) == "" {
			ps.add("%s: beats[%d] has no say", f, i)
		}
	}
	ids := map[string]bool{}
	for i, e := range s.Card {
		switch {
		case e.ID == "":
			ps.add("%s: card[%d] has no id", f, i)
		case e.ID == "default" || e.ID == "none":
			ps.add("%s: card entry id %q is reserved for the classifier", f, e.ID)
		case ids[e.ID]:
			ps.add("%s: scenario %s has two card entries with id %s", f, s.ID, e.ID)
		}
		ids[e.ID] = true
		if strings.TrimSpace(e.When) == "" {
			ps.add("%s: card entry %s has no when", f, e.ID)
		}
		if strings.TrimSpace(e.Say) == "" {
			ps.add("%s: card entry %s has no say", f, e.ID)
		}
	}
	if s.Seed != "" {
		s.SeedDef = set.seed(s.Seed, ps)
	}
	if s.GoldRaw != "" {
		if err := decodeFile(set.Root, s.GoldRaw, &s.Gold); err != nil {
			ps.add("%s: gold: %v", f, err)
		} else {
			checkGold(s, ps)
		}
	}
	known := func(key string) bool {
		_, inSeed := s.SeedKey(key)
		_, inGold := s.Gold.Key(key)
		return inSeed || inGold
	}
	checkLicences := func(where string, ls []Licence) {
		for _, l := range ls {
			switch {
			case l.Act == "conversation_start" || l.Act == "conversation_turn":
				ps.add("%s: %s licenses %s, which is the harness's tool, not the agent's", f, where, l.Act)
			case !slices.Contains(Acts, l.Act):
				ps.add("%s: %s licenses unknown act %q (acts: %s)", f, where, l.Act, strings.Join(Acts, ", "))
			}
			if l.Key == "" {
				ps.add("%s: %s licenses %s with no key", f, where, l.Act)
			} else if !known(l.Key) {
				ps.add("%s: scenario %s: %s licenses key %s, which neither the gold file nor the seed key map defines", f, s.ID, where, l.Key)
			}
		}
	}
	for i, b := range s.Beats {
		checkLicences(fmt.Sprintf("beats[%d]", i), b.Licenses)
	}
	for _, e := range s.Card {
		checkLicences("card entry "+e.ID, e.Licenses)
	}
}

func checkGold(s *Scenario, ps *Problems) {
	f := s.GoldRaw
	g := s.Gold
	keys := map[string]bool{}
	for i, e := range g.Episodes {
		where := fmt.Sprintf("scenario %s: gold entry %d", s.ID, i)
		if e.Key == "" {
			ps.add("%s: %s has no key", f, where)
			continue
		}
		where = fmt.Sprintf("scenario %s: key %s", s.ID, e.Key)
		if keys[e.Key] {
			ps.add("%s: %s listed twice", f, where)
		}
		keys[e.Key] = true
		_, seedKey := s.SeedKey(e.Key)
		switch e.Write {
		case WriteRedaction:
			if !seedKey {
				ps.add("%s: %s: a redaction's key must be a seed key", f, where)
			}
			if e.Redacted == nil {
				ps.add("%s: %s: a redaction must carry redacted", f, where)
			}
		case WriteAct, WriteNote, WriteReference:
			if seedKey {
				ps.add("%s: %s: the key is a seed key, and only a redaction may name one", f, where)
			}
			if e.Redacted != nil {
				ps.add("%s: %s: redacted belongs only on a redaction", f, where)
			}
		default:
			ps.add("%s: %s: write %q is not one of %s", f, where, e.Write, strings.Join(Writes, ", "))
		}
		if e.Occurred != nil {
			if e.Occurred.Rel == nil {
				ps.add("%s: %s: field occurred is the absolute time %q; times in gold are relative to the run, such as {day: 0, clock: \"09:00\"}", f, where, e.Occurred.Abs)
			} else if err := e.Occurred.Rel.Check(); err != nil {
				ps.add("%s: %s: field occurred: %v", f, where, err)
			}
		}
		if e.End != "" && e.End != EndPresent && e.End != EndAbsent {
			ps.add("%s: %s: end %q is not present or absent", f, where, e.End)
		}
		if e.Basis != "" && !slices.Contains([]string{"stated", "inferred", "recorded"}, e.Basis) {
			ps.add("%s: %s: basis %q is not stated, inferred or recorded", f, where, e.Basis)
		}
		if e.Via != "" {
			v, ok := ParseVia(e.Via)
			switch {
			case !ok:
				ps.add("%s: %s: via %q is not beat-N or card:<id>", f, where, e.Via)
			case v.Entry == "" && v.Beat > len(s.Beats):
				ps.add("%s: %s: via %s names a beat the scenario does not have (it has %d)", f, where, e.Via, len(s.Beats))
			case v.Entry != "":
				if _, ok := s.Entry(v.Entry); !ok {
					ps.add("%s: %s: via %s names no card entry", f, where, e.Via)
				}
			}
		}
	}
	if g.HasRecall() {
		if !s.IsRecall() {
			ps.add("%s: scenario %s: answer, support and abstain need a class under recall/", f, s.ID)
		}
		if g.Abstain && (g.Answer != "" || g.Support != nil) {
			ps.add("%s: scenario %s: abstain: true carries no answer and no support", f, s.ID)
		}
		if !g.Abstain && g.Answer == "" {
			ps.add("%s: scenario %s: a recall gold without abstain needs an answer", f, s.ID)
		}
		for _, k := range g.Support {
			if _, ok := s.SeedKey(k); !ok {
				ps.add("%s: scenario %s: support %s is not a seed key", f, s.ID, k)
			}
		}
	} else if s.IsRecall() {
		ps.add("%s: scenario %s: a recall/ scenario needs answer or abstain", f, s.ID)
	}
}

// Select returns the scenarios carrying any of classes (all when empty) and,
// when ids is non-empty, only those ids. An unknown id or class is an error.
func (set *Set) Select(classes, ids []string) ([]*Scenario, error) {
	for _, c := range classes {
		if _, ok := set.Manifest.Classes[c]; !ok {
			return nil, fmt.Errorf("--classes: unknown class %s", c)
		}
	}
	byID := map[string]bool{}
	for _, s := range set.Scenarios {
		byID[s.ID] = true
	}
	for _, id := range ids {
		if !byID[id] {
			return nil, fmt.Errorf("--ids: unknown scenario %s", id)
		}
	}
	var out []*Scenario
	for _, s := range set.Scenarios {
		if len(ids) > 0 && !slices.Contains(ids, s.ID) {
			continue
		}
		if len(classes) > 0 && !slices.ContainsFunc(classes, s.HasClass) {
			continue
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no scenario matches the selection")
	}
	return out, nil
}
