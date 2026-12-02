package main

import (
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tuneinsight/lattigo/v5/core/rlwe"
	"github.com/tuneinsight/lattigo/v5/he/hefloat"

	"tugas4-if4020-17/internal/api"
	"tugas4-if4020-17/internal/client"
	crypt "tugas4-if4020-17/internal/crypto"
)

type item struct {
	product, discount  string
	qty                float64
	price, rate, fixed float64
}

var catalog = []item{
	{"demo-12500", "DEMO10-500", 2, 12500, 0.10, 500},
	{"coffee-250g", "HEMAT10", 1, 68000, 0.10, 0},
	{"mug-ceramic", "POTONGAN3000", 3, 50000, 0, 3000},
	{"keyboard-mech", "HEMAT15-3000", 1, 325000, 0.15, 3000},
	{"headphones", "", 1, 450000, 0, 0},
	{"mouse-wireless", "HEMAT20", 2, 150000, 0.20, 0},
	{"notebook-a5", "FLASH25", 4, 18000, 0.25, 0},
	{"usb-cable", "POTONGAN1000", 3, 35000, 0, 1000},
}

var (
	warmup  = flag.Int("warmup", 5, "warm-up runs, not recorded")
	runs    = flag.Int("runs", 30, "recorded runs per metric")
	server  = flag.String("server", "", "server URL for end-to-end runs, e.g. http://localhost:8080; empty skips end-to-end")
	out     = flag.String("out", "bench", "output prefix, writes <out>.csv and <out>.md")
	rows    [][]string
	timesMD strings.Builder
	sizesMD strings.Builder
	httpc   = &http.Client{Timeout: 3 * time.Minute}
)

func main() {
	flag.Parse()
	if *runs < 30 {
		must(fmt.Errorf("runs must be at least 30"))
	}
	for _, profile := range crypt.ProfileNames() {
		params, err := crypt.Parameters(profile)
		must(err)
		fmt.Printf("== %s (N=2^%d, %d pemanasan, %d run)\n", profile, params.LogN(), *warmup, *runs)
		keys, _, _ := client.GenerateKeys(params)
		serverBench(profile, keys)
		if *server != "" {
			e2eBench(profile, keys)
		}
	}
	writeOutputs()
}

func measure(profile, metric string, f func() error) {
	for range *warmup {
		must(f())
	}
	samples := make([]float64, *runs)
	for i := range samples {
		start := time.Now()
		must(f())
		samples[i] = float64(time.Since(start).Nanoseconds()) / 1e6
		rows = append(rows, []string{profile, metric, strconv.Itoa(i + 1), strconv.FormatFloat(samples[i], 'f', 4, 64), "ms"})
	}
	slices.Sort(samples)
	median := samples[len(samples)/2]
	if len(samples)%2 == 0 {
		median = (samples[len(samples)/2-1] + samples[len(samples)/2]) / 2
	}
	p95 := samples[int(math.Ceil(0.95*float64(len(samples))))-1]
	fmt.Printf("  %-28s median %10.3f ms   p95 %10.3f ms\n", metric, median, p95)
	fmt.Fprintf(&timesMD, "| %s | %s | %.3f | %.3f |\n", profile, metric, median, p95)
}

func size(profile, name string, n int) {
	b64 := base64.StdEncoding.EncodedLen(n)
	rows = append(rows, []string{profile, "size_" + name, "0", strconv.Itoa(n), "bytes"}, []string{profile, "size_" + name + "_base64", "0", strconv.Itoa(b64), "bytes"})
	fmt.Printf("  %-28s %12d byte (%9.1f KiB)   base64 %12d byte (%9.1f KiB)\n", name, n, float64(n)/1024, b64, float64(b64)/1024)
	fmt.Fprintf(&sizesMD, "| %s | %s | %d | %.1f | %d | %.1f |\n", profile, name, n, float64(n)/1024, b64, float64(b64)/1024)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func marshal(ct *rlwe.Ciphertext, err error) []byte {
	must(err)
	data, err := ct.MarshalBinary()
	must(err)
	return data
}

func slots(items []item) (qty, price, rate, fixed []float64) {
	qty = make([]float64, 8)
	for i, it := range items {
		qty[i] = it.qty
		price, rate, fixed = append(price, it.price), append(rate, it.rate), append(fixed, it.fixed)
	}
	return
}

func serverBench(profile string, keys *client.Keys) {
	params := keys.Params
	account := &crypt.Account{Parameters: params, PublicKey: keys.PK, RelinKey: keys.RLK}
	eval := hefloat.NewEvaluator(params, rlwe.NewMemEvaluationKeySet(keys.RLK))
	a, err := keys.Encrypt([]float64{12500})
	must(err)
	b, err := keys.Encrypt([]float64{2})
	must(err)
	product, err := eval.MulNew(a, b)
	must(err)
	relinearized, err := eval.RelinearizeNew(product)
	must(err)
	rescaled := hefloat.NewCiphertext(params, 1, relinearized.Level()-1)
	fmt.Printf(" evaluasi server tanpa jaringan dan DB (primitif pada level %d)\n", a.Level())
	measure(profile, "server_add", func() error { _, err := eval.AddNew(a, b); return err })
	measure(profile, "server_sub", func() error { _, err := eval.SubNew(a, b); return err })
	measure(profile, "server_mul", func() error { _, err := eval.MulNew(a, b); return err })
	measure(profile, "server_relin", func() error { _, err := eval.RelinearizeNew(product); return err })
	measure(profile, "server_rescale", func() error { return eval.Rescale(relinearized, rescaled) })

	fresh := marshal(keys.Encrypt([]float64{100000}))
	qty := marshal(keys.Encrypt([]float64{2}))
	meta := marshal(keys.Encrypt([]float64{1, 2, 1}))
	amount := marshal(keys.Encrypt([]float64{50000}))
	total, balance, err := crypt.EvaluateTransaction(account, fresh, qty, meta, 12500, 0.1, 500)
	must(err)
	measure(profile, "server_topup", func() error { _, err := crypt.EvaluateTopup(account, balance, amount); return err })
	measure(profile, "server_transact", func() error {
		_, _, err := crypt.EvaluateTransaction(account, balance, qty, meta, 12500, 0.1, 500)
		return err
	})

	for _, n := range []int{2, 8} {
		q, p, r, f := slots(catalog[:n])
		batch := marshal(keys.Encrypt(q))
		singles := make([][]byte, n)
		for i, it := range catalog[:n] {
			singles[i] = marshal(keys.Encrypt([]float64{it.qty}))
		}
		measure(profile, fmt.Sprintf("server_simd_batch_%d", n), func() error {
			_, err := crypt.EvaluateBatch(account, batch, p, r, f)
			return err
		})
		measure(profile, fmt.Sprintf("server_single_x%d", n), func() error {
			for i := range singles {
				if _, err := crypt.EvaluateBatch(account, singles[i], p[i:i+1], r[i:i+1], f[i:i+1]); err != nil {
					return err
				}
			}
			return nil
		})
	}

	q, p, r, f := slots(catalog)
	batchTotal, err := crypt.EvaluateBatch(account, marshal(keys.Encrypt(q)), p, r, f)
	must(err)
	size(profile, "ct_quantity", len(qty))
	size(profile, "ct_metadata", len(meta))
	size(profile, "ct_balance_fresh", len(fresh))
	size(profile, "ct_balance_after_tx", len(balance))
	size(profile, "ct_total", len(total))
	size(profile, "ct_simd_total", len(batchTotal))
	for _, n := range []int{2, 8} {
		size(profile, fmt.Sprintf("simd_batch_%d_request_response", n), len(qty)+len(batchTotal))
		size(profile, fmt.Sprintf("single_x%d_request_response", n), n*(len(qty)+len(total)))
	}
}

func e2eBench(profile string, keys *client.Keys) {
	enc := func(values ...float64) string {
		b64, err := client.EncodeCiphertext(must2(keys.Encrypt(values)))
		must(err)
		return b64
	}
	dec := func(b64 string, n int) error {
		ct, err := client.ParseCiphertext(b64)
		if err != nil {
			return err
		}
		_, err = keys.Decrypt(ct, n)
		return err
	}
	params, _, pk, rlk, err := keys.Marshal()
	must(err)
	user := fmt.Sprintf("bench-%s-%s", profile, strconv.FormatInt(time.Now().Unix(), 36))
	b64 := base64.StdEncoding.EncodeToString
	var activated api.CiphertextResponse
	must(call("POST", "/api/v1/users", api.ActivateRequest{UserID: user, Profile: profile, Parameters: b64(params), PublicKey: b64(pk), RelinearizeKey: b64(rlk), Balance: enc(0)}, &activated))
	path := "/api/v1/users/" + user

	fmt.Printf(" end-to-end ke %s (akun %s)\n", *server, user)
	measure(profile, "e2e_topup", func() error {
		var res api.CiphertextResponse
		if err := call("POST", path+"/topups", api.TopupRequest{Amount: enc(50000)}, &res); err != nil {
			return err
		}
		return dec(res.Ciphertext, 1)
	})
	measure(profile, "e2e_transact", func() error {
		var res api.TransactResponse
		req := api.TransactRequest{ProductID: "demo-12500", DiscountID: "DEMO10-500", Quantity: enc(2), Metadata: enc(1, 2, 1)}
		if err := call("POST", path+"/transactions", req, &res); err != nil {
			return err
		}
		if err := dec(res.Total, 1); err != nil {
			return err
		}
		return dec(res.Balance, 1)
	})

	quote := func(items []item) error {
		req := api.BatchQuoteRequest{}
		q, _, _, _ := slots(items)
		for _, it := range items {
			req.Items = append(req.Items, api.BatchItem{ProductID: it.product, DiscountID: it.discount})
		}
		req.Quantities = enc(q...)
		var res api.BatchQuoteResponse
		if err := call("POST", path+"/quotes/batch", req, &res); err != nil {
			return err
		}
		return dec(res.Total, len(items))
	}
	for _, n := range []int{2, 8} {
		measure(profile, fmt.Sprintf("e2e_simd_batch_%d", n), func() error { return quote(catalog[:n]) })
		measure(profile, fmt.Sprintf("e2e_single_x%d", n), func() error {
			for i := range n {
				if err := quote(catalog[i : i+1]); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

func must2[T any](v T, err error) T {
	must(err)
	return v
}

func call(method, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, *server+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct {
			Error struct{ Code, Message string }
		}
		json.NewDecoder(res.Body).Decode(&e)
		return fmt.Errorf("%s %s: %d %s %s", method, path, res.StatusCode, e.Error.Code, e.Error.Message)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func writeOutputs() {
	f, err := os.Create(*out + ".csv")
	must(err)
	w := csv.NewWriter(f)
	must(w.Write([]string{"profile", "metric", "run", "value", "unit"}))
	must(w.WriteAll(rows))
	must(f.Close())

	var md strings.Builder
	fmt.Fprintf(&md, "# Hasil benchmark server, end-to-end, dan SIMD\n\n")
	fmt.Fprintf(&md, "- Waktu: %s\n- Mesin: %s/%s, %d CPU\n- Runtime: %s\n- Library: %s\n- Pengukuran: %d pemanasan + %d run, timer monotonik (time.Since), P95 nearest-rank\n",
		time.Now().Format(time.RFC3339), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.Version(), client.Library, *warmup, *runs)
	if *server == "" {
		md.WriteString("- End-to-end: tidak dijalankan (flag -server kosong)\n")
	} else {
		fmt.Fprintf(&md, "- End-to-end: server %s (HTTP + PostgreSQL)\n", *server)
	}
	md.WriteString("\n## Waktu\n\n| Profil | Metrik | Median (ms) | P95 (ms) |\n|---|---|---|---|\n")
	md.WriteString(timesMD.String())
	md.WriteString("\n## Ukuran\n\n| Profil | Artefak | Byte | KiB | Base64 (byte) | Base64 (KiB) |\n|---|---|---|---|---|---|\n")
	md.WriteString(sizesMD.String())
	must(os.WriteFile(*out+".md", []byte(md.String()), 0o644))
	fmt.Printf("data mentah: %s.csv, ringkasan: %s.md\n", *out, *out)
}
