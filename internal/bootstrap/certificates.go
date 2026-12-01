// Package bootstrap generates reviewed installation bundles. It never connects
// to SSH hosts, downloads programs, or executes a remote topology.
package bootstrap

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"time"
)

func certificates(hosts []string) (ca, key, cert, serverKey []byte, err error) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		err = e
		return
	}
	now := time.Now()
	serial, e := certificateSerial()
	if e != nil {
		err = e
		return
	}
	authority := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Topophany private CA"}, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(5, 0, 0), IsCA: true, BasicConstraintsValid: true, MaxPathLen: 0, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	raw, e := x509.CreateCertificate(rand.Reader, authority, authority, pub, priv)
	if e != nil {
		err = e
		return
	}
	ca = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
	private, e := x509.MarshalPKCS8PrivateKey(priv)
	if e != nil {
		err = e
		return
	}
	key = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})
	var names []string
	var ips []net.IP
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			ips = append(ips, ip)
		} else {
			names = append(names, h)
		}
	}
	cert, serverKey, err = serverCertificate(authority, priv, names, ips, now, now.AddDate(1, 0, 0))
	return
}

func certificateSerial() (*big.Int, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	if serial.Sign() == 0 {
		serial.SetInt64(1)
	}
	return serial, nil
}

func serverCertificate(ca *x509.Certificate, signer ed25519.PrivateKey, names []string, ips []net.IP, now, until time.Time) ([]byte, []byte, error) {
	if now.Before(ca.NotBefore) || !now.Before(ca.NotAfter) || len(names)+len(ips) == 0 {
		return nil, nil, errors.New("current CA validity and at least one server name are required")
	}
	if ca.NotAfter.Before(until) {
		until = ca.NotAfter
	}
	from := now.Add(-5 * time.Minute)
	if from.Before(ca.NotBefore) {
		from = ca.NotBefore
	}
	serial, err := certificateSerial()
	if err != nil {
		return nil, nil, err
	}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	leaf := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "Topophany collector"},
		NotBefore: from, NotAfter: until, DNSNames: names, IPAddresses: ips,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	raw, err := x509.CreateCertificate(rand.Reader, leaf, ca, pub, signer)
	if err != nil {
		return nil, nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}), nil
}

// expires is when the first certificate in a PEM stops being valid; zero
// when there is none to read.
func expires(certPEM []byte) time.Time {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return time.Time{}
	}
	c, e := x509.ParseCertificate(block.Bytes)
	if e != nil {
		return time.Time{}
	}
	return c.NotAfter
}
