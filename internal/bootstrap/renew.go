package bootstrap

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

type Renewal struct {
	Certificate string    `json:"certificate"`
	Key         string    `json:"key"`
	NotAfter    time.Time `json:"not_after"`
}

func Renew(ctx context.Context, bundle, output string, days int, now time.Time) (Renewal, error) {
	if bundle == "" || output == "" || days < 1 || days > 366 {
		return Renewal{}, errors.New("specify --bundle, a new --output directory and 1..366 days")
	}
	readCert := func(name string) (*x509.Certificate, error) {
		raw, err := secure.ReadBounded(filepath.Join(bundle, "payload", name), 1<<20)
		if err != nil {
			return nil, err
		}
		block, _ := pem.Decode(raw)
		if block == nil || block.Type != "CERTIFICATE" {
			return nil, errors.New("invalid bundle certificate PEM")
		}
		return x509.ParseCertificate(block.Bytes)
	}
	ca, err := readCert("ca.pem")
	if err != nil {
		return Renewal{}, err
	}
	previous, err := readCert("server.pem")
	if err != nil {
		return Renewal{}, err
	}
	if ca.CheckSignatureFrom(ca) != nil || previous.IsCA || previous.CheckSignatureFrom(ca) != nil {
		return Renewal{}, errors.New("bundle collector certificate must be issued by its private CA")
	}
	raw, err := secure.PrivateRead(filepath.Join(bundle, "authority", "ca-key.pem"))
	if err != nil {
		return Renewal{}, err
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "PRIVATE KEY" {
		return Renewal{}, errors.New("invalid private CA PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(ed25519.PrivateKey)
	if err != nil || !ok || !key.Public().(ed25519.PublicKey).Equal(ca.PublicKey) {
		return Renewal{}, errors.New("CA key does not match the bundle CA")
	}
	cert, private, err := serverCertificate(ca, key, previous.DNSNames, previous.IPAddresses, now, now.AddDate(0, 0, days))
	if err != nil {
		return Renewal{}, err
	}
	if err := secure.MkdirAll(filepath.Dir(output), 0700); err != nil {
		return Renewal{}, err
	}
	if err := os.Mkdir(output, 0700); err != nil {
		return Renewal{}, err
	}
	paths := Renewal{Certificate: filepath.Join(output, "server.pem"), Key: filepath.Join(output, "server-key.pem"), NotAfter: expires(cert)}
	success := false
	defer func() {
		if !success {
			os.Remove(paths.Certificate)
			os.Remove(paths.Key)
			os.Remove(output)
		}
	}()
	if runtime.GOOS == "windows" {
		if err := restrictWindowsDirectory(ctx, output); err != nil {
			return Renewal{}, err
		}
	}
	if err := secure.AtomicWrite(paths.Certificate, cert, 0644); err != nil {
		return Renewal{}, err
	}
	if err := secure.AtomicWrite(paths.Key, private, 0600); err != nil {
		return Renewal{}, err
	}
	success = true
	return paths, nil
}
