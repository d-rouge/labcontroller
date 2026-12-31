package assistant

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
)

// Vault seals the keys of the AI services, so that the database alone does not reveal them.
type Vault struct{ aead cipher.AEAD }

// NewVault takes 32 random bytes in base64, which must stay outside the database.
func NewVault(encoded string) (*Vault, error) {
	secret, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(secret) != 32 {
		return nil, errors.New("ASSISTANT_ENCRYPTION_KEY must be 32 bytes in base64")
	}
	defer clear(secret)
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, errors.New("prepare the encryption of the assistant key")
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, errors.New("prepare the encryption of the assistant key")
	}
	return &Vault{aead}, nil
}

// purpose ties a sealed key to its owner and service. A changed row can neither lend the key to someone else nor send it to another company.
func purpose(owner, service string) []byte {
	return []byte("labcontroller assistant key v1 " + owner + " " + service)
}

func (v *Vault) Seal(owner, service, key string) []byte {
	return v.aead.Seal(nil, nil, []byte(key), purpose(owner, service))
}

// Open fails when the encryption key has changed since the key was sealed.
func (v *Vault) Open(owner, service string, sealed []byte) (string, error) {
	key, err := v.aead.Open(nil, nil, sealed, purpose(owner, service))
	if err != nil {
		return "", errors.New("the stored assistant key cannot be decrypted")
	}
	return string(key), nil
}
