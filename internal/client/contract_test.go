package client

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type localSpec struct {
	Paths      map[string]map[string]any `yaml:"paths"`
	Components struct {
		Schemas map[string]struct {
			Properties map[string]any `yaml:"properties"`
		} `yaml:"schemas"`
	} `yaml:"components"`
}

func loadLocalSpec(t *testing.T) localSpec {
	t.Helper()
	raw, err := os.ReadFile("../../docs/openapi-client.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var s localSpec
	if err := yaml.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func jsonFields(typ reflect.Type) []string {
	var fields []string
	for i := range typ.NumField() {
		field := typ.Field(i)
		if field.Anonymous {
			fields = append(fields, jsonFields(field.Type)...)
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		fields = append(fields, name)
	}
	slices.Sort(fields)
	return fields
}

func TestLocalDTOsMatchOpenAPI(t *testing.T) {
	s := loadLocalSpec(t)
	for _, dto := range []any{
		HealthLocalResponse{}, AccountItem{}, AccountsResponse{}, CreateAccountRequest{}, ImportLocalResponse{},
		CiphertextPreview{}, DecryptedValue{}, ActivateLocalResponse{}, BalanceLocalResponse{},
		TopupLocalRequest{}, TopupLocalResponse{}, TransactLocalRequest{}, TransactLocalResponse{},
		TransactionItem{}, TransactionsLocalResponse{},
		BatchBillLocalItemRequest{}, BatchBillsLocalRequest{}, BatchBillSlotResult{}, BatchPaddingSlot{}, BatchBillsLocalResponse{},
	} {
		typ := reflect.TypeOf(dto)
		var documented []string
		for name := range s.Components.Schemas[typ.Name()].Properties {
			documented = append(documented, name)
		}
		slices.Sort(documented)
		if fields := jsonFields(typ); !slices.Equal(fields, documented) {
			t.Errorf("%s: fields %v, documented %v", typ.Name(), fields, documented)
		}
	}
}

func TestLocalRoutesAreDocumented(t *testing.T) {
	source, err := os.ReadFile("client.go")
	if err != nil {
		t.Fatal(err)
	}
	var registered []string
	for _, match := range regexp.MustCompile(`HandleFunc\("([A-Z]+) ([^"]+)"`).FindAllStringSubmatch(string(source), -1) {
		registered = append(registered, strings.ToLower(match[1])+" "+match[2])
	}
	var documented []string
	for path, operations := range loadLocalSpec(t).Paths {
		for method := range operations {
			documented = append(documented, method+" "+path)
		}
	}
	slices.Sort(registered)
	slices.Sort(documented)
	if !slices.Equal(registered, documented) {
		t.Errorf("registered %v\ndocumented %v", registered, documented)
	}
}
