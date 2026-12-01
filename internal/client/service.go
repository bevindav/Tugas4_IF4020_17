package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tuneinsight/lattigo/v5/core/rlwe"
	"github.com/tuneinsight/lattigo/v5/he/hefloat"

	"tugas4-if4020-17/internal/api"
)

const contentType = "Content-Type"

type Config struct{ Address, ServerURL, KeysDir string }

func LoadConfig() Config {
	get := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}
	return Config{get("CLIENT_ADDRESS", "127.0.0.1:3000"), get("SERVER_URL", "http://localhost:8080"), get("KEYS_DIR", "./keys")}
}

type Err struct {
	Status  int    `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Source  string `json:"source"`
}

func (e *Err) Error() string { return e.Code + ": " + e.Message }

func clientErr(status int, code, format string, a ...any) *Err {
	return &Err{status, code, fmt.Sprintf(format, a...), "client"}
}

type Value struct {
	Raw      float64 `json:"raw"`
	Rounded  float64 `json:"rounded"`
	Negative bool    `json:"negative"`
}

func newValue(raw float64) Value {
	r := math.Round(raw*100)/100 + 0
	return Value{raw, r, r < 0}
}

type Service struct {
	cfg      Config
	http     *http.Client
	mu       sync.Mutex
	accounts map[string]*Account
	cts      map[string]string
	ctOrder  []string
}

func NewService(cfg Config) *Service {
	return &Service{cfg: cfg, http: &http.Client{Timeout: 3 * time.Minute}, accounts: map[string]*Account{}, cts: map[string]string{}}
}

func (s *Service) Router(static fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /local/profiles", wrap(s.profiles))
	mux.HandleFunc("GET /local/catalog", wrap(s.catalog))
	mux.HandleFunc("GET /local/accounts", wrap(func(*http.Request) (any, error) { return ListAccounts(s.cfg.KeysDir), nil }))
	mux.HandleFunc("POST /local/accounts", wrap(s.activate))
	mux.HandleFunc("POST /local/accounts/import", wrap(s.importAccount))
	mux.HandleFunc("GET /local/accounts/{id}/export", s.export)
	mux.HandleFunc("GET /local/accounts/{id}/balance", wrap(s.balance))
	mux.HandleFunc("POST /local/accounts/{id}/topup", wrap(s.topup))
	mux.HandleFunc("POST /local/accounts/{id}/transact", wrap(s.transact))
	mux.HandleFunc("GET /local/accounts/{id}/transactions", wrap(s.transactions))
	mux.HandleFunc("POST /local/accounts/{id}/batch", wrap(s.batch))
	mux.HandleFunc("POST /local/cross-decrypt", wrap(s.crossDecrypt))
	mux.HandleFunc("GET /local/ciphertexts/{ref}", s.ciphertext)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/local/") && r.Header.Get("X-CKKS-Client") != "gui" {
			writeError(w, clientErr(403, "forbidden", "local API is only for the bundled GUI"))
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func wrap(f func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := f(r)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set(contentType, "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var e *Err
	if !errors.As(err, &e) {
		e = clientErr(500, "internal_error", "%v", err)
	}
	writeJSON(w, e.Status, map[string]any{"error": e})
}

func (s *Service) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, _ := json.Marshal(in)
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.ServerURL+"/api/v1"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set(contentType, "application/json")
	res, err := s.http.Do(req)
	if err != nil {
		return &Err{502, "server_unreachable", err.Error(), "server"}
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		var e struct{ Error Err }
		if json.NewDecoder(res.Body).Decode(&e) != nil || e.Error.Code == "" {
			e.Error = Err{Code: "http_error", Message: res.Status}
		}
		e.Error.Status, e.Error.Source = res.StatusCode, "server"
		return &e.Error
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (s *Service) account(id string) (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.accounts[id]; ok {
		return a, nil
	}
	if !validID(id) {
		return nil, clientErr(404, "local_account_not_found", "no local keys for %q", id)
	}
	a, err := LoadAccount(filepath.Join(s.cfg.KeysDir, id))
	if err != nil {
		return nil, clientErr(404, "local_account_not_found", "no local keys for %q", id)
	}
	s.accounts[id] = a
	return a, nil
}

func (s *Service) save(a *Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[a.Meta.UserID] = a
	return SaveAccount(filepath.Join(s.cfg.KeysDir, a.Meta.UserID), a)
}

func (s *Service) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.accounts, id)
	os.RemoveAll(filepath.Join(s.cfg.KeysDir, id))
}

func (s *Service) keep(ct *rlwe.Ciphertext, b64 string) CtInfo {
	info := describe(ct, b64)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.cts[info.Ref]; !ok {
		s.cts[info.Ref] = b64
		s.ctOrder = append(s.ctOrder, info.Ref)
		if len(s.ctOrder) > 64 {
			delete(s.cts, s.ctOrder[0])
			s.ctOrder = s.ctOrder[1:]
		}
	}
	return info
}

type op struct {
	s              *Service
	r              *http.Request
	a              *Account
	err            error
	sent, received []any
}

func (s *Service) op(r *http.Request, body any) *op {
	o := &op{s: s, r: r, sent: []any{}, received: []any{}}
	if id := r.PathValue("id"); id != "" {
		o.a, o.err = s.account(id)
	}
	if body != nil && o.err == nil {
		dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
		dec.DisallowUnknownFields()
		if err := dec.Decode(body); err != nil {
			o.err = clientErr(400, "invalid_request", "invalid JSON: %v", err)
		}
	}
	return o
}

func (o *op) fail(err error) {
	if o.err == nil {
		o.err = err
	}
}

func (o *op) call(method, path string, in, out any) {
	if o.err == nil {
		o.err = o.s.call(o.r.Context(), method, path, in, out)
	}
}

func (o *op) user(method, suffix string, in, out any) {
	if o.err == nil {
		o.call(method, "/users/"+url.PathEscape(o.a.Meta.UserID)+suffix, in, out)
	}
}

func (o *op) catalog() *api.CatalogResponse {
	c := &api.CatalogResponse{}
	o.call("GET", "/catalog", nil, c)
	return c
}

func (o *op) params(profile string) string {
	var p api.ProfilesResponse
	o.call("GET", "/profiles", nil, &p)
	for _, item := range p.Profiles {
		if item.Name == profile {
			return item.Parameters
		}
	}
	o.fail(clientErr(400, "unknown_profile", "server has no profile %q", profile))
	return ""
}

func (o *op) enc(label string, values ...float64) string {
	if o.err != nil {
		return ""
	}
	ct, err := o.a.Keys.Encrypt(values)
	if err != nil {
		o.fail(err)
		return ""
	}
	b64, err := EncodeCiphertext(ct)
	o.fail(err)
	o.sent = append(o.sent, map[string]any{"label": label, "ct": o.s.keep(ct, b64)})
	return b64
}

func (o *op) open(b64 string, n int) ([]float64, CtInfo) {
	if o.err != nil {
		return make([]float64, n), CtInfo{}
	}
	ct, err := ParseCiphertext(b64)
	if err != nil {
		o.fail(clientErr(502, "invalid_ciphertext", "%v", err))
		return make([]float64, n), CtInfo{}
	}
	info := o.s.keep(ct, b64)
	values, err := o.a.Keys.Decrypt(ct, n)
	if err != nil {
		o.fail(clientErr(400, "decrypt_failed", "%v", err))
		return make([]float64, n), info
	}
	return values, info
}

func (o *op) dec(label, b64 string, n int) []float64 {
	values, info := o.open(b64, n)
	o.received = append(o.received, map[string]any{"label": label, "ct": info})
	return values
}

func (o *op) done(out map[string]any) (any, error) {
	out["sent"], out["received"] = o.sent, o.received
	return out, o.err
}

func catalogIDs(c *api.CatalogResponse) (products, discounts []string) {
	for _, p := range c.Products {
		products = append(products, p.ID)
	}
	for _, d := range c.Discounts {
		discounts = append(discounts, d.ID)
	}
	return
}

func (o *op) syncIDMap(c *api.CatalogResponse) {
	if o.err != nil {
		return
	}
	o.s.mu.Lock()
	changed := o.a.IDMap.Extend(catalogIDs(c))
	o.s.mu.Unlock()
	if changed {
		o.fail(o.s.save(o.a))
	}
}

type item struct {
	ProductID  string  `json:"product_id"`
	DiscountID string  `json:"discount_id"`
	Quantity   float64 `json:"quantity"`
}

func (o *op) expected(c *api.CatalogResponse, it item) float64 {
	if it.Quantity < 1 || it.Quantity > 1e6 || it.Quantity != math.Trunc(it.Quantity) {
		o.fail(clientErr(400, "invalid_quantity", "quantity must be a positive integer"))
	}
	price, rate, fixed, found := -1.0, 0.0, 0.0, it.DiscountID == ""
	for _, p := range c.Products {
		if p.ID == it.ProductID {
			price = p.Price
		}
	}
	for _, d := range c.Discounts {
		if d.ID == it.DiscountID {
			rate, fixed, found = d.Rate, d.Fixed, true
		}
	}
	if price < 0 {
		o.fail(clientErr(400, "unknown_product", "product %q is not in the catalog", it.ProductID))
	}
	if !found {
		o.fail(clientErr(400, "unknown_discount", "discount %q is not in the catalog", it.DiscountID))
	}
	return price*it.Quantity*(1-rate) - fixed
}

func (s *Service) profiles(r *http.Request) (any, error) {
	var p api.ProfilesResponse
	o := s.op(r, nil)
	o.call("GET", "/profiles", nil, &p)
	for i := range p.Profiles {
		p.Profiles[i].Parameters = ""
	}
	return p, o.err
}

func (s *Service) catalog(r *http.Request) (any, error) {
	o := s.op(r, nil)
	return o.catalog(), o.err
}

func (s *Service) activate(r *http.Request) (any, error) {
	var req struct {
		UserID  string `json:"user_id"`
		Profile string `json:"profile"`
	}
	o := s.op(r, &req)
	if o.err == nil && !validID(req.UserID) {
		o.fail(clientErr(400, "invalid_user_id", "user_id must be 1-64 letters, digits, '.', '_' or '-'"))
	}
	if _, err := os.Stat(filepath.Join(s.cfg.KeysDir, req.UserID)); o.err == nil && err == nil {
		o.fail(clientErr(409, "local_account_exists", "keys for %q already exist locally", req.UserID))
	}
	paramsB64 := o.params(req.Profile)
	paramsData, _ := base64.StdEncoding.DecodeString(paramsB64)
	var params hefloat.Parameters
	if o.err == nil {
		o.fail(params.UnmarshalBinary(paramsData))
	}
	cat := o.catalog()
	if o.err != nil {
		return nil, o.err
	}
	keys, pairTime, relinTime := GenerateKeys(params)
	o.a = &Account{Meta{req.UserID, req.Profile, s.cfg.ServerURL, Library, time.Now().UTC()}, keys, NewIDMap()}
	o.a.IDMap.Extend(catalogIDs(cat))
	if err := s.save(o.a); err != nil {
		return nil, err
	}
	zero := o.enc("Enc(0) saldo awal", 0)
	_, _, pk, rlk, err := keys.Marshal()
	o.fail(err)
	b64 := base64.StdEncoding.EncodeToString
	var res api.CiphertextResponse
	o.call("POST", "/users", api.ActivateRequest{UserID: req.UserID, Profile: req.Profile, Parameters: paramsB64, PublicKey: b64(pk), RelinearizeKey: b64(rlk), Balance: zero}, &res)
	if o.err != nil {
		s.remove(req.UserID)
		return nil, o.err
	}
	bal := o.dec("Saldo dari server", res.Ciphertext, 1)
	return o.done(map[string]any{
		"account": o.a.Meta, "balance": newValue(bal[0]), "keygen_ms": pairTime.Milliseconds(), "relin_keygen_ms": relinTime.Milliseconds(),
		"sizes": map[string]int{"parameters": len(paramsData), "public_key": len(pk), "relinearization_key": len(rlk)},
	})
}

func (s *Service) export(w http.ResponseWriter, r *http.Request) {
	a, err := s.account(r.PathValue("id"))
	var data []byte
	if err == nil {
		data, err = ExportZip(a)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set(contentType, "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", a.Meta.UserID+"-keys.zip"))
	w.Write(data)
}

func (s *Service) importAccount(r *http.Request) (any, error) {
	data, _ := io.ReadAll(io.LimitReader(r.Body, 128<<20))
	a, err := ImportZip(data)
	if err != nil {
		return nil, clientErr(400, "invalid_key_bundle", "%v", err)
	}
	o := s.op(r, nil)
	want := o.params(a.Meta.Profile)
	got, _ := a.Keys.Params.MarshalBinary()
	if o.err == nil && base64.StdEncoding.EncodeToString(got) != want {
		o.fail(clientErr(400, "parameters_mismatch", "parameters do not match server profile %q", a.Meta.Profile))
	}
	if o.err == nil {
		o.fail(s.save(a))
	}
	return a.Meta, o.err
}

func (s *Service) balance(r *http.Request) (any, error) {
	o := s.op(r, nil)
	var res api.CiphertextResponse
	o.user("GET", "/balance", nil, &res)
	bal := o.dec("Saldo dari server", res.Ciphertext, 1)
	return o.done(map[string]any{"balance": newValue(bal[0])})
}

func (s *Service) topup(r *http.Request) (any, error) {
	var req struct{ Amount float64 }
	o := s.op(r, &req)
	if o.err == nil && !(req.Amount > 0 && req.Amount <= 1e12) {
		o.fail(clientErr(400, "invalid_amount", "amount must be between 0 and 1e12"))
	}
	amount := o.enc("Enc(nominal)", req.Amount)
	var res api.CiphertextResponse
	o.user("POST", "/topups", api.TopupRequest{Amount: amount}, &res)
	bal := o.dec("Saldo baru", res.Ciphertext, 1)
	return o.done(map[string]any{"balance": newValue(bal[0])})
}

func (s *Service) transact(r *http.Request) (any, error) {
	var it item
	o := s.op(r, &it)
	cat := o.catalog()
	want := o.expected(cat, it)
	o.syncIDMap(cat)
	if o.err != nil {
		return nil, o.err
	}
	meta := []float64{float64(o.a.IDMap.Products[it.ProductID]), it.Quantity, float64(o.a.IDMap.Discounts[it.DiscountID])}
	qty := o.enc("Enc(kuantitas)", it.Quantity)
	metaB64 := o.enc("Enc(metadata)", meta...)
	var res api.TransactResponse
	o.user("POST", "/transactions", api.TransactRequest{ProductID: it.ProductID, DiscountID: it.DiscountID, Quantity: qty, Metadata: metaB64}, &res)
	total := o.dec("Enc(tagihan)", res.Total, 1)
	bal := o.dec("Enc(saldo baru)", res.Balance, 1)
	return o.done(map[string]any{
		"transaction_id": res.TransactionID, "metadata_plain": meta, "expected_total": want,
		"total": newValue(total[0]), "balance": newValue(bal[0]),
	})
}

func (s *Service) transactions(r *http.Request) (any, error) {
	o := s.op(r, nil)
	var res api.TransactionsResponse
	o.user("GET", "/transactions", nil, &res)
	o.syncIDMap(o.catalog())
	rows := []map[string]any{}
	for _, t := range res.Transactions {
		meta, metaInfo := o.open(t.Metadata, 3)
		total, totalInfo := o.open(t.Total, 1)
		rows = append(rows, map[string]any{
			"transaction_id": t.TransactionID, "created_at": t.CreatedAt,
			"metadata_ct": metaInfo, "total_ct": totalInfo, "total": newValue(total[0]),
			"product": Recover(meta[0], o.a.IDMap.Products), "quantity": Recover(meta[1], nil), "discount": Recover(meta[2], o.a.IDMap.Discounts),
		})
	}
	return rows, o.err
}

func (s *Service) batch(r *http.Request) (any, error) {
	var req struct{ Items []item }
	o := s.op(r, &req)
	if o.err == nil && (len(req.Items) < 1 || len(req.Items) > 8) {
		o.fail(clientErr(400, "invalid_batch", "batch must contain 1 to 8 items"))
	}
	if o.err != nil {
		return nil, o.err
	}
	cat := o.catalog()
	slots, want := make([]float64, 8), make([]float64, len(req.Items))
	items := make([]api.BatchItem, len(req.Items))
	for i, it := range req.Items {
		want[i], slots[i] = o.expected(cat, it), it.Quantity
		items[i] = api.BatchItem{ProductID: it.ProductID, DiscountID: it.DiscountID}
	}
	q := o.enc("Enc(q) 8 slot", slots...)
	var res api.BatchQuoteResponse
	o.user("POST", "/quotes/batch", api.BatchQuoteRequest{Items: items, Quantities: q}, &res)
	values := o.dec("Enc(tagihan per slot)", res.Total, 8)
	return o.done(map[string]any{"slots": slots, "values": values, "expected": want})
}

func (s *Service) crossDecrypt(r *http.Request) (any, error) {
	var req struct{ Target, Key string }
	o := s.op(r, &req)
	if o.err == nil {
		o.a, o.err = s.account(req.Key)
	}
	var res api.CiphertextResponse
	o.call("GET", "/users/"+url.PathEscape(req.Target)+"/balance", nil, &res)
	v := o.dec("Saldo "+req.Target, res.Ciphertext, 1)
	return o.done(map[string]any{"balance": newValue(v[0])})
}

func (s *Service) ciphertext(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	b64, ok := s.cts[r.PathValue("ref")]
	s.mu.Unlock()
	if !ok {
		http.Error(w, "ciphertext expired", http.StatusNotFound)
		return
	}
	w.Write([]byte(b64))
}
