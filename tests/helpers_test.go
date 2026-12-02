package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tugas4-if4020-17/internal/api"
	"tugas4-if4020-17/internal/client"
	crypt "tugas4-if4020-17/internal/crypto"
	"tugas4-if4020-17/internal/store"
)

const moneyTolerance = 0.05

var (
	profile = envOr("TEST_PROFILE", "compact")
	runTag  = strconv.FormatInt(time.Now().Unix(), 36)
	reports []*report
)

type check struct {
	Label    string `json:"label"`
	Expected string `json:"expected"`
	Actual   string `json:"actual,omitempty"`
	Raw      string `json:"raw_decrypted,omitempty"`
	AbsErr   string `json:"abs_error,omitempty"`
	RelErr   string `json:"rel_error,omitempty"`
	OK       bool   `json:"ok"`
}

type step struct {
	Action   string  `json:"action"`
	Method   string  `json:"method,omitempty"`
	Path     string  `json:"path,omitempty"`
	Request  any     `json:"request,omitempty"`
	Status   int     `json:"status,omitempty"`
	Response any     `json:"response,omitempty"`
	Note     string  `json:"note,omitempty"`
	Checks   []check `json:"checks,omitempty"`
	body     []byte
}

type report struct {
	ID          string  `json:"id"`
	Scenario    string  `json:"scenario"`
	Expectation string  `json:"expectation"`
	Profile     string  `json:"profile"`
	Tolerance   string  `json:"tolerance"`
	Result      string  `json:"result"`
	Steps       []*step `json:"steps"`
}

type env struct {
	t       *testing.T
	r       *report
	db      *sql.DB
	srv     *httptest.Server
	catalog api.CatalogResponse
}

func TestMain(m *testing.M) {
	code := m.Run()
	if len(reports) > 0 {
		if err := writeReports(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			code = 1
		}
	}
	os.Exit(code)
}

func setup(t *testing.T, id, scenario, expectation string) *env {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	e := &env{t: t, r: &report{
		ID: id, Scenario: scenario, Expectation: expectation, Profile: profile,
		Tolerance: fmt.Sprintf("uang: abs(hasil - acuan) <= %g; ID/kuantitas: abs(hasil - round(hasil)) <= %g", moneyTolerance, client.IDTolerance),
	}}
	e.start()
	t.Cleanup(func() {
		e.stop()
		e.r.Result = "PASS"
		if t.Failed() {
			e.r.Result = "FAIL"
		}
		reports = append(reports, e.r)
	})
	if err := json.Unmarshal(e.get("/api/v1/catalog"), &e.catalog); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) start() {
	db, err := store.Open(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		e.t.Fatal(err)
	}
	e.db, e.srv = db, httptest.NewServer(api.NewRouter(db, profile))
}

func (e *env) stop() {
	e.srv.Close()
	e.db.Close()
}

func (e *env) add(action string) *step {
	s := &step{Action: action}
	e.r.Steps = append(e.r.Steps, s)
	return s
}

func (e *env) note(action, note string) {
	e.add(action).Note = note
}

func (e *env) send(method, path string, body any) (int, []byte, []byte) {
	var raw []byte
	switch b := body.(type) {
	case nil:
	case string:
		raw = []byte(b)
	default:
		raw, _ = json.Marshal(b)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, bytes.NewReader(raw))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := e.srv.Client().Do(req)
	if err != nil {
		return 0, raw, []byte("connection closed by server: " + err.Error())
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return res.StatusCode, raw, data
}

func (e *env) get(path string) []byte {
	_, _, data := e.send("GET", path, nil)
	return data
}

func (e *env) call(action, method, path string, body any) *step {
	status, raw, data := e.send(method, path, body)
	s := e.add(action)
	s.Method, s.Path, s.Status, s.body = method, path, status, data
	if len(raw) > 0 {
		s.Request = preview(raw)
	}
	s.Response = preview(data)
	return s
}

func decode[T any](e *env, s *step) T {
	var v T
	if err := json.Unmarshal(s.body, &v); err != nil {
		e.t.Errorf("%s: decode response: %v", s.Action, err)
	}
	return v
}

func preview(data []byte) any {
	var v any
	if json.Unmarshal(data, &v) != nil {
		return shorten(string(data))
	}
	return trim(v)
}

func trim(v any) any {
	switch x := v.(type) {
	case string:
		return shorten(x)
	case map[string]any:
		for k, val := range x {
			x[k] = trim(val)
		}
	case []any:
		for i := range x {
			x[i] = trim(x[i])
		}
	}
	return v
}

func shorten(s string) string {
	if len(s) <= 96 {
		return s
	}
	return fmt.Sprintf("%s...%s (%d chars)", s[:32], s[len(s)-16:], len(s))
}

func (e *env) assert(s *step, label, expected, actual string, ok bool) {
	s.Checks = append(s.Checks, check{Label: label, Expected: expected, Actual: actual, OK: ok})
	if !ok {
		e.t.Errorf("%s: %s: expected %s, got %s", s.Action, label, expected, actual)
	}
}

func (e *env) status(s *step, want int) {
	e.assert(s, "HTTP status", strconv.Itoa(want), strconv.Itoa(s.Status), s.Status == want)
}

func measure(label string, raw float64, want *big.Rat) (check, float64) {
	c := check{Label: label, Expected: ratString(want), Raw: strconv.FormatFloat(raw, 'g', -1, 64)}
	got := new(big.Rat).SetFloat64(raw)
	if got == nil {
		c.AbsErr, c.RelErr = "inf", "inf"
		return c, math.Inf(1)
	}
	abs := new(big.Rat).Sub(got, want)
	abs.Abs(abs)
	absF, _ := abs.Float64()
	c.AbsErr = fmt.Sprintf("%.6e", absF)
	if want.Sign() == 0 {
		c.RelErr = "tidak terdefinisi (y=0)"
	} else {
		rel, _ := new(big.Rat).Quo(abs, new(big.Rat).Abs(want)).Float64()
		c.RelErr = fmt.Sprintf("%.6e", rel)
	}
	return c, absF
}

func (e *env) money(s *step, acc *client.Account, label, b64 string, want *big.Rat) float64 {
	raw := decrypt(e.t, acc, b64, 1)[0]
	c, abs := measure(label, raw, want)
	c.OK = abs <= moneyTolerance
	s.Checks = append(s.Checks, c)
	if !c.OK {
		e.t.Errorf("%s: %s: expected %s, raw %s, abs error %s", s.Action, label, c.Expected, c.Raw, c.AbsErr)
	}
	return raw
}

func (e *env) differs(s *step, acc *client.Account, label, b64 string, want *big.Rat) {
	raw := decrypt(e.t, acc, b64, 1)[0]
	c, abs := measure(label, raw, want)
	c.Expected = "bukan " + c.Expected + " (galat > toleransi)"
	c.OK = abs > moneyTolerance
	s.Checks = append(s.Checks, c)
	if !c.OK {
		e.t.Errorf("%s: %s: value was recovered (%s)", s.Action, label, c.Raw)
	}
}

func (e *env) observe(s *step, acc *client.Account, label, b64 string, want *big.Rat) {
	raw := decrypt(e.t, acc, b64, 1)[0]
	c, _ := measure(label, raw, want)
	c.Expected = "dicatat saja: " + c.Expected
	c.OK = true
	s.Checks = append(s.Checks, c)
}

func rat(s string) *big.Rat {
	v, ok := new(big.Rat).SetString(s)
	if !ok {
		panic("bad rational " + s)
	}
	return v
}

func ratF(f float64) *big.Rat {
	return rat(strconv.FormatFloat(f, 'f', -1, 64))
}

func ratString(v *big.Rat) string {
	s := v.FloatString(8)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

func sum(values ...*big.Rat) *big.Rat {
	total := new(big.Rat)
	for _, v := range values {
		total.Add(total, v)
	}
	return total
}

func neg(v *big.Rat) *big.Rat {
	return new(big.Rat).Neg(v)
}

func (e *env) bill(product string, qty int, discount string) *big.Rat {
	price, rate, fixed := (*big.Rat)(nil), new(big.Rat), new(big.Rat)
	for _, p := range e.catalog.Products {
		if p.ID == product {
			price = ratF(p.Price)
		}
	}
	for _, d := range e.catalog.Discounts {
		if d.ID == discount {
			rate, fixed = ratF(d.Rate), ratF(d.Fixed)
		}
	}
	if price == nil {
		e.t.Fatalf("product %q not in catalog", product)
	}
	factor := new(big.Rat).Sub(big.NewRat(1, 1), rate)
	total := new(big.Rat).Mul(price, big.NewRat(int64(qty), 1))
	total.Mul(total, factor)
	return total.Sub(total, fixed)
}

func (e *env) newAccount(prefix string) *client.Account {
	return e.newAccountProfile(prefix, profile)
}

func (e *env) newAccountProfile(prefix, name string) *client.Account {
	params, err := crypt.Parameters(name)
	if err != nil {
		e.t.Fatal(err)
	}
	keys, _, _ := client.GenerateKeys(params)
	acc := &client.Account{
		Meta:  client.Meta{UserID: prefix + "-" + runTag, Profile: name, Library: client.Library, CreatedAt: time.Now().UTC()},
		Keys:  keys,
		IDMap: client.NewIDMap(),
	}
	var products, discounts []string
	for _, p := range e.catalog.Products {
		products = append(products, p.ID)
	}
	for _, d := range e.catalog.Discounts {
		discounts = append(discounts, d.ID)
	}
	acc.IDMap.Extend(products, discounts)
	return acc
}

func encrypt(t *testing.T, acc *client.Account, values ...float64) string {
	ct, err := acc.Keys.Encrypt(values)
	if err != nil {
		t.Fatal(err)
	}
	b64, err := client.EncodeCiphertext(ct)
	if err != nil {
		t.Fatal(err)
	}
	return b64
}

func decrypt(t *testing.T, acc *client.Account, b64 string, n int) []float64 {
	ct, err := client.ParseCiphertext(b64)
	if err != nil {
		t.Fatalf("parse ciphertext: %v", err)
	}
	values, err := acc.Keys.Decrypt(ct, n)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	return values
}

func b64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}

func userPath(acc *client.Account, suffix string) string {
	return "/api/v1/users/" + acc.Meta.UserID + suffix
}

func (e *env) activateWith(acc *client.Account, relin []byte) *step {
	params, _, pk, rlk, err := acc.Keys.Marshal()
	if err != nil {
		e.t.Fatal(err)
	}
	if relin != nil {
		rlk = relin
	}
	return e.call("Activate "+acc.Meta.UserID, "POST", "/api/v1/users", api.ActivateRequest{
		UserID: acc.Meta.UserID, Profile: acc.Meta.Profile, Parameters: b64(params),
		PublicKey: b64(pk), RelinearizeKey: b64(rlk), Balance: encrypt(e.t, acc, 0),
	})
}

func (e *env) activate(acc *client.Account) *step {
	s := e.activateWith(acc, nil)
	e.status(s, http.StatusCreated)
	return s
}

func (e *env) balance(acc *client.Account) *step {
	return e.call("CheckBalance "+acc.Meta.UserID, "GET", userPath(acc, "/balance"), nil)
}

func (e *env) topup(acc *client.Account, amount string) *step {
	value, err := strconv.ParseFloat(amount, 64)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.call("Topup "+amount, "POST", userPath(acc, "/topups"), api.TopupRequest{Amount: encrypt(e.t, acc, value)})
}

func (e *env) transact(acc *client.Account, product string, qty int, discount string) *step {
	meta := []float64{float64(acc.IDMap.Products[product]), float64(qty), float64(acc.IDMap.Discounts[discount])}
	action := fmt.Sprintf("Transact %s q=%d diskon=%q", product, qty, discount)
	return e.call(action, "POST", userPath(acc, "/transactions"), api.TransactRequest{
		ProductID: product, DiscountID: discount, Quantity: encrypt(e.t, acc, float64(qty)), Metadata: encrypt(e.t, acc, meta...),
	})
}

func (e *env) history(acc *client.Account) *step {
	return e.call("GetTransact "+acc.Meta.UserID, "GET", userPath(acc, "/transactions"), nil)
}

type txWant struct {
	product  string
	qty      int
	discount string
	total    *big.Rat
}

func (e *env) checkHistory(s *step, acc *client.Account, want map[string]txWant) {
	got := decode[api.TransactionsResponse](e, s)
	e.assert(s, "jumlah riwayat", strconv.Itoa(len(want)), strconv.Itoa(len(got.Transactions)), len(got.Transactions) == len(want))
	for _, tx := range got.Transactions {
		w, ok := want[tx.TransactionID]
		if !ok {
			e.assert(s, "transaction_id dikenal", "salah satu ID dari Transact", tx.TransactionID, false)
			continue
		}
		e.money(s, acc, "tagihan "+tx.TransactionID, tx.Total, w.total)
		meta := decrypt(e.t, acc, tx.Metadata, 3)
		e.recovered(s, tx.TransactionID+" product_id", meta[0], acc.IDMap.Products, w.product)
		e.recovered(s, tx.TransactionID+" kuantitas", meta[1], nil, strconv.Itoa(w.qty))
		e.recovered(s, tx.TransactionID+" discount_id", meta[2], acc.IDMap.Discounts, w.discount)
	}
}

func (e *env) recovered(s *step, label string, raw float64, table map[string]int, want string) {
	r := client.Recover(raw, table)
	actual := strconv.FormatInt(r.Int, 10)
	if table != nil {
		actual = r.ID
	}
	c, _ := measure(label, raw, big.NewRat(r.Int, 1))
	c.Expected, c.Actual = want, actual
	c.OK = r.Clean && actual == want
	s.Checks = append(s.Checks, c)
	if !c.OK {
		e.t.Errorf("%s: %s: expected %q, recovered %q from %s", s.Action, label, want, actual, c.Raw)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func writeReports() error {
	dir := filepath.Join("results", profile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# Hasil pengujian U01-U10 (profil %s)\n\n", profile)
	fmt.Fprintf(&md, "- Waktu: %s\n- Runtime: %s %s/%s, %d CPU\n- Library: %s\n- Toleransi: %s\n\n",
		time.Now().Format(time.RFC3339), runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), client.Library, reports[0].Tolerance)
	md.WriteString("| ID | Skenario | Ekspektasi | Hasil | Detail |\n|---|---|---|---|---|\n")
	for _, r := range reports {
		var data bytes.Buffer
		enc := json.NewEncoder(&data)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, r.ID+".json"), data.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(&md, "| %s | %s | %s | %s | [%s.json](%s.json) |\n", r.ID, r.Scenario, r.Expectation, r.Result, r.ID, r.ID)
	}
	return os.WriteFile(filepath.Join(dir, "summary.md"), []byte(md.String()), 0o644)
}
