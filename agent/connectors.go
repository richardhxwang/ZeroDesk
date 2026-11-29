package main

import "net/http"

// Connectors (Settings › Connectors): services this device works with on
// the user's behalf. The first is 1Password (onepassword.go).

func (s *server) connectorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/connectors/1password", s.auth(s.handleOPStatus))
	mux.HandleFunc("PUT /api/connectors/1password", s.auth(s.handleOPConnect))
	mux.HandleFunc("DELETE /api/connectors/1password", s.auth(s.handleOPDisconnect))
	mux.HandleFunc("GET /api/connectors/1password/vaults", s.auth(s.handleOPVaults))
	mux.HandleFunc("PUT /api/connectors/1password/vault", s.auth(s.handleOPVault))
	mux.HandleFunc("POST /api/connectors/1password/save", s.auth(s.handleOPSave))
	mux.HandleFunc("POST /api/connectors/1password/install", s.auth(s.handleOPInstall))
	mux.HandleFunc("GET /api/connectors/1password/devices", s.auth(s.handleOPDevices))
	mux.HandleFunc("POST /api/connectors/1password/connect", s.auth(s.handleOPConnectDevice))
}
