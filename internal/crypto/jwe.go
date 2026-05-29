package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	mrand "math/rand"
	"time"
)

// JWEEncryptor JWE encryptor
type JWEEncryptor struct{}

// b64url Base64 URL encoding (no padding)
func b64url(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}

// jwkToPublicKey converts JWK to RSA public key
func jwkToPublicKey(jwk map[string]string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(jwk["n"])
	if err != nil {
		return nil, fmt.Errorf("failed to decode n: %w", err)
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(jwk["e"])
	if err != nil {
		return nil, fmt.Errorf("failed to decode e: %w", err)
	}
	n := new(big.Int).SetBytes(nBytes)
	e := new(big.Int).SetBytes(eBytes)
	return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
}

// Encrypt encrypts the password
func (j *JWEEncryptor) Encrypt(
	password string,
	publicKey map[string]string,
	issuer, audience, region string,
) (string, error) {
	// Header
	header := map[string]string{
		"alg": "RSA-OAEP-256",
		"kid": publicKey["kid"],
		"enc": "A256GCM",
		"cty": "enc",
		"typ": "application/aws+signin+jwe",
	}
	headerJSON, _ := json.Marshal(header)
	headerB64 := b64url(headerJSON)

	// CEK (Content Encryption Key)
	cek := make([]byte, 32)
	if _, err := rand.Read(cek); err != nil {
		return "", err
	}

	// RSA-OAEP-256 encrypt CEK
	pubKey, err := jwkToPublicKey(publicKey)
	if err != nil {
		return "", err
	}
	encryptedCEK, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pubKey, cek, nil)
	if err != nil {
		return "", err
	}

	// Claims
	now := time.Now().Unix()
	claims := map[string]interface{}{
		"iss":      fmt.Sprintf("%s.%s", region, issuer),
		"iat":      now,
		"nbf":      now,
		"jti":      genUUID(),
		"exp":      now + 300,
		"aud":      fmt.Sprintf("%s.%s", region, audience),
		"password": password,
	}
	plaintext, _ := json.Marshal(claims)

	// AES-256-GCM encryption
	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	// AAD = headerB64
	ciphertext := gcm.Seal(nil, iv, plaintext, []byte(headerB64))

	// Separate ciphertext and tag (last 16 bytes)
	ct := ciphertext[:len(ciphertext)-16]
	tag := ciphertext[len(ciphertext)-16:]

	// JWE Compact: header.encKey.iv.ciphertext.tag
	return fmt.Sprintf("%s.%s.%s.%s.%s",
		headerB64,
		b64url(encryptedCEK),
		b64url(iv),
		b64url(ct),
		b64url(tag),
	), nil
}

// genUUID generates a simple UUID
func genUUID() string {
	b := make([]byte, 16)
	for i := range b {
		b[i] = byte(mrand.Intn(256))
	}
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
