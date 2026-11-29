package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base32"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// idLength is the number of base32 characters in a device id (60 bits).
const idLength = 12

// maxAddresses is the largest address list a device may report.
const maxAddresses = 8

var idEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// newID returns a random device id: 12 characters from [a-z2-7].
func newID() (string, error) {
	b := make([]byte, 8) // 64 bits; the first 60 encode into 12 characters
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return idEncoding.EncodeToString(b)[:idLength], nil
}

// newSecret returns a random 256-bit secret as 64 hex characters.
func newSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// validID reports whether s has the exact shape of a device id.
func validID(s string) bool {
	if len(s) != idLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z') && !(c >= '2' && c <= '7') {
			return false
		}
	}
	return true
}

// Namer builds DNS names under one configured domain.
type Namer struct {
	Domain string // e.g. "zerodesk.cloud", lower case, no trailing dot
}

// Apex returns "<id>.<domain>".
func (n Namer) Apex(id string) string { return id + "." + n.Domain }

// Wildcard returns "*.<id>.<domain>".
func (n Namer) Wildcard(id string) string { return "*." + n.Apex(id) }

// AddressName returns the name that resolves to a, e.g.
// "192-168-1-23.<id>.<domain>" or "2001-db8--1.<id>.<domain>".
func (n Namer) AddressName(id string, a netip.Addr) string {
	return addressLabel(a) + "." + n.Apex(id)
}

// UnderID reports whether name is the apex of id or a name below it.
func (n Namer) UnderID(id, name string) bool {
	apex := n.Apex(id)
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	return name == apex || strings.HasSuffix(name, "."+apex)
}

func addressLabel(a netip.Addr) string {
	s := a.String() // RFC 5952 form for IPv6: lower case, "::" compression
	if a.Is4() {
		return strings.ReplaceAll(s, ".", "-")
	}
	return strings.ReplaceAll(s, ":", "-")
}

// parseAddress validates one reported address and returns its canonical form.
func parseAddress(s string) (netip.Addr, error) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%q is not an IP address", s)
	}
	switch {
	case a.Zone() != "":
		return netip.Addr{}, fmt.Errorf("%q: zoned addresses are not accepted", s)
	case a.Is4In6():
		return netip.Addr{}, fmt.Errorf("%q: send IPv4-mapped addresses in IPv4 form", s)
	case a.IsUnspecified():
		return netip.Addr{}, fmt.Errorf("%q: unspecified address", s)
	case a.IsLoopback():
		return netip.Addr{}, fmt.Errorf("%q: loopback address", s)
	case a.IsMulticast():
		return netip.Addr{}, fmt.Errorf("%q: multicast address", s)
	case a.IsLinkLocalUnicast():
		return netip.Addr{}, fmt.Errorf("%q: link-local address", s)
	}
	if a.Is4() {
		b := a.As4()
		if b[0] == 0 || a == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
			return netip.Addr{}, fmt.Errorf("%q: not a host address", s)
		}
	}
	// A DNS label may not start or end with a hyphen, which rules out
	// IPv6 forms such as "::5" or "fd00::".
	label := addressLabel(a)
	if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
		return netip.Addr{}, fmt.Errorf("%q: address cannot be written as a DNS label", s)
	}
	return a, nil
}

// parseAddresses validates a reported list, removing duplicates while
// keeping the order.
func parseAddresses(list []string) ([]netip.Addr, error) {
	if len(list) > maxAddresses {
		return nil, fmt.Errorf("at most %d addresses", maxAddresses)
	}
	seen := make(map[netip.Addr]bool, len(list))
	out := make([]netip.Addr, 0, len(list))
	for _, s := range list {
		a, err := parseAddress(s)
		if err != nil {
			return nil, err
		}
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out, nil
}

// recordType returns "A" or "AAAA" for a.
func recordType(a netip.Addr) string {
	if a.Is4() {
		return "A"
	}
	return "AAAA"
}

// Minimum and maximum RSA key sizes accepted in a CSR. Let's Encrypt
// refuses RSA keys above 4096 bits, so they are refused here with a
// clear 400 instead of a CA error.
const (
	minRSABits = 2048
	maxRSABits = 4096
)

var errBadCSR = errors.New("bad csr")

// parseCSR decodes and checks a PEM certificate request for device id.
// Its names (Subject CN and DNS SANs) must be a non-empty subset of
// {"*.<id>.<domain>", "<id>.<domain>"}; no other identifiers are allowed.
func (n Namer) parseCSR(id, pemText string) (*x509.CertificateRequest, error) {
	block, rest := pem.Decode([]byte(pemText))
	if block == nil || (block.Type != "CERTIFICATE REQUEST" && block.Type != "NEW CERTIFICATE REQUEST") {
		return nil, fmt.Errorf("%w: expected one PEM CERTIFICATE REQUEST", errBadCSR)
	}
	if strings.TrimSpace(string(rest)) != "" {
		return nil, fmt.Errorf("%w: unexpected data after the request", errBadCSR)
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: cannot parse request", errBadCSR)
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, fmt.Errorf("%w: signature does not verify", errBadCSR)
	}
	if len(csr.IPAddresses) > 0 || len(csr.EmailAddresses) > 0 || len(csr.URIs) > 0 {
		return nil, fmt.Errorf("%w: only DNS names are allowed", errBadCSR)
	}

	allowed := map[string]bool{n.Wildcard(id): true, n.Apex(id): true}
	// Go's parser fills DNSNames, IPAddresses, EmailAddresses and URIs and
	// silently skips every other GeneralName (otherName, registeredID,
	// directoryName...), and the CA gets the original CSR. So the raw
	// extension is checked too: only dNSName entries, only allowed names.
	if err := checkRawSANs(csr, allowed); err != nil {
		return nil, err
	}
	names := append([]string{}, csr.DNSNames...)
	if cn := csr.Subject.CommonName; cn != "" {
		names = append(names, cn)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%w: no names", errBadCSR)
	}
	for _, name := range names {
		if !allowed[name] {
			return nil, fmt.Errorf("%w: name %q is not allowed for this device", errBadCSR, name)
		}
	}

	switch k := csr.PublicKey.(type) {
	case *ecdsa.PublicKey:
		if k.Curve != elliptic.P256() {
			return nil, fmt.Errorf("%w: ECDSA keys must use P-256", errBadCSR)
		}
	case *rsa.PublicKey:
		if bits := k.N.BitLen(); bits < minRSABits || bits > maxRSABits {
			return nil, fmt.Errorf("%w: RSA keys must be %d to %d bits", errBadCSR, minRSABits, maxRSABits)
		}
	default:
		return nil, fmt.Errorf("%w: key must be ECDSA P-256 or RSA", errBadCSR)
	}
	return csr, nil
}

var oidSubjectAltName = asn1.ObjectIdentifier{2, 5, 29, 17}

// checkRawSANs reads every subjectAltName extension the CSR requests and
// accepts only dNSName ([2] IA5String) entries whose value is allowed.
func checkRawSANs(csr *x509.CertificateRequest, allowed map[string]bool) error {
	for _, ext := range csr.Extensions {
		if !ext.Id.Equal(oidSubjectAltName) {
			continue
		}
		var names []asn1.RawValue
		rest, err := asn1.Unmarshal(ext.Value, &names)
		if err != nil || len(rest) != 0 {
			return fmt.Errorf("%w: cannot read the subject alternative names", errBadCSR)
		}
		for _, gn := range names {
			if gn.Class != asn1.ClassContextSpecific || gn.Tag != 2 || gn.IsCompound {
				return fmt.Errorf("%w: only DNS names are allowed", errBadCSR)
			}
			if !allowed[string(gn.Bytes)] {
				return fmt.Errorf("%w: name %q is not allowed for this device", errBadCSR, string(gn.Bytes))
			}
		}
	}
	return nil
}
