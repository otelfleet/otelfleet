package tailnet

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"os"
)

func CertCovers(certFile string, ip netip.Addr) (bool, error) {
	data, err := os.ReadFile(certFile)
	if err != nil {
		return false, fmt.Errorf("reading certificate: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return false, errors.New("no certificate found in " + certFile)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return false, fmt.Errorf("parsing certificate: %w", err)
	}
	return cert.VerifyHostname(ip.String()) == nil, nil
}
