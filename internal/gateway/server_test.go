package gateway

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mcp-platform/internal/localtools"
	"mcp-platform/internal/proxy"
)

func TestGatewayToolsList(t *testing.T) {
	store := proxy.NewStore()
	localService, err := localtools.NewService("../../API文档归档/API文档归档", store, 3*time.Second)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	mux := http.NewServeMux()
	NewServer(store, localService).Register(mux)
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "\"tools\"") {
		t.Fatalf("expected tools in response: %s", w.Body.String())
	}
}
