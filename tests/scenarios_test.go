package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"testing"

	"github.com/tuneinsight/lattigo/v5/core/rlwe"
	"github.com/tuneinsight/lattigo/v5/he/hefloat"

	"tugas4-if4020-17/internal/api"
	"tugas4-if4020-17/internal/client"
)

func TestU01ActivateZero(t *testing.T) {
	e := setup(t, "U01", "Aktivasi dengan Enc(0), lalu CheckBalance", "Dekripsi saldo mendekati 0 dalam toleransi")
	a := e.newAccount("u01")
	s := e.activate(a)
	e.money(s, a, "saldo di respons Activate", decode[api.CiphertextResponse](e, s).Ciphertext, rat("0"))
	s = e.balance(a)
	e.status(s, http.StatusOK)
	e.money(s, a, "saldo CheckBalance", decode[api.CiphertextResponse](e, s).Ciphertext, rat("0"))
}

func TestU02Restart(t *testing.T) {
	e := setup(t, "U02", "Restart klien dan server, impor kunci dan parameter lama", "Saldo dan riwayat tetap terdekripsi tanpa keygen baru")
	a := e.newAccount("u02")
	e.activate(a)
	e.status(e.topup(a, "100000"), http.StatusOK)
	s := e.transact(a, "demo-12500", 2, "DEMO10-500")
	e.status(s, http.StatusCreated)
	txID := decode[api.TransactResponse](e, s).TransactionID
	before := decode[api.CiphertextResponse](e, e.balance(a)).Ciphertext
	bundle, err := client.ExportZip(a)
	if err != nil {
		t.Fatal(err)
	}
	pkBefore, _ := a.Keys.PK.MarshalBinary()
	e.note("Ekspor kunci", fmt.Sprintf("ExportZip: params.bin, secret.key, public.key, relin.key, account.json, idmap.json (%d byte)", len(bundle)))

	e.stop()
	a = nil
	e.start()
	e.note("Restart", "Server HTTP ditutup dan koneksi DB diputus lalu dibuka ulang; objek kunci klien di memori dibuang")

	b, err := client.ImportZip(bundle)
	if err != nil {
		t.Fatal(err)
	}
	pkAfter, _ := b.Keys.PK.MarshalBinary()
	s = e.add("Impor kunci")
	e.assert(s, "public key hasil impor sama dengan sebelum restart (tanpa keygen)", "true", strconv.FormatBool(bytes.Equal(pkBefore, pkAfter)), bytes.Equal(pkBefore, pkAfter))

	s = e.balance(b)
	e.status(s, http.StatusOK)
	after := decode[api.CiphertextResponse](e, s).Ciphertext
	e.assert(s, "ciphertext saldo di DB tidak berubah setelah restart", "identik", strconv.FormatBool(before == after), before == after)
	e.money(s, b, "saldo setelah restart", after, rat("78000"))

	s = e.history(b)
	e.status(s, http.StatusOK)
	e.checkHistory(s, b, map[string]txWant{txID: {"demo-12500", 2, "DEMO10-500", rat("22000")}})
}

func TestU03TwoAccounts(t *testing.T) {
	e := setup(t, "U03", "Dua akun dengan kunci berbeda", "Transaksi terpisah; kunci akun 2 tidak memulihkan nilai akun 1")
	a, b := e.newAccount("u03-a"), e.newAccount("u03-b")
	e.activate(a)
	e.activate(b)
	pkA, _ := a.Keys.PK.MarshalBinary()
	pkB, _ := b.Keys.PK.MarshalBinary()
	s := e.add("Bandingkan kunci")
	e.assert(s, "public key akun A berbeda dengan akun B", "berbeda", strconv.FormatBool(!bytes.Equal(pkA, pkB)), !bytes.Equal(pkA, pkB))

	e.status(e.topup(a, "100000"), http.StatusOK)
	e.status(e.topup(b, "50000"), http.StatusOK)
	sa := e.transact(a, "demo-12500", 2, "DEMO10-500")
	e.status(sa, http.StatusCreated)
	ra := decode[api.TransactResponse](e, sa)
	e.money(sa, a, "tagihan A", ra.Total, rat("22000"))
	sb := e.transact(b, "mug-ceramic", 1, "POTONGAN1000")
	e.status(sb, http.StatusCreated)
	rb := decode[api.TransactResponse](e, sb)
	e.money(sb, b, "tagihan B", rb.Total, rat("49000"))

	s = e.balance(a)
	balA := decode[api.CiphertextResponse](e, s).Ciphertext
	e.money(s, a, "saldo A dengan kunci A", balA, rat("78000"))
	e.differs(s, b, "saldo A didekripsi dengan kunci B", balA, rat("78000"))
	s = e.balance(b)
	balB := decode[api.CiphertextResponse](e, s).Ciphertext
	e.money(s, b, "saldo B dengan kunci B", balB, rat("1000"))
	e.differs(s, a, "saldo B didekripsi dengan kunci A", balB, rat("1000"))

	e.checkHistory(e.history(a), a, map[string]txWant{ra.TransactionID: {"demo-12500", 2, "DEMO10-500", rat("22000")}})
	e.checkHistory(e.history(b), b, map[string]txWant{rb.TransactionID: {"mug-ceramic", 1, "POTONGAN1000", rat("49000")}})
}

func TestU04RepeatedTopup(t *testing.T) {
	e := setup(t, "U04", "Topup berulang (bulat dan desimal)", "Saldo mendekati penjumlahan acuan di setiap langkah")
	a := e.newAccount("u04")
	e.activate(a)
	want := rat("0")
	for _, amount := range []string{"100000", "25000.5", "0.75", "33333.33", "1000000", "12.34", "7"} {
		want = sum(want, rat(amount))
		s := e.topup(a, amount)
		e.status(s, http.StatusOK)
		e.money(s, a, "saldo setelah topup "+amount, decode[api.CiphertextResponse](e, s).Ciphertext, want)
	}
	s := e.balance(a)
	e.money(s, a, "saldo akhir CheckBalance", decode[api.CiphertextResponse](e, s).Ciphertext, want)
}

func TestU05Discounts(t *testing.T) {
	e := setup(t, "U05", "Diskon persen, potongan tetap, dan kombinasi; cek tagihan, saldo, dan GetTransact", "Tagihan, saldo, dan riwayat sesuai acuan")
	a := e.newAccount("u05")
	e.activate(a)
	e.status(e.topup(a, "1000000"), http.StatusOK)
	balance := rat("1000000")
	cases := []txWant{
		{"demo-12500", 3, "", nil},
		{"coffee-250g", 2, "HEMAT10", nil},
		{"mug-ceramic", 1, "POTONGAN3000", nil},
		{"demo-12500", 2, "DEMO10-500", nil},
		{"keyboard-mech", 1, "HEMAT15-3000", nil},
	}
	history := map[string]txWant{}
	for _, c := range cases {
		c.total = e.bill(c.product, c.qty, c.discount)
		balance = sum(balance, neg(c.total))
		s := e.transact(a, c.product, c.qty, c.discount)
		e.status(s, http.StatusCreated)
		res := decode[api.TransactResponse](e, s)
		e.money(s, a, "tagihan", res.Total, c.total)
		e.money(s, a, "saldo setelah transaksi", res.Balance, balance)
		history[res.TransactionID] = c
	}
	s := e.history(a)
	e.status(s, http.StatusOK)
	e.checkHistory(s, a, history)
	s = e.balance(a)
	e.money(s, a, "saldo akhir CheckBalance", decode[api.CiphertextResponse](e, s).Ciphertext, balance)
}

func TestU06Overdraft(t *testing.T) {
	e := setup(t, "U06", "Tagihan lebih besar dari saldo", "Server tetap mengurangi, klien mendeteksi saldo negatif")
	a := e.newAccount("u06")
	e.activate(a)
	e.status(e.topup(a, "10000"), http.StatusOK)
	bill := e.bill("keyboard-mech", 1, "")
	want := sum(rat("10000"), neg(bill))
	s := e.transact(a, "keyboard-mech", 1, "")
	e.status(s, http.StatusCreated)
	res := decode[api.TransactResponse](e, s)
	e.money(s, a, "tagihan", res.Total, bill)
	raw := e.money(s, a, "saldo setelah transaksi", res.Balance, want)
	e.assert(s, "klien mendeteksi saldo negatif", "saldo < 0", strconv.FormatFloat(raw, 'g', -1, 64), raw < 0)
	s = e.balance(a)
	e.money(s, a, "saldo CheckBalance", decode[api.CiphertextResponse](e, s).Ciphertext, want)
}

func TestU07DepthLimit(t *testing.T) {
	e := setup(t, "U07", "Perkalian ct x ct beruntun melewati kapasitas level tanpa bootstrapping", "Level dan scale tercatat tiap tahap; tahap melewati kapasitas ditolak library atau galat > toleransi")
	a := e.newAccount("u07")
	params := a.Keys.Params
	eval := hefloat.NewEvaluator(params, rlwe.NewMemEvaluationKeySet(a.Keys.RLK))
	fresh := func(v float64) *rlwe.Ciphertext {
		ct, err := a.Keys.Encrypt([]float64{v})
		if err != nil {
			t.Fatal(err)
		}
		return ct
	}
	value := func(ct *rlwe.Ciphertext) string {
		b, err := client.EncodeCiphertext(ct)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	stage := func(ct *rlwe.Ciphertext, label string) *step {
		return e.add(fmt.Sprintf("%s: level=%d, log2(scale)=%.4f", label, ct.Level(), math.Log2(ct.Scale.Float64())))
	}

	ct := fresh(1.5)
	want := rat("1.5")
	e.money(stage(ct, "Tahap 0 Enc(1.5)"), a, "nilai", value(ct), want)
	for k := 1; ; k++ {
		m := fresh(2)
		eval.DropLevel(m, m.Level()-ct.Level())
		product, err := eval.MulRelinNew(ct, m)
		if err != nil {
			s := e.add(fmt.Sprintf("Tahap %d MulRelin", k))
			e.assert(s, "library menolak perkalian", "error", err.Error(), true)
			break
		}
		want = new(big.Rat).Mul(want, rat("2"))
		s := stage(product, fmt.Sprintf("Tahap %d kali Enc(2) sebelum rescale", k))
		if err = eval.Rescale(product, product); err != nil {
			s.Note = "Rescale ditolak library: " + err.Error()
			e.differs(s, a, "nilai tanpa rescale (scale melebihi modulus tersisa)", value(product), want)
			e.assert(s, "kapasitas level habis", fmt.Sprintf("tahap > %d", params.MaxLevel()), strconv.Itoa(k), k > params.MaxLevel())
			break
		}
		ct = product
		e.money(stage(ct, fmt.Sprintf("Tahap %d setelah relin+rescale", k)), a, "nilai", value(ct), want)
	}

	e.activate(a)
	low := fresh(2)
	eval.DropLevel(low, low.Level()-1)
	meta := encrypt(t, a, float64(a.IDMap.Products["demo-12500"]), 2, 0)
	before := decode[api.CiphertextResponse](e, e.balance(a)).Ciphertext
	s := e.call("Transact dengan Enc(q) level 1 (kurang dari 2 level untuk 2 perkalian)", "POST", userPath(a, "/transactions"), api.TransactRequest{ProductID: "demo-12500", Quantity: value(low), Metadata: meta})
	e.status(s, http.StatusBadRequest)
	e.unchanged(s, a, before, 0)
}

func TestU08InvalidInput(t *testing.T) {
	e := setup(t, "U08", "JSON/tipe salah, Base64 invalid, biner gagal load, ciphertext termodifikasi yang masih valid", "Input tidak valid menghasilkan 400 tanpa mengubah data; ciphertext termodifikasi yang formatnya valid diterima karena CKKS tidak mengautentikasi ciphertext")
	a := e.newAccount("u08")
	e.activate(a)
	e.status(e.topup(a, "50000"), http.StatusOK)
	e.status(e.transact(a, "demo-12500", 2, "DEMO10-500"), http.StatusCreated)
	valid := encrypt(t, a, 1000)
	meta := encrypt(t, a, float64(a.IDMap.Products["demo-12500"]), 1, 0)
	data, err := client.ParseCiphertext(valid)
	if err != nil {
		t.Fatal(err)
	}
	full, _ := data.MarshalBinary()
	other := e.newAccountProfile("u08-other", otherProfile())

	topups := []struct{ name, body string }{
		{"body kosong", ""},
		{"JSON rusak", `{"amount_ciphertext":`},
		{"tipe salah (angka, bukan string)", `{"amount_ciphertext":12345}`},
		{"field tidak dikenal", fmt.Sprintf(`{"amount_ciphertext":%q,"amount":1000}`, valid)},
		{"Base64 invalid", `{"amount_ciphertext":"@@bukan-base64@@"}`},
		{"Base64 URL-safe (bukan standar RFC 4648)", fmt.Sprintf(`{"amount_ciphertext":%q}`, urlSafe(valid))},
		{"biner bukan ciphertext", fmt.Sprintf(`{"amount_ciphertext":%q}`, b64([]byte("bukan ciphertext lattigo")))},
		{"ciphertext terpotong", fmt.Sprintf(`{"amount_ciphertext":%q}`, b64(full[:len(full)/2]))},
		{"ciphertext dari profil " + otherProfile(), fmt.Sprintf(`{"amount_ciphertext":%q}`, encrypt(t, other, 1000))},
	}
	for _, c := range topups {
		bal, n := e.snapshot(a)
		s := e.call("Topup: "+c.name, "POST", userPath(a, "/topups"), c.body)
		e.status(s, http.StatusBadRequest)
		e.unchanged(s, a, bal, n)
	}

	transacts := []struct{ name, body string }{
		{"kuantitas bertipe angka", fmt.Sprintf(`{"product_id":"demo-12500","quantity_ciphertext":2,"metadata_ciphertext":%q}`, meta)},
		{"metadata Base64 invalid", fmt.Sprintf(`{"product_id":"demo-12500","quantity_ciphertext":%q,"metadata_ciphertext":"!!"}`, valid)},
		{"product_id kosong", fmt.Sprintf(`{"product_id":"","quantity_ciphertext":%q,"metadata_ciphertext":%q}`, valid, meta)},
		{"kuantitas biner rusak", fmt.Sprintf(`{"product_id":"demo-12500","quantity_ciphertext":%q,"metadata_ciphertext":%q}`, b64(full[:64]), meta)},
	}
	for _, c := range transacts {
		bal, n := e.snapshot(a)
		s := e.call("Transact: "+c.name, "POST", userPath(a, "/transactions"), c.body)
		e.status(s, http.StatusBadRequest)
		e.unchanged(s, a, bal, n)
	}

	ghost := e.newAccount("u08-badkey")
	params, _, _, rlk, _ := ghost.Keys.Marshal()
	s := e.call("Activate dengan public_key bukan objek kunci", "POST", "/api/v1/users", api.ActivateRequest{
		UserID: ghost.Meta.UserID, Profile: profile, Parameters: b64(params), PublicKey: b64([]byte("bukan public key")), RelinearizeKey: b64(rlk), Balance: encrypt(t, ghost, 0),
	})
	e.status(s, http.StatusBadRequest)
	status, _, _ := e.send("GET", userPath(ghost, "/balance"), nil)
	e.assert(s, "akun tidak terbentuk", "404", strconv.Itoa(status), status == http.StatusNotFound)

	s = e.call("Topup: ciphertext diganti Enc_pk(1000000) oleh pihak lain (pk publik)", "POST", userPath(a, "/topups"), api.TopupRequest{Amount: encrypt(t, a, 1000000)})
	e.status(s, http.StatusOK)
	s.Note = "Format valid sehingga server menerima; server tidak bisa membedakan ciphertext asli dan pengganti"
	e.money(s, a, "saldo setelah substitusi", decode[api.CiphertextResponse](e, s).Ciphertext, sum(rat("28000"), rat("1000000")))

	data.Value[0].Coeffs[0][7] ^= 1
	tampered, err := client.EncodeCiphertext(data)
	if err != nil {
		t.Fatal(err)
	}
	s = e.call("Topup: Enc(1000) dengan satu bit koefisien diubah", "POST", userPath(a, "/topups"), api.TopupRequest{Amount: tampered})
	e.status(s, http.StatusOK)
	s.Note = "Ciphertext termodifikasi tetap lolos validasi format; perubahan hanya terlihat setelah klien mendekripsi"
	e.observe(s, a, "saldo setelah ciphertext termodifikasi", decode[api.CiphertextResponse](e, s).Ciphertext, sum(rat("1028000"), rat("1000")))
}

func TestU09ForeignRelinKey(t *testing.T) {
	e := setup(t, "U09", "Relinearization key dari pasangan kunci lain", "Library menolak atau hasil dekripsi salah (bisa tanpa error)")
	a, b := e.newAccount("u09"), e.newAccount("u09-other")
	rlkB, err := b.Keys.RLK.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	s := e.activateWith(a, rlkB)
	s.Note = "pk dari pasangan A, rlk dari pasangan B"
	if s.Status == http.StatusBadRequest {
		e.assert(s, "aktivasi ditolak", "400", "400", true)
		return
	}
	e.status(s, http.StatusCreated)
	s = e.topup(a, "100000")
	e.status(s, http.StatusOK)
	e.money(s, a, "saldo setelah topup (tanpa relinearisasi)", decode[api.CiphertextResponse](e, s).Ciphertext, rat("100000"))
	s = e.transact(a, "demo-12500", 2, "DEMO10-500")
	if s.Status == http.StatusBadRequest {
		e.assert(s, "transaksi ditolak", "400", "400", true)
		return
	}
	e.status(s, http.StatusCreated)
	s.Note = "Server tidak mengembalikan error; relinearisasi memakai rlk yang salah"
	res := decode[api.TransactResponse](e, s)
	e.differs(s, a, "tagihan didekripsi kunci A", res.Total, rat("22000"))
	e.differs(s, a, "saldo didekripsi kunci A", res.Balance, rat("78000"))
}

func TestU10InactiveAccount(t *testing.T) {
	e := setup(t, "U10", "CheckBalance/Topup/Transact/GetTransact untuk akun belum aktif", "404 Not Found (sesuai dokumentasi API)")
	a := e.newAccount("u10-ghost")
	e.status(e.balance(a), http.StatusNotFound)
	e.status(e.topup(a, "1000"), http.StatusNotFound)
	e.status(e.transact(a, "demo-12500", 1, ""), http.StatusNotFound)
	e.status(e.history(a), http.StatusNotFound)
	s := e.balance(a)
	e.assert(s, "akun tetap tidak ada setelah request ditolak", "404", strconv.Itoa(s.Status), s.Status == http.StatusNotFound)
}

func (e *env) snapshot(acc *client.Account) (string, int) {
	var bal api.CiphertextResponse
	var hist api.TransactionsResponse
	if err := json.Unmarshal(e.get(userPath(acc, "/balance")), &bal); err != nil {
		e.t.Fatal(err)
	}
	if err := json.Unmarshal(e.get(userPath(acc, "/transactions")), &hist); err != nil {
		e.t.Fatal(err)
	}
	return bal.Ciphertext, len(hist.Transactions)
}

func (e *env) unchanged(s *step, acc *client.Account, balance string, count int) {
	bal, n := e.snapshot(acc)
	e.assert(s, "ciphertext saldo tidak berubah", "identik", strconv.FormatBool(bal == balance), bal == balance)
	e.assert(s, "jumlah riwayat tidak berubah", strconv.Itoa(count), strconv.Itoa(n), n == count)
}

func otherProfile() string {
	if profile == "compact" {
		return "standard"
	}
	return "compact"
}

func urlSafe(s string) string {
	out := []byte(s)
	for i, c := range out {
		switch c {
		case '+':
			out[i] = '-'
		case '/':
			out[i] = '_'
		}
	}
	return string(bytes.TrimRight(out, "="))
}
