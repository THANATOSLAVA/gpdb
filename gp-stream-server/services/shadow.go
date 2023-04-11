/*
Package services provodes some functional primitives and each of that is an implementation of one or more interfaces.

The package should not import any sub-packages in gpss except the root package.
If a primitive's implementation rely on other primitives, should import interface definition from root package.
*/
package services

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base32"
	"errors"

	gpss "github.com/pivotal/gp-stream-server"
)

const (
	defaultAESKey   = "winter is coming"
	defaultIVString = "long live friendship"
)

var (
	aesKey256          [32]byte
	aesIV              []byte
	errUnpaddingFailed = errors.New("decrypt failed, perhaps you are using different keys to encrypt and decrypt")
	baseEncoder        = base32.StdEncoding.WithPadding(base32.NoPadding)
)

// NewIntelligencer returns a new Intelligencer which is an implementation using AES256 CBC mode with PKCS7 padding algorithm.
func NewIntelligencer() (*Intelligencer, error) {
	return &Intelligencer{}, nil
}

// Intelligencer is an implementation of IntelligenceService.
type Intelligencer struct{}

// Encrypt encrypts the text to ciphertext using key, if key is empty, a default key is used.
func (i *Intelligencer) Encrypt(ctx context.Context, kt *gpss.KeyText) (ciphertext string, err error) {
	// padding
	var textBytes = pkcs7Padding([]byte(kt.GetText()), aes.BlockSize)
	var keyBytes = []byte(kt.GetKey())
	var ciphertextBytes []byte
	// encrypt
	if ciphertextBytes, err = i.encrypt(keyBytes, textBytes); nil != err {
		return
	}
	ciphertext = base32Encode(ciphertextBytes) // base32 encode
	return
}

// Decrypt decrypts the ciphertext to text using key, if key is empty, a default key is used.
func (i *Intelligencer) Decrypt(ctx context.Context, kt *gpss.KeyText) (text string, err error) {
	var keyBytes = []byte(kt.GetKey())
	var ciphertextBytes []byte
	// base32 decode
	if ciphertextBytes, err = base32Decode(kt.GetText()); nil != err {
		return
	}
	// decrypt
	ciphertextBytes, err = i.decrypt(keyBytes, ciphertextBytes)
	if nil != err {
		return
	}
	// unpadding
	ciphertextBytes, err = pkcs7Unpadding(ciphertextBytes)
	text = string(ciphertextBytes)
	return
}

func (i *Intelligencer) encrypt(key []byte, text []byte) (ciphertext []byte, err error) {
	ciphertext = make([]byte, len(text))
	block, err := newBlock(key)
	if nil != err {
		return
	}
	mode := cipher.NewCBCEncrypter(block, aesIV)
	mode.CryptBlocks(ciphertext, text)
	return
}

func (i *Intelligencer) decrypt(key []byte, ciphertext []byte) (text []byte, err error) {
	text = make([]byte, len(ciphertext))
	block, err := newBlock(key)
	if nil != err {
		return
	}
	mode := cipher.NewCBCDecrypter(block, aesIV)
	mode.CryptBlocks(text, ciphertext)
	return
}

func newBlock(key []byte) (block cipher.Block, err error) {
	var key256 [32]byte
	if 0 == len(key) {
		key256 = aesKey256
	} else {
		key256 = sha256.Sum256(key)
	}
	key = key256[:]
	block, err = aes.NewCipher(key)
	return
}

// pkcs7Padding use PKCS7 to fill data blcok
// https://tools.ietf.org/html/rfc5652#section-6.3
func pkcs7Padding(text []byte, blockSize int) []byte {
	padding := blockSize - len(text)%blockSize
	padtext := bytes.Repeat([]byte{byte(padding)}, padding)
	return append(text, padtext...)
}

// pkcs7Unpadding use PKCS7 to unpad data blcok
func pkcs7Unpadding(text []byte) ([]byte, error) {
	length := len(text)
	unpadding := int(text[length-1])
	var rest = length - unpadding
	if rest < 0 {
		return text, errUnpaddingFailed
	}
	return text[:rest], nil
}

func base32Encode(data []byte) string {
	return baseEncoder.EncodeToString(data)
}

func base32Decode(s string) ([]byte, error) {
	return baseEncoder.DecodeString(s)
}

func init() {
	aesKey256 = sha256.Sum256([]byte(defaultAESKey))
	ivBytes := sha256.Sum256([]byte(defaultIVString))
	aesIV = ivBytes[:aes.BlockSize]
}
