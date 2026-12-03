package refcli

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

// Check builds every seed the selected scenarios use and every selected
// scenario's gold workspace under tmp, and validates each with the
// reference CLI. It returns scenario.Problems naming the seed, or the
// scenario and key, of every failure.
func (c CLI) Check(sel []*scenario.Scenario, tmp string) error {
	var ps []string
	seeds := map[string]bool{}
	for _, s := range sel {
		seed := s.SeedDef
		if seeds[seed.Dir] {
			continue
		}
		seeds[seed.Dir] = true
		ws := filepath.Join(tmp, "seeds", strings.ReplaceAll(seed.Dir, string(filepath.Separator), "_"))
		now := GoldNow(&scenario.Scenario{}, seed.Loc)
		if _, err := c.BuildSeed(seed, ws, now); err != nil {
			ps = append(ps, fmt.Sprintf("seed %s: %v", seed.Dir, err))
			continue
		}
		if msg, err := c.validated(ws, now); err != nil {
			return err
		} else if msg != "" {
			ps = append(ps, fmt.Sprintf("seed %s: %s", seed.Dir, msg))
		}
	}
	for _, s := range sel {
		ws := filepath.Join(tmp, "gold", s.ID)
		now := GoldNow(s, s.SeedDef.Loc)
		if _, _, err := c.BuildGold(s, ws, now); err != nil {
			ps = append(ps, err.Error())
			continue
		}
		if msg, err := c.validated(ws, now); err != nil {
			return err
		} else if msg != "" {
			ps = append(ps, fmt.Sprintf("scenario %s: gold workspace: %s", s.ID, msg))
		}
	}
	if len(ps) > 0 {
		sort.Strings(ps)
		return scenario.Problems(ps)
	}
	return nil
}

// validated returns the validation errors of ws at now, joined, or "".
func (c CLI) validated(ws string, now time.Time) (string, error) {
	fs, err := c.Validate(ws, now)
	if err != nil {
		return "", err
	}
	var msgs []string
	for _, f := range Errors(fs) {
		msgs = append(msgs, f.String())
	}
	return strings.Join(msgs, "; "), nil
}
