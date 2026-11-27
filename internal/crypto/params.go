package crypto

import (
	"fmt"

	"github.com/tuneinsight/lattigo/v5/he/hefloat"
)

func Parameters(profile string) (hefloat.Parameters, error) {
	literal := hefloat.ParametersLiteral{LogDefaultScale: 45, LogP: []int{61}}
	switch profile {
	case "compact":
		literal.LogN = 14
		literal.LogQ = []int{55, 45, 45, 45, 45}
	case "standard":
		literal.LogN = 15
		literal.LogQ = []int{55, 45, 45, 45, 45}
	default:
		return hefloat.Parameters{}, fmt.Errorf("unknown CKKS profile %q", profile)
	}
	return hefloat.NewParametersFromLiteral(literal)
}

func ProfileNames() []string {
	return []string{"compact", "standard"}
}
