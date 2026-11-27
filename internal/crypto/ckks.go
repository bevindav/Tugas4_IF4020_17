package crypto

import (
	"fmt"
	"math"

	"github.com/tuneinsight/lattigo/v5/core/rlwe"
	"github.com/tuneinsight/lattigo/v5/he/hefloat"
)

type Account struct {
	Parameters hefloat.Parameters
	PublicKey  *rlwe.PublicKey
	RelinKey   *rlwe.RelinearizationKey
	GaloisKeys []*rlwe.GaloisKey
}

func LoadAccount(profile string, paramsData, publicData, relinData []byte, galoisData [][]byte) (*Account, error) {
	want, err := Parameters(profile)
	if err != nil {
		return nil, err
	}
	var got hefloat.Parameters
	if err := got.UnmarshalBinary(paramsData); err != nil {
		return nil, fmt.Errorf("invalid CKKS parameters: %w", err)
	}
	if !got.Equal(&want) {
		return nil, fmt.Errorf("CKKS parameters do not match profile %q", profile)
	}
	pk := new(rlwe.PublicKey)
	if err := pk.UnmarshalBinary(publicData); err != nil {
		return nil, fmt.Errorf("invalid public key: %w", err)
	}
	if len(pk.Value) != 2 || pk.Value[0].Q.N() != got.N() || pk.Value[1].Q.N() != got.N() || pk.Value.LevelQ() != got.MaxLevel() || pk.Value.LevelP() != got.MaxLevelP() {
		return nil, fmt.Errorf("public key does not match CKKS profile %q", profile)
	}
	rlk := new(rlwe.RelinearizationKey)
	if err := rlk.UnmarshalBinary(relinData); err != nil {
		return nil, fmt.Errorf("invalid relinearization key: %w", err)
	}
	if !validGadgetKey(rlk.GadgetCiphertext, got.N()) || rlk.LevelQ() != got.MaxLevel() || rlk.LevelP() != got.MaxLevelP() {
		return nil, fmt.Errorf("relinearization key does not match CKKS profile %q", profile)
	}
	galoisKeys := make([]*rlwe.GaloisKey, len(galoisData))
	for i, data := range galoisData {
		galoisKeys[i] = new(rlwe.GaloisKey)
		if err := galoisKeys[i].UnmarshalBinary(data); err != nil {
			return nil, fmt.Errorf("invalid inner-sum key: %w", err)
		}
		if !validGadgetKey(galoisKeys[i].GadgetCiphertext, got.N()) || galoisKeys[i].NthRoot != got.RingQ().NthRoot() || galoisKeys[i].LevelQ() != got.MaxLevel() || galoisKeys[i].LevelP() != got.MaxLevelP() {
			return nil, fmt.Errorf("inner-sum key does not match CKKS profile %q", profile)
		}
	}
	return &Account{Parameters: got, PublicKey: pk, RelinKey: rlk, GaloisKeys: galoisKeys}, nil
}

func validGadgetKey(key rlwe.GadgetCiphertext, n int) bool {
	return len(key.Value) > 0 && len(key.Value[0]) > 0 && len(key.Value[0][0]) > 0 && key.Value[0][0][0].Q.N() == n
}

func ValidateCiphertext(params hefloat.Parameters, data []byte) (*rlwe.Ciphertext, error) {
	ct := new(rlwe.Ciphertext)
	if err := ct.UnmarshalBinary(data); err != nil {
		return nil, fmt.Errorf("invalid ciphertext: %w", err)
	}
	if ct.MetaData == nil || len(ct.Value) != 2 || ct.Value[0].N() != params.N() || ct.Value[1].N() != params.N() {
		return nil, fmt.Errorf("ciphertext does not match CKKS profile")
	}
	if ct.Degree() != 1 || ct.Level() < 2 || ct.Level() > params.MaxLevel() {
		return nil, fmt.Errorf("ciphertext degree or level is invalid")
	}
	if math.IsNaN(ct.Scale.Float64()) || math.IsInf(ct.Scale.Float64(), 0) || ct.Scale.Float64() <= 0 || !ct.Scale.InDelta(params.DefaultScale(), 20) || !ct.IsBatched {
		return nil, fmt.Errorf("ciphertext encoding or scale is invalid")
	}
	return ct, nil
}

func EncryptVector(account *Account, values []float64) ([]byte, error) {
	if len(values) == 0 || len(values) > account.Parameters.MaxSlots() {
		return nil, fmt.Errorf("vector size is outside CKKS slot capacity")
	}
	encoder := hefloat.NewEncoder(account.Parameters)
	pt := hefloat.NewPlaintext(account.Parameters, account.Parameters.MaxLevel())
	if err := encoder.Encode(values, pt); err != nil {
		return nil, err
	}
	ct, err := rlwe.NewEncryptor(account.Parameters, account.PublicKey).EncryptNew(pt)
	if err != nil {
		return nil, err
	}
	return ct.MarshalBinary()
}

func EvaluateTopup(account *Account, balanceData, amountData []byte) ([]byte, error) {
	balance, err := ValidateCiphertext(account.Parameters, balanceData)
	if err != nil {
		return nil, err
	}
	amount, err := ValidateCiphertext(account.Parameters, amountData)
	if err != nil {
		return nil, err
	}
	eval := hefloat.NewEvaluator(account.Parameters, rlwe.NewMemEvaluationKeySet(account.RelinKey))
	if err := align(eval, balance, amount); err != nil {
		return nil, err
	}
	result, err := eval.AddNew(balance, amount)
	if err != nil {
		return nil, err
	}
	return result.MarshalBinary()
}

func EvaluateTransaction(account *Account, balanceData, quantityData, metadataData []byte, price, discount, fixed float64) (totalData, balanceResult []byte, err error) {
	balance, err := ValidateCiphertext(account.Parameters, balanceData)
	if err != nil {
		return nil, nil, err
	}
	quantity, err := ValidateCiphertext(account.Parameters, quantityData)
	if err != nil {
		return nil, nil, err
	}
	if _, err = ValidateCiphertext(account.Parameters, metadataData); err != nil {
		return nil, nil, fmt.Errorf("invalid metadata ciphertext: %w", err)
	}
	if quantity.Level() < 2 {
		return nil, nil, fmt.Errorf("quantity ciphertext has insufficient multiplicative depth")
	}
	eval := hefloat.NewEvaluator(account.Parameters, rlwe.NewMemEvaluationKeySet(account.RelinKey))
	priceCT, err := EncryptVector(account, []float64{price})
	if err != nil {
		return nil, nil, err
	}
	factorCT, err := EncryptVector(account, []float64{1 - discount})
	if err != nil {
		return nil, nil, err
	}
	fixedCT, err := EncryptVector(account, []float64{fixed})
	if err != nil {
		return nil, nil, err
	}
	priceCipher, err := ValidateCiphertext(account.Parameters, priceCT)
	if err != nil {
		return nil, nil, err
	}
	amount, err := eval.MulRelinNew(priceCipher, quantity)
	if err != nil {
		return nil, nil, err
	}
	if err = eval.Rescale(amount, amount); err != nil {
		return nil, nil, err
	}
	factorCipher, err := ValidateCiphertext(account.Parameters, factorCT)
	if err != nil {
		return nil, nil, err
	}
	eval.DropLevel(factorCipher, factorCipher.Level()-amount.Level())
	if err = matchScale(eval, factorCipher, amount.Scale); err != nil {
		return nil, nil, err
	}
	amount, err = eval.MulRelinNew(amount, factorCipher)
	if err != nil {
		return nil, nil, err
	}
	if err = eval.Rescale(amount, amount); err != nil {
		return nil, nil, err
	}
	fixedCipher, err := ValidateCiphertext(account.Parameters, fixedCT)
	if err != nil {
		return nil, nil, err
	}
	eval.DropLevel(fixedCipher, fixedCipher.Level()-amount.Level())
	if err = matchScale(eval, fixedCipher, amount.Scale); err != nil {
		return nil, nil, err
	}
	total, err := eval.SubNew(amount, fixedCipher)
	if err != nil {
		return nil, nil, err
	}
	if err = align(eval, balance, total); err != nil {
		return nil, nil, err
	}
	newBalance, err := eval.SubNew(balance, total)
	if err != nil {
		return nil, nil, err
	}
	totalData, err = total.MarshalBinary()
	if err != nil {
		return nil, nil, err
	}
	balanceResult, err = newBalance.MarshalBinary()
	return totalData, balanceResult, err
}

func EvaluateBatch(account *Account, quantityData []byte, prices, discounts, fixed []float64) (totalData []byte, err error) {
	const batchSize = 8
	if len(prices) == 0 || len(prices) > batchSize || len(discounts) != len(prices) || len(fixed) != len(prices) {
		return nil, fmt.Errorf("batch must contain one to eight matching items")
	}
	quantity, err := ValidateCiphertext(account.Parameters, quantityData)
	if err != nil {
		return nil, err
	}
	if quantity.Level() < 2 {
		return nil, fmt.Errorf("quantity ciphertext has insufficient multiplicative depth")
	}
	priceSlots, factorSlots, fixedSlots := make([]float64, batchSize), make([]float64, batchSize), make([]float64, batchSize)
	for i := range prices {
		priceSlots[i], factorSlots[i], fixedSlots[i] = prices[i], 1-discounts[i], fixed[i]
	}
	priceData, err := EncryptVector(account, priceSlots)
	if err != nil {
		return nil, err
	}
	factorData, err := EncryptVector(account, factorSlots)
	if err != nil {
		return nil, err
	}
	fixedData, err := EncryptVector(account, fixedSlots)
	if err != nil {
		return nil, err
	}
	priceCT, err := ValidateCiphertext(account.Parameters, priceData)
	if err != nil {
		return nil, err
	}
	factorCT, err := ValidateCiphertext(account.Parameters, factorData)
	if err != nil {
		return nil, err
	}
	fixedCT, err := ValidateCiphertext(account.Parameters, fixedData)
	if err != nil {
		return nil, err
	}
	eval := hefloat.NewEvaluator(account.Parameters, rlwe.NewMemEvaluationKeySet(account.RelinKey))
	total, err := eval.MulRelinNew(priceCT, quantity)
	if err != nil {
		return nil, err
	}
	if err = eval.Rescale(total, total); err != nil {
		return nil, err
	}
	eval.DropLevel(factorCT, factorCT.Level()-total.Level())
	if err = matchScale(eval, factorCT, total.Scale); err != nil {
		return nil, err
	}
	total, err = eval.MulRelinNew(total, factorCT)
	if err != nil {
		return nil, err
	}
	if err = eval.Rescale(total, total); err != nil {
		return nil, err
	}
	eval.DropLevel(fixedCT, fixedCT.Level()-total.Level())
	if err = matchScale(eval, fixedCT, total.Scale); err != nil {
		return nil, err
	}
	total, err = eval.SubNew(total, fixedCT)
	if err != nil {
		return nil, err
	}
	totalData, err = total.MarshalBinary()
	return totalData, err
}

func align(eval *hefloat.Evaluator, left, right *rlwe.Ciphertext) error {
	level := min(left.Level(), right.Level())
	eval.DropLevel(left, left.Level()-level)
	eval.DropLevel(right, right.Level()-level)
	return matchScale(eval, right, left.Scale)
}

func matchScale(eval *hefloat.Evaluator, ct *rlwe.Ciphertext, scale rlwe.Scale) error {
	if ct.Scale.InDelta(scale, 20) {
		ct.Scale = scale
		return nil
	}
	return eval.SetScale(ct, scale)
}
