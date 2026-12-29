package studio

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGrafanaFromEnv(t *testing.T) {
	t.Setenv("AX_STUDIO_GRAFANA", "")
	if g, err := grafanaFromEnv(); g != nil || err != nil {
		t.Fatalf("no address: got %v, %v", g, err)
	}
	if got := (*Grafana)(nil).frameSource(); got != "'none'" {
		t.Errorf("no Grafana: frame source %q, want 'none'", got)
	}

	t.Setenv("AX_STUDIO_GRAFANA", " http://mac.example:3000/grafana/ ")
	t.Setenv("AX_STUDIO_GRAFANA_TASK", "my_task-1")
	g, err := grafanaFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if g.URL != "http://mac.example:3000/grafana" || g.Machines != "ax-machines" || g.Task != "my_task-1" {
		t.Errorf("got %+v", *g)
	}
	if got := g.frameSource(); got != "http://mac.example:3000" {
		t.Errorf("frame source %q", got)
	}
}

func TestGrafanaFromEnvRefuses(t *testing.T) {
	for _, bad := range []string{
		"mac.example:3000",
		"ftp://mac.example",
		"http://",
		"http://user:pw@mac.example",
		"http://mac.example/?orgId=1",
		"http://mac.example/#x",
		"http://mac.example; script-src *",
		"http://*.example",
	} {
		t.Setenv("AX_STUDIO_GRAFANA", bad)
		if g, err := grafanaFromEnv(); err == nil {
			t.Errorf("%q: accepted as %+v", bad, *g)
		}
	}
	t.Setenv("AX_STUDIO_GRAFANA", "http://mac.example:3000")
	t.Setenv("AX_STUDIO_GRAFANA_MACHINES", "a/b?x=1")
	if _, err := grafanaFromEnv(); err == nil {
		t.Error("a dashboard UID with a slash was accepted")
	}
}

func TestFrameSourceHeader(t *testing.T) {
	for _, tc := range []struct{ addr, want string }{
		{"", "frame-src 'none';"},
		{"https://grafana.example", "frame-src https://grafana.example;"},
	} {
		t.Setenv("AX_STUDIO_GRAFANA", tc.addr)
		srv, err := NewServer(Options{Addr: "127.0.0.1:0"})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/healthz", nil))
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, tc.want) || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("AX_STUDIO_GRAFANA=%q: policy %q lacks %q", tc.addr, csp, tc.want)
		}
	}
	t.Setenv("AX_STUDIO_GRAFANA", "not an address")
	if _, err := NewServer(Options{Addr: "127.0.0.1:0"}); err == nil {
		t.Error("a bad AX_STUDIO_GRAFANA did not stop the server from starting")
	}
}
