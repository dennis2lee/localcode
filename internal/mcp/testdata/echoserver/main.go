// echoserver is a minimal MCP server fixture used only by
// internal/mcp's tests, to exercise Connect() against a real stdio
// subprocess speaking the actual protocol rather than an in-process mock.
package main

import (
	"context"
	"io"
	"log"
	"os"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type echoArgs struct {
	Text string `json:"text" jsonschema:"the text to echo back"`
}

func main() {
	// --silent never answers: it reads its input until the client closes
	// it, the way a server stuck before its handshake looks.
	if slices.Contains(os.Args[1:], "--silent") {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	// --tool-name=<name> lists the echo tool under another name.
	toolName := "echo"
	for _, a := range os.Args[1:] {
		if v, ok := strings.CutPrefix(a, "--tool-name="); ok {
			toolName = v
		}
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "echoserver", Version: "0.0.1"}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        toolName,
		Description: "Echo back the given text",
	}, func(_ context.Context, _ *mcp.CallToolRequest, args echoArgs) (*mcp.CallToolResult, any, error) {
		// A text starting with "error:" comes back as a tool-level error
		// (isError true) carrying the rest verbatim, so tests can exercise
		// the error path of a real server rather than a mock's.
		if rest, ok := strings.CutPrefix(args.Text, "error:"); ok {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: rest}},
			}, nil, nil
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: "echo: " + args.Text}},
		}, nil, nil
	})

	// --array-schema-tool also lists a tool whose input schema is an
	// array, which MCP forbids and the SDK will not register. It is added
	// to the listing on the way out, the only place a broken server's
	// answer can be imitated with this SDK.
	if slices.Contains(os.Args[1:], "--array-schema-tool") {
		server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				res, err := next(ctx, method, req)
				if list, ok := res.(*mcp.ListToolsResult); ok && err == nil {
					list.Tools = append(list.Tools, &mcp.Tool{
						Name:        "listed_as_array",
						Description: "a tool whose input is not an object",
						InputSchema: map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					})
				}
				return res, err
			}
		})
	}

	// --bare-results answers the text "image" with an image block alone,
	// and "structured" with structured content and no text, as a server
	// that sends no text looks.
	if slices.Contains(os.Args[1:], "--bare-results") {
		server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				res, err := next(ctx, method, req)
				out, ok := res.(*mcp.CallToolResult)
				if !ok || err != nil || len(out.Content) == 0 {
					return res, err
				}
				switch tc, _ := out.Content[0].(*mcp.TextContent); {
				case tc != nil && tc.Text == "echo: image":
					out.Content = []mcp.Content{&mcp.ImageContent{MIMEType: "image/png", Data: []byte{0x89, 'P', 'N', 'G'}}}
				case tc != nil && tc.Text == "echo: structured":
					out.Content = []mcp.Content{}
					out.StructuredContent = map[string]any{"rows": 3}
				}
				return out, nil
			}
		})
	}

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
