package assistant

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"strings"
)

// DeriveSecretKey dérive une clé AES-256 (32 octets) déterministe à partir du secret applicatif.
func DeriveSecretKey(masterSecret string) []byte {
	s := strings.TrimSpace(masterSecret)
	if s == "" {
		s = "sanad-pharma-default-assistant-key-change-me"
	}
	h := sha256.Sum256([]byte("sanad-assistant-llm-key-v1:" + s))
	return h[:]
}

// EncryptAPIKey chiffre une clé API en AES-256-GCM (nonce 12 octets préfixé).
func EncryptAPIKey(plaintext string, key []byte) ([]byte, error) {
	pt := strings.TrimSpace(plaintext)
	if pt == "" {
		return nil, nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(pt), nil), nil
}

// DecryptAPIKey déchiffre une clé API précédemment chiffrée par EncryptAPIKey.
func DecryptAPIKey(ciphertext []byte, key []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(ciphertext) < gcm.NonceSize() {
		return "", errors.New("données chiffrées invalides")
	}
	nonce := ciphertext[:gcm.NonceSize()]
	data := ciphertext[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// MaskAPIKey produit un indicateur masqué sûr (ex. "••••••X9kQ") jamais réversible.
func MaskAPIKey(plaintext string) string {
	pt := strings.TrimSpace(plaintext)
	if pt == "" {
		return ""
	}
	if len(pt) <= 4 {
		return "••••"
	}
	return "••••••" + pt[len(pt)-4:]
}
