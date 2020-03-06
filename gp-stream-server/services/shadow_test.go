package services

import (
	"context"
	"fmt"
	"testing"

	gpss "github.com/pivotal/gp-stream-server"
)

func TestEncryptAndDecrypt(t *testing.T) {
	var ctx = context.Background()
	var intelligencer, _ = NewIntelligencer()
	cases := []struct {
		key  string
		text string
	}{
		{"a key", "a password"},
		{"", "a password"},
		{"", "xmen"},
		{"key", ""},
		{"", ""},
	}

	for _, c := range cases {
		kt := gpss.NewKeyText(c.key, c.text)
		ciphertext, err := intelligencer.Encrypt(ctx, kt)
		if nil != err {
			t.Error(err)
			continue
		}
		fmt.Printf("cipher text: %v\n", ciphertext)
		kt = gpss.NewKeyText(c.key, ciphertext)
		text, err := intelligencer.Decrypt(ctx, kt)
		if nil != err {
			t.Error(err)
			continue
		}
		if text != c.text {
			t.Errorf("Encrypt and Decrypt failed, got %s, want %s", text, c.text)
		}
	}
}
