package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

func TestSigningKeyMustMatchReviewedTrust(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(rand.Reader)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(public)
	trusted := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	if !keyMatchesPublic(private, trusted) {
		t.Fatal("matching release key rejected")
	}
	if keyMatchesPublic(other, trusted) {
		t.Fatal("unreviewed signing identity accepted")
	}
	if keyMatchesPublic(private, []byte("invalid")) {
		t.Fatal("invalid trust accepted")
	}
}
