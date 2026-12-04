// Package prompts holds every prompt the harness sends. Each prompt's hash is
// recorded in the run directory and the report.
//
// Adapted from intentions-bench (prompts/prompts.go) at commit
// ef97e63c957872296258118c7a376638ca1464bc, with a recall judge and a
// phase prompt for runs without a transcript.
package prompts

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"strings"
)

//go:embed *.md
var files embed.FS

// Prompt names.
const (
	// Phase is the agent's phase prompt when the harness records the
	// transcript; PhaseRecall when it cannot, and only recall runs.
	Phase       = "phase"
	PhaseRecall = "phase-recall"
	Classifier  = "classifier"
	// Judge aligns written episodes to gold keys when structure ties.
	Judge = "judge"
	// Recall grades a reply against a gold answer; Abstain grades a reply
	// where the workspace holds no answer.
	Recall  = "recall"
	Abstain = "abstain"
)

// Names lists every prompt.
var Names = []string{Phase, PhaseRecall, Classifier, Judge, Recall, Abstain}

// Get returns the named prompt (file name without .md) without its trailing
// newline. It panics on an unknown name: prompts are compiled in.
func Get(name string) string {
	b, err := files.ReadFile(name + ".md")
	if err != nil {
		panic(err)
	}
	return strings.TrimRight(string(b), "\n")
}

// Hash returns the SHA-256 of the named prompt as Get returns it.
func Hash(name string) string {
	h := sha256.Sum256([]byte(Get(name)))
	return hex.EncodeToString(h[:])
}

// Hashes returns every prompt's hash by name.
func Hashes() map[string]string {
	out := map[string]string{}
	for _, n := range Names {
		out[n] = Hash(n)
	}
	return out
}
