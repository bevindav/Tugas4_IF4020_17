package api

type ActivateRequest struct {
	UserID         string `json:"user_id"`
	Profile        string `json:"profile"`
	Parameters     string `json:"parameters"`
	PublicKey      string `json:"public_key"`
	RelinearizeKey string `json:"relinearization_key"`
	Balance        string `json:"balance_ciphertext"`
}

type CiphertextResponse struct {
	UserID     string `json:"user_id"`
	Ciphertext string `json:"balance_ciphertext"`
}

type TopupRequest struct {
	Amount string `json:"amount_ciphertext"`
}

type TransactRequest struct {
	ProductID  string `json:"product_id"`
	DiscountID string `json:"discount_id,omitempty"`
	Quantity   string `json:"quantity_ciphertext"`
	Metadata   string `json:"metadata_ciphertext"`
}

type TransactResponse struct {
	TransactionID string `json:"transaction_id"`
	Total         string `json:"total_ciphertext"`
	Balance       string `json:"balance_ciphertext"`
}

type Transaction struct {
	TransactionID string `json:"transaction_id"`
	Metadata      string `json:"metadata_ciphertext"`
	Total         string `json:"total_ciphertext"`
	CreatedAt     string `json:"created_at"`
}

type TransactionsResponse struct {
	UserID       string        `json:"user_id"`
	Transactions []Transaction `json:"transactions"`
}

type CatalogResponse struct {
	Products  []Product  `json:"products"`
	Discounts []Discount `json:"discounts"`
}

type Product struct {
	ID     string  `json:"product_id"`
	Name   string  `json:"name"`
	Price  float64 `json:"price"`
	Active bool    `json:"active"`
}

type Discount struct {
	ID     string  `json:"discount_id"`
	Rate   float64 `json:"rate"`
	Fixed  float64 `json:"fixed_amount"`
	Active bool    `json:"active"`
}

type BatchItem struct {
	ProductID  string `json:"product_id"`
	DiscountID string `json:"discount_id,omitempty"`
}

type BatchQuoteRequest struct {
	Items      []BatchItem `json:"items"`
	Quantities string      `json:"quantities_ciphertext"`
}

type BatchQuoteResponse struct {
	Total string `json:"total_ciphertext"`
	Count int    `json:"count"`
}

type Profile struct {
	Name            string `json:"name"`
	Parameters      string `json:"parameters"`
	LogN            int    `json:"log_n"`
	LogDefaultScale int    `json:"log_default_scale"`
	MaxSlots        int    `json:"max_slots"`
}

type ProfilesResponse struct {
	Library  string    `json:"library"`
	Version  string    `json:"version"`
	Profiles []Profile `json:"profiles"`
}
