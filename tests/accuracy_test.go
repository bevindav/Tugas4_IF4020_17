package tests

import (
	"encoding/csv"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"tugas4-if4020-17/internal/api"
)

type operation struct {
	topup    string
	product  string
	qty      int
	discount string
}

var sequences = [][]operation{
	{{topup: "500000"}, {product: "demo-12500", qty: 2}, {product: "coffee-250g", qty: 1, discount: "HEMAT10"}, {product: "demo-12500", qty: 2, discount: "DEMO10-500"}},
	{{topup: "250000.5"}, {product: "mug-ceramic", qty: 3}, {product: "tea-green-50", qty: 2, discount: "POTONGAN3000"}, {product: "keyboard-mech", qty: 1, discount: "HEMAT15-3000"}},
	{{topup: "1000000"}, {product: "headphones", qty: 1}, {product: "mouse-wireless", qty: 2, discount: "HEMAT20"}, {product: "backpack", qty: 1, discount: "HEMAT10-1000"}},
	{{topup: "75000.25"}, {product: "pen-gel", qty: 5}, {product: "notebook-a5", qty: 4, discount: "FLASH25"}, {product: "usb-cable", qty: 3, discount: "POTONGAN1000"}},
	{{topup: "1500000"}, {product: "webcam", qty: 2}, {product: "power-bank", qty: 1, discount: "HEMAT15"}, {product: "microphone-usb", qty: 1, discount: "HEMAT15-3000"}},
}

func TestAccuracySequences(t *testing.T) {
	e := setup(t, "AKURASI", fmt.Sprintf("%d rangkaian berurutan x %d operasi (1 topup, 1 transaksi tanpa diskon, 2 transaksi dengan diskon) = %d perubahan saldo pada satu akun", len(sequences), len(sequences[0]), len(sequences)*len(sequences[0])), "Setiap perubahan saldo dan tagihan berada dalam toleransi terhadap acuan big.Rat")
	a := e.newAccount("akurasi")
	e.activate(a)
	rows := [][]string{{"profile", "sequence", "op", "operation", "value", "expected", "raw_decrypted", "abs_error", "rel_error", "within_tolerance"}}
	maxAbs, sumAbs, maxRel := 0.0, 0.0, 0.0
	record := func(seq, op int, name, value, raw string, want *big.Rat) {
		f, _ := strconv.ParseFloat(raw, 64)
		c, abs := measure(value, f, want)
		rows = append(rows, []string{profile, strconv.Itoa(seq), strconv.Itoa(op), name, value, c.Expected, c.Raw, c.AbsErr, c.RelErr, strconv.FormatBool(abs <= moneyTolerance)})
		if value != "saldo" {
			return
		}
		sumAbs += abs
		maxAbs = max(maxAbs, abs)
		if rel, err := strconv.ParseFloat(c.RelErr, 64); err == nil {
			maxRel = max(maxRel, rel)
		}
	}

	balance := new(big.Rat)
	for i, seq := range sequences {
		for j, op := range seq {
			if op.topup != "" {
				balance = sum(balance, rat(op.topup))
				s := e.topup(a, op.topup)
				e.status(s, http.StatusOK)
				raw := e.money(s, a, "saldo", decode[api.CiphertextResponse](e, s).Ciphertext, balance)
				record(i+1, j+1, op.name(), "saldo", strconv.FormatFloat(raw, 'g', -1, 64), balance)
				continue
			}
			bill := e.bill(op.product, op.qty, op.discount)
			balance = sum(balance, neg(bill))
			s := e.transact(a, op.product, op.qty, op.discount)
			e.status(s, http.StatusCreated)
			res := decode[api.TransactResponse](e, s)
			rawBill := e.money(s, a, "tagihan", res.Total, bill)
			rawBalance := e.money(s, a, "saldo", res.Balance, balance)
			record(i+1, j+1, op.name(), "tagihan", strconv.FormatFloat(rawBill, 'g', -1, 64), bill)
			record(i+1, j+1, op.name(), "saldo", strconv.FormatFloat(rawBalance, 'g', -1, 64), balance)
		}
	}

	changes := len(sequences) * len(sequences[0])
	s := e.add("Ringkasan galat saldo")
	s.Note = fmt.Sprintf("%d perubahan saldo; galat absolut maks %.6e, rata-rata %.6e; galat relatif maks %.6e", changes, maxAbs, sumAbs/float64(changes), maxRel)
	e.assert(s, "galat absolut maksimum dalam toleransi", fmt.Sprintf("<= %g", moneyTolerance), fmt.Sprintf("%.6e", maxAbs), maxAbs <= moneyTolerance)

	dir := filepath.Join("results", profile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(dir, "accuracy.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	w := csv.NewWriter(file)
	if err := w.WriteAll(rows); err != nil {
		t.Fatal(err)
	}
}

func (o operation) name() string {
	if o.topup != "" {
		return "topup " + o.topup
	}
	discount := o.discount
	if discount == "" {
		discount = "tanpa diskon"
	}
	return fmt.Sprintf("transact %s q=%d %s", o.product, o.qty, discount)
}
