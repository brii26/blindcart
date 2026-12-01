package server

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/brii26/blindcart/internal/wire"
)

const (
	activateBodyLimit = 64 << 20
	defaultBodyLimit  = 16 << 20
)

var errInvalidJSON = errors.New("expected one JSON object")

func readJSON(w http.ResponseWriter, r *http.Request, dst any, required func() bool) bool {
	const tooLarge = "The request body exceeds the limit."
	limit := int64(defaultBodyLimit)
	if r.URL.Path == wire.APIPrefix+"/activate" {
		limit = activateBodyLimit
	}
	if r.ContentLength > limit {
		writeError(w, http.StatusRequestEntityTooLarge, wire.CodePayloadTooLarge, tooLarge)
		return false
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusBadRequest, wire.CodeInvalidJSON, "Content-Type must be application/json.")
		return false
	}

	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := decodeStrict(r, dst); err != nil {
		var sizeError *http.MaxBytesError
		if !errors.As(err, &sizeError) {
			// A malformed prefix can stop the decoder before it reaches the limit.
			_, err = io.Copy(io.Discard, r.Body)
		}
		if errors.As(err, &sizeError) {
			writeError(w, http.StatusRequestEntityTooLarge, wire.CodePayloadTooLarge, tooLarge)
			return false
		}
		writeError(w, http.StatusBadRequest, wire.CodeInvalidJSON, "Malformed JSON, unknown or missing field, or wrong type.")
		return false
	}
	if !required() {
		writeError(w, http.StatusBadRequest, wire.CodeInvalidJSON, "Malformed JSON, unknown or missing field, or wrong type.")
		return false
	}
	return true
}

func decodeStrict(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	// Decode through an interface so a top-level null clears it.
	if err := decoder.Decode(&dst); err != nil {
		return err
	}
	if dst == nil {
		return errInvalidJSON
	}
	// Token distinguishes EOF from trailing data without decoding another value.
	_, err := decoder.Token()
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errInvalidJSON
	}
	return err
}

func writeError(w http.ResponseWriter, status int, code wire.ErrorCode, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(wire.ErrorResponse{Error: wire.ErrorBody{Code: code, Message: msg}})
}

func writeCryptoError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidCiphertext):
		writeError(w, http.StatusBadRequest, wire.CodeInvalidCiphertext, "A ciphertext cannot be loaded or has the wrong level or scale.")
	case errors.Is(err, ErrInvalidKey):
		writeError(w, http.StatusBadRequest, wire.CodeInvalidKey, "Public keys cannot be loaded or do not match the parameters.")
	case errors.Is(err, ErrUnsupportedParams):
		writeError(w, http.StatusBadRequest, wire.CodeUnsupportedParams, "The parameters are not an allowed profile.")
	case errors.Is(err, ErrBatchTooLarge):
		writeError(w, http.StatusBadRequest, wire.CodeBatchTooLarge, "The batch exceeds the configured item or slot capacity.")
	default:
		writeInternalError(w)
	}
}

func writeInternalError(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, wire.CodeInternal, "Unexpected server error.")
}
