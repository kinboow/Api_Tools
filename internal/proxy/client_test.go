package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mcp-platform/internal/model"
	"mcp-platform/pkg/mcpproto"
)

func TestClientListToolsFromSSEUpstream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Tool-Range"); got != "demo" {
			t.Fatalf("expected Tool-Range demo, got %s", got)
		}
		if r.Header.Get("X-API-Key") != "k1" {
			t.Fatalf("expected X-API-Key k1")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message\n"))
		_, _ = w.Write([]byte("data: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"tools\":[{\"name\":\"echo\",\"description\":\"Echo\"}]}}\n\n"))
	}))
	defer server.Close()

	client := NewClient(3 * time.Second)
	tools, err := client.ListTools(context.Background(), model.UpstreamMCP{BaseURL: server.URL, AuthType: model.AuthAPIKey, APIKey: "k1", ToolRange: "demo"})
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("unexpected tools: %+v", tools)
	}
}

func TestPublishToolsUsesNamespacePrefix(t *testing.T) {
	items := PublishTools(model.UpstreamMCP{ID: "up1", Namespace: "qianchuan"}, []mcpproto.Tool{{Name: "echo"}})
	if len(items) != 1 || items[0].Name != "qianchuan_echo" || items[0].OriginToolName != "echo" {
		t.Fatalf("unexpected published tools: %+v", items)
	}
}
