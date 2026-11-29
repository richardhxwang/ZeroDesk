package main

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The SSH hint: the far end is a socket the listener takes (also IPv6
// loopback only), the near end is one explicit loopback address, and the
// URL opens exactly that address and port with the one-time path; a
// second local port is offered for when the first is taken.
func TestSSHForwardFollowsTheListener(t *testing.T) {
	cases := []struct {
		sv                       serving
		link                     string
		arg, url, altArg, altURL string
	}{
		{serving{Main: "[::1]:9000"}, "http://[::1]:9000/q/abc",
			"'127.0.0.1:9000:[::1]:9000'", "http://127.0.0.1:9000/q/abc", "'127.0.0.1:19000:[::1]:9000'", "http://127.0.0.1:19000/q/abc"},
		{serving{Main: "127.0.0.1:8686"}, "http://127.0.0.1:8686/q/abc",
			"'127.0.0.1:8686:127.0.0.1:8686'", "http://127.0.0.1:8686/q/abc", "'127.0.0.1:18686:127.0.0.1:8686'", "http://127.0.0.1:18686/q/abc"},
		{serving{Main: ":8686"}, "http://203.0.113.9:8686/q/abc",
			"'127.0.0.1:8686:127.0.0.1:8686'", "http://127.0.0.1:8686/q/abc", "'127.0.0.1:18686:127.0.0.1:8686'", "http://127.0.0.1:18686/q/abc"},
		// bound to one address only
		{serving{Main: "203.0.113.9:9000"}, "http://203.0.113.9:9000/q/abc",
			"'127.0.0.1:9000:203.0.113.9:9000'", "http://127.0.0.1:9000/q/abc", "'127.0.0.1:19000:203.0.113.9:9000'", "http://127.0.0.1:19000/q/abc"},
		{serving{Main: "[2001:db8::5]:80"}, "http://[2001:db8::5]/q/abc",
			"'127.0.0.1:8686:[2001:db8::5]:80'", "http://127.0.0.1:8686/q/abc", "'127.0.0.1:18686:[2001:db8::5]:80'", "http://127.0.0.1:18686/q/abc"},
		{serving{Main: "[::1]:60000"}, "http://[::1]:60000/q/abc",
			"'127.0.0.1:60000:[::1]:60000'", "http://127.0.0.1:60000/q/abc", "'127.0.0.1:50000:[::1]:60000'", "http://127.0.0.1:50000/q/abc"},
	}
	for _, c := range cases {
		h := sshForward(c.sv, c.link)
		if h.Arg != c.arg || h.URL != c.url || h.AltArg != c.altArg || h.AltURL != c.altURL {
			t.Errorf("%+v: %+v; want %q %q %q %q", c.sv, h, c.arg, c.url, c.altArg, c.altURL)
		}
		// the browser opens the address and port the tunnel binds
		for _, pair := range [][2]string{{h.Arg, h.URL}, {h.AltArg, h.AltURL}} {
			spec := shellWord(t, "sh", pair[0])
			u, err := url.Parse(pair[1])
			if err != nil {
				t.Fatal(err)
			}
			bind, port, _ := strings.Cut(spec, ":")
			lport, _, _ := strings.Cut(port, ":")
			if bind != "127.0.0.1" || u.Hostname() != bind || u.Port() != lport {
				t.Errorf("%s binds %s:%s, the URL is %s", spec, bind, lport, pair[1])
			}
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
		for _, arg := range []string{h.Arg, h.AltArg} {
			got := shellWord(t, sh, arg)
			if !strings.HasPrefix(got, "127.0.0.1:") || !strings.HasSuffix(got, ":[::1]:9000") {
				t.Errorf("%s: %s becomes %s", sh, arg, got)
			}
		}
	}
	if strings.ContainsAny(strings.Trim(h.Arg, "'"), "'") || !strings.HasPrefix(h.Arg, "'") || !strings.HasSuffix(h.Arg, "'") {
		t.Errorf("not one quoted word: %s", h.Arg)
	}
}

// What the CLI prints for a plain link that crosses the internet: the
// whole command with ExitOnForwardFailure, the URL on the bound address
// with the live key, and what to do when the port is taken.
func TestPrintedSSHHint(t *testing.T) {
	cases := []struct {
		main, arg, url, altArg, altURL string
	}{
		{"[::1]:9000", "'127.0.0.1:9000:[::1]:9000'", "http://127.0.0.1:9000/q/", "'127.0.0.1:19000:[::1]:9000'", "http://127.0.0.1:19000/q/"},
		{"127.0.0.1:8686", "'127.0.0.1:8686:127.0.0.1:8686'", "http://127.0.0.1:8686/q/", "'127.0.0.1:18686:127.0.0.1:8686'", "http://127.0.0.1:18686/q/"},
		{"203.0.113.9:9000", "'127.0.0.1:9000:203.0.113.9:9000'", "http://127.0.0.1:9000/q/", "'127.0.0.1:19000:203.0.113.9:9000'", "http://127.0.0.1:19000/q/"},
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
		for _, want := range []string{
			"run ssh -o ExitOnForwardFailure=yes -L " + c.arg + " <server>, keep it running, and open " + c.url + key + ".",
			"If ssh exits because the local port is in use, do not open that link; use another local port: ssh -o ExitOnForwardFailure=yes -L " + c.altArg + " <server>, then open " + c.altURL + key + ".",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing %q in\n%s", c.main, want, text)
			}
		}
		if strings.Contains(text, "localhost") {
			t.Errorf("%s: the hint opens localhost:\n%s", c.main, text)
		}
		for _, lang := range []string{"zh", "ja"} {
			tl := cliTextFor(lang)
			if strings.Count(tl.plainPublic, "%s") != 4 || !strings.Contains(tl.plainPublic, "ExitOnForwardFailure=yes") {
				t.Errorf("%s hint: %s", lang, tl.plainPublic)
			}
		}
	}
}
