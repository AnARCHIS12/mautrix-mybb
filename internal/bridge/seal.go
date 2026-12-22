package bridge

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
)

// sealer encrypts forum session tokens at rest, bound to the Matrix account that owns them.
type sealer struct{ aead cipher.AEAD }

func newSealer(secret string) (sealer, error) {
	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return sealer{}, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return sealer{aead: aead}, err
}

func (s sealer) seal(plain, owner string) []byte {
	return s.aead.Seal(nil, nil, []byte(plain), []byte(owner))
}

func (s sealer) open(sealed []byte, owner string) (string, error) {
	plain, err := s.aead.Open(nil, nil, sealed, []byte(owner))
	return string(plain), err
}
