//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestU00Harness(t *testing.T) {
	result := Result{
		ID: "U00", Category: "Harness smoke", Profile: "P1", Started: time.Now(),
		Steps:    []string{"Start server and client", "Check health", "Restart both", "Compare database snapshots"},
		Expected: "Both processes return healthy before and after restart; database contents stay identical",
	}
	dir, err := filepath.Abs("../../results/scenarios")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		result.Pass = !t.Failed()
		result.Finished = time.Now()
		if err := Record(dir, result); err != nil {
			t.Error(err)
		}
	})
	env := StartEnv(t, "P1")
	first, err := SnapshotDB(env.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	captures := []Capture{}
	check := func(url string) {
		t.Helper()
		client := &http.Client{Timeout: 2 * time.Second}
		res, err := client.Get(url + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var body map[string]any
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 200 || body["status"] != "ok" {
			t.Fatalf("unhealthy %s: %d %v", url, res.StatusCode, body)
		}
		captures = append(captures, Capture{Method: "GET", Path: "/healthz", Status: res.StatusCode, Response: body})
	}
	check(env.ServerURL)
	check(env.ClientURL)
	env.RestartServer(t)
	env.RestartClient(t)
	check(env.ServerURL)
	check(env.ClientURL)
	second, err := SnapshotDB(env.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("database changed after restart")
	}
	result.Actual = map[string]any{"healthy_responses": len(captures), "snapshot": second, "unchanged": first == second}
	if err := CaptureHTTP(dir, result.ID, captures); err != nil {
		t.Fatal(err)
	}
}
