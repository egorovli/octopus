package certs

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBundledIntermediate(t *testing.T) {
	t.Parallel()

	contents, err := os.ReadFile("certum-dv-tls-g2-r39-ca.pem")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	block, rest := pem.Decode(contents)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		t.Fatal("certificate file is not exactly one PEM certificate")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("ParseCertificate() error = %v", err)
	}
	if certificate.Subject.CommonName != "Certum DV TLS G2 R39 CA" || !certificate.IsCA {
		t.Fatalf("unexpected certificate subject/CA flag: %q/%t", certificate.Subject.CommonName, certificate.IsCA)
	}
	if certificate.NotAfter.Before(time.Date(2039, 6, 5, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("certificate expires unexpectedly early: %s", certificate.NotAfter)
	}

	fingerprint := sha256.Sum256(certificate.Raw)
	got := strings.ToUpper(hex.EncodeToString(fingerprint[:]))
	want := "83C0A5A76844C840DFAF820FFD02ADF6573A26823EF6AF758A3384A0AC044083"
	if got != want {
		t.Fatalf("SHA-256 fingerprint = %s, want %s", got, want)
	}
}
