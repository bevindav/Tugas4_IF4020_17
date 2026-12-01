package main

import (
	"encoding/base64"
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/tuneinsight/lattigo/v5/core/rlwe"

	"tugas4-if4020-17/internal/client"
	crypt "tugas4-if4020-17/internal/crypto"
)

var (
	warmup = flag.Int("warmup", 5, "warm-up runs, not recorded")
	runs   = flag.Int("runs", 30, "recorded runs per metric")
	out    = flag.String("out", "clientbench.csv", "raw data CSV")
	rows   [][]string
)

func measure(profile, metric string, f func()) {
	for range *warmup {
		f()
	}
	samples := make([]float64, *runs)
	for i := range samples {
		start := time.Now()
		f()
		samples[i] = float64(time.Since(start).Nanoseconds()) / 1e6
		rows = append(rows, []string{profile, metric, strconv.Itoa(i + 1), strconv.FormatFloat(samples[i], 'f', 4, 64), "ms"})
	}
	slices.Sort(samples)
	median := samples[len(samples)/2]
	if len(samples)%2 == 0 {
		median = (samples[len(samples)/2-1] + samples[len(samples)/2]) / 2
	}
	p95 := samples[int(math.Ceil(0.95*float64(len(samples))))-1]
	fmt.Printf("  %-22s median %9.3f ms   p95 %9.3f ms\n", metric, median, p95)
}

func size(profile, name string, data []byte) {
	b64 := base64.StdEncoding.EncodedLen(len(data))
	rows = append(rows, []string{profile, "size_" + name, "0", strconv.Itoa(len(data)), "bytes"}, []string{profile, "size_" + name + "_base64", "0", strconv.Itoa(b64), "bytes"})
	fmt.Printf("  %-22s %10d byte   base64 %10d\n", name, len(data), b64)
}

func main() {
	flag.Parse()
	if *runs < 30 {
		fmt.Fprintln(os.Stderr, "runs must be at least 30")
		os.Exit(1)
	}
	for _, profile := range crypt.ProfileNames() {
		params, err := crypt.Parameters(profile)
		if err != nil {
			panic(err)
		}
		fmt.Printf("== %s (N=2^%d, %d pemanasan, %d run)\n", profile, params.LogN(), *warmup, *runs)
		keys, _, _ := client.GenerateKeys(params)
		ct, _ := keys.Encrypt([]float64{12345.67})
		kgen := rlwe.NewKeyGenerator(params)
		measure(profile, "keygen_sk_pk", func() { kgen.GenKeyPairNew() })
		measure(profile, "keygen_rk", func() { kgen.GenRelinearizationKeyNew(keys.SK) })
		measure(profile, "encrypt", func() { keys.Encrypt([]float64{12345.67}) })
		measure(profile, "decrypt", func() { keys.Decrypt(ct, 1) })
		measure(profile, "encrypt_8x_single", func() {
			for range 8 {
				keys.Encrypt([]float64{1})
			}
		})
		measure(profile, "encrypt_simd_8slot", func() { keys.Encrypt([]float64{1, 2, 3, 4, 5, 6, 7, 8}) })

		account := &crypt.Account{Parameters: params, PublicKey: keys.PK, RelinKey: keys.RLK}
		balance, _ := keys.Encrypt([]float64{100000})
		balanceData, _ := balance.MarshalBinary()
		qty, _ := keys.Encrypt([]float64{2})
		qtyData, _ := qty.MarshalBinary()
		meta, _ := keys.Encrypt([]float64{1, 2, 1})
		metaData, _ := meta.MarshalBinary()
		_, after, err := crypt.EvaluateTransaction(account, balanceData, qtyData, metaData, 12500, 0.1, 500)
		if err != nil {
			panic(err)
		}
		paramsData, skData, pkData, rlkData, _ := keys.Marshal()
		size(profile, "parameters", paramsData)
		size(profile, "secret_key", skData)
		size(profile, "public_key", pkData)
		size(profile, "relinearization_key", rlkData)
		size(profile, "ct_balance_fresh", balanceData)
		size(profile, "ct_balance_after_tx", after)
		size(profile, "ct_metadata", metaData)
	}
	f, err := os.Create(*out)
	if err != nil {
		panic(err)
	}
	w := csv.NewWriter(f)
	w.Write([]string{"profile", "metric", "run", "value", "unit"})
	w.WriteAll(rows)
	f.Close()
	fmt.Println("data mentah:", *out)
}
