package wire

import (
	"regexp"
	"time"
)

const (
	APIPrefix     = "/api/v1"
	FormatVersion = 1
	StatusActive  = "ACTIVE"
)

var userIDPattern = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

func ValidUserID(id string) bool {
	return userIDPattern.MatchString(id)
}

type ActivateRequest struct {
	FormatVersion int    `json:"format_version"`
	UserID        string `json:"user_id"`
	Params        string `json:"params"`
	PublicKey     string `json:"public_key"`
	RelinKey      string `json:"relin_key"`
	Balance       string `json:"balance"`
}

type ActivateResponse struct {
	UserID  string `json:"user_id"`
	Status  string `json:"status"`
	Balance string `json:"balance"`
}

type BalanceResponse struct {
	UserID  string `json:"user_id"`
	Balance string `json:"balance"`
}

type TopupRequest struct {
	UserID string `json:"user_id"`
	Amount string `json:"amount"`
}

type TransactRequest struct {
	UserID       string `json:"user_id"`
	ProductCode  string `json:"product_code"`
	DiscountCode string `json:"discount_code"`
	Quantity     string `json:"quantity"`
	Metadata     string `json:"metadata"`
}

type TransactResponse struct {
	TransactionID string `json:"transaction_id"`
	Bill          string `json:"bill"`
	Balance       string `json:"balance"`
}

type BatchBillItem struct {
	ProductCode  string `json:"product_code"`
	DiscountCode string `json:"discount_code"`
}

type BatchBillsRequest struct {
	UserID     string          `json:"user_id"`
	Items      []BatchBillItem `json:"items"`
	Quantities string          `json:"quantities"`
}

type BatchBillsResponse struct {
	UserID string `json:"user_id"`
	N      int    `json:"n"`
	Bills  string `json:"bills"`
}

type Transaction struct {
	TransactionID string    `json:"transaction_id"`
	CreatedAt     time.Time `json:"created_at"`
	Metadata      string    `json:"metadata"`
	Bill          string    `json:"bill"`
}

type TransactionsResponse struct {
	UserID       string        `json:"user_id"`
	Transactions []Transaction `json:"transactions"`
}

type Product struct {
	ID    int     `json:"id"`
	Code  string  `json:"code"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

type Discount struct {
	ID      int     `json:"id"`
	Code    string  `json:"code"`
	Name    string  `json:"name"`
	Percent float64 `json:"percent"`
	Fixed   float64 `json:"fixed"`
}

type CatalogResponse struct {
	Products  []Product  `json:"products"`
	Discounts []Discount `json:"discounts"`
}

type HealthResponse struct {
	Status string `json:"status"`
}
