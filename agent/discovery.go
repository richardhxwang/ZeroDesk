package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pion/logging"
	"github.com/pion/mdns/v2"
	"golang.org/x/net/ipv4"
)

// Devices on the same network find each other over DNS-SD
// (_zerodesk._tcp.local), answered by ZeroDesk itself (github.com/pion/mdns,
// sharing port 5353 with avahi-daemon like lanname.go). The TXT record says
// v=1, the device's name, its secure-address id and its preferred URL; no
// token. Settings › Devices lists what it finds; connecting one needs that
// device's code (or its access token), or zerodesk.cc's vault.

const (
	zdService      = "_zerodesk._tcp"
	discoveryTTL   = 10 * time.Minute // forget a device not heard from
	discoveryReset = 5 * time.Minute  // rebuild when the interfaces change
)

type foundDevice struct {
	Instance string    `json:"-"`
	Name     string    `json:"name"`
	ID       string    `json:"id"`
	URL      string    `json:"url"`
	Addr     string    `json:"addr"`
	Seen     time.Time `json:"seen"`
}

type discovery struct {
	mu       sync.Mutex
	conn     *mdns.Conn
	instance string
	found    map[string]foundDevice
}

var lanDiscovery = &discovery{found: map[string]foundDevice{}}

func startDiscovery() {
	host, _ := os.Hostname()
	lanDiscovery.instance = "ZeroDesk " + strings.ToLower(host) + " " + randomHex(2)
	go lanDiscovery.loop()
}

// ownTXT describes this device: its preferred address (HTTPS when ready).
func ownTXT() []mdns.TXTEntry {
	host, _ := os.Hostname()
	v := loadHTTPSView(httpsDir(), time.Now())
	u := v.URL
	if u == "" {
		if addrs, _ := lanIPv4s(); len(addrs) > 0 {
			u = "http://" + addrs[0] + portSuffixHTTPS(mainListenPort()) + "/"
		}
	}
	return []mdns.TXTEntry{mdns.NewTXTString("v", "1"), mdns.NewTXTString("name", host), mdns.NewTXTString("id", v.ID), mdns.NewTXTString("url", u)}
}

func (d *discovery) loop() {
	var last string
	for {
		addrs, ifaces := lanIPv4s()
		key := strings.Join(addrs, ",")
		if key != last || d.conn == nil {
			d.stop()
			if len(ifaces) > 0 {
				if err := d.start(ifaces); err != nil {
					log.Printf("discovery: %v", err)
				}
			}
			last = key
		}
		time.Sleep(discoveryReset)
	}
}

func (d *discovery) start(ifaces []net.Interface) error {
	lc := net.ListenConfig{Control: func(_, _ string, rc syscall.RawConn) error {
		var serr error
		if err := rc.Control(func(fd uintptr) {
			serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
		}); err != nil {
			return err
		}
		return serr
	}}
	pc, err := lc.ListenPacket(context.Background(), "udp4", "0.0.0.0:5353")
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	lf := &logging.DefaultLoggerFactory{Writer: log.Writer(), DefaultLogLevel: logging.LogLevelError, ScopeLevels: map[string]logging.LogLevel{}}
	conn, err := mdns.NewServer(ipv4.NewPacketConn(pc), nil,
		mdns.WithLocalNames(strings.ToLower(host)+".local"),
		mdns.WithInterfaces(ifaces...),
		mdns.WithLoggerFactory(lf),
		mdns.WithResponseTTL(120),
	)
	if err != nil {
		pc.Close()
		return err
	}
	if err := conn.Register(mdns.ServiceInstance{Instance: d.instance, Service: zdService, Domain: "local", Port: uint16(mainListenPort()), Text: ownTXT()}); err != nil {
		conn.Close()
		return err
	}
	conn.OnServiceDiscovered(func(ev mdns.ServiceEvent) { d.note(ev) })
	if err := conn.Browse(context.Background(), zdService); err != nil {
		conn.Close()
		return err
	}
	d.mu.Lock()
	d.conn = conn
	d.mu.Unlock()
	return nil
}

func (d *discovery) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		_ = d.conn.Close()
		d.conn = nil
	}
}

// refresh announces the current TXT (the secure address changed).
func (d *discovery) refresh() {
	d.mu.Lock()
	c := d.conn
	d.mu.Unlock()
	if c != nil {
		_ = c.UpdateTXT(d.instance, zdService, ownTXT())
	}
}

func txtValue(list []mdns.TXTEntry, key string) string {
	for _, e := range list {
		if strings.EqualFold(e.Key, key) {
			return string(e.Value)
		}
	}
	return ""
}

func (d *discovery) note(ev mdns.ServiceEvent) {
	in := ev.Instance
	if in.Instance == d.instance || txtValue(in.Text, "v") != "1" {
		return
	}
	f := foundDevice{Instance: in.Instance, Name: txtValue(in.Text, "name"), ID: txtValue(in.Text, "id"), URL: txtValue(in.Text, "url"), Seen: time.Now()}
	if ev.Addr.IsValid() {
		f.Addr = ev.Addr.String()
	}
	if f.ID != "" && !validHTTPSID(f.ID) {
		f.ID = ""
	}
	if u, err := url.Parse(f.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		if f.Addr == "" {
			return
		}
		f.URL = "http://" + net.JoinHostPort(f.Addr, fmt.Sprint(in.Port)) + "/"
	}
	if f.Name == "" {
		f.Name = in.Instance
	}
	d.mu.Lock()
	d.found[in.Instance] = f
	d.mu.Unlock()
}

func (d *discovery) list(now time.Time) []foundDevice {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []foundDevice{}
	for k, f := range d.found {
		if now.Sub(f.Seen) > discoveryTTL {
			delete(d.found, k)
			continue
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// GET /api/discovered: ZeroDesk devices on this network that are not on
// this desktop yet.
func (s *server) handleDiscovered(w http.ResponseWriter, r *http.Request) {
	ownID, _ := httpsNames.get()
	known := map[string]bool{}
	for _, p := range s.peers.all() {
		if u, err := url.Parse(p.URL); err == nil {
			known[strings.ToLower(u.Hostname())] = true
		}
	}
	out := []foundDevice{}
	for _, f := range lanDiscovery.list(time.Now()) {
		u, _ := url.Parse(f.URL)
		if (ownID != "" && f.ID == ownID) || (u != nil && known[strings.ToLower(u.Hostname())]) || known[f.Addr] {
			continue
		}
		out = append(out, f)
	}
	v := s.https.status()
	writeJSON(w, http.StatusOK, map[string]any{"devices": out, "id": v.ID, "entry": v.Entry})
}

// ---- connecting a device found here with its code ----

// openBlob decrypts a blob from the code service and returns its URL.
func openBlob(key []byte, blob string) (string, error) {
	raw, err := b64url.DecodeString(strings.TrimRight(blob, "="))
	if err != nil || len(raw) < 12+16 {
		return "", errors.New("damaged sign-in data")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, raw[:12], raw[12:], nil)
	if err != nil {
		return "", errors.New("damaged sign-in data")
	}
	var msg struct {
		V   int    `json:"v"`
		URL string `json:"url"`
	}
	if json.Unmarshal(plain, &msg) != nil || msg.V != 1 {
		return "", errors.New("damaged sign-in data")
	}
	u, err := url.Parse(msg.URL)
	if err != nil || u.Scheme != "https" || u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("damaged sign-in data")
	}
	return msg.URL, nil
}

// codeConnectTransport carries tokenByCode's requests (nil: the default);
// tests trust their own certificate through it.
var codeConnectTransport http.RoundTripper

// tokenByCode signs in to another device with its code, as the zerodesk.cc
// page would, and reads its access token with that session. The session is
// only for that: it is signed out again right away, so connecting devices
// this way, however often, leaves no sign-ins behind on the other device
// (which keeps a limited number).
func tokenByCode(ctx context.Context, codeService, code string) (devURL, token string, err error) {
	c, ok := normalizeCode(code)
	if !ok {
		return "", "", errors.New("enter the code shown on that device")
	}
	keys := deriveCode(c)
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Timeout: 15 * time.Second, Jar: jar, Transport: codeConnectTransport}
	get := func(u string, out any) error {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		resp, err := hc.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("answer %d", resp.StatusCode)
		}
		return json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(out)
	}
	var b struct{ Blob string }
	if err := get(strings.TrimRight(codeService, "/")+"/v1/codes/"+keys.Lookup, &b); err != nil {
		return "", "", errors.New("that code didn't work; check it on the device")
	}
	devURL, err = openBlob(keys.EncKey, b.Blob)
	if err != nil {
		return "", "", err
	}
	body, _ := json.Marshal(map[string]string{"proof": keys.Proof})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, devURL+"api/code-signin", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("that device does not answer: %w", err)
	}
	var e struct{ Error string }
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		defer signOutCodeSession(hc, devURL)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return "", "", errors.New("that code didn't work; check it on the device")
	case resp.StatusCode != http.StatusOK && e.Error != "":
		return "", "", fmt.Errorf("that device refused: %s", e.Error)
	case resp.StatusCode != http.StatusOK:
		return "", "", fmt.Errorf("that device answered %d", resp.StatusCode)
	}
	var t struct{ Token string }
	if err := get(devURL+"api/access-token", &t); err != nil || t.Token == "" {
		return "", "", errors.New("that device did not hand out its access token")
	}
	return devURL, t.Token, nil
}

// signOutCodeSession ends the session tokenByCode signed in with (its cookie
// is in hc's jar), on its own deadline: the caller's may be over already.
func signOutCodeSession(hc *http.Client, devURL string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, devURL+"api/logout", nil)
	resp, err := hc.Do(req)
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("answer %d", resp.StatusCode)
		}
	}
	if err != nil {
		log.Printf("discovery: could not sign out of %s after reading its token: %v", devURL, err)
	}
}

// POST /api/discovered/connect {url, code}: connect a device found on this
// network with its code (or, for a device without a secure address, its
// access token in code).
func (s *server) handleDiscoveredConnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL  string `json:"url"`
		Name string `json:"name"`
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	target, secret := strings.TrimSpace(body.URL), strings.TrimSpace(body.Code)
	if _, isCode := normalizeCode(secret); isCode {
		svc := s.https.settings().apiBase()
		if svc == "" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "codes need the secure address; enter that device's access token instead", "code": "no_code_service"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		u, tok, err := tokenByCode(ctx, svc, secret)
		cancel()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		target, secret = u, tok
	}
	if !peerReachable(r.Context(), target, localPrefixes()) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "this device cannot reach that one", "code": "unreachable"})
		return
	}
	v, fail := s.addPeer(r.Context(), peerAddRequest{URL: target, Token: secret, Name: body.Name})
	if fail != nil {
		fail.write(w)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
