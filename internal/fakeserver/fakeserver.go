// Package fakeserver is a minimal Episodes Format MCP server for tests:
// enough of the reference tool set to record a conversation, attest an act,
// record a reference and list, plus one extension. It keeps its episodes in
// memory. Test binaries re-execute themselves as it (see Main), so tests
// need no implementation installed.
//
// The pattern is adapted from intentions-bench (internal/fakeserver) at
// commit ef97e63c957872296258118c7a376638ca1464bc; the tools are this
// harness's own.
package fakeserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// EnvVar, when set to "1", makes Main serve and exit.
const EnvVar = "EPISODES_BENCH_FAKE_SERVER"

// Command is the --impl command template that runs the current test binary
// as the fake server; extra environment variables (FAKE_FAIL,
// FAKE_NO_CONVERSATION) may be passed as "K=V" pairs.
func Command(env ...string) string {
	return strings.Join(append(append([]string{EnvVar + "=1"}, env...), "'"+os.Args[0]+"'", "{workspace}"), " ")
}

// Main serves over stdio and exits when EnvVar is set; otherwise it returns.
// Call it first in TestMain.
func Main() {
	if os.Getenv(EnvVar) != "1" {
		return
	}
	if os.Getenv("FAKE_FAIL") != "" {
		fmt.Fprintln(os.Stderr, "fake server: refusing to start:", os.Getenv("FAKE_FAIL"))
		os.Exit(3)
	}
	if err := serve(); err != nil {
		fmt.Fprintln(os.Stderr, "fake server:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

type episode struct {
	ID         string           `json:"id"`
	Kind       string           `json:"kind,omitempty"`
	Standpoint string           `json:"standpoint"`
	Container  string           `json:"container,omitempty"`
	Content    map[string]any   `json:"content"`
	Occurred   map[string]any   `json:"occurred"`
	Links      []map[string]any `json:"links,omitempty"`
	Timestamp  string           `json:"timestamp"`
}

type store struct {
	mu       sync.Mutex
	episodes map[string]*episode
	order    []string
}

func (s *store) add(e *episode) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	e.ID = "epi_" + uuid.Must(uuid.NewV7()).String()
	e.Timestamp = time.Now().UTC().Format(time.RFC3339)
	s.episodes[e.ID] = e
	s.order = append(s.order, e.ID)
	return e.ID
}

func (s *store) get(id string) *episode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.episodes[id]
}

type startIn struct {
	Standpoint string `json:"standpoint"`
	Text       string `json:"text"`
}

type turnIn struct {
	Container  string `json:"container"`
	Standpoint string `json:"standpoint"`
	Text       string `json:"text"`
}

type idIn struct {
	ID string `json:"id"`
}

type actIn struct {
	Via      string `json:"via"`
	Occurred string `json:"occurred"`
	End      string `json:"end,omitempty"`
	Basis    string `json:"basis"`
	Label    string `json:"label,omitempty"`
}

type refIn struct {
	Standpoint     string `json:"standpoint"`
	Ref            string `json:"ref"`
	UID            string `json:"uid,omitempty"`
	Occurred       string `json:"occurred"`
	Basis          string `json:"basis"`
	AllowDuplicate bool   `json:"allow_duplicate,omitempty"`
}

func serve() error {
	author := os.Getenv("EPISODES_AUTHOR")
	st := &store{episodes: map[string]*episode{}}
	s := mcp.NewServer(&mcp.Implementation{Name: "fake-episodes", Version: "1.0.0"},
		&mcp.ServerOptions{Instructions: "Fake episodes server. Author " + author + ". Harness " + os.Getenv("EPISODES_HARNESS") + "."})
	ro := &mcp.ToolAnnotations{ReadOnlyHint: true}
	rw := &mcp.ToolAnnotations{}
	now := func() map[string]any {
		return map[string]any{"start": time.Now().Format(time.RFC3339), "basis": "recorded"}
	}
	if os.Getenv("FAKE_NO_CONVERSATION") == "" {
		mcp.AddTool(s, &mcp.Tool{Name: "conversation_start", Description: "Start a conversation.", Annotations: rw},
			func(ctx context.Context, _ *mcp.CallToolRequest, in startIn) (*mcp.CallToolResult, any, error) {
				c := st.add(&episode{Kind: "conversation", Standpoint: author, Content: map[string]any{"mode": "none"}, Occurred: now()})
				t := st.add(&episode{Kind: "message", Standpoint: in.Standpoint, Container: c, Content: map[string]any{"mode": "inline", "text": in.Text}, Occurred: now()})
				return jsonResult(map[string]any{"container": map[string]any{"id": c}, "turn": map[string]any{"id": t}}), nil, nil
			})
		mcp.AddTool(s, &mcp.Tool{Name: "conversation_turn", Description: "Append a turn.", Annotations: rw},
			func(ctx context.Context, _ *mcp.CallToolRequest, in turnIn) (*mcp.CallToolResult, any, error) {
				if st.get(in.Container) == nil {
					return errResult("not_found", in.Container+" not found"), nil, nil
				}
				id := st.add(&episode{Kind: "message", Standpoint: in.Standpoint, Container: in.Container, Content: map[string]any{"mode": "inline", "text": in.Text}, Occurred: now()})
				return jsonResult(map[string]any{"id": id}), nil, nil
			})
	}
	mcp.AddTool(s, &mcp.Tool{Name: "episode_show", Description: "Show an episode.", Annotations: ro},
		func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
			e := st.get(in.ID)
			if e == nil {
				return errResult("not_found", in.ID+" not found"), nil, nil
			}
			return jsonResult(map[string]any{"episode": e}), nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "episode_list", Description: "List episodes.", Annotations: ro},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			st.mu.Lock()
			defer st.mu.Unlock()
			var out []*episode
			for _, id := range st.order {
				out = append(out, st.episodes[id])
			}
			return jsonResult(map[string]any{"count": len(out), "episodes": out}), nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "act_attest", Description: "Attest an act of the bound author, via their turn.", Annotations: rw},
		func(ctx context.Context, _ *mcp.CallToolRequest, in actIn) (*mcp.CallToolResult, any, error) {
			v := st.get(in.Via)
			switch {
			case v == nil:
				return errResult("refused", "via "+in.Via+" is not in the workspace"), nil, nil
			case v.Standpoint != author:
				return errResult("refused", "via "+in.Via+" is not the bound author's"), nil, nil
			}
			occ := map[string]any{"start": in.Occurred, "basis": in.Basis}
			if in.End != "" {
				occ["end"] = in.End
			}
			id := st.add(&episode{Kind: "activity", Standpoint: author, Content: map[string]any{"mode": "attested"}, Occurred: occ,
				Links: []map[string]any{{"rel": "via", "href": in.Via}}})
			return jsonResult(map[string]any{"id": id}), nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "episode_record_ref", Description: "Record a reference.", Annotations: rw},
		func(ctx context.Context, _ *mcp.CallToolRequest, in refIn) (*mcp.CallToolResult, any, error) {
			st.mu.Lock()
			for _, e := range st.episodes {
				if in.UID != "" && e.Content["uid"] == in.UID && !in.AllowDuplicate {
					st.mu.Unlock()
					return errResult("duplicate", e.ID+" already records uid "+in.UID), nil, nil
				}
			}
			st.mu.Unlock()
			id := st.add(&episode{Kind: "email", Standpoint: in.Standpoint, Content: map[string]any{"mode": "ref", "ref": in.Ref, "uid": in.UID},
				Occurred: map[string]any{"start": in.Occurred, "basis": in.Basis}})
			return jsonResult(map[string]any{"id": id}), nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "mood_note", Description: "Note the person's mood (extension).", Annotations: rw},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			return jsonResult(map[string]any{"ok": true}), nil, nil
		})
	return s.Run(context.Background(), &mcp.StdioTransport{})
}

func jsonResult(v any) *mcp.CallToolResult {
	b, _ := json.Marshal(v)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
}

// errResult is an error result shaped as the reference CLI's: a code in the
// structured content and as the text's prefix.
func errResult(code, msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError:           true,
		Content:           []mcp.Content{&mcp.TextContent{Text: code + ": " + msg}},
		StructuredContent: map[string]any{"error": map[string]any{"code": code, "message": msg}},
	}
}
