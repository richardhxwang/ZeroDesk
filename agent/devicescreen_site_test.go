package main

import (
	"strings"
	"testing"
)

// The site where the code is entered is typed by hand: the small screen
// shows all of it (one line, two, or scrolling through more), never cut
// off, never another site's name. The text checked is the text drawn.
func TestSmallScreenShowsTheWholeSite(t *testing.T) {
	type drawn struct {
		s        string
		x, width int
	}
	var got []drawn
	prev := screenTextDrawn
	t.Cleanup(func() { screenTextDrawn = prev })
	screenTextDrawn = func(s string, x, _, width int) { got = append(got, drawn{s, x, width}) }
	qr := "https://192-0-2-10.abcdefghijkl.zerodesk.cc:8686/q/" + strings.Repeat("a", 32)
	for _, site := range []string{
		"zerodesk.cc",
		"cert.home.example:8443",
		"issuing-service.departments.example-corporation.internal:18443",
	} {
		covered := make([]bool, len(site))
		for tick := 0; tick < 40; tick++ {
			got = nil
			info := screenInfo{Running: true, Host: "x.local", Own: "x.local", Addrs: []string{"192.0.2.10"}, Link: "192.0.2.10", QR: qr, Code: "7K3M-Q2PX", Site: site, Lang: "en", Tick: tick}
			img, err := renderScreen(320, 170, info)
			if err != nil {
				t.Fatal(err)
			}
			// the QR code's white box; the text keeps 12 px from it
			columnEnd := 320
			for x := 0; x < 320; x++ {
				if c := img.RGBAAt(x, 85); c.R == 255 && c.G == 255 && c.B == 255 {
					columnEnd = x - 12
					break
				}
			}
			if columnEnd > 200 {
				t.Fatal("no QR code drawn")
			}
			for _, d := range got {
				if strings.Contains(d.s, "…") {
					t.Fatalf("%s: drawn cut off: %q", site, d.s)
				}
				line := strings.TrimSuffix(d.s, " ·")
				if len(line) < 2 || !strings.Contains(site, line) {
					continue
				}
				if d.x+d.width > columnEnd {
					t.Errorf("%s: %q runs into the code (%d > %d)", site, d.s, d.x+d.width, columnEnd)
				}
				for i := strings.Index(site, line); i >= 0 && i < len(site); {
					for k := 0; k < len(line); k++ {
						covered[i+k] = true
					}
					next := strings.Index(site[i+1:], line)
					if next < 0 {
						break
					}
					i += 1 + next
				}
			}
		}
		for i, c := range covered {
			if !c {
				t.Fatalf("%s: %q is never shown", site, site[i:])
			}
		}
	}
}
