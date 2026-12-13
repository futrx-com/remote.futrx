package runner

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// keyValidator checks a key of an api-key method, whose form has one
// field, through the adapter's KeyValidator, the way service/auth's
// APIKeyService asks: the format before a stored key is used, and the key
// with the vendor before a new one is saved.
type keyValidator struct {
	validator adapter.KeyValidator
	method    adapter.SignInMethod
}

var (
	_ auth.APIKeyValidator       = keyValidator{}
	_ auth.APIKeyFormatValidator = keyValidator{}
)

// ValidateAPIKeyFormat rejects a key of the wrong kind without network
// access.
func (v keyValidator) ValidateAPIKeyFormat(key string) error {
	return v.validator.ValidateKeyFormat(v.method.ID, methodKeys(v.method, key))
}

// ValidateAPIKey checks a new key's format, then the key with the vendor.
func (v keyValidator) ValidateAPIKey(ctx context.Context, key string) error {
	keys := methodKeys(v.method, key)
	if err := v.validator.ValidateKeyFormat(v.method.ID, keys); err != nil {
		return err
	}
	return v.validator.ValidateKey(ctx, v.method.ID, keys)
}

// methodKeys returns key as the values of method's one-field form, by
// variable name, or none for an empty key.
func methodKeys(method adapter.SignInMethod, key string) map[string]string {
	if key == "" || len(method.Key.Fields) == 0 {
		return nil
	}
	return map[string]string{method.Key.Fields[0].EnvVar: key}
}

// keyEnvironment returns the variables a run of method with keys receives:
// the method's fixed variables, then each key in its own.
func keyEnvironment(method adapter.SignInMethod, keys map[string]string) []string {
	if len(keys) == 0 {
		return nil
	}
	environment := append([]string(nil), method.Key.Env...)
	for _, field := range method.Key.Fields {
		if value, ok := keys[field.EnvVar]; ok {
			environment = append(environment, field.EnvVar+"="+value)
		}
	}
	return environment
}
