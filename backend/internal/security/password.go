package security

import (
	"errors"

	"github.com/alexedwards/argon2id"
)

var (
	passwordParams = &argon2id.Params{
		Memory:      19 * 1024,
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	}
	errInvalidEncodedHash = errors.New("security.VerifyPassword: invalid encoded hash")
	dummyPasswordHash     = "$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

// DummyVerify performs the same Argon2id work as VerifyPassword and discards
// the result, so logins for unknown users take just as long.
func DummyVerify(password string) {
	_, _ = argon2id.ComparePasswordAndHash(password, dummyPasswordHash)
}

func HashPassword(password string) (string, error) {
	return argon2id.CreateHash(password, passwordParams)
}

func VerifyPassword(password string, encodedHash string) (bool, error) {
	params, salt, key, err := argon2id.DecodeHash(encodedHash)
	if err != nil {
		return false, errInvalidEncodedHash
	}
	if params.Memory < 8*uint32(params.Parallelism) ||
		params.Memory > 256*1024 ||
		params.Iterations == 0 || params.Iterations > 10 ||
		params.Parallelism == 0 || params.Parallelism > 16 ||
		len(salt) != int(passwordParams.SaltLength) ||
		len(key) != int(passwordParams.KeyLength) {
		return false, errInvalidEncodedHash
	}
	match, err := argon2id.ComparePasswordAndHash(password, encodedHash)
	if err != nil {
		return false, errInvalidEncodedHash
	}
	return match, nil
}
