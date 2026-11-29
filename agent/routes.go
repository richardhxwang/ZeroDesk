package main

import (
	"io/fs"
	"net/http"
)

// routes registers every endpoint. Patterns that conflict make ServeMux panic
// at start-up, so routes_test.go builds this for both platforms.
func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/hello", handleHello)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	if isCP0() {
		// pairing is confirmed on the device's own screen and keyboard
		mux.HandleFunc("POST /api/pair/start", s.handlePairStart)
		mux.HandleFunc("GET /api/pair/status", s.handlePairStatus)
		mux.HandleFunc("POST /api/pair/cancel", s.handlePairCancel)
	} else {
		for _, p := range []string{"POST /api/pair/start", "GET /api/pair/status", "POST /api/pair/cancel"} {
			mux.HandleFunc(p, notOnThisMachine)
		}
	}
	mux.HandleFunc("GET /q/{key}", s.handleQRLogin)
	// the secure address and zerodesk.cc (https_api.go, https_pages.go)
	mux.HandleFunc("GET /q/code", handleQCode)
	mux.HandleFunc("GET /q/connect", handleQConnect)
	mux.HandleFunc("POST /api/code-signin", s.handleCodeSignin)
	mux.HandleFunc("POST /api/link", s.handleLink)
	mux.HandleFunc("GET /api/https", s.auth(s.handleHTTPSGet))
	mux.HandleFunc("PUT /api/https", s.auth(s.handleHTTPSPut))
	mux.HandleFunc("POST /api/https/handoff", s.auth(s.handleHandoff))
	mux.HandleFunc("POST /api/zerodesk-cc/add", s.auth(s.handleAddToDevices))
	mux.HandleFunc("GET /api/discovered", s.auth(s.handleDiscovered))
	mux.HandleFunc("POST /api/discovered/connect", s.auth(s.handleDiscoveredConnect))
	mux.HandleFunc("GET /api/session", s.auth(s.handleSession))
	mux.HandleFunc("GET /api/sessions", s.auth(s.handleSessionsList))
	mux.HandleFunc("DELETE /api/sessions/{id}", s.auth(s.handleSessionRevoke))
	mux.HandleFunc("POST /api/sessions/reset", s.auth(s.handleSessionsReset))
	mux.HandleFunc("GET /api/zagent/handoff", s.handleZagentHandoff)
	if isCP0() {
		// pairing settings: how the device's own screen and keyboard confirm a browser
		mux.HandleFunc("GET /api/pairing", s.auth(s.handlePairingGet))
		mux.HandleFunc("PUT /api/pairing", s.auth(s.handlePairingPut))
	} else {
		for _, p := range []string{"GET /api/pairing", "PUT /api/pairing"} {
			mux.HandleFunc(p, s.auth(notOnThisMachine))
		}
	}
	mux.HandleFunc("GET /api/hosts", s.auth(s.handleHostsGet))
	mux.HandleFunc("PUT /api/hosts", s.auth(s.handleHostsPut))
	mux.HandleFunc("GET /api/capabilities", s.auth(s.handleCapabilities))
	mux.HandleFunc("GET /api/peers", s.auth(s.handlePeersList))
	mux.HandleFunc("POST /api/peers", s.auth(s.handlePeersAdd))
	mux.HandleFunc("PATCH /api/peers/{id}", s.auth(s.handlePeersRename))
	mux.HandleFunc("DELETE /api/peers/{id}", s.auth(s.handlePeersRemove))
	mux.HandleFunc("GET /api/access-token", s.auth(s.handleAccessToken))
	s.connectorRoutes(mux) // Settings › Connectors (connectors.go)
	// other devices: /d/<id>/… is that device's own ZeroDesk (peers.go)
	mux.HandleFunc("POST /api/peers/{id}/window", s.auth(s.handlePeerWindowOpen))
	mux.HandleFunc("DELETE /api/peers/windows/{cap}", s.auth(s.handlePeerWindowClose))
	// a window of another device: the capability in the path is its credential (peers.go);
	// every method spelt out, since a method-less pattern would conflict with "GET /"
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		mux.HandleFunc(m+" /p/{cap}", s.handlePeerWindow)
		mux.HandleFunc(m+" /p/{cap}/{rest...}", s.handlePeerWindow)
	}
	mux.HandleFunc("GET /api/wallpaper", s.auth(handleWallpaper))
	mux.HandleFunc("GET /api/wallpaper/custom", s.auth(handleCustomWallpaperGet))
	mux.HandleFunc("PUT /api/wallpaper/custom", s.auth(handleCustomWallpaperPut))
	mux.HandleFunc("DELETE /api/wallpaper/custom", s.auth(handleCustomWallpaperDelete))
	mux.HandleFunc("GET /api/sys", s.auth(handleSys))
	mux.HandleFunc("GET /api/apps", s.auth(s.apps.handleList))
	mux.HandleFunc("GET /api/apps/icon", s.auth(s.apps.handleIcon))
	mux.HandleFunc("GET /api/apps/foreground", s.auth(s.apps.handleForeground))
	mux.HandleFunc("POST /api/apps/open", s.auth(s.apps.handleOpen))
	if isCP0() {
		// back to the launcher on the LCD
		mux.HandleFunc("POST /api/apps/home", s.auth(s.apps.handleHome))
	} else {
		mux.HandleFunc("POST /api/apps/home", s.auth(notOnThisMachine))
	}
	mux.HandleFunc("GET /api/fs/list", s.auth(handleFsList))
	mux.HandleFunc("GET /api/fs/get", s.auth(handleFsGet))
	mux.HandleFunc("GET /api/audio/peaks", s.auth(handleAudioPeaks))
	mux.HandleFunc("GET /api/piano/{name}", s.auth(handlePianoSample))
	mux.HandleFunc("GET /api/presets", s.auth(handlePresetsList))
	mux.HandleFunc("POST /api/presets/{id}", s.auth(handlePresetFetch))
	mux.HandleFunc("DELETE /api/presets/{id}", s.auth(handlePresetDelete))
	mux.HandleFunc("GET /api/presets/{id}/{file}", s.auth(handlePresetFile))
	mux.HandleFunc("GET /api/shell", s.auth(handleShellGet))
	mux.HandleFunc("POST /api/shell", s.auth(handleShellSet))
	mux.HandleFunc("POST /api/shell/zsh", s.auth(handleShellInstallZsh))
	mux.HandleFunc("GET /api/settings", s.auth(handleSettingsGet))
	mux.HandleFunc("POST /api/settings", s.auth(handleSettingsSet))
	mux.HandleFunc("GET /api/wifi/networks", s.auth(handleWifiList))
	mux.HandleFunc("POST /api/wifi/connect", s.auth(handleWifiConnect))
	mux.HandleFunc("POST /api/wifi/disconnect", s.auth(handleWifiDisconnect))
	mux.HandleFunc("POST /api/system/reboot", s.auth(handleReboot))
	mux.HandleFunc("POST /api/zerodesk/power", s.auth(handleZeroDeskPower))
	mux.HandleFunc("GET /api/zagent/settings", s.auth(handleZagentSettings))
	mux.HandleFunc("GET /api/zagent/options", s.auth(handleZagentOptions))
	mux.HandleFunc("POST /api/zagent/set", s.auth(handleZagentSet))
	mux.HandleFunc("GET /api/zagent/web/{path...}", s.auth(handleZagentWeb()))
	mux.HandleFunc("POST /api/zagent/web/{path...}", s.auth(handleZagentWeb()))
	mux.HandleFunc("POST /api/fs/upload", s.auth(handleFsUpload))
	mux.HandleFunc("POST /api/fs/op", s.auth(handleFsOp))
	mux.HandleFunc("GET /api/trash", s.auth(handleTrashList))
	mux.HandleFunc("POST /api/trash/op", s.auth(handleTrashOp))
	mux.HandleFunc("POST /api/deb/install", s.auth(handleDebInstall))
	mux.HandleFunc("GET /api/deb/info", s.auth(handleDebInfo))
	mux.HandleFunc("GET /api/deb/icon", s.auth(handleDebIcon))
	if isCP0() {
		// the CardputerZero Store: arm64 packages built for the device
		mux.HandleFunc("GET /api/store/catalog", s.auth(handleStoreCatalog))
		mux.HandleFunc("GET /api/store/asset", s.auth(handleStoreAsset))
		mux.HandleFunc("POST /api/store/install", s.auth(handleStoreInstall))
	} else {
		for _, p := range []string{"GET /api/store/catalog", "GET /api/store/asset", "POST /api/store/install"} {
			mux.HandleFunc(p, s.auth(notOnThisMachine))
		}
	}
	// Flathub, the App Store of a generic machine (flathub.go)
	fhRoutes := map[string]http.HandlerFunc{
		"GET /api/flathub/status": handleFlathubStatus,
		"GET /api/flathub/list":   handleFlathubList,
		"GET /api/flathub/search": handleFlathubSearch,
		"GET /api/flathub/app":    handleFlathubApp,
		"GET /api/flathub/asset":  handleFlathubAsset,
		"POST /api/flathub/setup": handleFlathubSetup,
	}
	for p, h := range fhRoutes {
		if isCP0() {
			h = notOnThisMachine
		}
		mux.HandleFunc(p, s.auth(h))
	}
	// installs either store runs on its own, watched by the window (storejobs.go)
	mux.HandleFunc("GET /api/store/jobs", s.auth(handleStoreJobs))
	mux.HandleFunc("POST /api/store/jobs", s.auth(handleStoreJobAdd))
	mux.HandleFunc("DELETE /api/store/jobs/{id}", s.auth(handleStoreJobRemove))
	mux.HandleFunc("POST /api/rec/start", s.auth(handleRecStart))
	mux.HandleFunc("POST /api/rec/stop", s.auth(handleRecStop))
	mux.HandleFunc("POST /api/rec/pause", s.auth(handleRecPause))
	mux.HandleFunc("GET /api/rec/status", s.auth(handleRecStatus))
	if isCP0() {
		// the internal LCD; other machines have none (capabilities.go)
		mux.HandleFunc("GET /ws/screen", s.auth(s.handleScreenWS))
	}
	mux.HandleFunc("GET /ws/term", s.auth(handleTermWS))
	mux.HandleFunc("GET /ws/vnc", s.auth(s.handleVNCWS))
	mux.HandleFunc("GET /api/webapps", s.auth(s.webapps.handleList))
	mux.HandleFunc("GET /api/webapps/{id}/icon", s.auth(s.webapps.handleIcon))
	mux.HandleFunc("POST /api/webapps/{id}/session", s.auth(s.webapps.handleSessionOpen))
	mux.HandleFunc("DELETE /api/webapps/session/{cap}", s.auth(s.webapps.handleSessionClose))
	mux.HandleFunc("POST /api/webapps/session/{cap}/alive", s.auth(s.webapps.handleSessionAlive))
	mux.HandleFunc("GET /api/webapps/{id}/storage", s.auth(s.webapps.handleStorageGet))
	mux.HandleFunc("PUT /api/webapps/{id}/storage", s.auth(s.webapps.handleStoragePut))
	// window content: authorised by the capability in the path, not the cookie (docs/APP-SPEC.md §6)
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		mux.HandleFunc(m+" /x/", s.webapps.handleCap)
	}
	if isCP0() {
		// virtual copies of the LCD for launcher apps (vapps.go)
		mux.HandleFunc("GET /api/vapps", s.auth(s.vapps.handleList))
		mux.HandleFunc("POST /api/vapps/start", s.auth(s.vapps.handleStart))
		mux.HandleFunc("POST /api/vapps/stop", s.auth(s.vapps.handleStop))
		mux.HandleFunc("GET /ws/vapp", s.auth(s.vapps.handleWS))
	} else {
		// answer clearly instead of falling through to the web UI's index.html
		for _, p := range []string{"GET /ws/screen", "GET /api/vapps", "POST /api/vapps/start", "POST /api/vapps/stop", "GET /ws/vapp"} {
			mux.HandleFunc(p, s.auth(notOnThisMachine))
		}
	}

	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", staticHandler(sub))
	return mux
}
