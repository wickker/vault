package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

func encryptRaw(t *testing.T, padded []byte) string {
	t.Helper()
	block, err := aes.NewCipher(testKey)
	if err != nil {
		t.Fatal(err)
	}
	iv := make([]byte, aes.BlockSize)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return hex.EncodeToString(append(iv, out...))
}

func TestDecryptRoundTrip(t *testing.T) {
	for _, plain := range []string{"", "hunter2", strings.Repeat("x", aes.BlockSize), strings.Repeat("y", 100)} {
		enc, err := Encrypt(plain, testKey)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decrypt(enc, testKey)
		if err != nil || got != plain {
			t.Fatalf("Decrypt(Encrypt(%q)) = %q, %v", plain, got, err)
		}
	}
}

func TestDecryptRejectsBadInput(t *testing.T) {
	block := strings.Repeat("00", aes.BlockSize)
	badPadByte := append([]byte(strings.Repeat("a", 14)), 2, 3)
	zeroPad := append([]byte(strings.Repeat("a", 15)), 0)
	overPad := append([]byte(strings.Repeat("a", 15)), 17)

	tests := []struct {
		name  string
		input string
		want  error
	}{
		{"not hex", "zz" + block + block, hex.InvalidByteError('z')},
		{"odd length hex", block + block + "0", hex.ErrLength},
		{"empty", "", errCipherTextLength},
		{"IV only", block, errCipherTextLength},
		{"IV plus partial block", block + "00", errCipherTextLength},
		{"not a block multiple", block + block + "00", errCipherTextLength},
		{"padding byte zero", encryptRaw(t, zeroPad), errPadding},
		{"padding byte over block size", encryptRaw(t, overPad), errPadding},
		{"padding bytes disagree", encryptRaw(t, badPadByte), errPadding},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Decrypt(tt.input, testKey)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Decrypt() = %q, %v; want error %v", got, err, tt.want)
			}
		})
	}
}

func FuzzDecrypt(f *testing.F) {
	enc, err := Encrypt("hunter2", testKey)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(enc)
	f.Add("")
	f.Add(strings.Repeat("00", 2*aes.BlockSize))
	f.Fuzz(func(t *testing.T, input string) {
		_, _ = Decrypt(input, testKey)
	})
}
