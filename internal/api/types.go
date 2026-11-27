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
	UserID        string        `json:"user_id"`
	Transactions []Transaction `json:"transactions"`
}
