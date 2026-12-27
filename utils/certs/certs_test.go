package certs

import (
	"bytes"
	"crypto/sha256"
	"os"
	"testing"
)

func TestPrivateKeyAndFingerprint(t *testing.T) {
	dir := t.TempDir()
	cm := NewSelfSignedCertManager("raido_proxy", dir)
	for i := range 2 {
		cfg, err := cm.GetTLSConfig()
		if err != nil {
			t.Fatal(err)
		}
		hash, err := cm.GetCertHash()
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(cfg.Certificates[0].Certificate[0])
		if !bytes.Equal(hash, sum[:]) {
			t.Fatal("fingerprint mismatch")
		}
		info, err := os.Stat(cm.KeyPath)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal(info, err)
		}
		if i == 0 {
			if err := os.Chmod(cm.KeyPath, 0644); err != nil {
				t.Fatal(err)
			}
			cm = NewSelfSignedCertManager("raido_proxy", dir)
		}
	}
	if err := os.Remove(cm.KeyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := cm.GetTLSConfig(); err == nil {
		t.Fatal("silently replaced incomplete keypair")
	}
}
