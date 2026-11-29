package main

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The SSH hint: the far end is a socket the listener takes (also IPv6
// loopback only), the near end is one explicit loopback address, and the
// URL opens exactly that address and port with the one-time path.
func TestSSHForwardFollowsTheListener(t *testing.T) {
	cases := []struct {
		sv        serving
		link      string
		arg, url  string
		wantLocal string
	}{
		{serving{Main: "[::1]:9000"}, "http://[::1]:9000/q/abc", "'127.0.0.1:9000:[::1]:9000'", "http://127.0.0.1:9000/q/abc", "9000"},
		{serving{Main: "127.0.0.1:8686"}, "http://127.0.0.1:8686/q/abc", "'127.0.0.1:8686:127.0.0.1:8686'", "http://127.0.0.1:8686/q/abc", "8686"},
		{serving{Main: ":8686"}, "http://203.0.113.9:8686/q/abc", "'127.0.0.1:8686:127.0.0.1:8686'", "http://127.0.0.1:8686/q/abc", "8686"},
		// bound to one address only
		{serving{Main: "203.0.113.9:9000"}, "http://203.0.113.9:9000/q/abc", "'127.0.0.1:9000:203.0.113.9:9000'", "http://127.0.0.1:9000/q/abc", "9000"},
		{serving{Main: "[2001:db8::5]:80"}, "http://[2001:db8::5]/q/abc", "'127.0.0.1:8686:[2001:db8::5]:80'", "http://127.0.0.1:8686/q/abc", "8686"},
	}
	for _, c := range cases {
		h := sshForward(c.sv, c.link)
		if h.Arg != c.arg || h.URL != c.url {
			t.Errorf("%+v: %+v; want %q %q", c.sv, h, c.arg, c.url)
		}
		if h.Command != "ssh -o ExitOnForwardFailure=yes -o ClearAllForwardings=no -L "+c.arg {
			t.Errorf("%+v: command %q", c.sv, h.Command)
		}
		// the browser opens the address and port the tunnel binds
		spec := shellWord(t, "sh", h.Arg)
		u, err := url.Parse(h.URL)
		if err != nil {
			t.Fatal(err)
		}
		bind, rest, _ := strings.Cut(spec, ":")
		lport, _, _ := strings.Cut(rest, ":")
		if bind != "127.0.0.1" || u.Hostname() != bind || u.Port() != lport || lport != c.wantLocal {
			t.Errorf("%s binds %s:%s, the URL is %s", spec, bind, lport, h.URL)
		}
	}
}

// shellWord is what shell sh makes of word: exactly one argument, or
// the test fails.
func shellWord(t *testing.T, sh, word string) string {
	t.Helper()
	out, err := exec.Command(sh, "-c", `for a in `+word+`; do printf '<%s>' "$a"; done`).CombinedOutput()
	if err != nil {
		t.Fatalf("%s rejects %s: %v %s", sh, word, err, out)
	}
	s := string(out)
	if !strings.HasPrefix(s, "<") || !strings.HasSuffix(s, ">") || strings.Count(s, "<") != 1 {
		t.Fatalf("%s splits %s into %s", sh, word, s)
	}
	return s[1 : len(s)-1]
}

// The -L argument survives the shells people paste it into: zsh (the
// macOS default) treats an unquoted [::1] as a pattern and stops with
// "no matches found"; a POSIX shell keeps it as one word.
func TestSSHForwardArgumentIsQuoted(t *testing.T) {
	h := sshForward(serving{Main: "[::1]:9000"}, "http://[::1]:9000/q/abc")
	shells := []string{"sh"}
	if _, err := exec.LookPath("zsh"); err == nil {
		shells = append(shells, "zsh")
	} else {
		t.Log("zsh not installed: checked with sh only")
	}
	for _, sh := range shells {
		if got := shellWord(t, sh, h.Arg); got != "127.0.0.1:9000:[::1]:9000" {
			t.Errorf("%s: %s becomes %s", sh, h.Arg, got)
		}
	}
}

// A client configuration with ClearAllForwardings yes drops every -L, so
// ssh logs in without the tunnel and the link reaches whatever holds the
// port. The printed command still has its forward under such a
// configuration (ssh -G prints the configuration it would use).
func TestSSHCommandKeepsItsForwardUnderClearAllForwardings(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("ssh not installed")
	}
	cfg := filepath.Join(t.TempDir(), "ssh_config")
	if err := os.WriteFile(cfg, []byte("Host *\n  ClearAllForwardings yes\n  ExitOnForwardFailure no\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := sshForward(serving{Main: "[::1]:9000"}, "http://[::1]:9000/q/abc")
	// the printed command as a shell runs it, with -G and the configuration
	// file added before the server
	cmd := strings.Replace(h.Command, "ssh ", "ssh -G -F "+shellQuote(cfg)+" ", 1) + " box.example"
	out, err := exec.Command("sh", "-c", cmd).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v %s", cmd, err, out)
	}
	conf := strings.ToLower(string(out))
	if !strings.Contains(conf, "\nclearallforwardings no\n") || !strings.Contains(conf, "\nexitonforwardfailure yes\n") {
		t.Errorf("options not in force:\n%s", grepLines(conf, "forward"))
	}
	if !regexp.MustCompile(`(?m)^localforward \[?127\.0\.0\.1\]?:9000 \[::1\]:9000$`).MatchString(conf) {
		t.Errorf("no local forward:\n%s", grepLines(conf, "forward"))
	}
}

func grepLines(s, sub string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// What the CLI prints for a plain link that crosses the internet: one
// command (with ExitOnForwardFailure and ClearAllForwardings=no), one URL
// on the bound address with the live key, and, when the port is taken,
// to choose Log Out on the other device while its tunnel still runs
// (closing the tunnel leaves that device's session cookie for 127.0.0.1,
// which the link would carry here), then close it and run the same
// command again, closing every page opened through it; or a fresh
// profile when that device is gone. Never
// another local port: devices on 127.0.0.1 share cookies across ports.
func TestPrintedSSHHint(t *testing.T) {
	cases := []struct {
		main, arg, url string
	}{
		{"[::1]:9000", "'127.0.0.1:9000:[::1]:9000'", "http://127.0.0.1:9000/q/"},
		{"127.0.0.1:8686", "'127.0.0.1:8686:127.0.0.1:8686'", "http://127.0.0.1:8686/q/"},
		{"203.0.113.9:9000", "'127.0.0.1:9000:203.0.113.9:9000'", "http://127.0.0.1:9000/q/"},
	}
	for _, c := range cases {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
		if err := os.MkdirAll(configDir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := writeJSONFile(servingPath(), serving{PID: os.Getpid(), Main: c.main}); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		link, rc := printSigninLink(&out, cliTextFor("en"), false)
		if rc != 0 {
			t.Fatalf("%s: rc %d", c.main, rc)
		}
		key := link[strings.LastIndex(link, "/q/")+3:]
		text := out.String()
		want := "or on your computer run ssh -o ExitOnForwardFailure=yes -o ClearAllForwardings=no -L " + c.arg + " <server>, keep it running, and open " + c.url + key +
			". If ssh exits because the local port is in use, do not open that link. If the other device can still be reached: while its tunnel still runs, open its page, choose Log Out in the ZeroDesk menu and wait for its sign-in page; then close every page opened through that tunnel, close that tunnel and run this command again." +
			" If that device can no longer be reached: close every page opened through that tunnel, close the tunnel, run this command again and open this link in a browser profile that has never opened 127.0.0.1, or in a new private window after closing every private window already open.\n"
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q in\n%s", c.main, want, text)
		}
		if n := strings.Count(text, "ssh -o"); n != 1 {
			t.Errorf("%s: %d ssh commands:\n%s", c.main, n, text)
		}
		hint := text[strings.Index(text, "This link is not encrypted"):]
		if n := strings.Count(hint, "http://"); n != 1 {
			t.Errorf("%s: %d URLs in the hint:\n%s", c.main, n, hint)
		}
		if strings.Contains(text, "localhost") || strings.Contains(text, "another local port") {
			t.Errorf("%s:\n%s", c.main, text)
		}
	}
	// every language names the menu item as the desktop shows it, says
	// to sign out before closing the tunnel, and offers a private window
	quote := map[string][2]string{"en": {"Log Out", ""}, "zh": {"“", "”"}, "ja": {"「", "」"}}
	private := map[string]string{"en": "private window", "zh": "无痕窗口", "ja": "プライベートウィンドウ"}
	for _, lang := range []string{"en", "zh", "ja"} {
		tl := cliTextFor(lang)
		if strings.Count(tl.plainPublic, "%s") != 2 || strings.Contains(tl.plainPublic, "-L") {
			t.Errorf("%s hint: %s", lang, tl.plainPublic)
		}
		label := uiLabel(t, lang, "menu.logout")
		named := label
		if lang != "en" {
			named = quote[lang][0] + label + quote[lang][1]
		}
		logOut := strings.Index(tl.plainPublic, named)
		closeAt := strings.LastIndex(tl.plainPublic, map[string]string{"en": "close that tunnel", "zh": "关闭该隧道", "ja": "そのトンネルを閉じて"}[lang])
		if logOut < 0 || closeAt < logOut || !strings.Contains(tl.plainPublic, "ZeroDesk") || !strings.Contains(tl.plainPublic, private[lang]) {
			t.Errorf("%s hint (menu item %q): %s", lang, named, tl.plainPublic)
		}
		// both ways out close the pages opened through the old tunnel (an
		// open desktop keeps polling and would carry its cookie to this
		// device), and the unreachable case asks for a cookie-free profile
		pages := map[string]string{"en": "close every page opened through that tunnel", "zh": "关闭通过该隧道打开的所有页面", "ja": "そのトンネル経由で開いたページをすべて閉じ"}[lang]
		fresh := map[string]string{"en": "never opened 127.0.0.1", "zh": "从未打开过 127.0.0.1", "ja": "127.0.0.1 を一度も開いていない"}[lang]
		if n := strings.Count(tl.plainPublic, pages); n != 2 || !strings.Contains(tl.plainPublic, fresh) {
			t.Errorf("%s hint: %d mentions of %q, %q present=%v: %s", lang, n, pages, fresh, strings.Contains(tl.plainPublic, fresh), tl.plainPublic)
		}
	}
}

// uiLabel is the desktop's text for key in lang (ui/src/state/i18n).
func uiLabel(t *testing.T, lang, key string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "ui", "src", "state", "i18n", lang+".ts"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*'` + regexp.QuoteMeta(key) + `':\s*'([^']*)'`).FindSubmatch(b)
	if m == nil {
		t.Fatalf("%s: no %s", lang, key)
	}
	return string(m[1])
}
