package crypto

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
)

// A ciphertext whose length field passes but whose msg key is wrong is an
// error that names no key material, and a short one is not a panic (#315).
// The gateway logs the error, and anybody can provoke it under somebody's
// auth key id; it copies a frame to exactly its length and has no recover,
// so reading past a short one ended the gateway for every user.
func TestAWrongMsgKeyIsAnErrorWithoutTheKey(t *testing.T) {
	authKey := make([]byte, 256)
	for i := range authKey {
		authKey[i] = byte(i)
	}
	key := NewAuthKey(1, authKey)
	msgKey := make([]byte, 16)
	for _, length := range []int{32, 48, 96} {
		for name, decrypt := range map[string]func([]byte, []byte) ([]byte, error){
			"v2": key.AesIgeDecrypt,
			"v1": key.AesIgeDecryptV1,
		} {
			prepare := key.prepareAES
			if name == "v1" {
				prepare = key.prepareAESV1
			}
			aesKey, aesIV := prepare(msgKey, false)
			ciphertext, err := NewAES256IGECryptor(aesKey, aesIV).Encrypt(make([]byte, length))
			if err != nil {
				t.Fatal(err)
			}
			exact := ciphertext[:length:length]
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s, %d bytes: panicked: %v", name, length, r)
					}
				}()
				_, err := decrypt(msgKey, exact)
				if err == nil {
					t.Errorf("%s, %d bytes: a wrong msg key was let through", name, length)
					return
				}
				for what, secret := range map[string][]byte{"auth key": authKey[88 : 88+32], "aes key": aesKey, "aes iv": aesIV} {
					if strings.Contains(err.Error(), hex.EncodeToString(secret)) {
						t.Errorf("%s, %d bytes: the error names the %s: %v", name, length, what, err)
					}
				}
			}()
		}
	}
}

// A length field near 2^32 under a correct msg key is refused: messageLen+32
// wrapped in uint32 and let a 32-byte message claim four gigabytes (#315).
func TestALengthNear2To32IsRefused(t *testing.T) {
	authKey := make([]byte, 256)
	for i := range authKey {
		authKey[i] = byte(i)
	}
	key := NewAuthKey(1, authKey)
	plain := make([]byte, 32)
	binary.LittleEndian.PutUint32(plain[28:], 0xfffffff0)
	digest := sha256.Sum256(append(append([]byte(nil), key.partForMsgKey(false)...), plain...))
	msgKey := digest[8 : 8+16]
	aesKey, aesIV := key.prepareAES(msgKey, false)
	ciphertext, err := NewAES256IGECryptor(aesKey, aesIV).Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := key.AesIgeDecrypt(msgKey, ciphertext); err == nil {
		t.Errorf("a %d-byte message claiming %d bytes was let through", len(x), binary.LittleEndian.Uint32(x[28:]))
	}
}

// A ciphertext too short to hold the 32-byte message header is an error, not a
// panic. A malformed auth.bindTempAuthKey proof reaches AesIgeDecryptV1 with
// such a buffer; before the guard, reading messageLen at x[28:] ran out of
// range and only the recover interceptor kept authsession alive (#315).
func TestAShortCiphertextIsNotAPanic(t *testing.T) {
	authKey := make([]byte, 256)
	for i := range authKey {
		authKey[i] = byte(i)
	}
	key := NewAuthKey(1, authKey)
	msgKey := make([]byte, 16)
	// A malformed proof is rejected without a panic by one of two guards: a
	// buffer that is not a whole number of cipher blocks (28, the length the
	// stand probe sent) is refused by the block-size check inside Decrypt; a
	// block-aligned buffer below the 32-byte header (16) reaches the new
	// len(x) < 32 guard, which is where x[28:] used to read out of range.
	for _, length := range []int{16, 28} {
		for name, decrypt := range map[string]func([]byte, []byte) ([]byte, error){
			"v2": key.AesIgeDecrypt,
			"v1": key.AesIgeDecryptV1,
		} {
			buf := make([]byte, length)
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s, %d bytes: panicked: %v", name, length, r)
					}
				}()
				if _, err := decrypt(msgKey, buf); err == nil {
					t.Errorf("%s, %d bytes: a short ciphertext was let through", name, length)
				}
			}()
		}
	}
}
