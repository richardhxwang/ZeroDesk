package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// A test bed (services/cert/README.md, "self-hosted staging") sets these
// in the environment of the ZeroDesk service: certificates from the CA's
// staging environment are accepted (ZERODESK_ACME_DIRECTORY=staging), and
// zerodesk mode registers with and returns to a test instance
// (ZERODESK_CERT_SERVER, ZERODESK_ENTRY_PAGE).
//
// The other entries of the same binary are separate processes that do not
// inherit that environment: `zerodesk -signin-code`, `-signin-link`,
// `-claim` and `-https` (run by the installer or by hand) and the
// CardputerZero screen (`zerodesk-cp0-screen`, started by the launcher).
// Each of them judges the certificate and the code service itself, so with
// only the service's unit edited they would refuse the staging certificate
// (no sign-in code on the screen or from -signin-code) and `-https` would
// take a test identity for one of another mode. So the service writes the
// values it runs with to https/testbed.json at start (and removes the file
// when none is set), and every other entry takes from it each variable its
// own environment does not set. One place to set them: the service's
// environment. A variable set in an entry's own environment wins.
var testBedVars = []string{"ZERODESK_ACME_DIRECTORY", "ZERODESK_CERT_SERVER", "ZERODESK_ENTRY_PAGE"}

const testBedFile = "testbed.json"

// publishTestBedEnv is the service's half: the test-bed variables it runs
// with, or no file when it runs with none.
func publishTestBedEnv(dir string) error {
	vals := map[string]string{}
	for _, k := range testBedVars {
		if v := os.Getenv(k); v != "" {
			vals[k] = v
		}
	}
	path := filepath.Join(dir, testBedFile)
	if len(vals) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(vals)
	return writeFileAtomic(path, b)
}

// adoptTestBedEnv is the other entries' half: each test-bed variable not
// set here is taken from what the service published.
func adoptTestBedEnv(dir string) {
	var vals map[string]string
	if !readJSON(filepath.Join(dir, testBedFile), &vals) {
		return
	}
	for _, k := range testBedVars {
		if _, set := os.LookupEnv(k); !set && vals[k] != "" {
			_ = os.Setenv(k, vals[k])
		}
	}
}
