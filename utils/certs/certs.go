package certs

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// CertManager defines the interface for managing TLS configuration
type CertManager interface {
	GetTLSConfig() (*tls.Config, error)
}

// SelfSignedCertManager handles self-signed certificate generation
type SelfSignedCertManager struct {
	Host     string
	CertDir  string
	CertPath string
	KeyPath  string
	certDER  []byte // Store the generated cert in DER format
}

// NewSelfSignedCertManager creates a new manager for self-signed certificates
func NewSelfSignedCertManager(host, certDir string) *SelfSignedCertManager {
	certFileName := fmt.Sprintf("%s_cert.pem", host)
	keyFileName := fmt.Sprintf("%s_key.pem", host)

	return &SelfSignedCertManager{
		Host:     host,
		CertDir:  certDir,
		CertPath: filepath.Join(certDir, certFileName),
		KeyPath:  filepath.Join(certDir, keyFileName),
	}
}

func (cm *SelfSignedCertManager) GetCertHash() ([]byte, error) {
	if cm.certDER == nil {
		if _, err := cm.GetCertificate(); err != nil {
			return nil, err
		}
	}
	// Compute and return the SHA-256 hash of the certificate
	fingerprint := sha256.Sum256(cm.certDER)
	return fingerprint[:], nil
}

// GetTLSConfig generates or loads a self-signed certificate and returns a tls.Config
func (cm *SelfSignedCertManager) GetTLSConfig() (*tls.Config, error) {
	cert, err := cm.GetCertificate()
	if err != nil {
		return nil, err
	}

	return &tls.Config{
		Certificates: []tls.Certificate{*cert},
		MinVersion:   tls.VersionTLS13,
	}, nil
}

// GetCertificate loads or generates a self-signed certificate
func (cm *SelfSignedCertManager) GetCertificate() (*tls.Certificate, error) {
	key, keyErr := os.Lstat(cm.KeyPath)
	cert, certErr := os.Lstat(cm.CertPath)
	if os.IsNotExist(keyErr) && os.IsNotExist(certErr) {
		return cm.generateSelfSignedCert()
	}
	if keyErr != nil {
		return nil, keyErr
	}
	if certErr != nil {
		return nil, certErr
	}
	if !key.Mode().IsRegular() || !cert.Mode().IsRegular() {
		return nil, fmt.Errorf("expected regular certificate and key files")
	}
	// Repair keys written by older versions, which inherited the process umask.
	if err := os.Chmod(cm.KeyPath, 0600); err != nil {
		return nil, err
	}
	pair, err := tls.LoadX509KeyPair(cm.CertPath, cm.KeyPath)
	if err != nil {
		return nil, err
	}
	cm.certDER = pair.Certificate[0]
	return &pair, nil
}

// generateSelfSignedCert generates and saves a self-signed certificate
func (cm *SelfSignedCertManager) generateSelfSignedCert() (*tls.Certificate, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}

	notBefore := time.Now()
	notAfter := notBefore.Add(365 * 24 * time.Hour) // 1-year validity

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}

	var ips []net.IP
	for _, ip := range []string{"127.0.0.1", "::1"} {
		parsed := net.ParseIP(ip)
		if parsed == nil {
			return nil, err
		}
		ips = append(ips, parsed)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName: cm.Host,
		},
		DNSNames:    []string{cm.Host},
		IPAddresses: ips,
		NotBefore:   notBefore,
		NotAfter:    notAfter,
		KeyUsage:    x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageServerAuth,
		},
		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(cm.CertDir, 0700); err != nil {
		return nil, err
	}
	if err := writePEM(cm.KeyPath, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(priv)); err != nil {
		return nil, err
	}
	if err := writePEM(cm.CertPath, "CERTIFICATE", der); err != nil {
		_ = os.Remove(cm.KeyPath)
		return nil, err
	}
	cm.certDER = der
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, nil
}

func writePEM(path, kind string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = pem.Encode(f, &pem.Block{Type: kind, Bytes: data})
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}
