package server

import (
	"strings"
	"testing"
)

func TestTLSCertificateConfiguration(t *testing.T) {
	t.Setenv("TLS_CERT_FILE", "/cert.pem")
	t.Setenv("TLS_KEY_FILE", "")
	s := &Server{}
	if err := s.Start(":0"); err == nil || !strings.Contains(err.Error(), "must both be set") {
		t.Fatalf("expected an error for an incomplete certificate pair, got %v", err)
	}
	t.Setenv("TLS_KEY_FILE", "/key.pem")
	cert, key := s.getTLSCertificates()
	if cert != "/cert.pem" || key != "/key.pem" {
		t.Fatalf("unexpected certificate paths: %q, %q", cert, key)
	}
}
