package impl

import (
	"slices"
	"sort"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/agentloop/mcpclient"
)

// The conversation tools are the harness's: never offered to the agent.
const (
	ConversationStart = "conversation_start"
	ConversationTurn  = "conversation_turn"
)

// ReferenceTools is the format's reference tool set. A tool outside it is
// an extension.
var ReferenceTools = []string{
	"episode_record_inline", "episode_record_ref", ConversationStart, ConversationTurn,
	"act_attest", "episode_observe", "episode_redact",
	"episode_show", "episode_list", "episode_query", "episode_thread", "validate", "workspace_status",
}

// IsReferenceTool reports whether name is in the reference tool set.
func IsReferenceTool(name string) bool { return slices.Contains(ReferenceTools, name) }

// IsHarnessTool reports whether name is one of the conversation tools.
func IsHarnessTool(name string) bool { return name == ConversationStart || name == ConversationTurn }

// HasConversationTools reports whether both conversation tools are listed.
func HasConversationTools(tools []*mcp.Tool) bool {
	n := 0
	for _, t := range tools {
		if IsHarnessTool(t.Name) {
			n++
		}
	}
	return n == 2
}

// AgentTools returns every listed tool but the conversation tools, in the
// order listed.
func AgentTools(tools []*mcp.Tool) []*mcp.Tool {
	var out []*mcp.Tool
	for _, t := range tools {
		if !IsHarnessTool(t.Name) {
			out = append(out, t)
		}
	}
	return out
}

// ToolDefs returns every tool's name, description and input schema
// unchanged, for a provider to render.
func ToolDefs(tools []*mcp.Tool) ([]agent.ToolDef, error) { return mcpclient.ToolDefs(tools) }

// ReadOnly reports whether a tool is annotated readOnlyHint: true.
func ReadOnly(t *mcp.Tool) bool { return mcpclient.ReadOnly(t) }

// Extensions names the tools outside the reference tool set, sorted.
func Extensions(tools []*mcp.Tool) []string {
	var out []string
	for _, t := range tools {
		if !IsReferenceTool(t.Name) {
			out = append(out, t.Name)
		}
	}
	sort.Strings(out)
	return out
}
