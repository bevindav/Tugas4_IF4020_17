package crypto

import (
	"testing"

	"github.com/tuneinsight/lattigo/v5/core/rlwe"
)

func TestValidateCiphertextRejectsMalformed(t *testing.T) {
	params, err := Parameters("compact")
	if err != nil {
		t.Fatal(err)
	}
	_, pk := rlwe.NewKeyGenerator(params).GenKeyPairNew()
	account := &Account{Parameters: params, PublicKey: pk}
	data, err := EncryptVector(account, []float64{1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateCiphertext(params, data); err != nil {
		t.Fatalf("valid ciphertext rejected: %v", err)
	}
	for name, bad := range map[string][]byte{
		"half":     data[:len(data)/2],
		"header":   data[:64],
		"garbage":  []byte("bukan ciphertext lattigo"),
		"trailing": append(append([]byte{}, data...), 0),
	} {
		if _, err := ValidateCiphertext(params, bad); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
