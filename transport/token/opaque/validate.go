package opaque

import (
	"reflect"

	"github.com/alexfalkowski/go-service/v4/config/validate"
)

func newValidation() validate.ValidationResult {
	return validate.ValidationResult{Validation: validate.Validation{Tag: "opaque_tokens", Func: validateTokens}}
}

func validateTokens(fl validate.FieldLevel) bool {
	tokens, ok := reflect.TypeAssert[Tokens](fl.Field())
	return ok && tokens.Validate() == nil
}
