package admin

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mcp-platform/internal/proxy"
)

func TestAdminCreateAndListUpstreams(t *testing.T) {
	store := proxy.NewStore()
	mux := http.NewServeMux()
	NewServer(store, proxy.NewClient(3*time.Second), nil, nil, "").Register(mux)

	createReq := httptest.NewRequest(http.MethodPost, "/admin/upstream-mcps", bytes.NewBufferString(`{"name":"mock","providerType":"mock","namespace":"mock","baseUrl":"http://example.com/mcp","authType":"none","enabled":true}`))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	mux.ServeHTTP(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", createW.Code, createW.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/admin/upstream-mcps", nil)
	listW := httptest.NewRecorder()
	mux.ServeHTTP(listW, listReq)
	if listW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listW.Code)
	}
	if !strings.Contains(listW.Body.String(), "mock") {
		t.Fatalf("expected mock in response: %s", listW.Body.String())
	}
}
