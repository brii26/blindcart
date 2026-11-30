package wire

import (
	"encoding/base64"
	"errors"
	"strings"
)

// EncodeB64 encodes bytes using canonical standard Base64 with padding.
func EncodeB64(b []byte) string {
	return base64.StdEncoding.EncodeToString(b)
}

// DecodeB64Strict decodes canonical standard Base64 without line breaks.
func DecodeB64Strict(value string) ([]byte, error) {
	if value == "" {
		return nil, errors.New("empty base64 string")
	}
	// Encoding.Strict still accepts CR and LF.
	if strings.ContainsAny(value, "\r\n") {
		return nil, errors.New("base64 contains a line break")
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil {
		return nil, err
	}
	if EncodeB64(decoded) != value {
		return nil, errors.New("non-canonical base64")
	}
	return decoded, nil
}
