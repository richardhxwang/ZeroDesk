package main

import "errors"

// One round of the HTTPS manager (step) works for the settings it read.
// Another process (`zerodesk -https`, the installer) can save other
// settings at any time, and the command line can apply them itself (an Off
// that removes the device at the service and deletes its identity). What a
// round leaves outside the device, a registration or DNS records, is
// therefore only made while the settings on disk are still the round's,
// with state.lock held until the result is stored: a change saved meanwhile
// waits for it and records its removal, and a round that read older
// settings ends instead of publishing for them.

// errSuperseded: the settings changed during the round; the next round
// applies the new ones.
var errSuperseded = errors.New("the secure address setting changed; applying the new one")

// whileCurrent runs fn with state.lock held when the settings on disk are
// still set, and returns errSuperseded without running it otherwise. fn
// must not take state.lock itself.
func (m *httpsManager) whileCurrent(set httpsSettings, fn func() error) error {
	unlock := lockHTTPS(m.dir)
	defer unlock()
	if loadHTTPSSettings(m.dir) != set {
		return errSuperseded
	}
	return fn()
}
