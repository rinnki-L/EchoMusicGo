package airplay

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"testing"
)

func TestEncryptAESKey(t *testing.T) {
	key := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	out1, err := encryptAESKey(key)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if len(out1) != 256 {
		t.Fatalf("ciphertext len=%d want 256", len(out1))
	}
	out2, err := encryptAESKey(key)
	if err != nil {
		t.Fatalf("encrypt2: %v", err)
	}
	if bytes.Equal(out1, out2) {
		t.Fatal("OAEP should be randomized")
	}
}

func TestEncryptRAOPPayload(t *testing.T) {
	key := [16]byte{0x42}
	iv := [16]byte{0x24}
	payload := make([]byte, 20)
	for i := range payload {
		payload[i] = byte(i)
	}
	out := encryptRAOPPayload(key, iv, payload)
	if len(out) != len(payload) {
		t.Fatalf("len=%d want %d", len(out), len(payload))
	}
	if !bytes.Equal(out[16:], payload[16:]) {
		t.Fatal("tail must pass through")
	}
	block, _ := aes.NewCipher(key[:])
	dec := make([]byte, 16)
	cipher.NewCBCDecrypter(block, iv[:]).CryptBlocks(dec, out[:16])
	if !bytes.Equal(dec, payload[:16]) {
		t.Fatalf("decrypted=% x want % x", dec, payload[:16])
	}
	// Short payload passes through untouched.
	short := []byte{1, 2, 3}
	if got := encryptRAOPPayload(key, iv, short); !bytes.Equal(got, short) {
		t.Fatalf("short=% x", got)
	}
}
