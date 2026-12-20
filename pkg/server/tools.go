package server

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type sendInput struct {
	Text    string `json:"text" jsonschema:"The message to text the owner. Plain text; Markdown is not rendered."`
	ReplyTo string `json:"reply_to,omitempty" jsonschema:"Optional Linq message id to answer as a threaded (swipe) reply, which iMessage shows quoting that message. Use the id given with a message the user sent."`
}

func makeServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "imessage-notify-mcp", Version: "0.1.0"}, &mcp.ServerOptions{
		Capabilities: &mcp.ServerCapabilities{
			// The static catalog does not need long-lived list-change subscriptions.
			Tools:   &mcp.ToolCapabilities{},
			Logging: &mcp.LoggingCapabilities{},
		},
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:  "send_imessage",
		Title: "Send iMessage",
		Description: fmt.Sprintf("Text the owner of this server (the user) on iMessage. Use it whenever the user asks you to "+
			"text, message or notify them on iMessage or their phone. The recipient is fixed by the server, so only "+
			"provide the message text: 1 to %d characters (emoji may count as 2). To answer a message the user sent, "+
			"pass its Linq message id as reply_to so the answer appears as a reply quoting it.", maxTextLength),
		InputSchema: sendInputSchema(),
		Annotations: toolAnnotations(),
	}, sendIMessage)
	return s
}

func sendInputSchema() *jsonschema.Schema {
	schema, err := jsonschema.For[sendInput](nil)
	if err != nil {
		panic(err)
	}
	minLength, maxLength := 1, maxTextLength
	schema.Properties["text"].MinLength = &minLength
	schema.Properties["text"].MaxLength = &maxLength
	return schema
}

func sendIMessage(ctx context.Context, _ *mcp.CallToolRequest, input sendInput) (*mcp.CallToolResult, any, error) {
	if err := validateText(input.Text); err != nil {
		return toolError(err), nil, nil
	}
	if input.ReplyTo != "" && !messageID.MatchString(input.ReplyTo) {
		return toolError(errors.New("reply_to must be a Linq message id (a UUID)")), nil, nil
	}
	config, err := linqConfigFromEnv()
	if err != nil {
		return toolError(err), nil, nil
	}
	sent, err := sendText(ctx, config, input.Text, input.ReplyTo)
	if err != nil {
		return toolError(err), nil, nil
	}
	text := fmt.Sprintf("Sent to the user over %s (Linq message %s", sent.Service, sent.MessageID)
	if sent.Status != "" {
		text += ", status " + sent.Status
	}
	text += ")."
	if sent.Service != "" && sent.Service != "iMessage" {
		text += " Linq sent it over " + sent.Service + " instead of iMessage; tell the user."
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

// toolError reports a failed call to the agent and logs it. Errors carry no
// credentials (linqError formats only Linq's code, message and trace id).
func toolError(err error) *mcp.CallToolResult {
	log.Printf("send_imessage: %v", err)
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

// toolAnnotations marks a tool read-only, non-destructive and closed-world.
// MCP treats an omitted destructiveHint or openWorldHint as true, so both are
// set to false explicitly. The hints are client discovery metadata, not
// permissions.
func toolAnnotations() *mcp.ToolAnnotations {
	destructive, openWorld := false, false
	return &mcp.ToolAnnotations{Title: "Send iMessage", ReadOnlyHint: true, DestructiveHint: &destructive, OpenWorldHint: &openWorld}
}
