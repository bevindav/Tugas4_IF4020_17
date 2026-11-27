package api

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	tm "time"

	crypt "tugas4-if4020-17/internal/crypto"
	"tugas4-if4020-17/internal/store"
)

type Handler struct {
	store          store.Repository
	defaultProfile string
}

var errCiphertext = errors.New("invalid ciphertext operation")

func NewRouter(db *sql.DB, defaultProfile string) http.Handler {
	h := Handler{store: store.Repository{DB: db}, defaultProfile: defaultProfile}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/users", h.activate)
	mux.HandleFunc("GET /api/v1/users/{userID}/balance", h.balance)
	mux.HandleFunc("POST /api/v1/users/{userID}/topups", h.topup)
	mux.HandleFunc("POST /api/v1/users/{userID}/transactions", h.transact)
	mux.HandleFunc("POST /api/v1/users/{userID}/quotes/batch", h.quoteBatch)
	mux.HandleFunc("GET /api/v1/users/{userID}/transactions", h.transactions)
	mux.HandleFunc("GET /api/v1/catalog", h.catalog)
	mux.HandleFunc("GET /api/v1/profiles", h.profiles)
	return mux
}

func (h Handler) profiles(w http.ResponseWriter, _ *http.Request) {
	response := ProfilesResponse{Library: "Lattigo", Version: "v5.0.7", Profiles: []Profile{}}
	for _, name := range crypt.ProfileNames() {
		params, err := crypt.Parameters(name)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "could not load CKKS profile")
			return
		}
		data, err := params.MarshalBinary()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "could not serialize CKKS profile")
			return
		}
		response.Profiles = append(response.Profiles, Profile{Name: name, Parameters: base64.StdEncoding.EncodeToString(data), LogN: params.LogN(), LogDefaultScale: params.LogDefaultScale(), MaxSlots: params.MaxSlots()})
	}
	writeJSON(w, http.StatusOK, response)
}

func (h Handler) activate(w http.ResponseWriter, r *http.Request) {
	var request ActivateRequest
	if !decodeJSON(w, r, &request) || !validID(request.UserID) {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON or user_id")
		return
	}
	if request.Profile == "" {
		request.Profile = h.defaultProfile
	}
	params, err := decodeBase64(request.Parameters)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_parameters", "parameters must be standard Base64")
		return
	}
	publicKey, err := decodeBase64(request.PublicKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_public_key", "public_key must be standard Base64")
		return
	}
	relinKey, err := decodeBase64(request.RelinearizeKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_relinearization_key", "relinearization_key must be standard Base64")
		return
	}
	balance, err := decodeBase64(request.Balance)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ciphertext", "balance_ciphertext must be standard Base64")
		return
	}
	account, err := crypt.LoadAccount(request.Profile, params, publicKey, relinKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_crypto_context", err.Error())
		return
	}
	if _, err = crypt.ValidateCiphertext(account.Parameters, balance); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ciphertext", err.Error())
		return
	}
	if err = h.store.Activate(r.Context(), request.UserID, request.Profile, params, publicKey, relinKey, balance); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "account_exists", "user_id is already active")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "could not activate account")
		return
	}
	writeJSON(w, http.StatusCreated, CiphertextResponse{UserID: request.UserID, Ciphertext: request.Balance})
}

func (h Handler) quoteBatch(w http.ResponseWriter, r *http.Request) {
	var request BatchQuoteRequest
	if !decodeJSON(w, r, &request) || len(request.Items) == 0 || len(request.Items) > 8 {
		writeError(w, http.StatusBadRequest, "invalid_request", "items must contain one to eight entries")
		return
	}
	prices := make([]store.LinePrice, len(request.Items))
	for i, item := range request.Items {
		if !validID(item.ProductID) || (item.DiscountID != "" && !validID(item.DiscountID)) {
			writeError(w, http.StatusBadRequest, "invalid_request", "invalid product_id or discount_id")
			return
		}
		prices[i] = store.LinePrice{ProductID: item.ProductID, DiscountID: item.DiscountID}
	}
	quantity, err := decodeBase64(request.Quantities)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ciphertext", "quantities_ciphertext must be standard Base64")
		return
	}
	a, err := h.store.Account(r.Context(), r.PathValue("userID"))
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	unitPrices, rates, fixed, err := h.store.BatchPrices(r.Context(), prices)
	if err != nil {
		h.writeOperationError(w, err)
		return
	}
	account, err := accountFromRow(a)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not load account keys")
		return
	}
	total, err := crypt.EvaluateBatch(account, quantity, unitPrices, rates, fixed)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ciphertext", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, BatchQuoteResponse{Total: base64.StdEncoding.EncodeToString(total), Count: len(request.Items)})
}

func (h Handler) balance(w http.ResponseWriter, r *http.Request) {
	a, err := h.store.Account(r.Context(), r.PathValue("userID"))
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, CiphertextResponse{UserID: r.PathValue("userID"), Ciphertext: base64.StdEncoding.EncodeToString(a.Balance)})
}

func (h Handler) topup(w http.ResponseWriter, r *http.Request) {
	var request TopupRequest
	if !decodeJSON(w, r, &request) {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON")
		return
	}
	amount, err := decodeBase64(request.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ciphertext", "amount_ciphertext must be standard Base64")
		return
	}
	result, err := h.store.Topup(r.Context(), r.PathValue("userID"), func(row store.Account) ([]byte, error) {
		account, err := accountFromRow(row)
		if err != nil {
			return nil, err
		}
		result, err := crypt.EvaluateTopup(account, row.Balance, amount)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", errCiphertext, err)
		}
		return result, nil
	})
	if err != nil {
		h.writeOperationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, CiphertextResponse{UserID: r.PathValue("userID"), Ciphertext: base64.StdEncoding.EncodeToString(result)})
}

func (h Handler) transact(w http.ResponseWriter, r *http.Request) {
	var request TransactRequest
	if !decodeJSON(w, r, &request) || !validID(request.ProductID) || (request.DiscountID != "" && !validID(request.DiscountID)) {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON, product_id, or discount_id")
		return
	}
	quantity, err := decodeBase64(request.Quantity)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ciphertext", "quantity_ciphertext must be standard Base64")
		return
	}
	metadata, err := decodeBase64(request.Metadata)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_ciphertext", "metadata_ciphertext must be standard Base64")
		return
	}
	item, balance, err := h.store.Transact(r.Context(), r.PathValue("userID"), request.ProductID, request.DiscountID, func(row store.Account, price, rate, fixed float64) ([]byte, []byte, error) {
		account, err := accountFromRow(row)
		if err != nil {
			return nil, nil, err
		}
		total, balance, err := crypt.EvaluateTransaction(account, row.Balance, quantity, metadata, price, rate, fixed)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %v", errCiphertext, err)
		}
		return total, balance, nil
	}, metadata)
	if err != nil {
		h.writeOperationError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, TransactResponse{TransactionID: item.ID, Total: base64.StdEncoding.EncodeToString(item.Total), Balance: base64.StdEncoding.EncodeToString(balance)})
}

func (h Handler) transactions(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	if _, err := h.store.Account(r.Context(), userID); err != nil {
		h.writeStoreError(w, err)
		return
	}
	items, err := h.store.Transactions(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not read transactions")
		return
	}
	response := TransactionsResponse{UserID: userID, Transactions: make([]Transaction, 0, len(items))}
	for _, item := range items {
		response.Transactions = append(response.Transactions, Transaction{TransactionID: item.ID, Metadata: base64.StdEncoding.EncodeToString(item.Metadata), Total: base64.StdEncoding.EncodeToString(item.Total), CreatedAt: item.Created.UTC().Format(tm.RFC3339Nano)})
	}
	writeJSON(w, http.StatusOK, response)
}

func (h Handler) catalog(w http.ResponseWriter, r *http.Request) {
	products, discounts, err := h.store.Catalog(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not read catalog")
		return
	}
	response := CatalogResponse{Products: make([]Product, 0, len(products)), Discounts: make([]Discount, 0, len(discounts))}
	for _, item := range products {
		response.Products = append(response.Products, Product{ID: item.ID, Name: item.Name, Price: item.Price, Active: item.Active})
	}
	for _, item := range discounts {
		response.Discounts = append(response.Discounts, Discount{ID: item.ID, Rate: item.Rate, Fixed: item.Fixed, Active: item.Active})
	}
	writeJSON(w, http.StatusOK, response)
}

func accountFromRow(row store.Account) (*crypt.Account, error) {
	return crypt.LoadAccount(row.Profile, row.Parameters, row.PublicKey, row.RelinearizeKey)
}

func (h Handler) writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "account not found")
		return
	}
	writeError(w, http.StatusInternalServerError, "internal_error", "database operation failed")
}

func (h Handler) writeOperationError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "account, product, or discount not found")
		return
	}
	if errors.Is(err, errCiphertext) {
		writeError(w, http.StatusBadRequest, "invalid_ciphertext", err.Error())
		return
	}
	writeError(w, http.StatusInternalServerError, "internal_error", "operation failed")
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return false
	}
	return errors.Is(decoder.Decode(new(any)), io.EOF)
}

func decodeBase64(value string) ([]byte, error) {
	if value == "" {
		return nil, errors.New("empty Base64 value")
	}
	return base64.StdEncoding.Strict().DecodeString(value)
}

func validID(value string) bool {
	return value != "" && len(value) <= 128 && strings.TrimSpace(value) == value
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
