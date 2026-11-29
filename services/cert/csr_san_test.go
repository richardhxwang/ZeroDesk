package main

import (
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"testing"
)

// sanCSR builds a CSR whose subjectAltName extension holds exactly the
// given GeneralNames, so names Go's parser skips can be smuggled in.
func sanCSR(t *testing.T, names ...asn1.RawValue) string {
	t.Helper()
	val, err := asn1.Marshal(names)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:         pkix.Name{},
		ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 17}, Value: val}},
	}, p256(t))
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func dnsName(s string) asn1.RawValue {
	return asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 2, Bytes: []byte(s)}
}

func TestCSRRawSANs(t *testing.T) {
	n := Namer{Domain: testDomain}
	id := "abcdefghijkm"
	apex, wild := n.Apex(id), n.Wildcard(id)

	// otherName [0] { type-id OID, [0] EXPLICIT value }: here a UPN.
	upnValue, _ := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true,
		Bytes: mustMarshal(t, "admin@corp.example")})
	otherName := asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true,
		Bytes: append(mustMarshal(t, asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 20, 2, 3}), upnValue...)}
	// registeredID [8] OBJECT IDENTIFIER (implicit).
	oid := mustMarshal(t, asn1.ObjectIdentifier{1, 2, 3, 4})
	var oidRaw asn1.RawValue
	if _, err := asn1.Unmarshal(oid, &oidRaw); err != nil {
		t.Fatal(err)
	}
	registeredID := asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 8, Bytes: oidRaw.Bytes}

	for name, csr := range map[string]string{
		"extra otherName":    sanCSR(t, dnsName(apex), otherName),
		"extra registeredID": sanCSR(t, dnsName(wild), registeredID),
		"only registeredID":  sanCSR(t, registeredID),
	} {
		parsed, err := x509.ParseCertificateRequest(pemBytes(t, csr))
		if err != nil {
			t.Fatalf("%s: Go cannot parse the test CSR: %v", name, err)
		}
		if len(parsed.IPAddresses)+len(parsed.EmailAddresses)+len(parsed.URIs) != 0 {
			t.Fatalf("%s: test CSR should hide its extra name from Go's fields", name)
		}
		if _, err := n.parseCSR(id, csr); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := n.parseCSR(id, sanCSR(t, dnsName(apex), dnsName(wild))); err != nil {
		t.Fatalf("plain DNS SANs refused: %v", err)
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := asn1.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func pemBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, _ := pem.Decode([]byte(s))
	if b == nil {
		t.Fatal("no PEM")
	}
	return b.Bytes
}
