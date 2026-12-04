// Package testutil holds test doubles shared across packages.
package testutil

import (
	"os"
	"path/filepath"
	"time"

	"github.com/nodelogicau/agentloop/agenttest"
	"github.com/nodelogicau/episodes-bench/internal/refcli"
	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

// Reply is a scripted assistant turn: text, then tool calls.
type Reply = agenttest.Reply

// ToolUse is one scripted tool call.
type ToolUse = agenttest.ToolUse

// Model is an agent.Provider, through the Anthropic adapter, whose replies
// come from Script. It records every request.
type Model = agenttest.Model

// ToolNames lists the names of the tools offered in a request.
var ToolNames = agenttest.ToolNames

// LastUser returns the text of the request's last user message, and whether
// that message carries tool results.
var LastUser = agenttest.LastUser

// Author is the person in every test seed.
const Author = "https://example.com/people/ada"

// Seed returns an empty seed in Australia/Melbourne.
func Seed() *scenario.Seed {
	loc, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		panic(err)
	}
	return &scenario.Seed{Author: Author, Zone: loc.String(), Loc: loc, Dir: "seeds/empty", Keys: map[string]string{}}
}

// Seeder builds every seed as an empty directory, so that tests need no
// reference CLI.
type Seeder struct{}

// BuildSeed implements play.Seeder.
func (Seeder) BuildSeed(s *scenario.Seed, ws string, now time.Time) (refcli.Built, error) {
	return refcli.Built{Now: now, IDs: map[string]string{}}, os.MkdirAll(filepath.Clean(ws), 0o755)
}
