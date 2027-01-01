package opaque

import (
	"github.com/alexfalkowski/go-service/v4/config/validate"
	"github.com/alexfalkowski/go-service/v4/strings"
)

func newValidation() validate.ValidationResult {
	return validate.ValidationResult{Validation: validate.Validation{Tag: "opaque_registry", Func: validateRegistry}}
}

func validateRegistry(fl validate.FieldLevel) bool {
	return validSource(fl.Field().String())
}

func validSource(source string) bool {
	kind, name, ok := strings.CutColon(source)
	return ok && (kind == "file" || kind == "env") && !strings.IsEmpty(name)
}
