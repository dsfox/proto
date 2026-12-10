package crypto

import (
	"testing"
)

// A short ciphertext whose length field passes but whose msg key is wrong is
// an error, not a panic: the gateway copies a frame to exactly its length and
// has no recover, so reading past it ended the gateway for every user (#315).
func TestAShortCiphertextUnderAWrongMsgKeyIsAnError(t *testing.T) {
	key := NewAuthKey(1, make([]byte, 256))
	msgKey := make([]byte, 16)
	for _, length := range []int{32, 48} {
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
				if _, err := decrypt(msgKey, exact); err == nil {
					t.Errorf("%s, %d bytes: a wrong msg key was let through", name, length)
				}
			}()
		}
	}
}
