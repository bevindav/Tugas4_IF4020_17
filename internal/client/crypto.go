package client

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/tuneinsight/lattigo/v5/core/rlwe"
	"github.com/tuneinsight/lattigo/v5/he/hefloat"
)

type Keys struct {
	Params hefloat.Parameters
	SK     *rlwe.SecretKey
	PK     *rlwe.PublicKey
	RLK    *rlwe.RelinearizationKey
}

func GenerateKeys(params hefloat.Parameters) (k *Keys, pairTime, relinTime time.Duration) {
	kgen := rlwe.NewKeyGenerator(params)
	start := time.Now()
	sk, pk := kgen.GenKeyPairNew()
	pairTime = time.Since(start)
	start = time.Now()
	rlk := kgen.GenRelinearizationKeyNew(sk)
	return &Keys{params, sk, pk, rlk}, pairTime, time.Since(start)
}

func (k *Keys) Encrypt(values []float64) (*rlwe.Ciphertext, error) {
	pt := hefloat.NewPlaintext(k.Params, k.Params.MaxLevel())
	if err := hefloat.NewEncoder(k.Params).Encode(values, pt); err != nil {
		return nil, err
	}
	return rlwe.NewEncryptor(k.Params, k.PK).EncryptNew(pt)
}

func (k *Keys) Decrypt(ct *rlwe.Ciphertext, n int) ([]float64, error) {
	if ct.Value[0].N() != k.Params.N() || ct.Level() > k.Params.MaxLevel() {
		return nil, errors.New("ciphertext does not match account parameters")
	}
	values := make([]float64, k.Params.MaxSlots())
	if err := hefloat.NewEncoder(k.Params).Decode(rlwe.NewDecryptor(k.Params, k.SK).DecryptNew(ct), values); err != nil {
		return nil, err
	}
	for i := range values[:n] {
		if math.IsNaN(values[i]) || math.IsInf(values[i], 0) {
			values[i] = 0
		}
	}
	return values[:n], nil
}

func (k *Keys) Marshal() (params, sk, pk, rlk []byte, err error) {
	if params, err = k.Params.MarshalBinary(); err != nil {
		return
	}
	if sk, err = k.SK.MarshalBinary(); err != nil {
		return
	}
	if pk, err = k.PK.MarshalBinary(); err != nil {
		return
	}
	rlk, err = k.RLK.MarshalBinary()
	return
}

func UnmarshalKeys(params, sk, pk, rlk []byte) (*Keys, error) {
	k := &Keys{SK: new(rlwe.SecretKey), PK: new(rlwe.PublicKey), RLK: new(rlwe.RelinearizationKey)}
	err := errors.Join(k.Params.UnmarshalBinary(params), k.SK.UnmarshalBinary(sk), k.PK.UnmarshalBinary(pk), k.RLK.UnmarshalBinary(rlk))
	if err != nil {
		return nil, err
	}
	if k.SK.Value.Q.N() != k.Params.N() || k.PK.Value[0].Q.N() != k.Params.N() {
		return nil, errors.New("keys do not match parameters")
	}
	return k, nil
}

func ParseCiphertext(b64 string) (*rlwe.Ciphertext, error) {
	data, err := base64.StdEncoding.Strict().DecodeString(b64)
	if err != nil {
		return nil, err
	}
	ct := new(rlwe.Ciphertext)
	if err := ct.UnmarshalBinary(data); err != nil {
		return nil, err
	}
	if ct.MetaData == nil || len(ct.Value) != 2 {
		return nil, errors.New("invalid ciphertext")
	}
	return ct, nil
}

func EncodeCiphertext(ct *rlwe.Ciphertext) (string, error) {
	data, err := ct.MarshalBinary()
	return base64.StdEncoding.EncodeToString(data), err
}

type CtInfo struct {
	Ref       string  `json:"ref"`
	Preview   string  `json:"preview"`
	SizeBytes int     `json:"size_bytes"`
	Base64Len int     `json:"base64_len"`
	Level     int     `json:"level"`
	LogScale  float64 `json:"log2_scale"`
}

func describe(ct *rlwe.Ciphertext, b64 string) CtInfo {
	sum := sha256.Sum256([]byte(b64))
	info := CtInfo{Ref: hex.EncodeToString(sum[:12]), Preview: b64, Base64Len: len(b64), Level: ct.Level()}
	info.SizeBytes = len(b64)/4*3 - strings.Count(b64[max(0, len(b64)-2):], "=")
	if len(b64) > 96 {
		info.Preview = b64[:32] + "..." + b64[len(b64)-48:]
	}
	if s := ct.Scale.Float64(); s > 0 {
		info.LogScale = math.Round(math.Log2(s)*100) / 100
	}
	return info
}
