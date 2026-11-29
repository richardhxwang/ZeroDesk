package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// `zerodesk -signin-code [-wait 90s]`: the install's last line. Run as the
// user ZeroDesk runs as, after the service started. It waits for the
// secure address, makes a code, posts it and prints
// "Open zerodesk.cc and enter XXXX-XXXX". Without a code service (own
// domain) it prints a one-time sign-in link instead; when HTTPS is not
// ready in time it prints the plain alternatives.
//
// `zerodesk -claim <code>` stores a claim code from zerodesk.cc (the
// installer passes it on standard input, never on a command line).

var errHTTPSNotReady = errors.New("the secure address is not ready")

// issueSigninCode makes a code, posts {lookup, blob} and keeps it in
// codes.json for the sign-in check.
func issueSigninCode(ctx context.Context, dir, source string, newSvc func(string) certService) (liveCode, error) {
	v := loadHTTPSView(dir, time.Now())
	if !v.Ready || v.CodeService == "" {
		return liveCode{}, errHTTPSNotReady
	}
	code := randomCodeChars(codeLength)
	keys := deriveCode(code)
	blob, err := sealAddresses(keys.EncKey, v.URLs)
	if err != nil {
		return liveCode{}, err
	}
	if err := newSvc(v.CodeService).PostCode(ctx, keys.Lookup, blob); err != nil {
		return liveCode{}, err
	}
	lc := liveCode{Code: code, Proof: keys.Proof, Expires: time.Now().Add(codeLifetime - 15*time.Second), Source: source}
	return lc, addCode(dir, lc, time.Now())
}

// signinLink is a one-time link to the device itself: its HTTPS name when
// ready, else http://<address>:<port> on a socket the running service
// listens on. public is true for a plain-HTTP link that leaves the local
// networks (not encrypted over the internet).
func signinLink(dir string, now time.Time) (link string, public bool, err error) {
	key, err := newLinkKey(dir, now)
	if err != nil {
		return "", false, err
	}
	if v := loadHTTPSView(dir, now); v.Ready {
		return v.URL + "q/" + key, false, nil
	}
	base, public := plainLinkBase(cliServing(), reportAddrs(interfaceAddrs()))
	return base + "q/" + key, public, nil
}

// cliServing is where the running service listens, as it published it;
// the defaults when it published nothing (not running yet).
func cliServing() serving {
	if sv, ok := readServing(); ok {
		return sv
	}
	return serving{Main: mainListenAddr()}
}

// plainLinkBase: the first address ZeroDesk takes connections on, private
// IPv4 first, then Tailscale, public IPv4 and global IPv6; else this
// machine itself (127.0.0.1) when it listens there only; else the one
// address the listener is bound to (::1, say); else
// <hostname>.local. sv.Main is the listener's own address (port80.go), so
// the port is the real one also for -addr :0. public: the address is not
// on a local network.
func plainLinkBase(sv serving, addrs []netip.Addr) (string, bool) {
	for class := 0; class <= 3; class++ {
		for _, a := range addrs {
			if reportClass(a) != class {
				continue
			}
			port, ok := sv.linkPort(a.String())
			if !ok {
				continue
			}
			host := a.String()
			if a.Is6() {
				host = "[" + host + "]"
			}
			return "http://" + host + portSuffix(port) + "/", class >= 2
		}
	}
	if port, ok := sv.linkPort("127.0.0.1"); ok {
		// only this machine: the link works through ssh -L
		return "http://127.0.0.1" + portSuffix(port) + "/", true
	}
	if h, port, err := net.SplitHostPort(sv.Main); err == nil && h != "" {
		if a, err := netip.ParseAddr(h); err == nil && !a.IsUnspecified() {
			// bound to one address that is not reported: ::1 (only this
			// machine, through ssh -L), or a link-local or ULA address.
			// That address, nothing else answers.
			if port == "80" {
				port = ""
			}
			host := a.String()
			if a.Is6() {
				host = "[" + host + "]"
			}
			return "http://" + host + portSuffix(port) + "/", a.IsLoopback() || reportClass(a) >= 2
		}
	}
	host, _ := os.Hostname()
	return "http://" + strings.TrimSuffix(strings.ToLower(host), ".local") + ".local" + portSuffix(sv.mainPort()) + "/", false
}

func cliLang() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		v := strings.ToLower(os.Getenv(k))
		switch {
		case strings.HasPrefix(v, "zh"):
			return "zh"
		case strings.HasPrefix(v, "ja"):
			return "ja"
		case v != "":
			return "en"
		}
	}
	return "en"
}

type cliText struct {
	enterCode, claimWait, link, orLink, portClosed, notReady, plainPublic   string
	applied, notConfirmed, removed, notRemoved, stopped, superseded, failed string
}

func cliTextFor(lang string) cliText {
	switch lang {
	case "zh":
		return cliText{
			enterCode:    "在电脑浏览器中打开 %s，输入登录码 %s",
			claimWait:    "生成安装命令的 %s 页面将自动完成登录。",
			link:         "在电脑浏览器中打开一次性登录链接（10 分钟内有效，仅可使用一次）：%s",
			orLink:       "或在电脑浏览器中打开一次性登录链接（10 分钟内有效，仅可使用一次）：%s",
			portClosed:   "无法从互联网访问端口 %d。请在服务商的防火墙（安全组）中开放该端口。",
			notReady:     "HTTPS 尚未就绪。",
			plainPublic:  "此链接经互联网传输时未加密；请在自己的网络中使用，或通过 ssh -L %d:127.0.0.1:%d <服务器> 后打开 http://localhost:%d。",
			applied:      "已切换安全地址方式。",
			notConfirmed: "正在运行的 ZeroDesk 服务未确认此更改（服务可能未运行），本命令已自行完成切换。",
			removed:      "已从 %s 删除本设备的名称和 DNS 记录。",
			notRemoved:   "暂时无法从 %s 删除本设备的名称和 DNS 记录（%s）。设置已保存，ZeroDesk 运行时将继续重试。",
			stopped:      "无法从 %s 删除本设备的名称和 DNS 记录（%s）。ZeroDesk 不再自动重试；再次运行此命令会重试一次。",
			superseded:   "在此期间已保存另一项安全地址更改，本次更改未获确认。请重新运行此命令。",
			failed:       "无法应用此更改：%s",
		}
	case "ja":
		return cliText{
			enterCode:    "パソコンのブラウザで %s を開き、サインインコード %s を入力してください",
			claimWait:    "インストールコマンドを作成した %s のタブが自動でサインインを完了します。",
			link:         "ワンタイムサインインリンクを開いてください（有効期限 10 分、1 回のみ）：%s",
			orLink:       "またはワンタイムサインインリンクを開いてください（有効期限 10 分、1 回のみ）：%s",
			portClosed:   "インターネットからポート %d に接続できません。プロバイダのファイアウォール（セキュリティグループ）で開放してください。",
			notReady:     "HTTPS はまだ準備中です。",
			plainPublic:  "このリンクはインターネット上で暗号化されません。自分のネットワークで使うか、ssh -L %d:127.0.0.1:%d <サーバー> を実行して http://localhost:%d を開いてください。",
			applied:      "セキュアアドレスの方式を切り替えました。",
			notConfirmed: "実行中の ZeroDesk サービスから確認がありませんでした（停止している可能性があります）。このコマンドで切り替えを行いました。",
			removed:      "%s からこのデバイスの名前と DNS レコードを削除しました。",
			notRemoved:   "%s からこのデバイスの名前と DNS レコードをまだ削除できません（%s）。設定は保存済みで、ZeroDesk の実行中に再試行します。",
			stopped:      "%s からこのデバイスの名前と DNS レコードを削除できませんでした（%s）。ZeroDesk は自動では再試行しません。このコマンドをもう一度実行すると再試行します。",
			superseded:   "この間に別のセキュアアドレスの変更が保存されたため、今回の変更は確認されていません。コマンドをもう一度実行してください。",
			failed:       "変更を適用できませんでした：%s",
		}
	}
	return cliText{
		enterCode:    "Open %s and enter %s",
		claimWait:    "The %s tab that made the install command signs in by itself.",
		link:         "Open this one-time sign-in link (10 minutes, works once): %s",
		orLink:       "Or open this one-time sign-in link (10 minutes, works once): %s",
		portClosed:   "Port %d can't be reached from the internet. Open it in your provider's firewall (security group).",
		notReady:     "HTTPS is not ready yet.",
		plainPublic:  "This link is not encrypted over the internet; use it on your own network, or through ssh -L %d:127.0.0.1:%d <server> and http://localhost:%d.",
		applied:      "The secure address mode is switched.",
		notConfirmed: "The running ZeroDesk service did not confirm the change (it may not be running); this command switched it itself.",
		removed:      "Removed this device's names and DNS records from %s.",
		notRemoved:   "This device's names and DNS records at %s could not be removed yet (%s). The setting is saved; ZeroDesk keeps trying while it runs.",
		stopped:      "This device's names and DNS records at %s could not be removed (%s). ZeroDesk no longer retries by itself; running this command again tries once more.",
		superseded:   "Another change of the secure address was saved meanwhile, so this one is not confirmed. Run the command again.",
		failed:       "The change could not be applied: %s",
	}
}

// runSigninCode is `zerodesk -signin-code`: the code for zerodesk.cc when
// there is a code service, then always a one-time link to the device.
// Exit status 0 printed a code, 3 only the link (HTTPS off, own domain or
// not ready in time).
func runSigninCode(out io.Writer, wait time.Duration) int {
	return runSigninCodeMachine(out, wait, false)
}

// signinResult is what -machine adds after the human text (install.sh
// reprints it at the very end, see the contract's Device notes).
type signinResult struct {
	link, code, reachable, https string
}

func (r signinResult) write(out io.Writer) {
	fmt.Fprintf(out, "ZERODESK_SIGNIN_URL=%s\nZERODESK_CODE=%s\nZERODESK_REACHABLE=%s\nZERODESK_HTTPS=%s\n", r.link, r.code, r.reachable, r.https)
}

func runSigninCodeMachine(out io.Writer, wait time.Duration, machine bool) int {
	dir := httpsDir()
	t := cliTextFor(cliLang())
	deadline := time.Now().Add(wait)
	var v httpsView
	for {
		v = loadHTTPSView(dir, time.Now())
		// with a public name, also wait for the service's check of the
		// port, which runs again once the certificate is served
		settled := v.Ready && (v.Public == "" || v.Reachable != nil)
		if settled || v.Mode == httpsModeOff || v.Mode == httpsModeInvalid || !time.Now().Before(deadline) {
			break
		}
		time.Sleep(2 * time.Second)
	}
	port := v.Port
	if port == 0 {
		port = cliServing().port()
	}
	rc := 3
	res := signinResult{reachable: "unknown", https: "not_ready"}
	switch {
	case v.Mode == httpsModeOff:
		res.https = "off"
	case v.Ready:
		res.https = "ready"
	}
	if v.Ready && v.Reachable != nil {
		res.reachable = map[bool]string{true: "yes", false: "no"}[*v.Reachable]
	}
	if v.Ready && v.Reachable != nil && !*v.Reachable {
		fmt.Fprintf(out, t.portClosed+"\n", port)
	}
	if v.Ready && v.CodeService != "" {
		if _, err := os.Stat(claimPath(dir)); err == nil {
			fmt.Fprintf(out, t.claimWait+"\n", v.codeSite())
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		lc, err := issueSigninCode(ctx, dir, "cli", func(b string) certService { return newCertClient(b) })
		cancel()
		if err == nil {
			fmt.Fprintf(out, t.enterCode+"\n", v.codeSite(), formatCode(lc.Code))
			res.code = formatCode(lc.Code)
			rc = 0
		} else {
			fmt.Fprintf(os.Stderr, "zerodesk: sign-in code: %v\n", err)
		}
	} else if v.Mode == httpsModeInvalid {
		fmt.Fprintln(os.Stderr, "zerodesk:", loadHTTPSSettings(dir).Problem)
	} else if v.Mode != httpsModeOff && !v.Ready {
		fmt.Fprintln(out, t.notReady)
	}
	link, code := printSigninLink(out, t, port, rc == 0)
	res.link = link
	if machine {
		res.write(out)
	}
	if code != 0 {
		return code
	}
	return rc
}

// printSigninLink prints a fresh one-time link (and the warning for a
// plain-HTTP link to a public address).
func printSigninLink(out io.Writer, t cliText, port int, afterCode bool) (string, int) {
	link, public, err := signinLink(httpsDir(), time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, "zerodesk: sign-in link:", err)
		return "", 1
	}
	format := t.link
	if afterCode {
		format = t.orLink
	}
	fmt.Fprintf(out, format+"\n", link)
	if public {
		fmt.Fprintf(out, t.plainPublic+"\n", port, port, port)
	}
	return link, 0
}

// runSigninLink is `zerodesk -signin-link`.
func runSigninLink(out io.Writer) int {
	port := cliServing().port()
	if v := loadHTTPSView(httpsDir(), time.Now()); v.Port != 0 {
		port = v.Port
	}
	_, rc := printSigninLink(out, cliTextFor(cliLang()), port, false)
	return rc
}

// runHTTPSCommand is `zerodesk -https <mode> [-domain d -cloudflare-dns-token t|- -cert-server u]`:
// the same as Settings › General › Secure address. A token of "-" is read
// from standard input. The running service follows within 30 s.
func runHTTPSCommand(out io.Writer, in io.Reader, mode, domain, token, server string) int {
	if token == "-" {
		b, _ := io.ReadAll(io.LimitReader(in, 4096))
		token = strings.TrimSpace(string(b))
	}
	dir := httpsDir()
	cur := loadHTTPSSettings(dir)
	_, terr := os.Stat(filepath.Join(dir, "cloudflare-token"))
	next, err := normalizeHTTPSSettings(httpsSettings{Mode: mode, Domain: domain, Server: server}, cur, token, terr == nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "zerodesk:", err)
		return 2
	}
	next, err = storeHTTPSSettings(dir, next, token)
	if err != nil {
		fmt.Fprintln(os.Stderr, "zerodesk:", err)
		return 1
	}
	return applyFromCLI(out, dir, next, cliApplyWait, newHTTPSManager)
}

// cliApplyWait is how long `zerodesk -https` waits for the running service.
var cliApplyWait = 25 * time.Second

// cliApplyOutcome is what `zerodesk -https` found out about its change.
type cliApplyOutcome struct {
	Answered   bool // the running service answered (else the command applied it)
	Superseded bool // the answer is for another settings version: nothing confirmed
	Removed    []string
	Left       []cleanupView
	Error      string
	Code       int // 0: applied and nothing left to remove; 3 otherwise
}

// applyHTTPSChange asks the running service to apply the saved settings
// next (by their version) and waits for its answer; without one it applies
// them itself (newManager), the same way.
func applyHTTPSChange(dir string, next httpsSettings, wait time.Duration, newManager func(string) *httpsManager) cliApplyOutcome {
	ans, ok := askServiceToApply(dir, next.Version, wait)
	if !ok {
		m := newManager(dir)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		ans, _ = m.applyVersion(ctx, next.Version, nil)
		cancel()
	}
	o := cliApplyOutcome{Answered: ok, Superseded: ans.Version != next.Version, Removed: ans.Removed, Left: ans.Left, Error: ans.Error}
	if o.Superseded || o.Error != "" || len(o.Left) > 0 {
		o.Code = 3
	}
	return o
}

// applyFromCLI is applyHTTPSChange, printed. It returns 0 when the change
// is applied and nothing is left to remove, 3 otherwise (also when the
// removal of the old names could not be confirmed).
func applyFromCLI(out io.Writer, dir string, next httpsSettings, wait time.Duration, newManager func(string) *httpsManager) int {
	o := applyHTTPSChange(dir, next, wait, newManager)
	printApplyOutcome(out, cliTextFor(cliLang()), o)
	return o.Code
}

func printApplyOutcome(out io.Writer, t cliText, o cliApplyOutcome) {
	switch {
	case o.Superseded:
		fmt.Fprintln(out, t.superseded)
		return
	case o.Error != "":
		fmt.Fprintf(out, t.failed+"\n", o.Error)
	case o.Answered:
		fmt.Fprintln(out, t.applied)
	default:
		fmt.Fprintln(out, t.notConfirmed)
	}
	for _, w := range o.Removed {
		fmt.Fprintf(out, t.removed+"\n", w)
	}
	for _, l := range o.Left {
		format := t.notRemoved
		if l.Stopped {
			format = t.stopped
		}
		fmt.Fprintf(out, format+"\n", l.What, l.Error)
	}
}

func dedupe(list []string) []string {
	out := []string{}
	for _, s := range list {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// runClaim stores a claim code read from r (one line).
func runClaim(r io.Reader) int {
	b, _ := io.ReadAll(io.LimitReader(r, 256))
	if err := writeClaim(httpsDir(), strings.TrimSpace(string(b)), time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "zerodesk:", err)
		return 2
	}
	return 0
}
