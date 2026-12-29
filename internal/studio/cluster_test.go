package studio

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRefuseLocal(t *testing.T) {
	called := false
	h := refuseLocal(func(http.ResponseWriter, *http.Request) { called = true })
	t.Setenv("AX_STUDIO_CONTEXT", "team")
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodPost, "/", nil))
	if called || w.Code != http.StatusForbidden {
		t.Fatalf("cluster mode: called=%v code=%d, want a refusal", called, w.Code)
	}
	t.Setenv("AX_STUDIO_CONTEXT", "")
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil))
	if !called {
		t.Fatal("local mode: the action was refused")
	}
}

func TestParseMachines(t *testing.T) {
	got, err := parseMachines([]byte(`{"workers":[
	 {"nodeName":"b","labels":{"chip":"amd64"},"status":{"state":"WORKER_STATE_ACTIVE","capacity":{"cpuMillicores":"6000","memoryBytes":"100"},"allocated":{"actors":2,"cpuMillicores":"1500","memoryBytes":"40"}}},
	 {"nodeName":"a","status":{"state":"WORKER_STATE_UNAVAILABLE","capacity":{"cpuMillicores":"2000"}}}]}`))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	if got[0].Name != "a" || got[0].Ready || got[0].CPUTotal != 0 {
		t.Errorf("unavailable machine: %+v", got[0])
	}
	if want := (Machine{"b", "amd64", true, 2, 1500, 6000, 40, 100}); got[1] != want {
		t.Errorf("got %+v, want %+v", got[1], want)
	}
}

func TestParsePlacements(t *testing.T) {
	got, err := parsePlacements([]byte(`{"actors":[
	 {"metadata":{"name":"run"},"status":{"assignedNode":"a","workerAssignment":{"nodeName":"a"}}},
	 {"metadata":{"name":"paused"},"status":{"assignedNode":"b"}},
	 {"metadata":{"name":"suspended"},"status":{},"workerSelector":{"matchLabels":{"machine":"c"}}},
	 {"metadata":{"name":"stored"},"status":{}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]Placement{"run": {"a", true}, "paused": {"b", false}, "suspended": {"c", false}, "stored": {}} {
		if got[name] != want {
			t.Errorf("%s: got %+v, want %+v", name, got[name], want)
		}
	}
}
