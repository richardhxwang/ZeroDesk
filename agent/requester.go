package main

import (
	"net"
	"strings"
)

// requesterLabel names who is asking to pair, for the device-screen prompt:
// the browser and system (e.g. "Chrome · macOS"), plus the address when it
// is IPv4. A full IPv6 address does not fit on the 320px screen and tells
// people little, so it is shown only when the User-Agent names nothing.
// Only fixed names are taken from the User-Agent, never its text, so a
// request cannot put words of its own on the approval screen.
func requesterLabel(ip, ua string) string {
	var parts []string
	if b := browserName(ua); b != "" {
		parts = append(parts, b)
	}
	if o := systemName(ua); o != "" {
		parts = append(parts, o)
	}
	if v4 := net.ParseIP(ip).To4(); v4 != nil {
		parts = append(parts, v4.String())
	} else if len(parts) == 0 {
		parts = append(parts, ip)
	}
	return strings.Join(parts, " · ")
}

func browserName(ua string) string {
	switch {
	case strings.Contains(ua, "Edg/"), strings.Contains(ua, "EdgiOS/"), strings.Contains(ua, "EdgA/"):
		return "Edge"
	case strings.Contains(ua, "OPR/"), strings.Contains(ua, "OPiOS/"):
		return "Opera"
	case strings.Contains(ua, "Firefox/"), strings.Contains(ua, "FxiOS/"):
		return "Firefox"
	case strings.Contains(ua, "Chrome/"), strings.Contains(ua, "CriOS/"), strings.Contains(ua, "Chromium/"):
		return "Chrome"
	case strings.Contains(ua, "Safari/") && strings.Contains(ua, "Version/"):
		return "Safari"
	}
	return ""
}

func systemName(ua string) string {
	switch {
	case strings.Contains(ua, "iPhone"):
		return "iOS"
	case strings.Contains(ua, "iPad"):
		return "iPadOS"
	case strings.Contains(ua, "Android"):
		return "Android"
	case strings.Contains(ua, "CrOS"):
		return "ChromeOS"
	case strings.Contains(ua, "Windows"):
		return "Windows"
	case strings.Contains(ua, "Macintosh"), strings.Contains(ua, "Mac OS X"):
		return "macOS"
	case strings.Contains(ua, "Linux"):
		return "Linux"
	}
	return ""
}
