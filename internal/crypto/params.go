package crypto

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/tuneinsight/lattigo/v5/he/hefloat"
)

//go:embed profiles.json
var profilesJSON []byte

type profileConfig struct {
	LogN         int   `json:"log_n"`
	LogQ         []int `json:"log_q"`
	LogP         []int `json:"log_p"`
	DefaultScale int   `json:"log_default_scale"`
}

func Parameters(profile string) (hefloat.Parameters, error) {
	var profiles map[string]profileConfig
	if err := json.Unmarshal(profilesJSON, &profiles); err != nil {
		return hefloat.Parameters{}, fmt.Errorf("load CKKS profiles: %w", err)
	}
	config, ok := profiles[profile]
	if !ok {
		return hefloat.Parameters{}, fmt.Errorf("unknown CKKS profile %q", profile)
	}
	literal := hefloat.ParametersLiteral{LogN: config.LogN, LogQ: config.LogQ, LogP: config.LogP, LogDefaultScale: config.DefaultScale}
	return hefloat.NewParametersFromLiteral(literal)
}

func ProfileNames() []string {
	return []string{"compact", "standard"}
}
