package client

import (
	"encoding/json"
	"time"

	"github.com/brii26/blindcart/internal/keystore"
)

type HealthLocalResponse struct {
	Status          string   `json:"status"`
	ServerURL       string   `json:"server_url"`
	ServerReachable bool     `json:"server_reachable"`
	Profiles        []string `json:"profiles"`
	DefaultProfile  string   `json:"default_profile"`
}

type AccountItem struct {
	keystore.Account
	Path string `json:"path"`
}

type AccountsResponse struct {
	KeysDir  string        `json:"keys_dir"`
	Accounts []AccountItem `json:"accounts"`
}

type CreateAccountRequest struct {
	UserID  string `json:"user_id"`
	Profile string `json:"profile"`
}

type ActivateLocalResponse struct {
	UserID      string         `json:"user_id"`
	Status      string         `json:"status"`
	Balance     DecryptedValue `json:"balance"`
	RequestJSON any            `json:"request_json"`
}

type BalanceLocalResponse struct {
	UserID  string         `json:"user_id"`
	Balance DecryptedValue `json:"balance"`
}

type TopupLocalRequest struct {
	Amount json.Number `json:"amount"`
}

type TopupLocalResponse struct {
	UserID      string         `json:"user_id"`
	Balance     DecryptedValue `json:"balance"`
	RequestJSON any            `json:"request_json"`
}

type TransactLocalRequest struct {
	ProductCode  string      `json:"product_code"`
	DiscountCode *string     `json:"discount_code"`
	Quantity     json.Number `json:"quantity"`
}

type TransactLocalResponse struct {
	TransactionID    string         `json:"transaction_id"`
	ProductCode      string         `json:"product_code"`
	DiscountCode     string         `json:"discount_code"`
	Quantity         int            `json:"quantity"`
	Bill             DecryptedValue `json:"bill"`
	Balance          DecryptedValue `json:"balance"`
	ReferenceBill    float64        `json:"reference_bill"`
	ReferenceDisplay string         `json:"reference_display"`
	AbsError         float64        `json:"abs_error"`
	RequestJSON      any            `json:"request_json"`
}

type TransactionItem struct {
	TransactionID   string            `json:"transaction_id"`
	CreatedAt       time.Time         `json:"created_at"`
	ProductID       int               `json:"product_id"`
	ProductIDRaw    string            `json:"product_id_raw"`
	ProductIDValid  bool              `json:"product_id_valid"`
	ProductCode     string            `json:"product_code"`
	ProductName     string            `json:"product_name"`
	Quantity        int               `json:"quantity"`
	QuantityRaw     string            `json:"quantity_raw"`
	QuantityValid   bool              `json:"quantity_valid"`
	DiscountID      int               `json:"discount_id"`
	DiscountIDRaw   string            `json:"discount_id_raw"`
	DiscountIDValid bool              `json:"discount_id_valid"`
	DiscountCode    string            `json:"discount_code"`
	DiscountName    string            `json:"discount_name"`
	MetadataRaw     []string          `json:"metadata_raw"`
	MetadataPreview CiphertextPreview `json:"metadata_preview"`
	Bill            DecryptedValue    `json:"bill"`
}

type TransactionsLocalResponse struct {
	UserID       string            `json:"user_id"`
	Transactions []TransactionItem `json:"transactions"`
}

type ImportLocalResponse struct {
	Account AccountItem `json:"account"`
}

type BatchBillLocalItemRequest struct {
	ProductCode  string      `json:"product_code"`
	DiscountCode *string     `json:"discount_code"`
	Quantity     json.Number `json:"quantity"`
}

type BatchBillsLocalRequest struct {
	Items []BatchBillLocalItemRequest `json:"items"`
}

type BatchBillSlotResult struct {
	Slot             int     `json:"slot"`
	ProductCode      string  `json:"product_code"`
	ProductName      string  `json:"product_name"`
	DiscountCode     string  `json:"discount_code"`
	DiscountName     string  `json:"discount_name"`
	Quantity         int     `json:"quantity"`
	BillRaw          string  `json:"bill_raw"`
	BillDisplay      string  `json:"bill_display"`
	ReferenceBill    float64 `json:"reference_bill"`
	ReferenceDisplay string  `json:"reference_display"`
	AbsError         float64 `json:"abs_error"`
}

type BatchPaddingSlot struct {
	Slot         int    `json:"slot"`
	DecryptedRaw string `json:"decrypted_raw"`
}

type BatchBillsLocalResponse struct {
	UserID               string                `json:"user_id"`
	N                    int                   `json:"n"`
	QuantitiesCiphertext CiphertextPreview     `json:"quantities_ciphertext"`
	BillsCiphertext      CiphertextPreview     `json:"bills_ciphertext"`
	Slots                []BatchBillSlotResult `json:"slots"`
	PaddingSlots         []BatchPaddingSlot    `json:"padding_slots"`
	RequestJSON          any                   `json:"request_json"`
}
