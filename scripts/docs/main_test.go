package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/brii26/blindcart/internal/wire"
)

func TestBuildProducesEveryLinkedFile(t *testing.T) {
	out := t.TempDir()
	if err := build("../..", out); err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`(?:href=|url: )['"]([^'"#:]+\.(?:html|css|yaml))['"]`)
	for _, page := range []string{"index.html", "api.html"} {
		data, err := os.ReadFile(filepath.Join(out, page))
		if err != nil {
			t.Fatal(err)
		}
		matches := links.FindAllStringSubmatch(string(data), -1)
		if len(matches) == 0 {
			t.Fatalf("%s: no local links found", page)
		}
		for _, match := range matches {
			if _, err := os.Stat(filepath.Join(out, match[1])); err != nil {
				t.Errorf("%s links to %s, which is not built", page, match[1])
			}
		}
	}
}

func TestIntroductionListsEveryErrorCode(t *testing.T) {
	data, err := os.ReadFile("../../docs/site/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []wire.ErrorCode{
		wire.CodeInvalidJSON, wire.CodeInvalidField, wire.CodeInvalidBase64, wire.CodeInvalidCiphertext,
		wire.CodeInvalidKey, wire.CodeUnsupportedParams, wire.CodeUnsupportedFormatVersion,
		wire.CodeUnknownProduct, wire.CodeUnknownDiscount, wire.CodeBatchTooLarge,
		wire.CodeAccountNotFound, wire.CodeAccountExists, wire.CodePayloadTooLarge, wire.CodeInternal,
	} {
		if !strings.Contains(string(data), "<code>"+string(code)+"</code>") {
			t.Errorf("introduction does not list %s", code)
		}
	}
}
