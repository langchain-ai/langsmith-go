package toolgateway

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDataKeepsEveryItem(t *testing.T) {
	resource := &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: "file:///a.json", Text: `{"id": 1}`}}
	for _, tc := range []struct {
		name    string
		content []mcp.Content
		want    string
	}{
		{"nothing", nil, `null`},
		{"embedded text", []mcp.Content{resource}, `{"id": 1}`},
		{"text and embedded text", []mcp.Content{&mcp.TextContent{Text: "done"}, resource}, `["done",{"id":1}]`},
		{"empty embedded text", []mcp.Content{&mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: "file:///empty"}}}, `""`},
		{"image", []mcp.Content{&mcp.ImageContent{MIMEType: "image/png", Data: []byte("x")}}, `{"type":"image","mimeType":"image/png","data":"eA=="}`},
	} {
		got, err := Data(&mcp.CallToolResult{Content: tc.content})
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: data = %s, %v; want %s", tc.name, got, err, tc.want)
		}
	}
}
