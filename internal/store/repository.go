package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	tm "time"
)

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("already exists")

type Repository struct {
	DB *sql.DB
}

type Account struct {
	Profile        string
	Parameters     []byte
	PublicKey      []byte
	RelinearizeKey []byte
	Balance        []byte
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

type Transaction struct {
	ID       string
	Metadata []byte
	Total    []byte
	Created  tm.Time
}

type LinePrice struct {
	ProductID  string
	DiscountID string
}

func (r Repository) Activate(ctx context.Context, userID, profile string, params, publicKey, relinKey, balance []byte) error {
	_, err := r.DB.ExecContext(ctx, `INSERT INTO accounts(user_id, profile, parameters, public_key, relinearization_key, balance_ciphertext) VALUES($1,$2,$3,$4,$5,$6)`, userID, profile, params, publicKey, relinKey, balance)
	if err != nil {
		var pgErr interface{ SQLState() string }
		if errors.As(err, &pgErr) && pgErr.SQLState() == "23505" {
			return ErrConflict
		}
	}
	return err
}

func (r Repository) Account(ctx context.Context, userID string) (Account, error) {
	var a Account
	err := r.DB.QueryRowContext(ctx, `SELECT profile, parameters, public_key, relinearization_key, balance_ciphertext FROM accounts WHERE user_id=$1`, userID).Scan(&a.Profile, &a.Parameters, &a.PublicKey, &a.RelinearizeKey, &a.Balance)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	return a, err
}

func (r Repository) UpdateBalance(ctx context.Context, userID string, balance []byte) error {
	result, err := r.DB.ExecContext(ctx, `UPDATE accounts SET balance_ciphertext=$2 WHERE user_id=$1`, userID, balance)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func (r Repository) Topup(ctx context.Context, userID string, update func(Account) ([]byte, error)) ([]byte, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	a, err := accountForUpdate(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	result, err := update(a)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET balance_ciphertext=$2 WHERE user_id=$1`, userID, result); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r Repository) Transact(ctx context.Context, userID, productID, discountID string, update func(Account, float64, float64, float64) ([]byte, []byte, error), metadata []byte) (Transaction, []byte, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Transaction{}, nil, err
	}
	defer tx.Rollback()
	a, err := accountForUpdate(ctx, tx, userID)
	if err != nil {
		return Transaction{}, nil, err
	}
	var price float64
	if err = tx.QueryRowContext(ctx, `SELECT price FROM products WHERE product_id=$1 AND active=TRUE`, productID).Scan(&price); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Transaction{}, nil, ErrNotFound
		}
		return Transaction{}, nil, err
	}
	rate, fixed := 0.0, 0.0
	if discountID != "" {
		if err = tx.QueryRowContext(ctx, `SELECT rate, fixed_amount FROM discounts WHERE discount_id=$1 AND active=TRUE`, discountID).Scan(&rate, &fixed); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Transaction{}, nil, ErrNotFound
			}
			return Transaction{}, nil, err
		}
	}
	total, balance, err := update(a, price, rate, fixed)
	if err != nil {
		return Transaction{}, nil, err
	}
	id, err := transactionID()
	if err != nil {
		return Transaction{}, nil, err
	}
	var discount any
	if discountID != "" {
		discount = discountID
	}
	var created tm.Time
	err = tx.QueryRowContext(ctx, `INSERT INTO transactions(transaction_id,user_id,product_id,discount_id,metadata_ciphertext,total_ciphertext) VALUES($1,$2,$3,$4,$5,$6) RETURNING created_at`, id, userID, productID, discount, metadata, total).Scan(&created)
	if err != nil {
		return Transaction{}, nil, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET balance_ciphertext=$2 WHERE user_id=$1`, userID, balance); err != nil {
		return Transaction{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return Transaction{}, nil, err
	}
	return Transaction{ID: id, Metadata: metadata, Total: total, Created: created}, balance, nil
}

func (r Repository) BatchPrices(ctx context.Context, items []LinePrice) ([]float64, []float64, []float64, error) {
	prices := make([]float64, len(items))
	rates := make([]float64, len(items))
	fixed := make([]float64, len(items))
	for i, item := range items {
		if err := r.DB.QueryRowContext(ctx, `SELECT price FROM products WHERE product_id=$1 AND active=TRUE`, item.ProductID).Scan(&prices[i]); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil, nil, ErrNotFound
			}
			return nil, nil, nil, err
		}
		if item.DiscountID != "" {
			if err := r.DB.QueryRowContext(ctx, `SELECT rate,fixed_amount FROM discounts WHERE discount_id=$1 AND active=TRUE`, item.DiscountID).Scan(&rates[i], &fixed[i]); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return nil, nil, nil, ErrNotFound
				}
				return nil, nil, nil, err
			}
		}
	}
	return prices, rates, fixed, nil
}

func (r Repository) Transactions(ctx context.Context, userID string) ([]Transaction, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT transaction_id, metadata_ciphertext, total_ciphertext, created_at FROM transactions WHERE user_id=$1 ORDER BY created_at DESC, transaction_id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Transaction{}
	for rows.Next() {
		var t Transaction
		if err := rows.Scan(&t.ID, &t.Metadata, &t.Total, &t.Created); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (r Repository) Catalog(ctx context.Context) ([]Product, []Discount, error) {
	products, err := r.DB.QueryContext(ctx, `SELECT product_id,name,price,active FROM products ORDER BY product_id`)
	if err != nil {
		return nil, nil, err
	}
	defer products.Close()
	ps := []Product{}
	for products.Next() {
		var p Product
		if err := products.Scan(&p.ID, &p.Name, &p.Price, &p.Active); err != nil {
			return nil, nil, err
		}
		ps = append(ps, p)
	}
	if err := products.Err(); err != nil {
		return nil, nil, err
	}
	discounts, err := r.DB.QueryContext(ctx, `SELECT discount_id,rate,fixed_amount,active FROM discounts ORDER BY discount_id`)
	if err != nil {
		return nil, nil, err
	}
	defer discounts.Close()
	ds := []Discount{}
	for discounts.Next() {
		var d Discount
		if err := discounts.Scan(&d.ID, &d.Rate, &d.Fixed, &d.Active); err != nil {
			return nil, nil, err
		}
		ds = append(ds, d)
	}
	return ps, ds, discounts.Err()
}

func accountForUpdate(ctx context.Context, tx *sql.Tx, userID string) (Account, error) {
	var a Account
	err := tx.QueryRowContext(ctx, `SELECT profile, parameters, public_key, relinearization_key, balance_ciphertext FROM accounts WHERE user_id=$1 FOR UPDATE`, userID).Scan(&a.Profile, &a.Parameters, &a.PublicKey, &a.RelinearizeKey, &a.Balance)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	return a, err
}

func transactionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate transaction ID: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
