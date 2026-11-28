//go:build e2e

package e2e

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Result struct {
	ID, Category, Profile string
	Inputs                any
	Steps                 []string
	Expected              string
	Actual                any
	Pass                  bool
	Started, Finished     time.Time
}

var resultMu sync.Mutex
var validResultID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Record saves full precision values and regenerates the summary from all result files.
func Record(dir string, result Result) error {
	resultMu.Lock()
	defer resultMu.Unlock()
	if !validResultID.MatchString(result.ID) {
		return fmt.Errorf("invalid result ID %q", result.ID)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, result.ID+".json"), result); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return err
	}
	var summary strings.Builder
	summary.WriteString("# Scenario results\n\n| ID | Category | Profile | Expected | Actual | Result |\n| --- | --- | --- | --- | --- | --- |\n")
	cell := func(s string) string {
		return strings.NewReplacer("|", "&#124;", "\n", " ", "\r", " ").Replace(s)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "-http.json") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var row Result
		if err := json.Unmarshal(data, &row); err != nil {
			return err
		}
		actual, err := json.Marshal(row.Actual)
		if err != nil {
			return err
		}
		status := "FAIL"
		if row.Pass {
			status = "PASS"
		}
		fmt.Fprintf(&summary, "| %s | %s | %s | %s | %s | %s |\n",
			cell(row.ID), cell(row.Category), cell(row.Profile), cell(row.Expected), cell(string(actual)), status)
	}
	return os.WriteFile(filepath.Join(dir, "SUMMARY.md"), []byte(summary.String()), 0o600)
}

type Capture struct {
	Method, Path      string
	Status            int
	Request, Response any
}

// CaptureHTTP accepts JSON values and abbreviates Base64 strings before saving report examples.
func CaptureHTTP(dir, id string, captures []Capture) error {
	if !validResultID.MatchString(id) {
		return fmt.Errorf("invalid capture ID %q", id)
	}
	data, err := json.Marshal(captures)
	if err != nil {
		return err
	}
	var values any
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	abbreviate(values)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return writeJSON(filepath.Join(dir, id+"-http.json"), values)
}

func abbreviate(value any) {
	switch value := value.(type) {
	case map[string]any:
		for key, item := range value {
			if text, ok := item.(string); ok && len(text) > 80 {
				if _, err := base64.StdEncoding.Strict().DecodeString(text); err == nil {
					value[key] = text[:80] + "..."
				}
			} else {
				abbreviate(item)
			}
		}
	case []any:
		for _, item := range value {
			abbreviate(item)
		}
	}
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
