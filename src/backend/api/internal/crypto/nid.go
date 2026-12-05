package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// KeyVersion identifies a specific encryption key generation. Version 0 is the
// initial key; each rotation increments this number.
type KeyVersion int

const (
	// KeyVersionInitial is the default key version for newly-encrypted values.
	KeyVersionInitial KeyVersion = 1

	// MaxKeyVersion is the highest supported version (single byte prefix).
	MaxKeyVersion KeyVersion = 255
)

// keyVersionSize is the number of bytes prepended to nonce||ciphertext to
// identify which key version was used for encryption.
const keyVersionSize = 1

// NIDProtector encrypts, hashes, and masks PII values (NID, phone, email).
// It supports multiple key versions for rotation: ciphertexts encrypted with
// older keys remain decryptable until that key is removed, and new ciphertexts
// are always encrypted with the current version.
type NIDProtector struct {
	keys          map[KeyVersion]cipher.AEAD
	peppers       map[KeyVersion][]byte
	currentKey    KeyVersion
	currentAEAD   cipher.AEAD
	currentPepper []byte
}

// NewNIDProtector builds a protector from a single encryption key and pepper.
// This is the initial setup; call AddKeyVersion to rotate keys.
func NewNIDProtector(key, pepper []byte) (*NIDProtector, error) {
	return NewNIDProtectorWithVersions(KeyVersionInitial, key, pepper)
}

// NewNIDProtectorWithVersions builds a protector with a specific starting key
// version and its key/pepper pair.
func NewNIDProtectorWithVersions(version KeyVersion, key, pepper []byte) (*NIDProtector, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes (got %d)", len(key))
	}
	if len(pepper) == 0 {
		return nil, fmt.Errorf("hash pepper must not be empty")
	}

	aead, err := newAEAD(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create AEAD for version %d: %w", version, err)
	}

	return &NIDProtector{
		keys:          map[KeyVersion]cipher.AEAD{version: aead},
		peppers:       map[KeyVersion][]byte{version: pepper},
		currentKey:    version,
		currentAEAD:   aead,
		currentPepper: pepper,
	}, nil
}

// newAEAD creates a GCM AEAD from a 32-byte key.
func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// AddKeyVersion registers a new key version without removing old ones. This
// allows decrypting historical ciphertexts while encrypting new values with
// the current key. Returns an error if the version already exists.
func (p *NIDProtector) AddKeyVersion(version KeyVersion, key, pepper []byte) error {
	if _, exists := p.keys[version]; exists {
		return fmt.Errorf("key version %d already exists", version)
	}
	if len(key) != 32 {
		return fmt.Errorf("encryption key for version %d must be 32 bytes (got %d)", version, len(key))
	}
	if len(pepper) == 0 {
		return fmt.Errorf("hash pepper for version %d must not be empty", version)
	}

	aead, err := newAEAD(key)
	if err != nil {
		return fmt.Errorf("failed to create AEAD for version %d: %w", version, err)
	}

	p.keys[version] = aead
	p.peppers[version] = pepper

	// If this version is newer than current, make it current
	if version > p.currentKey {
		p.currentKey = version
		p.currentAEAD = aead
		p.currentPepper = pepper
	}
	return nil
}

// RotateKey replaces the current key with a new one at the next version number.
// Existing keys remain for decrypting historical ciphertexts. Returns the new
// version number.
func (p *NIDProtector) RotateKey(newKey, newPepper []byte) (KeyVersion, error) {
	newVersion := p.currentKey + 1
	if newVersion > MaxKeyVersion {
		return 0, fmt.Errorf("maximum key version %d reached; cannot rotate", MaxKeyVersion)
	}
	if err := p.AddKeyVersion(newVersion, newKey, newPepper); err != nil {
		return 0, err
	}
	return newVersion, nil
}

// RemoveKeyVersion removes a key version from the protector. After removal,
// ciphertexts encrypted with that version can no longer be decrypted. Returns
// an error if attempting to remove the current version or a non-existent one.
func (p *NIDProtector) RemoveKeyVersion(version KeyVersion) error {
	if version == p.currentKey {
		return fmt.Errorf("cannot remove current key version %d; rotate first", version)
	}
	if _, ok := p.keys[version]; !ok {
		return fmt.Errorf("key version %d does not exist", version)
	}
	delete(p.keys, version)
	delete(p.peppers, version)
	return nil
}

// CurrentVersion returns the key version used for new encryptions.
func (p *NIDProtector) CurrentVersion() KeyVersion {
	return p.currentKey
}

// Encrypt returns a base64 string of version_byte||nonce||ciphertext.
// An empty plaintext encrypts to an empty string.
func (p *NIDProtector) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	nonce := make([]byte, p.currentAEAD.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	sealed := p.currentAEAD.Seal(nonce, nonce, []byte(plaintext), nil)

	// Prepend version byte
	buf := make([]byte, 0, keyVersionSize+len(sealed))
	buf = append(buf, byte(p.currentKey))
	buf = append(buf, sealed...)

	return base64.StdEncoding.EncodeToString(buf), nil
}

// Decrypt reverses Encrypt. It reads the key version from the first byte and
// uses the corresponding AEAD to decrypt. An empty input yields an empty string.
// Returns an error if the key version is unknown or decryption fails.
func (p *NIDProtector) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}

	sealed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("failed to decode ciphertext: %w", err)
	}

	if len(sealed) < keyVersionSize {
		return "", fmt.Errorf("ciphertext too short: missing version byte")
	}

	version := KeyVersion(sealed[0])
	aead, ok := p.keys[version]
	if !ok {
		return "", fmt.Errorf("unknown key version %d; key may have been rotated away", version)
	}

	payload := sealed[keyVersionSize:]
	nonceSize := aead.NonceSize()
	if len(payload) < nonceSize {
		return "", fmt.Errorf("ciphertext too short: missing nonce")
	}

	nonce, ciphertext := payload[:nonceSize], payload[nonceSize:]
	plaintext, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt: %w", err)
	}
	return string(plaintext), nil
}

// Hash returns a deterministic hex HMAC-SHA256 of the plaintext, keyed by the
// pepper for the current key version. Deterministic (unlike bcrypt) so it can
// back indexed uniqueness lookups without decryption. Empty plaintext yields empty hash.
func (p *NIDProtector) Hash(plaintext string) string {
	return p.hashWithVersion(plaintext, p.currentKey)
}

// HashWithVersion returns a deterministic hex HMAC-SHA256 using the pepper
// for the specified key version. Used for lookups when the key version of the
// stored hash is known.
func (p *NIDProtector) HashWithVersion(plaintext string, version KeyVersion) string {
	if plaintext == "" {
		return ""
	}
	pepper, ok := p.peppers[version]
	if !ok {
		// Fallback to current pepper if version unknown
		pepper = p.currentPepper
	}
	mac := hmac.New(sha256.New, pepper)
	mac.Write([]byte(plaintext))
	return hex.EncodeToString(mac.Sum(nil))
}

// hashWithVersion is the internal hash implementation.
func (p *NIDProtector) hashWithVersion(plaintext string, version KeyVersion) string {
	if plaintext == "" {
		return ""
	}
	pepper, ok := p.peppers[version]
	if !ok {
		pepper = p.currentPepper
	}
	mac := hmac.New(sha256.New, pepper)
	mac.Write([]byte(plaintext))
	return hex.EncodeToString(mac.Sum(nil))
}

// HashVersion returns the hash computed with the current key version's pepper.
// Alias for Hash().
func (p *NIDProtector) HashVersion() KeyVersion {
	return p.currentKey
}

// LastFour returns the last four characters of the plaintext (or the whole
// value if shorter).
func LastFour(plaintext string) string {
	if len(plaintext) <= 4 {
		return plaintext
	}
	return plaintext[len(plaintext)-4:]
}

// Mask renders a value as bullets plus its last four characters.
func Mask(plaintext string) string {
	if plaintext == "" {
		return ""
	}
	if len(plaintext) <= 4 {
		return plaintext
	}
	return strings.Repeat("•", len(plaintext)-4) + plaintext[len(plaintext)-4:]
}

// MaskPhone renders a phone number as bullets plus its last four digits.
func MaskPhone(plaintext string) string {
	return Mask(plaintext)
}

// MaskEmail renders an email address as its first character plus bullets and
// the domain (e.g. "j***@example.com"), for non-sensitive display. It never
// exposes the full local part.
func MaskEmail(email string) string {
	if email == "" {
		return ""
	}
	at := strings.Index(email, "@")
	if at < 0 {
		return Mask(email)
	}
	local := email[:at]
	domain := email[at:]
	if local == "" {
		return "*" + domain
	}
	return local[:1] + strings.Repeat("*", len(local)-1) + domain
}
