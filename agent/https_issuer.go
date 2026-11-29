package main

// codeIssuer names where this device's sign-in codes are valid: the issuing
// service they are posted to and the device's identity there, "" while the
// secure address is not ready or uses no code service (own domain, off).
// It changes when the device moves to another issuing service or registers
// again, so a code made for one value is not shown with another.
func codeIssuer(v httpsView) string {
	if !v.Ready || v.CodeService == "" || v.ID == "" {
		return ""
	}
	return v.CodeService + " " + v.ID
}
