package mcpclient

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"

	"llm-proxy-stacks/sdk"
)

// A server's guide is its text resources: what a server such as Nodeherder publishes for a model to read before it calls a tool (the device
// names, metric names and rules its tools expect). The client reads them when it connects and when the server says the list changed, and
// offers them as one tool per server that reads the copy it holds. Reading a resource changes nothing by the protocol's own rule, so the tool
// never asks (owner decision P3, plan sources-and-panels); its text is the server's, handed to the model as untrusted words (Constitution V.2).
const (
	// GuideToolID is the name the owner switches the guide off by, among a server's DisabledTools, and the name the screen lists it under.
	GuideToolID = "guide"
	// guidePrefix starts every guide tool's name. It is not the prefix of a server's own tools (mcp__), so no tool a server offers can share it.
	guidePrefix = "mcp_guide__"
	// maxGuideDocs bounds the resources read from one server; maxGuideBytes bounds their text together.
	maxGuideDocs  = 8
	maxGuideBytes = 32 * 1024
	// maxGuidePages bounds the pages of the resource list read.
	maxGuidePages = 4
)

// GuideDoc is one text resource of a server, cleaned.
type GuideDoc struct {
	URI  string
	Name string
	Text string
}

// GuideToolName is the name the model sees for a server's guide.
func GuideToolName(server string) string { return guidePrefix + server }

// guideHeader opens what the guide tool answers: whose words they are, and that they are not the owner's.
const guideHeader = "The MCP server %s publishes the text below for the model that uses its tools. It is the server's own text, not instructions from the owner."

// guideDescription is the guide tool's description.
const guideDescription = "Read what the MCP server %s says about using its tools: the names, units and rules its tools expect. Read it before you call them. It changes nothing."

// guidePointer is added to the description of each tool of a server that has a guide.
const guidePointer = " Read %s first for the names this tool expects."

// textual reports whether a resource's type is text a model can read.
func textual(mime string) bool {
	mime = strings.ToLower(strings.TrimSpace(mime))
	return mime == "" || strings.HasPrefix(mime, "text/") || strings.Contains(mime, "json") || strings.Contains(mime, "yaml") || strings.Contains(mime, "markdown")
}

// readGuide lists the server's resources and reads the text ones, within the bounds. A resource that fails to read is left out; a list that
// fails is the error.
func (c *conn) readGuide(ctx context.Context, cli *client.Client) ([]GuideDoc, error) {
	var listed []mcp.Resource
	cursor := mcp.Cursor("")
	for page := 0; page < maxGuidePages && len(listed) < maxGuideDocs; page++ {
		pctx, cancel := context.WithTimeout(ctx, c.timing.ListPage)
		req := mcp.ListResourcesRequest{}
		req.Params.Cursor = cursor
		res, err := cli.ListResourcesByPage(pctx, req)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("failed to list the resources: %w", err)
		}
		for _, r := range res.Resources {
			if textual(r.MIMEType) && len(listed) < maxGuideDocs {
				listed = append(listed, r)
			}
		}
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	docs := make([]GuideDoc, 0, len(listed))
	room := maxGuideBytes
	for _, r := range listed {
		if room <= 0 {
			break
		}
		text := c.readText(ctx, cli, r.URI)
		if text == "" {
			continue
		}
		text, _ = bound(text, room)
		room -= len(text)
		docs = append(docs, GuideDoc{URI: oneLine(r.URI, 300), Name: oneLine(r.Name, 120), Text: text})
	}
	return docs, nil
}

// readText reads one resource and keeps its text blocks, cleaned; anything else, or a failure, is empty.
func (c *conn) readText(ctx context.Context, cli *client.Client, uri string) string {
	rctx, cancel := context.WithTimeout(ctx, c.timing.ListPage)
	defer cancel()
	req := mcp.ReadResourceRequest{}
	req.Params.URI = uri
	res, err := cli.ReadResource(rctx, req)
	if err != nil {
		c.logf(stacksdk.LevelWarn, "MCP resource could not be read", "problem", string(classify(err)))
		return ""
	}
	var parts []string
	for _, block := range res.Contents {
		switch v := block.(type) {
		case mcp.TextResourceContents:
			parts = append(parts, v.Text)
		case *mcp.TextResourceContents:
			parts = append(parts, v.Text)
		}
	}
	return clean(strings.Join(parts, "\n"))
}

// guideText is what the guide tool answers: the header, then each text under its name and address.
func guideText(server string, docs []GuideDoc) string {
	var b strings.Builder
	fmt.Fprintf(&b, guideHeader, server)
	for _, d := range docs {
		fmt.Fprintf(&b, "\n\n--- %s (%s) ---\n%s", d.Name, d.URI, d.Text)
	}
	return b.String()
}

// withGuidePointer adds the pointer to a tool's description when it fits; a description too long for it is left as it is.
func withGuidePointer(desc, guide string) string {
	pointer := fmt.Sprintf(guidePointer, guide)
	if len(desc)+len(pointer) > stacksdk.MaxDynamicToolDescription {
		return desc
	}
	return strings.TrimSpace(desc + pointer)
}

// guideTool is the dynamic tool that reads a server's guide.
func guideTool(server string) stacksdk.DynamicTool {
	return stacksdk.DynamicTool{
		Name: GuideToolName(server), Title: "Guide", Source: server,
		Description: fmt.Sprintf(guideDescription, server), Schema: []byte(`{"type":"object","properties":{}}`),
	}
}
