// Package impl starts an implementation under test: a command template
// bound to one workspace, spoken to over MCP stdio as the client
// episodes-bench. The MCP plumbing is agentloop's (mcpclient); this package
// fixes the placeholder, the environment and the client name.
//
// Adapted from intentions-bench (internal/impl) at commit
// ef97e63c957872296258118c7a376638ca1464bc. Fixes made there must be ported
// by hand.
package impl

import (
	"context"
	"path/filepath"

	"github.com/nodelogicau/agentloop/mcpclient"
)

// Placeholder is replaced by the absolute workspace path in a command.
const Placeholder = "{workspace}"

// Harness is the MCP client name and the EPISODES_HARNESS value, so that
// every write is attributed to this harness.
const Harness = "episodes-bench"

// Version is the harness version reported as the MCP client.
var Version = "dev"

// Impl is an implementation under test: a label and a command template.
type Impl = mcpclient.Impl

// ServerInfo identifies an implementation, from initialize.
type ServerInfo = mcpclient.ServerInfo

// StartError is a server that failed before initialize completed.
type StartError = mcpclient.StartError

// Server is a running implementation bound to one workspace.
type Server = mcpclient.Server

// Result is a tool call's outcome, with the error code the implementation
// gave for an error result.
type Result = mcpclient.Result

// Parse reads "<label>=<command>"; the command must contain {workspace}.
func Parse(s string) (Impl, error) { return mcpclient.Parse(s, Placeholder) }

// Start runs impl against workspace: {workspace} becomes the absolute path,
// which is also the working directory; EPISODES_AUTHOR is set to author and
// EPISODES_HARNESS to Harness. It completes initialize and tools/list. The
// implementation's own clock is used: the format binds it, so no time is
// passed.
func Start(ctx context.Context, im Impl, workspace, author string) (*Server, error) {
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return mcpclient.Start(ctx, mcpclient.Command{
		Line: mcpclient.Expand(im.Command, Placeholder, abs),
		Dir:  abs,
		Env: []string{
			"EPISODES_AUTHOR=" + author,
			"EPISODES_HARNESS=" + Harness,
		},
	}, mcpclient.Client{Name: Harness, Version: Version})
}
