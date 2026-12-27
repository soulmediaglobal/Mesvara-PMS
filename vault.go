package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// vault mengenkripsi data yang harus bisa dibaca lagi, misalnya password akun social media (AES-256-GCM).
// Password login tidak lewat sini, karena cukup disimpan sebagai hash.
type vault struct{ aead cipher.AEAD }

var errVault = errors.New("tidak bisa dibuka dengan kunci ini")

// openVault memakai SECRET_KEY kalau diisi. Kalau kosong, kuncinya dari file di folder data, dibuat saat pertama kali menyala.
// Kunci yang hilang tidak bisa diganti: semua yang terenkripsi harus diisi ulang.
func openVault(key, file string) (*vault, error) {
	if key == "" {
		raw, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			raw, err = newVaultKey(file)
		}
		if err != nil {
			return nil, fmt.Errorf("kunci enkripsi %s tidak bisa dibaca: %w", file, err)
		}
		key = string(raw)
	}
	secret, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(secret) != 32 {
		return nil, errors.New("kunci enkripsi (SECRET_KEY atau data/kunci-rahasia.txt) tidak lengkap. Salin ulang dari kunci aslinya")
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &vault{aead}, nil
}

func newVaultKey(file string) ([]byte, error) {
	secret := make([]byte, 32)
	rand.Read(secret)
	key := []byte(base64.StdEncoding.EncodeToString(secret) + "\n")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(key)
	return key, errors.Join(err, f.Close())
}

func (v *vault) seal(text string) []byte {
	nonce := make([]byte, v.aead.NonceSize())
	rand.Read(nonce)
	return v.aead.Seal(nonce, nonce, []byte(text), nil)
}

func (v *vault) open(sealed []byte) (string, error) {
	n := v.aead.NonceSize()
	if len(sealed) < n {
		return "", errVault
	}
	text, err := v.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return "", errVault
	}
	return string(text), nil
}
