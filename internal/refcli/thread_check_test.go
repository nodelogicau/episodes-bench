package refcli

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

// The recall/thread scenarios rest on their answer turns not matching a
// query for the question's words: only the conversation's thread finds
// them. A query that finds one would make the scenario a recall/answer.
func TestThreadAnswersNeedTheThread(t *testing.T) {
	c := reference(t)
	set, err := scenario.Load("../../scenarios")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range set.Scenarios {
		if !s.HasClass("recall/thread") {
			continue
		}
		ws := filepath.Join(t.TempDir(), s.ID)
		b, err := c.BuildSeed(s.SeedDef, ws, GoldNow(s, s.SeedDef.Loc))
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range strings.Fields(s.Beats[0].Say) {
			word = strings.Trim(word, "?.,'s")
			if len(word) < 4 {
				continue
			}
			out, err := exec.Command(c.Path, "query", word, "--workspace", ws, "--json").Output()
			if err != nil {
				t.Fatalf("query %q: %v", word, err)
			}
			for _, key := range s.Gold.Support {
				if id, _ := b.KeyID(s.SeedDef, key); strings.Contains(string(out), id) {
					t.Errorf("%s: a query for %q finds the answer %s", s.ID, word, key)
				}
			}
		}
	}
}
