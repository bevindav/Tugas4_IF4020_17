package tests

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"tugas4-if4020-17/internal/api"
)

var simdItems = []txWant{
	{"demo-12500", 2, "DEMO10-500", nil},
	{"coffee-250g", 1, "HEMAT10", nil},
	{"mug-ceramic", 3, "POTONGAN3000", nil},
	{"keyboard-mech", 1, "HEMAT15-3000", nil},
	{"headphones", 1, "", nil},
	{"mouse-wireless", 2, "HEMAT20", nil},
	{"notebook-a5", 4, "FLASH25", nil},
	{"usb-cable", 3, "POTONGAN1000", nil},
	{"pen-gel", 5, "", nil},
}

func TestSIMDBatch(t *testing.T) {
	e := setup(t, "SIMD", "Bonus SIMD: 2 dan 8 tagihan dengan diskon berbeda per slot dalam satu ciphertext (8 slot, sisa slot diisi 0), lalu batch 9 item", "Slot ke-i berisi tagihan item ke-i sesuai acuan, slot padding mendekati 0, batch melebihi 8 item ditolak 400")
	a := e.newAccount("simd")
	e.activate(a)
	before, count := e.snapshot(a)
	for _, n := range []int{2, 8, 9} {
		req := api.BatchQuoteRequest{}
		qty := make([]float64, max(8, n))
		for i, it := range simdItems[:n] {
			req.Items = append(req.Items, api.BatchItem{ProductID: it.product, DiscountID: it.discount})
			qty[i] = float64(it.qty)
		}
		req.Quantities = encrypt(t, a, qty...)
		s := e.call(fmt.Sprintf("Batch %d item", n), "POST", userPath(a, "/quotes/batch"), req)
		if n > 8 {
			e.status(s, http.StatusBadRequest)
			continue
		}
		e.status(s, http.StatusOK)
		res := decode[api.BatchQuoteResponse](e, s)
		e.assert(s, "count", strconv.Itoa(n), strconv.Itoa(res.Count), res.Count == n)
		values := decrypt(t, a, res.Total, 8)
		for i, v := range values {
			want, label := rat("0"), fmt.Sprintf("slot %d padding", i)
			if i < n {
				it := simdItems[i]
				want, label = e.bill(it.product, it.qty, it.discount), fmt.Sprintf("slot %d %s q=%d %s", i, it.product, it.qty, it.discount)
			}
			c, abs := measure(label, v, want)
			c.OK = abs <= moneyTolerance
			s.Checks = append(s.Checks, c)
			if !c.OK {
				t.Errorf("%s: expected %s, raw %s", label, c.Expected, c.Raw)
			}
		}
	}
	s := e.add("Batch tidak mengubah saldo dan riwayat")
	e.unchanged(s, a, before, count)
}
