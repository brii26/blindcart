package wire

import (
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type spec struct {
	Paths map[string]map[string]struct {
		Responses map[string]struct {
			Content map[string]struct {
				Examples map[string]any `yaml:"examples"`
			} `yaml:"content"`
		} `yaml:"responses"`
	} `yaml:"paths"`
	Components struct {
		Schemas map[string]struct {
			Required   []string       `yaml:"required"`
			Properties map[string]any `yaml:"properties"`
			Enum       []ErrorCode    `yaml:"enum"`
		} `yaml:"schemas"`
	} `yaml:"components"`
}

func loadSpec(t *testing.T) spec {
	t.Helper()
	raw, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var s spec
	if err := yaml.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDTOsMatchOpenAPI(t *testing.T) {
	s := loadSpec(t)
	for _, dto := range []any{
		ActivateRequest{}, ActivateResponse{}, BalanceResponse{}, TopupRequest{}, TransactRequest{},
		TransactResponse{}, BatchBillItem{}, BatchBillsRequest{}, BatchBillsResponse{}, Transaction{}, TransactionsResponse{}, Product{}, Discount{},
		CatalogResponse{}, HealthResponse{}, ErrorBody{}, ErrorResponse{},
	} {
		typ := reflect.TypeOf(dto)
		var fields []string
		for i := range typ.NumField() {
			name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
			fields = append(fields, name)
		}
		slices.Sort(fields)

		schema, ok := s.Components.Schemas[typ.Name()]
		if !ok {
			t.Errorf("%s: no schema", typ.Name())
			continue
		}
		var props []string
		for name := range schema.Properties {
			props = append(props, name)
		}
		slices.Sort(props)
		required := slices.Sorted(slices.Values(schema.Required))

		if !slices.Equal(fields, props) || !slices.Equal(fields, required) {
			t.Errorf("%s: fields %v, properties %v, required %v", typ.Name(), fields, props, required)
		}
	}
}

func TestErrorCodesMatchOpenAPI(t *testing.T) {
	s := loadSpec(t)
	documented := slices.Sorted(slices.Values(s.Components.Schemas["ErrorCode"].Enum))
	var defined []ErrorCode
	for code := range errorStatus {
		defined = append(defined, code)
	}
	slices.Sort(defined)
	if !slices.Equal(defined, documented) {
		t.Fatalf("defined %v, documented %v", defined, documented)
	}

	for path, operations := range s.Paths {
		for method, op := range operations {
			for status, res := range op.Responses {
				for name := range res.Content["application/json"].Examples {
					if got := strconv.Itoa(ErrorCode(name).Status()); got != status {
						t.Errorf("%s %s: %s listed under %s, code maps to %s", method, path, name, status, got)
					}
				}
			}
		}
	}
}

func TestValidUserID(t *testing.T) {
	for id, want := range map[string]bool{
		"alice": true, "u_1": true, strings.Repeat("a", 32): true,
		"ab": false, strings.Repeat("a", 33): false, "Alice": false, "a b": false, "alice\n": false, "": false,
	} {
		if got := ValidUserID(id); got != want {
			t.Errorf("ValidUserID(%q) = %v, want %v", id, got, want)
		}
	}
}
