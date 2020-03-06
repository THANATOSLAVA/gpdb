// Package gpss is the root package of greenplum stream server.
//
// This package provides specifications, interfaces, and the global consts or variables.
// Any subpackages could import this package, but not vice versa.
// Any business logics should not be implemented in this package.
// The functions should be global or something related to the type defined in the package.
// Most interfaces should use context.Context as the first argument in its functions.
package gpss

import "context"

// IntelligenceService encrypts and decrypts using key
type IntelligenceService interface {
	Encrypt(ctx context.Context, keyAndText *KeyText) (ciphertext string, err error)
	Decrypt(ctx context.Context, keyAndCiphertext *KeyText) (text string, err error)
}

// NewKeyText return an KeyText instance.
func NewKeyText(key, text string) *KeyText {
	return &KeyText{
		key:  key,
		text: text,
	}
}

// KeyText is the key and text/ciphertext for encryption or decryption.
type KeyText struct {
	key  string
	text string
}

// GetKey returns the key
func (kt *KeyText) GetKey() string {
	return kt.key
}

// GetText returns the text
func (kt *KeyText) GetText() string {
	return kt.text
}
