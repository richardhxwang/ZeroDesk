package main

import (
	"image"
	"testing"

	"golang.org/x/image/font"
)

func TestRequesterLabel(t *testing.T) {
	const (
		chromeMac  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
		safariMac  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15"
		edgeWin    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0"
		firefoxLin = "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"
		safariIOS  = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1"
		chromeAnd  = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	)
	for _, c := range []struct{ ip, ua, want string }{
		{"fd00:1234:5678:9abc:def0:1234:5678:9abc", chromeMac, "Chrome · macOS"},
		{"192.168.1.23", chromeMac, "Chrome · macOS · 192.168.1.23"},
		{"::ffff:192.168.1.23", safariMac, "Safari · macOS · 192.168.1.23"},
		{"10.0.0.5", edgeWin, "Edge · Windows · 10.0.0.5"},
		{"fe80::1", firefoxLin, "Firefox · Linux"},
		{"fe80::1", safariIOS, "Safari · iOS"},
		{"fe80::1", chromeAnd, "Chrome · Android"},
		{"192.168.1.9", "curl/8.7.1", "192.168.1.9"},
		{"fe80::1", "", "fe80::1"},
		{"fe80::1", "Mozilla/5.0 (Hacked; Approve me) evil", "fe80::1"},
	} {
		if got := requesterLabel(c.ip, c.ua); got != c.want {
			t.Errorf("requesterLabel(%q, %q) = %q, want %q", c.ip, c.ua, got, c.want)
		}
	}
}

func TestPromptTitleFitsScreen(t *testing.T) {
	long := "Chrome · macOS · fd00:1234:5678:9abc:def0:1234:5678:9abc"
	var small font.Face
	for _, lang := range []string{"en", "zh"} {
		f, err := loadFont(lang)
		if err != nil {
			t.Skip("font:", err)
		}
		small = face(f, 12)
		title := fitTitle(small, promptFor(lang).title, long, 320-16)
		if w := textWidth(small, title); w > 320-16 {
			t.Errorf("%s: title %q is %dpx wide", lang, title, w)
		}
	}
	if got := fitTitle(small, "Connect", "Chrome · macOS · 192.168.1.23", 1000); got != "Connect · Chrome · macOS · 192.168.1.23" {
		t.Errorf("short title changed: %q", got)
	}
}

func TestPromptWithQRFits(t *testing.T) {
	q := qrLoginURL("192.168.100.234", false, "abcdefghijklmnop")
	for _, lang := range []string{"en", "zh"} {
		f, err := loadFont(lang)
		if err != nil {
			t.Skip("font:", err)
		}
		for _, show := range []string{"", "4821"} {
			img := image.NewRGBA(image.Rect(0, 0, 320, 170))
			if !drawPromptWithQR(img, f, promptFor(lang), lang, "", 4, show, "Chrome · macOS · 192.168.1.23", q, "cardputerzero.local:8686") {
				t.Errorf("%s show=%q: the prompt with a QR code did not fit 320x170", lang, show)
			}
		}
	}
}
