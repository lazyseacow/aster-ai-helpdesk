package conversation

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"
)

func pkcs7PadForTest(in []byte, blockSize int) []byte {
	pad := blockSize - len(in)%blockSize
	out := make([]byte, len(in)+pad)
	copy(out, in)
	for i := len(in); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}

func encryptFeishuForTest(keyMaterial, plain string) string {
	sum := sha256.Sum256([]byte(keyMaterial))
	block, _ := aes.NewCipher(sum[:])
	iv := make([]byte, aes.BlockSize)
	_, _ = rand.Read(iv)
	padded := pkcs7PadForTest([]byte(plain), aes.BlockSize)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(append(iv, out...))
}

func encryptWecomForTest(encodingKey, msg, corpID string) string {
	key, _ := wecomKey(encodingKey)
	block, _ := aes.NewCipher(key)
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len([]byte(msg))))
	plain := append(append(append(random, length...), []byte(msg)...), []byte(corpID)...)
	padded := pkcs7PadForTest(plain, 32)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out)
}

func TestFeishuEventCryptoAndSignature(t *testing.T) {
	const key, plain = "feishu-unit-key", `{"challenge":"abc"}`
	encrypted := encryptFeishuForTest(key, plain)
	got, err := decryptAESBase64(key, encrypted)
	if err != nil || string(got) != plain {
		t.Fatalf("decryptAESBase64 = %q, %v", got, err)
	}
	if sig := feishuSignature("1700000000", "nonce", key, "{}"); len(sig) != 64 || strings.ToLower(sig) != sig {
		t.Fatalf("unexpected feishu signature %q", sig)
	}
	if _, err := decryptAESBase64(key, "not-base64"); err == nil {
		t.Fatal("invalid ciphertext should fail")
	}
}

func TestWecomCryptoAndSignature(t *testing.T) {
	encodingKey := base64.StdEncoding.EncodeToString(bytesRepeatForTest('k', 32))[:43]
	const msg, corp = "<xml>hello</xml>", "ww-unit-corp"
	encrypted := encryptWecomForTest(encodingKey, msg, corp)
	plain, receiveID, err := wecomDecrypt(encodingKey, encrypted)
	if err != nil || string(plain) != msg || receiveID != corp {
		t.Fatalf("wecomDecrypt = %q, %q, %v", plain, receiveID, err)
	}
	sig := wecomSignature("token", "1700000000", "nonce", encrypted)
	if len(sig) != 40 {
		t.Fatalf("unexpected wecom signature %q", sig)
	}
	if _, _, err := wecomDecrypt("not-valid-key", encrypted); err == nil {
		t.Fatal("invalid encoding key should fail")
	}
	if _, err := wecomKey("short"); err == nil {
		t.Fatal("short key should fail")
	}
}

func bytesRepeatForTest(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}
