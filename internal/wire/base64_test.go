package wire

import "testing"

func TestBase64Strict(t *testing.T) {
	got, err := DecodeB64Strict("YWJj")
	if err != nil || string(got) != "abc" || EncodeB64(got) != "YWJj" {
		t.Fatalf("DecodeB64Strict(YWJj) = %q, %v", got, err)
	}
	for _, bad := range []string{"", "abc", "YWJj\n", "YW Jj", "YWJj-_", "YR=="} {
		if _, err := DecodeB64Strict(bad); err == nil {
			t.Errorf("DecodeB64Strict(%q) succeeded, want error", bad)
		}
	}
}
