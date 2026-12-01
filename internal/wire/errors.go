package wire

import "net/http"

type ErrorCode string

const (
	CodeInvalidJSON              ErrorCode = "INVALID_JSON"
	CodeInvalidField             ErrorCode = "INVALID_FIELD"
	CodeInvalidBase64            ErrorCode = "INVALID_BASE64"
	CodeInvalidCiphertext        ErrorCode = "INVALID_CIPHERTEXT"
	CodeInvalidKey               ErrorCode = "INVALID_KEY"
	CodeUnsupportedParams        ErrorCode = "UNSUPPORTED_PARAMS"
	CodeUnsupportedFormatVersion ErrorCode = "UNSUPPORTED_FORMAT_VERSION"
	CodeUnknownProduct           ErrorCode = "UNKNOWN_PRODUCT"
	CodeUnknownDiscount          ErrorCode = "UNKNOWN_DISCOUNT"
	CodeAccountNotFound          ErrorCode = "ACCOUNT_NOT_FOUND"
	CodeAccountExists            ErrorCode = "ACCOUNT_EXISTS"
	CodeBatchTooLarge            ErrorCode = "BATCH_TOO_LARGE"
	CodePayloadTooLarge          ErrorCode = "PAYLOAD_TOO_LARGE"
	CodeInternal                 ErrorCode = "INTERNAL"
)

var errorStatus = map[ErrorCode]int{
	CodeInvalidJSON:              http.StatusBadRequest,
	CodeInvalidField:             http.StatusBadRequest,
	CodeInvalidBase64:            http.StatusBadRequest,
	CodeInvalidCiphertext:        http.StatusBadRequest,
	CodeInvalidKey:               http.StatusBadRequest,
	CodeUnsupportedParams:        http.StatusBadRequest,
	CodeUnsupportedFormatVersion: http.StatusBadRequest,
	CodeUnknownProduct:           http.StatusBadRequest,
	CodeUnknownDiscount:          http.StatusBadRequest,
	CodeAccountNotFound:          http.StatusNotFound,
	CodeAccountExists:            http.StatusConflict,
	CodeBatchTooLarge:            http.StatusBadRequest,
	CodePayloadTooLarge:          http.StatusRequestEntityTooLarge,
	CodeInternal:                 http.StatusInternalServerError,
}

// Status returns the HTTP status of the code, or 500 for an unknown code.
func (c ErrorCode) Status() int {
	if s, ok := errorStatus[c]; ok {
		return s
	}
	return http.StatusInternalServerError
}

type ErrorBody struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}
