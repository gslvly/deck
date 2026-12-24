package main

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// Vault 放密码和密钥口令：Windows 上是凭据管理器，macOS 上是钥匙串，不写进自己的文件。
type Vault struct{ service string }

// Get 没存过时返回空的。
func (v Vault) Get(id string) (string, error) {
	secret, err := keyring.Get(v.service, id)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return secret, err
}

// Set 存下来；空的就是不用存，删掉以前的。
func (v Vault) Set(id, secret string) error {
	if secret != "" {
		return keyring.Set(v.service, id, secret)
	}
	if err := keyring.Delete(v.service, id); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
