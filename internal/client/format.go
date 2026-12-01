package client

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/brii26/blindcart/internal/wire"
)

const previewBase64Len = 64

type CiphertextPreview struct {
	Preview     string  `json:"preview"`
	B64Length   int     `json:"b64_length"`
	BinaryBytes int     `json:"binary_bytes"`
	Level       int     `json:"level"`
	LogScale    float64 `json:"log_scale"`
}

type DecryptedValue struct {
	Ciphertext   CiphertextPreview `json:"ciphertext"`
	DecryptedRaw string            `json:"decrypted_raw"`
	Display      string            `json:"display"`
	Negative     bool              `json:"negative"`
}

func BuildPreview(b64 string, binaryLen int, meta CiphertextMeta) CiphertextPreview {
	preview := b64
	if len(b64) > previewBase64Len {
		preview = b64[:previewBase64Len] + "..."
	}
	return CiphertextPreview{
		Preview:     preview,
		B64Length:   len(b64),
		BinaryBytes: binaryLen,
		Level:       meta.Level,
		LogScale:    meta.LogScale,
	}
}

func BuildDecryptedValue(x float64, preview CiphertextPreview) DecryptedValue {
	return DecryptedValue{
		Ciphertext:   preview,
		DecryptedRaw: FormatRawFloat(x),
		Display:      FormatIDR(x),
		Negative:     x < -BalanceTolerance,
	}
}

func FormatRawFloat(x float64) string {
	return strconv.FormatFloat(x, 'g', 17, 64)
}

// FormatIDR formats a float64 in Indonesian Rupiah with 2 decimal places (e.g. Rp78.000,00).
func FormatIDR(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "RpNaN"
	}
	cents := int64(math.Round(math.Abs(x) * 100))
	if cents == 0 {
		return "Rp0,00"
	}
	whole := cents / 100
	frac := cents % 100

	wholeStr := formatGroupedInt(whole)
	prefix := "Rp"
	if x < 0 {
		prefix = "-Rp"
	}
	return fmt.Sprintf("%s%s,%02d", prefix, wholeStr, frac)
}

func formatGroupedInt(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// AbbreviateRequestJSON clones a JSON-serializable struct into generic values with long Base64 fields shortened.
func AbbreviateRequestJSON(v any) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	abbreviateValue(out)
	return out, nil
}

func abbreviateValue(v any) {
	switch val := v.(type) {
	case map[string]any:
		for k, item := range val {
			if s, ok := item.(string); ok && len(s) > previewBase64Len {
				if _, err := wire.DecodeB64Strict(s); err == nil {
					val[k] = s[:previewBase64Len] + "..."
				}
			} else {
				abbreviateValue(item)
			}
		}
	case []any:
		for _, item := range val {
			abbreviateValue(item)
		}
	}
}
