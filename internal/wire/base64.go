package wire

import (
	"encoding/base64"
	"errors"
	"strings"
)

// DecodeB64Strict decodes canonical standard Base64 without line breaks.
func DecodeB64Strict(value string) ([]byte, error) {
	// Encoding.Strict still accepts CR and LF.
	if strings.ContainsAny(value, "\r\n") {
		return nil, errors.New("base64 contains a line break")
	}
	return base64.StdEncoding.Strict().DecodeString(value)
}
