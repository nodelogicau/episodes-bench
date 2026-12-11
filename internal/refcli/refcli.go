// Package refcli drives the pinned build of the reference CLI, `episodes`,
// for what the harness does not reimplement: building seed and gold
// workspaces, validating them, and reading a workspace back for scoring.
// The implementation under test is never consulted for any of these.
//
// The CLI shell (CLI, run, Version, Validate, Finding) is adapted from
// intentions-bench (internal/refcli) at commit
// ef97e63c957872296258118c7a376638ca1464bc; the builders are this
// harness's own.
package refcli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// SeedHarness is the harness named on every seed and gold episode.
const SeedHarness = "episodes-bench-seed"

// CLI is a reference CLI binary.
type CLI struct {
	// Path is the binary, found on PATH when it has no separator.
	Path string
}

func (c CLI) run(env []string, args ...string) ([]byte, []byte, error) {
	cmd := exec.Command(c.Path, args...)
	cmd.Env = append(os.Environ(), env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

// Version returns the binary's version and the format version it writes.
func (c CLI) Version() (version, format string, err error) {
	out, stderr, err := c.run(nil, "version", "--json")
	if err != nil {
		return "", "", fmt.Errorf("%s version: %w: %s", c.Path, err, strings.TrimSpace(string(stderr)))
	}
	var v struct {
		Version string `json:"version"`
		Format  string `json:"format"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return "", "", fmt.Errorf("%s version: %w", c.Path, err)
	}
	return v.Version, v.Format, nil
}

// Finding is one validation finding.
type Finding struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Path     string `json:"path,omitempty"`
	ID       string `json:"id,omitempty"`
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
}

func (f Finding) String() string {
	s := f.Code + ": " + f.Message
	if f.ID != "" {
		s = f.ID + ": " + s
	}
	return s
}

// Validate runs validate on a workspace at now (zero for the clock) and
// returns its findings. A workspace with errors is not an error here; the
// caller reads Errors.
func (c CLI) Validate(ws string, now time.Time) ([]Finding, error) {
	args := []string{"validate", "--workspace", ws, "--json"}
	if !now.IsZero() {
		args = append(args, "--now", now.Format(time.RFC3339))
	}
	out, stderr, err := c.run(nil, args...)
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 4) {
		return nil, fmt.Errorf("validate %s: %w: %s", ws, err, strings.TrimSpace(string(stderr)))
	}
	var v struct {
		Findings []Finding `json:"findings"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("validate %s: %w", ws, err)
	}
	return v.Findings, nil
}

// Errors returns the findings of severity error.
func Errors(fs []Finding) []Finding {
	var out []Finding
	for _, f := range fs {
		if f.Severity == "error" {
			out = append(out, f)
		}
	}
	return out
}

// WriteError is a writing verb the CLI refused or failed.
type WriteError struct {
	Verb    string
	Code    string
	Message string
}

func (e *WriteError) Error() string {
	return fmt.Sprintf("episodes %s: %s: %s", e.Verb, e.Code, e.Message)
}

// write runs a writing verb in ws at now with --json, attributed to author
// and SeedHarness, and returns its JSON result.
func (c CLI) write(ws, author string, now time.Time, args ...string) (map[string]any, error) {
	full := append(append([]string{}, args...), "--workspace", ws, "--json", "--author", author, "--harness", SeedHarness)
	if !now.IsZero() {
		full = append(full, "--now", now.Format(time.RFC3339))
	}
	out, stderr, err := c.run(nil, full...)
	verb := strings.Join(args[:min(2, len(args))], " ")
	if err != nil {
		var v struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(stderr, &v) == nil && v.Error.Code != "" {
			return nil, &WriteError{Verb: verb, Code: v.Error.Code, Message: v.Error.Message}
		}
		return nil, &WriteError{Verb: verb, Code: "failed", Message: strings.TrimSpace(err.Error() + ": " + string(stderr))}
	}
	var res map[string]any
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf("episodes %s: %w", verb, err)
	}
	return res, nil
}

// Init creates a workspace at ws for author, in zone.
func (c CLI) Init(ws, author, zone string) error {
	_, stderr, err := c.run(nil, "init", ws, "--author", author, "--zone", zone, "--json")
	if err != nil {
		return fmt.Errorf("episodes init %s: %w: %s", ws, err, strings.TrimSpace(string(stderr)))
	}
	return nil
}

// Episode is an episode as the reference CLI reads it.
type Episode struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind,omitempty"`
	Standpoint   string   `json:"standpoint,omitempty"`
	Container    string   `json:"container,omitempty"`
	Ordinal      int      `json:"ordinal,omitempty"`
	Label        string   `json:"label,omitempty"`
	Participants []string `json:"participants,omitempty"`
	Occurred     Occurred `json:"occurred"`
	Content      Content  `json:"content"`
	Links        []Link   `json:"links,omitempty"`
	Redacted     *struct {
		Fields []string `json:"fields"`
		Reason string   `json:"reason,omitempty"`
	} `json:"redacted,omitempty"`
	Timestamp string `json:"timestamp"`
}

// Occurred is an episode's occurred block.
type Occurred struct {
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
	Basis string `json:"basis,omitempty"`
	TZ    string `json:"tz,omitempty"`
}

// Content is an episode's content block.
type Content struct {
	Mode      string `json:"mode"`
	Text      string `json:"text,omitempty"`
	Ref       string `json:"ref,omitempty"`
	UID       string `json:"uid,omitempty"`
	MediaType string `json:"media_type,omitempty"`
}

// Link is a typed link.
type Link struct {
	Rel  string `json:"rel"`
	Href string `json:"href"`
}

// Via returns the href of the episode's via link, if any.
func (e *Episode) Via() string {
	for _, l := range e.Links {
		if l.Rel == "via" {
			return l.Href
		}
	}
	return ""
}

// RedactedFields returns the fields removed from the episode, if any.
func (e *Episode) RedactedFields() []string {
	if e.Redacted == nil {
		return nil
	}
	return e.Redacted.Fields
}

// Episodes reads every episode in ws, withdrawn ones included, by id.
//
// From episodes-cli 0.6.0, list --include-withdrawn gives a withdrawn
// episode (an inline one whose text was redacted) only as a placeholder of
// the fields that cannot be redacted, marked withdrawn, without its
// redacted block or label. Scoring needs both, so each one marked
// withdrawn is read again in full with show. Earlier builds list it in
// full and never mark it.
func (c CLI) Episodes(ws string) (map[string]*Episode, error) {
	out, stderr, err := c.run(nil, "list", "--workspace", ws, "--ndjson", "--include-withdrawn")
	if err != nil {
		return nil, fmt.Errorf("list %s: %w: %s", ws, err, strings.TrimSpace(string(stderr)))
	}
	eps := map[string]*Episode{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var e struct {
			Episode
			Withdrawn bool `json:"withdrawn"`
		}
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("list %s: %w", ws, err)
		}
		if e.ID == "" {
			// A trailing summary line, not an episode.
			continue
		}
		ep := &e.Episode
		if e.Withdrawn {
			full, err := c.Show(ws, e.ID)
			if err != nil {
				return nil, err
			}
			ep = full
		}
		eps[ep.ID] = ep
	}
	return eps, sc.Err()
}

// Show reads one episode in full, as `show --json` gives it.
func (c CLI) Show(ws, id string) (*Episode, error) {
	out, stderr, err := c.run(nil, "show", id, "--workspace", ws, "--json")
	if err != nil {
		return nil, fmt.Errorf("show %s in %s: %w: %s", id, ws, err, strings.TrimSpace(string(stderr)))
	}
	var v struct {
		Episode *Episode `json:"episode"`
	}
	if err := json.Unmarshal(out, &v); err != nil || v.Episode == nil || v.Episode.ID != id {
		return nil, fmt.Errorf("show %s in %s: no episode in the result: %v", id, ws, err)
	}
	return v.Episode, nil
}
