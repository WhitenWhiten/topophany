package app

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

// Keep the last valid pair until a complete new pair can be loaded. Only
// new connections use the new certificate; existing sessions can finish.
func serverTLS(cert, key, dir string) (*tls.Config, func() error, error) {
	if cert == "" {
		return nil, func() error { return nil }, nil
	}
	var current atomic.Pointer[tls.Certificate]
	reload := func() error {
		c, k, err := readTLSFiles(cert, key, dir)
		if err != nil {
			return err
		}
		pair, err := tls.X509KeyPair(c, k)
		if err != nil {
			return fmt.Errorf("tls-cert and tls-key: %w", err)
		}
		current.Store(&pair)
		return nil
	}
	if err := reload(); err != nil {
		return nil, nil, err
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		return current.Load(), nil
	}}, reload, nil
}

func readTLSFiles(cert, key, dir string) ([]byte, []byte, error) {
	const limit = 1 << 20
	readCert := func(path string) ([]byte, error) { return secure.ReadBounded(path, limit) }
	readKey := secure.PrivateRead
	if dir != "" {
		path, err := filepath.Abs(dir)
		if err != nil {
			return nil, nil, err
		}
		root, err := os.OpenRoot(path)
		if err != nil {
			return nil, nil, err
		}
		defer root.Close()
		read := func(name string, private bool) ([]byte, error) {
			name, err := filepath.Abs(name)
			if err != nil {
				return nil, err
			}
			name, err = filepath.Rel(path, name)
			if err != nil || !filepath.IsLocal(name) {
				return nil, errors.New("TLS file must be inside --tls-file-root")
			}
			check := func(s os.FileInfo, err error) error {
				switch {
				case err != nil:
					return err
				case !s.Mode().IsRegular() || s.Size() > limit:
					return errors.New("expected a bounded regular TLS file")
				case private && runtime.GOOS != "windows" && s.Mode().Perm()&0077 != 0:
					return errors.New("TLS key permissions must be 0600 or stricter")
				}
				return nil
			}
			if err = check(root.Stat(name)); err != nil {
				return nil, err
			}
			f, err := root.Open(name)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			if err = check(f.Stat()); err != nil {
				return nil, err
			}
			data, err := io.ReadAll(io.LimitReader(f, limit+1))
			if len(data) > limit {
				return nil, errors.New("TLS file limit exceeded")
			}
			return data, err
		}
		readCert = func(name string) ([]byte, error) { return read(name, false) }
		readKey = func(name string) ([]byte, error) { return read(name, true) }
	}
	c, err := readCert(cert)
	if err != nil {
		return nil, nil, fmt.Errorf("tls-cert %s: %w", cert, err)
	}
	k, err := readKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("tls-key %s: %w", key, err)
	}
	return c, k, nil
}
