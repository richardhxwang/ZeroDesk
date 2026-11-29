package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"net"
	"os"
	"strings"
	"syscall"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// The pairing prompt is drawn straight into the LCD framebuffer, on top of
// whatever app is showing, and the previous pixels are put back afterwards.

// CJK-capable font shipped with the launcher; Go Medium is the fallback.
var cjkFontPaths = []string{
	"/usr/share/APPLaunch/share/font/AlibabaPuHuiTi-3-55-Regular.ttf",
}

type promptText struct {
	title, question, confirm, allow, cancelKey, deny string
}

func promptFor(lang string) promptText {
	if lang == "zh" {
		return promptText{"ZeroDesk", "请输入浏览器上显示的连接码", "请核对浏览器上的连接码", "允许", "esc", "拒绝"}
	}
	return promptText{"ZeroDesk", "Type the code from your browser", "Check the code in your browser", "Allow", "esc", "Deny"}
}

func loadFont(lang string) (*opentype.Font, error) {
	if lang == "zh" {
		paths := cjkFontPaths
		if p := os.Getenv("ZERODESK_CJK_FONT"); p != "" {
			paths = append([]string{p}, paths...)
		}
		for _, p := range paths {
			if b, err := os.ReadFile(p); err == nil {
				if f, err := opentype.Parse(b); err == nil {
					return f, nil
				}
			}
		}
	}
	return opentype.Parse(gomedium.TTF)
}

func face(f *opentype.Font, size float64) font.Face {
	fc, _ := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	return fc
}

func textWidth(fc font.Face, s string) int {
	return font.MeasureString(fc, s).Ceil()
}

func drawText(dst draw.Image, fc font.Face, s string, x, baseline int, c color.Color) {
	d := &font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: fc, Dot: fixed.P(x, baseline)}
	d.DrawString(s)
}

func drawCentered(dst draw.Image, fc font.Face, s string, cx, baseline int, c color.Color) {
	drawText(dst, fc, s, cx-textWidth(fc, s)/2, baseline, c)
}

// fillRoundRect draws an anti-aliased rounded rectangle.
func fillRoundRect(dst *image.RGBA, r image.Rectangle, radius float64, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			// distance outside the rounded corner
			dx := math.Max(math.Max(float64(r.Min.X)+radius-px, px-(float64(r.Max.X)-radius)), 0)
			dy := math.Max(math.Max(float64(r.Min.Y)+radius-py, py-(float64(r.Max.Y)-radius)), 0)
			cov := radius + 0.5 - math.Hypot(dx, dy)
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			a := float64(c.A) / 255 * cov
			o := dst.RGBAAt(x, y)
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(float64(c.R)*a + float64(o.R)*(1-a)),
				G: uint8(float64(c.G)*a + float64(o.G)*(1-a)),
				B: uint8(float64(c.B)*a + float64(o.B)*(1-a)),
				A: 255,
			})
		}
	}
}

// splitRequester separates the IPv4 address requesterLabel puts last from
// the browser and system before it ("Chrome · macOS · 192.168.1.23" gives
// "Chrome · macOS" and "192.168.1.23"). ip is "" when who ends otherwise.
func splitRequester(who string) (rest, ip string) {
	parts := strings.Split(who, " · ")
	last := parts[len(parts)-1]
	if v4 := net.ParseIP(last); v4 == nil || v4.To4() == nil || !strings.Contains(last, ".") {
		return who, ""
	}
	return strings.Join(parts[:len(parts)-1], " · "), last
}

// fitTitle joins the prompt title and who is asking into one line of at
// most maxW. The IPv4 address at the end of who is what tells two computers
// with the same browser apart, so it is never the part that goes: trailing
// browser/system parts are dropped first, then the first one is shortened
// with "…", then the title.
func fitTitle(fc font.Face, title, who string, maxW int) string {
	if who == "" {
		return title
	}
	rest, ip := splitRequester(who)
	tail := ""
	if ip != "" {
		tail = " · " + ip
	}
	if rest == "" {
		if s := title + tail; textWidth(fc, s) <= maxW {
			return s
		}
		return ip
	}
	parts := strings.Split(rest, " · ")
	for n := len(parts); n > 0; n-- {
		if s := title + " · " + strings.Join(parts[:n], " · ") + tail; textWidth(fc, s) <= maxW {
			return s
		}
	}
	r := []rune(parts[0])
	for n := len(r) - 1; n > 0; n-- {
		if s := title + " · " + string(r[:n]) + "…" + tail; textWidth(fc, s) <= maxW {
			return s
		}
	}
	if ip != "" {
		if s := title + tail; textWidth(fc, s) <= maxW {
			return s
		}
		return ip
	}
	return title
}

// requesterLines is the header of the prompt beside the QR code, where the
// column is too narrow for one line: the title with the browser and system,
// shortened as needed, and the IPv4 address on a line of its own, whole.
func requesterLines(fc font.Face, title, who string, maxW int) []string {
	rest, ip := splitRequester(who)
	if ip == "" {
		return []string{fitTitle(fc, title, who, maxW)}
	}
	return []string{fitTitle(fc, title, rest, maxW), ip}
}

// renderPrompt returns the prompt as row-packed RGB565 (w*h*2 bytes). When
// the code is typed on the device (show == ""), it is shown only in the
// browser and the device shows one slot per digit with what has been typed
// so far. When pairing is set to confirm with OK, the device shows the code
// (show) to compare with the browser.
func renderPrompt(w, h int, typed string, slots int, show, from, lang, qr, addr string) ([]byte, error) {
	f, err := loadFont(lang)
	if err != nil {
		return nil, fmt.Errorf("font: %w", err)
	}
	t := promptFor(lang)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{14, 14, 16, 255}), image.Point{}, draw.Src)
	if qr != "" {
		if _, ok := drawPromptWithQR(img, f, t, lang, typed, slots, show, from, qr, addr); ok {
			return toRGB565(img), nil
		}
		// the code did not fit: the prompt without it
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{14, 14, 16, 255}), image.Point{}, draw.Src)
	}

	dim := color.RGBA{142, 142, 147, 255}
	white := color.RGBA{242, 242, 243, 255}
	accent := white

	small := face(f, 12)
	mid := face(f, 16)
	codeFace := face(f, 30)
	keyFace := face(f, 11)
	cx := w / 2

	// who is asking, so a request from an unknown browser or address stands out
	drawCentered(img, small, fitTitle(small, t.title, from, w-16), cx, 24, dim)
	question := t.question
	digits := []rune(typed)
	if show != "" {
		question, digits, slots = t.confirm, []rune(show), len([]rune(show))
	}
	drawCentered(img, mid, question, cx, 48, white)

	// one slot per digit; typed digits are drawn in their slot
	const slotW, slotH, gap = 38, 44, 10
	x := cx - (slots*slotW+(slots-1)*gap)/2
	for i := 0; i < slots; i++ {
		bg := color.RGBA{38, 38, 42, 255}
		if show == "" && i == len(digits) {
			bg = color.RGBA{58, 58, 62, 255} // the next digit goes here
		}
		fillRoundRect(img, image.Rect(x, 62, x+slotW, 62+slotH), 8, bg)
		if i < len(digits) {
			drawCentered(img, codeFace, string(digits[i]), x+slotW/2, 62+slotH/2+11, accent)
		}
		x += slotW + gap
	}

	// key hints: [OK] Allow     [ESC] Deny
	hint := func(key, label string, left int) int {
		kw := textWidth(keyFace, key) + 14
		fillRoundRect(img, image.Rect(left, 128, left+kw, 148), 5, color.RGBA{58, 58, 62, 255})
		drawCentered(img, keyFace, key, left+kw/2, 142, white)
		drawText(img, small, label, left+kw+7, 143, dim)
		return kw + 7 + textWidth(small, label)
	}
	okW := textWidth(keyFace, "OK") + 14 + 7 + textWidth(small, t.allow)
	escW := textWidth(keyFace, t.cancelKey) + 14 + 7 + textWidth(small, t.deny)
	start := cx - (okW+28+escW)/2
	start += hint("OK", t.allow, start) + 28
	hint(t.cancelKey, t.deny, start)

	out := make([]byte, w*h*2)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(x, y)
			v := uint16(c.R>>3)<<11 | uint16(c.G>>2)<<5 | uint16(c.B>>3)
			i := (y*w + x) * 2
			out[i] = byte(v)
			out[i+1] = byte(v >> 8)
		}
	}
	return out, nil
}

// drawPromptWithQR lays the prompt out in two columns: who is asking, the
// code and the keys on the left; on the right a sign-in QR code, so a phone
// can sign in by scanning instead of typing; the address along the bottom.
// It returns the header lines it drew (requesterLines) and reports false
// when the code does not fit.
func drawPromptWithQR(img *image.RGBA, f *opentype.Font, t promptText, lang, typed string, slots int, show, from, qr, addr string) ([]string, bool) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	dim := color.RGBA{142, 142, 147, 255}
	white := color.RGBA{242, 242, 243, 255}
	small := face(f, 12)
	keyFace := face(f, 11)

	side := h - 48
	box, err := drawQR(img, image.Rect(w-10-side, 12, w-10, 12+side), qr, 2)
	if err != nil || box.Dx() < 90 {
		return nil, false
	}
	drawCentered(img, small, screenTextFor(lang).scan, (box.Min.X+box.Max.X)/2, box.Max.Y+17, white)

	left, right := 14, box.Min.X-12
	colW := right - left
	header := requesterLines(small, t.title, from, colW)
	// with the address on its own line the rest moves down a little
	top, qy, slotY, slotH := 24, 50, 62, 42
	if len(header) > 1 {
		top, qy, slotY, slotH = 20, 56, 64, 40
	}
	for i, line := range header {
		drawText(img, small, line, left, top+15*i, dim)
	}

	question := t.question
	digits := []rune(typed)
	if show != "" {
		question, digits, slots = t.confirm, []rune(show), len([]rune(show))
	}
	qf := small
	for size := 15.0; size >= 11; size-- {
		if qf = face(f, size); textWidth(qf, question) <= colW {
			break
		}
	}
	drawText(img, qf, question, left, qy, white)

	const gap = 7
	slotW := min(38, (colW-(slots-1)*gap)/slots)
	if slotW < 24 {
		return nil, false
	}
	codeFace := face(f, 28)
	x := left
	for i := 0; i < slots; i++ {
		bg := color.RGBA{38, 38, 42, 255}
		if show == "" && i == len(digits) {
			bg = color.RGBA{58, 58, 62, 255}
		}
		fillRoundRect(img, image.Rect(x, slotY, x+slotW, slotY+slotH), 8, bg)
		if i < len(digits) {
			drawCentered(img, codeFace, string(digits[i]), x+slotW/2, slotY+slotH/2+10, white)
		}
		x += slotW + gap
	}

	hint := func(key, label string, at int) int {
		kw := textWidth(keyFace, key) + 14
		fillRoundRect(img, image.Rect(at, 118, at+kw, 138), 5, color.RGBA{58, 58, 62, 255})
		drawCentered(img, keyFace, key, at+kw/2, 132, white)
		drawText(img, small, label, at+kw+6, 133, dim)
		return kw + 6 + textWidth(small, label)
	}
	at := left + hint("OK", t.allow, left) + 16
	hint(t.cancelKey, t.deny, at)

	if addr != "" {
		af := small
		for size := 12.0; size >= 9; size-- {
			if af = face(f, size); textWidth(af, addr) <= colW {
				break
			}
		}
		drawText(img, af, addr, left, h-12, dim)
	}
	return header, true
}

// fbOverlay paints a prompt over the LCD and can restore what was there.
type fbOverlay struct {
	path  string
	geo   fbGeometry
	saved []byte
	frame []byte
	slots int
	show  string
	from  string
	lang  string
	qr    string
	addr  string
}

func newFBOverlay(path string, slots int, show, from, lang, qr, addr string) (*fbOverlay, error) {
	h := &screenHub{fbPath: path}
	geo, err := h.geometry()
	if err != nil {
		return nil, err
	}
	frame, err := renderPrompt(geo.width, geo.height, "", slots, show, from, lang, qr, addr)
	if err != nil {
		return nil, err
	}
	o := &fbOverlay{path: path, geo: geo, frame: frame, slots: slots, show: show, from: from, lang: lang, qr: qr, addr: addr}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	o.saved = make([]byte, geo.stride*geo.height)
	if _, err := f.ReadAt(o.saved, 0); err != nil {
		return nil, err
	}
	return o, nil
}

func (o *fbOverlay) write(rows func(y int) []byte) error {
	return writeFB(o.path, o.geo, rows)
}

// writeFB copies one row per line into the framebuffer through a shared
// mapping. On the CardputerZero the LCD is a DRM panel with fbdev
// emulation: write(2) only fills the shadow buffer, while stores into the
// mapping go through deferred I/O, which is what sends pixels to the panel.
func writeFB(path string, geo fbGeometry, rows func(y int) []byte) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	m, err := syscall.Mmap(int(f.Fd()), 0, geo.stride*geo.height, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return err
	}
	defer syscall.Munmap(m)
	for y := 0; y < geo.height; y++ {
		copy(m[y*geo.stride:(y+1)*geo.stride], rows(y))
	}
	return nil
}

// setTyped redraws the prompt with the digits typed so far.
func (o *fbOverlay) setTyped(typed string) error {
	frame, err := renderPrompt(o.geo.width, o.geo.height, typed, o.slots, o.show, o.from, o.lang, o.qr, o.addr)
	if err != nil {
		return err
	}
	o.frame = frame
	return o.paint()
}

func (o *fbOverlay) paint() error {
	rb := o.geo.width * 2
	return o.write(func(y int) []byte { return o.frame[y*rb : (y+1)*rb] })
}

func (o *fbOverlay) restore() error {
	rb := o.geo.width * 2
	return o.write(func(y int) []byte { return o.saved[y*o.geo.stride : y*o.geo.stride+rb] })
}
