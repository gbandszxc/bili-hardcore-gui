//go:build darwin || linux

package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func (e *Engine) stateKey(create bool) ([]byte, error) {
	path := filepath.Join(e.Dir, "state.key")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) && create {
		key := make([]byte, 32)
		rand.Read(key)
		if err := writeStateFile(path, key, os.Link); err == nil {
			return key, nil
		} else if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 32 {
		return nil, errors.New("本地密钥文件无效或权限过宽")
	}
	return os.ReadFile(path)
}

func (e *Engine) protect(name string, data []byte, encrypt bool) ([]byte, error) {
	key, err := e.stateKey(encrypt)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	if encrypt {
		return aead.Seal(nil, nil, data, []byte(name)), nil
	}
	return aead.Open(nil, nil, data, []byte(name))
}

func replaceFile(src, dst string) error {
	return os.Rename(src, dst)
}

func lockFile(dir, name string) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, errSessionLocked
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
