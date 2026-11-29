package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io/fs"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/webp"
)

// The ZeroDesk entry in the CardputerZero launcher (`zerodesk-screen`): a
// small status screen with the address to open on a computer. ZeroDesk
// itself runs as a service; this screen shows it, and S shuts it down or
// starts it again. Pairing prompts from the service are drawn over it; ESC
// returns to the launcher.
//
// It reads the keyboard without grabbing it, so the service can still grab it
// to read the pairing answer.

type screenInfo struct {
	Running bool
	Host    string   // the name to open: zerodesk.local while this device holds it, else Own
	Own     string   // e.g. cardputerzero.local
	Addrs   []string // LAN IPv4 addresses
	Link    string   // the address links use: one of Addrs ZeroDesk listens on, "" if none
	Port    string   // the port links use, "" for 80 (serving.linkPort)
	Lang    string
	QR      string // sign-in link shown as a QR code; empty hides it
	Code    string // sign-in code (XXXX-XXXX); empty hides it
	Site    string // where the code is entered: zerodesk.cc or the user's own issuing server
	Secure  string // the HTTPS name when ready, shown instead of Host
	Pending string // "starting" or "stopping" while S is being acted on
	WiFi    string // the Wi-Fi network the device is on, so people can compare it with their own
	Tick    int    // paints so far: a site too long for two lines scrolls through them
}

func pairingFlagPath() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	return filepath.Join(dir, "zerodesk-pairing")
}

func gatherScreenInfo() screenInfo {
	info := screenInfo{Lang: launcherLang()}
	host, _ := os.Hostname()
	info.Own = strings.ToLower(host) + ".local"
	info.Host = info.Own
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || strings.HasPrefix(ifc.Name, "tailscale") || strings.HasPrefix(ifc.Name, "docker") {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				info.Addrs = append(info.Addrs, ipn.IP.String())
			}
		}
	}
	// Where the service listens is what it published (port80.go), not what
	// answers on port 80: that may be another web server.
	sv, ok := readServing()
	if !ok {
		sv = serving{Main: ":8686"}
	} else if c, err := net.DialTimeout("tcp", sv.probeAddr(), 300*time.Millisecond); err == nil {
		c.Close()
		info.Running = true
	}
	info.useServing(sv)
	return info
}

// useServing sets Link and Port from where ZeroDesk listens, and Host to
// the shared name while the service holds it. The name leads to the first
// address ZeroDesk listens on (lanname.go), the Link, so it takes the
// Link's port: none when ZeroDesk also listens on port 80 there.
func (info *screenInfo) useServing(sv serving) {
	if sv.Shared != "" {
		info.Host = sv.Shared
	} else if info.Own != "" {
		info.Host = info.Own
	}
	info.Link, info.Port = "", sv.mainPort()
	if ip, port, ok := sv.link(info.Addrs); ok {
		info.Link, info.Port = ip, port
	}
}

// launcherLang follows the launcher's language setting when it has one.
func launcherLang() string {
	home, _ := os.UserHomeDir()
	b, err := os.ReadFile(filepath.Join(home, ".config", "cardputerzero", "config.json"))
	if err == nil {
		var cfg map[string]any
		if json.Unmarshal(b, &cfg) == nil {
			for _, k := range []string{"language", "lang", "locale"} {
				if v, ok := cfg[k].(string); ok && strings.HasPrefix(strings.ToLower(v), "zh") {
					return "zh"
				}
			}
		}
	}
	if strings.HasPrefix(os.Getenv("LANG"), "zh") {
		return "zh"
	}
	return "en"
}

type screenText struct {
	running, stopped, open, or, exit, scan, orOpen string
	shutDown, start, starting, stopping            string
	noNet, noNetHint                               string
	sameWiFi                                       string
	openAfterStart                                 string
}

func screenTextFor(lang string) screenText {
	if lang == "zh" {
		return screenText{"运行中", "未运行", "在电脑浏览器中打开", "或", "退出", "扫码登录", "或在浏览器打开", "关闭", "启动", "正在启动…", "正在关闭…",
			"未联网", "在 设置 › Wi-Fi 中连接网络", "需连同一 Wi-Fi：", "按 S 启动后，在电脑浏览器中打开"}
	}
	return screenText{"Running", "Not running", "Open in a browser on your computer", "or", "Exit", "Scan to sign in", "or open", "Shut Down", "Start", "Starting…", "Shutting down…",
		"No network", "Connect to Wi-Fi in Settings", "Same Wi-Fi: ", "Press S to start, then open in a browser"}
}

// appIcon decodes ZeroDesk's icon from the embedded web assets.
func appIcon(size int) image.Image {
	b, err := fs.ReadFile(webFS, "web/icons/cardputer-dark.webp")
	if err != nil {
		return nil
	}
	src, err := webp.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	// rounded tile mask
	r := float64(size) * 0.225
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := maxf(maxf(r-float64(x)-0.5, float64(x)+0.5-(float64(size)-r)), 0)
			dy := maxf(maxf(r-float64(y)-0.5, float64(y)+0.5-(float64(size)-r)), 0)
			if dx*dx+dy*dy > r*r {
				dst.SetRGBA(x, y, color.RGBA{})
			}
		}
	}
	return dst
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// renderScreen draws the status screen.
func renderScreen(w, h int, info screenInfo) (*image.RGBA, error) {
	f, err := loadFont(info.Lang)
	if err != nil {
		return nil, err
	}
	t := screenTextFor(info.Lang)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{14, 14, 16, 255}), image.Point{}, draw.Src)
	white := color.RGBA{242, 242, 243, 255}
	dim := color.RGBA{142, 142, 147, 255}
	green := color.RGBA{48, 209, 88, 255}
	red := color.RGBA{255, 69, 58, 255}

	title := face(f, 17)
	small := face(f, 12)
	big := face(f, 20)
	keyFace := face(f, 11)

	if info.Running && info.QR != "" {
		if renderQRScreen(img, info, t, title, small, keyFace, white, dim) {
			return img, nil
		}
		// the code did not fit: fall back to the address-only screen
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{14, 14, 16, 255}), image.Point{}, draw.Src)
	}

	// header: icon, name, status
	if ic := appIcon(26); ic != nil {
		draw.Draw(img, image.Rect(14, 10, 40, 36), ic, image.Point{}, draw.Over)
	}
	drawText(img, title, "ZeroDesk", 48, 29, white)
	// Running only means the service answers on the device itself; with no
	// network address no computer can reach it, so say that instead.
	offline := len(info.Addrs) == 0
	status, sc := t.stopped, red
	if info.Running {
		status, sc = t.running, green
		if offline {
			status, sc = t.noNet, color.RGBA{255, 159, 10, 255}
		}
	}
	switch info.Pending {
	case "starting":
		status, sc = t.starting, dim
	case "stopping":
		status, sc = t.stopping, dim
	}
	sw := textWidth(small, status)
	fillRoundRect(img, image.Rect(w-14-sw-22, 13, w-14, 33), 10, color.RGBA{40, 40, 44, 255})
	fillRoundRect(img, image.Rect(w-14-sw-14, 20, w-14-sw-8, 26), 3, sc)
	drawText(img, small, status, w-14-sw-4, 27, white)

	if offline {
		drawText(img, face(f, 15), t.noNet, 16, 72, white)
		drawText(img, small, t.noNetHint, 16, 96, dim)
		drawKeyHints(img, t, info, keyFace, small, white, dim)
		return img, nil
	}

	// address
	port := portSuffix(info.Port)
	open := t.open
	if !info.Running {
		open = t.openAfterStart // the address does not answer yet
	}
	// with the network's name on its own line everything moves up a little
	y := 0
	if info.WiFi != "" {
		y = -6
	}
	drawText(img, small, open, 16, 62+y, dim)
	addr := "http://" + info.Host + port
	if info.Secure != "" {
		addr = strings.TrimSuffix(info.Secure, "/")
	}
	drawText(img, big, fitText(big, addr, w-32), 16, 88+y, white)
	if info.Link != "" {
		alt := t.or + "  http://" + info.Link + port
		drawText(img, small, fitText(small, alt, w-32), 16, 110+y, dim)
	}
	if info.WiFi != "" {
		lf, label := fitNamed(info.Lang, 12, t.sameWiFi, info.WiFi, w-32)
		drawText(img, lf, label, 16, 124, dim)
	}

	drawKeyHints(img, t, info, keyFace, small, white, dim)
	return img, nil
}

// drawKeyHints draws "[ESC] Exit" and "[S] Shut Down" / "[S] Start" along
// the bottom.
func drawKeyHints(img *image.RGBA, t screenText, info screenInfo, keyFace, small font.Face, white, dim color.RGBA) {
	x := drawKeyHint(img, 16, 138, "ESC", t.exit, keyFace, small, white, dim)
	if info.Pending != "" {
		return
	}
	label := t.start
	if info.Running {
		label = t.shutDown
	}
	drawKeyHint(img, x+18, 138, "S", label, keyFace, small, white, dim)
}

// drawKeyHint draws one key cap (top at y) and its label from x; it returns
// where the label ends.
func drawKeyHint(img *image.RGBA, x, y int, key, label string, keyFace, small font.Face, white, dim color.RGBA) int {
	kw := max(textWidth(keyFace, key)+14, 22)
	fillRoundRect(img, image.Rect(x, y, x+kw, y+20), 5, color.RGBA{58, 58, 62, 255})
	drawCentered(img, keyFace, key, x+kw/2, y+14, white)
	drawText(img, small, label, x+kw+7, y+15, dim)
	return x + kw + 7 + textWidth(small, label)
}

// renderQRScreen puts the sign-in code on the right and the name, status and
// address on the left. It reports false when the code does not fit.
func renderQRScreen(img *image.RGBA, info screenInfo, t screenText, title, small, keyFace font.Face, white, dim color.RGBA) bool {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	side := h - 24
	top := 12
	if info.WiFi != "" {
		top = 22 // room for the network's name above the code
	}
	box, err := drawQR(img, image.Rect(w-12-side, top, w-12, top+side), info.QR, 2)
	if err != nil {
		return false
	}
	if info.WiFi != "" {
		// The code only works from the same network: name it. The label
		// may reach left past the code, up to the title.
		left := 48 + textWidth(title, "ZeroDesk") + 14
		lf, label := fitNamed(info.Lang, 11, t.sameWiFi, info.WiFi, box.Max.X-left)
		drawText(img, lf, label, box.Max.X-textWidth(lf, label), box.Min.Y-8, dim)
	}
	right := box.Min.X - 14 // the left column ends here

	if ic := appIcon(26); ic != nil {
		draw.Draw(img, image.Rect(14, 12, 40, 38), ic, image.Point{}, draw.Over)
	}
	drawText(img, title, "ZeroDesk", 48, 31, white)

	label := face(mustFont(info.Lang), 15)
	host := info.Host + portSuffix(info.Port)
	if info.Code != "" && info.Site != "" {
		// the code is what the user types on the computer; the QR code is
		// only a shortcut for a phone. The site is typed too: it is shown
		// whole, on one line, two, or scrolling through more.
		codeY, hostY := 86, 103
		sf, lines := siteLines(info.Lang, info.Site, right-16)
		if len(lines) == 1 {
			drawScreenText(img, sf, lines[0], 16, 60, dim)
		} else {
			shown := lines
			if len(lines) > 2 {
				off := (info.Tick / 2) % (len(lines) - 1)
				shown = lines[off : off+2]
			}
			drawScreenText(img, sf, shown[0], 16, 52, dim)
			drawScreenText(img, sf, shown[1], 16, 64, dim)
			codeY, hostY = 89, 104
		}
		cf := face(mustFont(info.Lang), 20)
		for size := 20.0; size >= 13 && textWidth(cf, info.Code) > right-16; size-- {
			cf = face(mustFont(info.Lang), size)
		}
		drawScreenText(img, cf, info.Code, 16, codeY, white)
		hf := face(mustFont(info.Lang), 11)
		drawScreenText(img, hf, fitText(hf, host, right-16), 16, hostY, dim)
	} else {
		drawText(img, label, t.scan, 16, 63, white)
		drawText(img, small, t.orOpen, 16, 83, dim)
	}
	hf := small
	for size := 13.0; size >= 9; size-- {
		hf = face(mustFont(info.Lang), size)
		if textWidth(hf, host) <= right-16 {
			break
		}
	}
	if info.Code == "" {
		drawText(img, hf, host, 16, 100, white)
	}

	// The code only shows while ZeroDesk runs, so the column has no status
	// line: the keys go one above the other (side by side they would run
	// into the code).
	if info.Pending == "stopping" {
		fillRoundRect(img, image.Rect(17, 118, 23, 124), 3, dim)
		drawText(img, small, t.stopping, 29, 125, dim)
	} else {
		drawKeyHint(img, 16, 111, "S", t.shutDown, keyFace, small, white, dim)
	}
	drawKeyHint(img, 16, 138, "ESC", t.exit, keyFace, small, white, dim)
	return true
}

// screenTextDrawn, when set (tests), sees every text the status screen
// draws: the text, where it starts and how wide it is.
var screenTextDrawn func(s string, x, baseline, width int)

func drawScreenText(img *image.RGBA, fc font.Face, s string, x, baseline int, c color.Color) {
	if screenTextDrawn != nil {
		screenTextDrawn(s, x, baseline, textWidth(fc, s))
	}
	drawText(img, fc, s, x, baseline, c)
}

// siteLines lays out the site where the code is entered in width pixels:
// one line ("site ·") from 12 down to 10 px, else lines of 10 px broken
// after '.', ':' or '-' where possible. Nothing is cut off.
func siteLines(lang, site string, width int) (font.Face, []string) {
	var fc font.Face
	for size := 12.0; size >= 10; size-- {
		fc = face(mustFont(lang), size)
		if textWidth(fc, site+" ·") <= width {
			return fc, []string{site + " ·"}
		}
	}
	return fc, wrapAddress(fc, site, width)
}

// wrapAddress breaks s into lines at most width pixels wide, after a '.',
// ':', '-' or '/' when one is in the second half of a line, else where the
// line is full. Every character is kept.
func wrapAddress(fc font.Face, s string, width int) []string {
	var lines []string
	r := []rune(s)
	for len(r) > 0 {
		n := len(r)
		for n > 1 && textWidth(fc, string(r[:n])) > width {
			n--
		}
		if n < len(r) {
			for i := n; i > n/2; i-- {
				if strings.ContainsRune(".:-/", r[i-1]) {
					n = i
					break
				}
			}
		}
		lines = append(lines, string(r[:n]))
		r = r[n:]
	}
	return lines
}

func portOfInt(p int) string {
	if p == 0 || p == 80 {
		return ""
	}
	return fmt.Sprint(p)
}

// screenCodes keeps a sign-in code on the screen: it posts a new one a
// minute before the shown one expires, in the background (PBKDF2 and the
// network take a moment), and shows nothing without a code service.
var screenCodes codeKeeper

type codeKeeper struct {
	mu     sync.Mutex
	busy   bool
	failed time.Time
	bound  codeBinding // what the last try was for: a new binding tries at once
	issue  func(ctx context.Context, dir string) error
}

// current is the code to show next to the site of hv (viewBinding): only
// a code made for that site, code service and identity. After a switch of
// the issuing service the old code is not shown with the new site's name;
// a new one is made at once and shown when it is posted.
func (k *codeKeeper) current(dir string, hv httpsView) string {
	now := time.Now()
	b := viewBinding(hv)
	if !hv.Ready || !b.valid() {
		return ""
	}
	lc, ok := codeForBinding(dir, "screen", b, now, 0)
	if ok && lc.Expires.Sub(now) >= time.Minute {
		return formatCode(lc.Code)
	}
	k.mu.Lock()
	start := !k.busy && (now.Sub(k.failed) > time.Minute || k.bound != b)
	if start {
		k.busy, k.bound = true, b
	}
	issue := k.issue
	k.mu.Unlock()
	if issue == nil {
		issue = func(ctx context.Context, dir string) error {
			_, err := issueSigninCode(ctx, dir, "screen", func(b string) certService { return newCertClient(b) })
			return err
		}
	}
	if start {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err := issue(ctx, dir)
			cancel()
			k.mu.Lock()
			k.busy = false
			if err != nil {
				k.failed = time.Now()
			}
			k.mu.Unlock()
		}()
	}
	if ok {
		return formatCode(lc.Code) // still valid while the next one comes
	}
	return ""
}

// fitText shortens s with an ellipsis until it is at most width pixels wide.
func fitText(fc font.Face, s string, width int) string {
	if textWidth(fc, s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if out := string(r) + "…"; textWidth(fc, out) <= width {
			return out
		}
	}
	return "…"
}

// fitNamed fits prefix+name into width: first by stepping the font down from
// size to 10 px (smaller is not readable on the 1.9-inch screen), then by cutting the middle out of the name (never the
// prefix), keeping its start and end, where networks such as "Home-5G" and
// "Home-2.4G" differ.
func fitNamed(lang string, size float64, prefix, name string, width int) (font.Face, string) {
	var fc font.Face
	for sz := size; sz >= 10; sz-- {
		fc = face(mustFont(lang), sz)
		if textWidth(fc, prefix+name) <= width {
			return fc, prefix + name
		}
	}
	r := []rune(name)
	for n := len(r) - 1; n >= 2; n-- {
		head := (n + 1) / 2
		out := prefix + string(r[:head]) + "…" + string(r[len(r)-(n-head):])
		if textWidth(fc, out) <= width {
			return fc, out
		}
	}
	return fc, fitText(fc, prefix+name, width)
}

// wifiName is the Wi-Fi network the device has an address on, if any.
func wifiName() string {
	for _, d := range netDevices() {
		if d.Type == "wifi" && strings.HasPrefix(d.State, "connected") && d.IP != "" {
			return d.Connection
		}
	}
	return ""
}

// mustFont is loadFont for callers that already loaded it once.
func mustFont(lang string) *opentype.Font {
	f, err := loadFont(lang)
	if err != nil {
		f, _ = opentype.Parse(gomedium.TTF)
	}
	return f
}

func toRGB565(img *image.RGBA) []byte {
	b := img.Bounds()
	out := make([]byte, b.Dx()*b.Dy()*2)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := img.RGBAAt(x, y)
			v := uint16(c.R>>3)<<11 | uint16(c.G>>2)<<5 | uint16(c.B>>3)
			i := (y*b.Dx() + x) * 2
			out[i] = byte(v)
			out[i+1] = byte(v >> 8)
		}
	}
	return out
}

// runDeviceScreen is the `zerodesk-screen` program started by the launcher.
func runDeviceScreen(fbPath, kbdMatch string) int {
	geo, err := (&screenHub{fbPath: fbPath}).geometry()
	if err != nil {
		fmt.Fprintln(os.Stderr, "zerodesk-screen:", err)
		return 1
	}
	if f, err := os.OpenFile(fbPath, os.O_RDWR, 0); err != nil {
		fmt.Fprintln(os.Stderr, "zerodesk-screen:", err)
		return 1
	} else {
		f.Close()
	}

	// the code is only valid while it is on screen
	defer os.Remove(qrKeyPath())

	quit := make(chan struct{})
	toggle := make(chan struct{}, 1)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; close(quit) }()

	if dev, err := findKeyboardNode(kbdMatch); err == nil {
		if kf, err := os.Open(dev); err == nil {
			defer kf.Close()
			go func() {
				buf := make([]byte, 24*16)
				for {
					n, err := kf.Read(buf)
					if err != nil {
						return
					}
					for i := 0; i+24 <= n; i += 24 {
						typ := binary.LittleEndian.Uint16(buf[i+16:])
						code := binary.LittleEndian.Uint16(buf[i+18:])
						val := int32(binary.LittleEndian.Uint32(buf[i+20:]))
						if typ == evKey && code == 1 && val == 1 { // ESC
							select {
							case <-quit:
							default:
								close(quit)
							}
							return
						}
						if typ == evKey && code == 31 && val == 1 { // S
							select {
							case toggle <- struct{}{}:
							default:
							}
						}
					}
				}
			}()
		}
	}

	var last []byte
	var pending string
	var pendingUntil time.Time
	var wifi string
	var wifiAt time.Time
	ticks := 0
	paint := func() {
		if _, err := os.Stat(pairingFlagPath()); err == nil {
			last = nil // the service's pairing prompt is on screen
			return
		}
		info := gatherScreenInfo()
		if pending != "" && (info.Running == (pending == "starting") || time.Now().After(pendingUntil)) {
			pending = ""
		}
		info.Pending = pending
		info.Tick = ticks
		ticks++
		if len(info.Addrs) > 0 {
			if time.Since(wifiAt) > 10*time.Second { // nmcli is not free on this CPU
				wifi, wifiAt = wifiName(), time.Now()
			}
			info.WiFi = wifi
		}
		if info.Running && info.Link != "" {
			if k, err := currentQRKey(qrKeyPath(), time.Now()); err == nil {
				info.QR = qrLoginURL(info.Link, info.Port, k.key)
				// straight to the HTTPS name when there is one: phones get
				// HTTPS without an extra hop
				if hv := loadHTTPSView(httpsDir(), time.Now()); hv.Ready {
					info.QR = hv.URL + strings.TrimPrefix(qrLoginPrefix, "/") + k.key
					info.Host, info.Port, info.Secure = hv.Host, portOfInt(hv.Port), hv.URL
				}
			}
			// the code and the site it is entered at come from one view
			if hv := loadHTTPSView(httpsDir(), time.Now()); hv.codeSite() != "" {
				if code := screenCodes.current(httpsDir(), hv); code != "" {
					info.Code, info.Site = code, hv.codeSite()
				}
			}
		}
		img, err := renderScreen(geo.width, geo.height, info)
		if err != nil {
			return
		}
		frame := toRGB565(img)
		if bytes.Equal(frame, last) {
			return
		}
		rb := geo.width * 2
		if writeFB(fbPath, geo, func(y int) []byte { return frame[y*rb : (y+1)*rb] }) == nil {
			last = frame
		}
	}
	paint()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-quit:
			return 0
		case <-tick.C:
			paint()
		case <-toggle:
			if pending != "" {
				continue
			}
			var err error
			if gatherScreenInfo().Running {
				pending, err = "stopping", stopZeroDesk()
			} else {
				pending, err = "starting", startZeroDesk()
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "zerodesk-screen:", err)
				pending = ""
			}
			pendingUntil = time.Now().Add(15 * time.Second)
			paint()
		}
	}
}
