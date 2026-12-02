package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

// A history that has called tools, sent with no tools: the compaction
// call. Converse refuses it outright when a toolUse or toolResult block
// arrives without a toolConfig ("The toolConfig field must be defined
// when using toolUse and toolResult content blocks"), so a session on
// Bedrock could never be compacted once it had run a tool.
func toolHistory() []Message {
	return []Message{
		{Role: RoleUser, Content: []Block{TextBlock("what is in the notes?")}},
		{Role: RoleAssistant, Content: []Block{
			TextBlock("Reading them."),
			{Type: BlockToolUse, ToolUseID: "t1", ToolName: "read_file", ToolInput: json.RawMessage(`{"path":"notes.md"}`)},
			{Type: BlockToolUse, ToolUseID: "t2", ToolName: "mcp__jira__get_issue", ToolInput: json.RawMessage(`{"key":"AB-1"}`)},
		}},
		{Role: RoleUser, Content: []Block{
			ToolResultBlock("t1", "buy milk", false),
			ToolResultBlock("t2", "no such issue", true),
		}},
		{Role: RoleAssistant, Content: []Block{TextBlock("The notes say to buy milk.")}},
		{Role: RoleUser, Content: []Block{TextBlock("Summarize our conversation so far.")}},
	}
}

func TestARequestWithNoToolsSendsNoToolBlocks(t *testing.T) {
	history := toolHistory()
	kept := toolHistory()
	req := minimalBedrockRequest()
	req.Messages = history

	sent := captureBedrockRequest(t, req)
	if sent.ToolConfig != nil {
		t.Fatalf("precondition: a request with no tools went with a toolConfig")
	}
	if len(sent.Messages) != len(history) {
		t.Fatalf("%d messages went, want %d", len(sent.Messages), len(history))
	}
	var texts []string
	for i, m := range sent.Messages {
		want := types.ConversationRoleUser
		if history[i].Role == RoleAssistant {
			want = types.ConversationRoleAssistant
		}
		if m.Role != want {
			t.Errorf("message %d went as %s, want %s", i, m.Role, want)
		}
		for _, c := range m.Content {
			switch b := c.(type) {
			case *types.ContentBlockMemberToolUse:
				t.Errorf("message %d carries a toolUse block (%s) with no toolConfig", i, aws.ToString(b.Value.Name))
			case *types.ContentBlockMemberToolResult:
				t.Errorf("message %d carries a toolResult block (%s) with no toolConfig", i, aws.ToString(b.Value.ToolUseId))
			case *types.ContentBlockMemberText:
				if strings.TrimSpace(b.Value) == "" {
					t.Errorf("message %d carries a blank text block", i)
				}
				texts = append(texts, b.Value)
			}
		}
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{
		"read_file", `{"path":"notes.md"}`, "buy milk",
		"mcp__jira__get_issue", `{"key":"AB-1"}`, "no such issue",
		"Reading them.", "The notes say to buy milk.",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("the request lost %q; it read:\n%s", want, all)
		}
	}
	if !strings.Contains(all, "error") {
		t.Errorf("the failed call is not marked as one:\n%s", all)
	}
	if !reflect.DeepEqual(history, kept) {
		t.Errorf("sending the request changed the caller's history")
	}
}

// With tools offered the history goes as it is: the model may be
// continuing one of those calls, and Converse pairs each result with its
// call by id.
func TestARequestWithToolsKeepsItsToolBlocks(t *testing.T) {
	req := minimalBedrockRequest()
	req.Messages = toolHistory()
	req.Tools = []Tool{{Name: "read_file", Description: "d"}}

	sent := captureBedrockRequest(t, req)
	uses, results := 0, 0
	for _, m := range sent.Messages {
		for _, c := range m.Content {
			switch c.(type) {
			case *types.ContentBlockMemberToolUse:
				uses++
			case *types.ContentBlockMemberToolResult:
				results++
			}
		}
	}
	if uses != 2 || results != 2 {
		t.Errorf("%d toolUse and %d toolResult blocks went, want 2 and 2", uses, results)
	}
}

// The Anthropic API has the same rule ("Requests which include tool_use
// or tool_result blocks must define tools"), and compaction sends it the
// same request.
func TestAnAnthropicRequestWithNoToolsSendsNoToolBlocks(t *testing.T) {
	for _, offered := range []bool{false, true} {
		var body struct {
			Tools    []json.RawMessage `json:"tools"`
			Messages []struct {
				Role    string `json:"role"`
				Content []struct {
					Type    string `json:"type"`
					Text    string `json:"text"`
					Content string `json:"content"`
				} `json:"content"`
			} `json:"messages"`
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, sseLine(map[string]any{"type": "message_stop"}))
		}))
		p := NewAnthropicDirect("sk-ant-test")
		p.BaseURL = srv.URL
		req := ChatRequest{Model: "claude-sonnet-5", MaxTokens: 32, Messages: toolHistory()}
		if offered {
			req.Tools = []Tool{{Name: "read_file", Description: "d"}}
		}
		stream, err := p.Chat(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		for range stream {
		}
		srv.Close()

		if len(body.Messages) != len(toolHistory()) {
			t.Fatalf("tools offered %v: %d messages went, want %d", offered, len(body.Messages), len(toolHistory()))
		}
		blocks := 0
		var texts []string
		for _, m := range body.Messages {
			for _, c := range m.Content {
				switch c.Type {
				case "tool_use", "tool_result":
					blocks++
				case "text":
					texts = append(texts, c.Text)
				}
			}
		}
		all := strings.Join(texts, "\n")
		if offered {
			if blocks != 4 {
				t.Errorf("with tools offered %d tool blocks went, want 4", blocks)
			}
			continue
		}
		if blocks != 0 {
			t.Errorf("with no tools offered %d tool blocks went", blocks)
		}
		for _, want := range []string{"read_file", `{"path":"notes.md"}`, "buy milk", "no such issue", "error"} {
			if !strings.Contains(all, want) {
				t.Errorf("the request lost %q; it read:\n%s", want, all)
			}
		}
	}
}
