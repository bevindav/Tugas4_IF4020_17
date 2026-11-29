package client

import (
	"math"
	"testing"

	crypt "tugas4-if4020-17/internal/crypto"
)

func newAccount(t *testing.T) *Account {
	params, err := crypt.Parameters("compact")
	if err != nil {
		t.Fatal(err)
	}
	keys, _, _ := GenerateKeys(params)
	return &Account{Meta{UserID: "u1", Profile: "compact"}, keys, NewIDMap()}
}

func TestRoundTrip(t *testing.T) {
	a := newAccount(t)
	for _, v := range []float64{0, 50000, 12345.67, -78000.5} {
		ct, err := a.Keys.Encrypt([]float64{v})
		if err != nil {
			t.Fatal(err)
		}
		b64, _ := EncodeCiphertext(ct)
		back, _ := ParseCiphertext(b64)
		got, err := a.Keys.Decrypt(back, 1)
		if err != nil || math.Abs(got[0]-v) > 1e-3 {
			t.Fatalf("%v -> %v %v", v, got, err)
		}
	}
}

func TestSaveLoadZip(t *testing.T) {
	a := newAccount(t)
	a.IDMap.Extend([]string{"b", "a"}, []string{"D1"})
	dir := t.TempDir()
	if err := SaveAccount(dir, a); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadAccount(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := ExportZip(loaded)
	b, err := ImportZip(data)
	if err != nil {
		t.Fatal(err)
	}
	ct, _ := a.Keys.Encrypt([]float64{42})
	got, _ := b.Keys.Decrypt(ct, 1)
	if math.Abs(got[0]-42) > 1e-3 || b.IDMap.Products["a"] != 1 || b.IDMap.Products["b"] != 2 {
		t.Fatalf("got %v map %v", got, b.IDMap)
	}
}

func TestWrongKey(t *testing.T) {
	a, b := newAccount(t), newAccount(t)
	ct, _ := a.Keys.Encrypt([]float64{100000})
	got, _ := b.Keys.Decrypt(ct, 1)
	if math.Abs(got[0]-100000) < 1 {
		t.Fatal("decryption with another key should fail")
	}
}

func TestIDMap(t *testing.T) {
	m := NewIDMap()
	m.Extend([]string{"x", "a"}, []string{"D"})
	m.Extend([]string{"b"}, nil)
	if m.Products["a"] != 1 || m.Products["x"] != 2 || m.Products["b"] != 3 || m.Discounts[""] != 0 {
		t.Fatal(m)
	}
	if r := Recover(2.0000003, m.Products); !r.Known || r.ID != "x" {
		t.Fatal(r)
	}
	if r := Recover(2.4, m.Products); r.Clean {
		t.Fatal(r)
	}
}
