package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/brii26/blindcart/internal/wire"
)

func TestU10InactiveAccount(t *testing.T) {
	const userID = "ghost"
	const payload = "AAAA"

	requests := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, wire.APIPrefix + "/balance/" + userID, nil},
		{http.MethodPost, wire.APIPrefix + "/topup", wire.TopupRequest{UserID: userID, Amount: payload}},
		{http.MethodPost, wire.APIPrefix + "/transact", wire.TransactRequest{
			UserID: userID, ProductCode: "P001", DiscountCode: "", Quantity: payload, Metadata: payload,
		}},
		{http.MethodGet, wire.APIPrefix + "/transactions/" + userID, nil},
	}

	result := Result{
		ID: "U10", Category: "Inactive account", Profile: "P1", Started: time.Now(),
		Inputs: map[string]any{"user_id": userID},
		Steps: []string{
			"Snapshot the database", "CheckBalance", "Topup", "Transact", "GetTransact",
			"Compare database snapshots",
		},
		Expected: "Every service returns 404 ACCOUNT_NOT_FOUND and the database stays identical",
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
	before, err := SnapshotDB(env.DBPath)
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	captures := []Capture{}
	observed := []string{}
	for _, request := range requests {
		var body io.Reader
		if request.body != nil {
			data, err := json.Marshal(request.body)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.NewReader(data)
		}
		req, err := http.NewRequest(request.method, env.ServerURL+request.path, body)
		if err != nil {
			t.Fatal(err)
		}
		if request.body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var response wire.ErrorResponse
		err = json.NewDecoder(res.Body).Decode(&response)
		_ = res.Body.Close()
		if err != nil {
			t.Fatalf("%s %s: status %d without a JSON error: %v", request.method, request.path, res.StatusCode, err)
		}
		if res.StatusCode != http.StatusNotFound || response.Error.Code != wire.CodeAccountNotFound {
			t.Errorf("%s %s = %d %s, want 404 %s", request.method, request.path,
				res.StatusCode, response.Error.Code, wire.CodeAccountNotFound)
		}
		observed = append(observed, request.method+" "+request.path+": "+res.Status+" "+string(response.Error.Code))
		captures = append(captures, Capture{
			Method: request.method, Path: request.path, Status: res.StatusCode,
			Request: request.body, Response: response,
		})
	}

	after, err := SnapshotDB(env.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Error("database changed after requests for an inactive account")
	}
	result.Actual = map[string]any{"responses": observed, "database_unchanged": before == after}
	if err := CaptureHTTP(dir, result.ID, captures); err != nil {
		t.Fatal(err)
	}
}
