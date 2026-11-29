package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
// codes.json for the sign-in check, bound to the code service, identity
// and site it was made for (codeBinding).
func issueSigninCode(ctx context.Context, dir, source string, newSvc func(string) certService) (liveCode, error) {
	v := loadHTTPSView(dir, time.Now())
	b := viewBinding(v)
	if !v.Ready || !b.valid() || b != currentCodeBinding(dir) {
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
	lc := liveCode{Code: code, Proof: keys.Proof, Expires: time.Now().Add(codeLifetime - 15*time.Second), Source: source, codeBinding: b}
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
	unchecked, unknown                                                      string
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
			plainPublic:  "此链接经互联网传输时未加密；请在自己的网络中使用，或在自己的电脑上运行 %s <服务器>，保持运行，然后打开 %s。若 ssh 提示本地端口已被占用并退出，请勿打开该链接。若还能访问另一台设备：趁它的隧道仍在运行，打开它的页面，在 ZeroDesk 菜单中选择“退出登录”，等出现登录页面后，关闭通过该隧道打开的所有页面，然后关闭该隧道，再重新运行此命令。若已无法访问那台设备：关闭通过该隧道打开的所有页面，关闭该隧道并重新运行此命令，然后在从未打开过 127.0.0.1 的浏览器配置文件中打开此链接，或先关闭所有已打开的无痕窗口，再在新的无痕窗口中打开。",
			applied:      "已切换安全地址方式。",
			notConfirmed: "正在运行的 ZeroDesk 服务未确认此更改（服务可能未运行），本命令已自行完成切换。",
			removed:      "已从 %s 删除本设备的名称和 DNS 记录。",
			notRemoved:   "暂时无法从 %s 删除本设备的名称和 DNS 记录（%s）。设置已保存，ZeroDesk 运行时将继续重试。",
			stopped:      "无法从 %s 删除本设备的名称和 DNS 记录（%s）。ZeroDesk 不再自动重试；再次运行此命令会重试一次。",
			superseded:   "在此期间已保存另一项安全地址更改，本次更改未获确认。请重新运行此命令。",
			failed:       "无法应用此更改：%s",
			unchecked:    "此更改已生效，但无法确认旧名称是否已删除：%s",
			unknown:      "无法确认设置已生效",
		}
	case "ja":
		return cliText{
			enterCode:    "パソコンのブラウザで %s を開き、サインインコード %s を入力してください",
			claimWait:    "インストールコマンドを作成した %s のタブが自動でサインインを完了します。",
			link:         "ワンタイムサインインリンクを開いてください（有効期限 10 分、1 回のみ）：%s",
			orLink:       "またはワンタイムサインインリンクを開いてください（有効期限 10 分、1 回のみ）：%s",
			portClosed:   "インターネットからポート %d に接続できません。プロバイダのファイアウォール（セキュリティグループ）で開放してください。",
			notReady:     "HTTPS はまだ準備中です。",
			plainPublic:  "このリンクはインターネット上で暗号化されません。自分のネットワークで使うか、自分のパソコンで %s <サーバー> を実行したままにして %s を開いてください。ssh がローカルポートを使用できずに終了した場合は、そのリンクを開かないでください。もう一方のデバイスにまだ接続できる場合は、そのトンネルが動いているうちにそのページを開き、ZeroDesk メニューで「ログアウト」を選んでサインインページが表示されるまで待ち、そのトンネル経由で開いたページをすべて閉じてから、そのトンネルを閉じてこのコマンドをもう一度実行してください。そのデバイスにもう接続できない場合は、そのトンネル経由で開いたページをすべて閉じ、トンネルを閉じてこのコマンドをもう一度実行し、127.0.0.1 を一度も開いていないブラウザプロファイルでこのリンクを開くか、開いているプライベートウィンドウをすべて閉じてから新しいプライベートウィンドウで開いてください。",
			applied:      "セキュアアドレスの方式を切り替えました。",
			notConfirmed: "実行中の ZeroDesk サービスから確認がありませんでした（停止している可能性があります）。このコマンドで切り替えを行いました。",
			removed:      "%s からこのデバイスの名前と DNS レコードを削除しました。",
			notRemoved:   "%s からこのデバイスの名前と DNS レコードをまだ削除できません（%s）。設定は保存済みで、ZeroDesk の実行中に再試行します。",
			stopped:      "%s からこのデバイスの名前と DNS レコードを削除できませんでした（%s）。ZeroDesk は自動では再試行しません。このコマンドをもう一度実行すると再試行します。",
			superseded:   "この間に別のセキュアアドレスの変更が保存されたため、今回の変更は確認されていません。コマンドをもう一度実行してください。",
			failed:       "変更を適用できませんでした：%s",
			unchecked:    "変更は有効になりましたが、古い名前が削除されたか確認できません：%s",
			unknown:      "設定が有効になったことを確認できません",
		}
	}
	return cliText{
		enterCode:    "Open %s and enter %s",
		claimWait:    "The %s tab that made the install command signs in by itself.",
		link:         "Open this one-time sign-in link (10 minutes, works once): %s",
		orLink:       "Or open this one-time sign-in link (10 minutes, works once): %s",
		portClosed:   "Port %d can't be reached from the internet. Open it in your provider's firewall (security group).",
		notReady:     "HTTPS is not ready yet.",
		plainPublic:  "This link is not encrypted over the internet; use it on your own network, or on your computer run %s <server>, keep it running, and open %s. If ssh exits because the local port is in use, do not open that link. If the other device can still be reached: while its tunnel still runs, open its page, choose Log Out in the ZeroDesk menu and wait for its sign-in page; then close every page opened through that tunnel, close that tunnel and run this command again. If that device can no longer be reached: close every page opened through that tunnel, close the tunnel, run this command again and open this link in a browser profile that has never opened 127.0.0.1, or in a new private window after closing every private window already open.",
		applied:      "The secure address mode is switched.",
		notConfirmed: "The running ZeroDesk service did not confirm the change (it may not be running); this command switched it itself.",
		removed:      "Removed this device's names and DNS records from %s.",
		notRemoved:   "This device's names and DNS records at %s could not be removed yet (%s). The setting is saved; ZeroDesk keeps trying while it runs.",
		stopped:      "This device's names and DNS records at %s could not be removed (%s). ZeroDesk no longer retries by itself; running this command again tries once more.",
		superseded:   "Another change of the secure address was saved meanwhile, so this one is not confirmed. Run the command again.",
		failed:       "The change could not be applied: %s",
		unchecked:    "The change is in force, but whether the old names are removed could not be checked: %s",
		unknown:      "the setting is not confirmed to be in force",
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
	link, code := printSigninLink(out, t, rc == 0)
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
func printSigninLink(out io.Writer, t cliText, afterCode bool) (string, int) {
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
		h := sshForward(cliServing(), link)
		fmt.Fprintf(out, t.plainPublic+"\n", h.Command, h.URL)
	}
	return link, 0
}

// sshHint is the SSH tunnel the CLI suggests for a plain link that would
// cross the internet: Command is the ssh command up to the server (the
// -L argument quoted for a POSIX shell or zsh, where an unquoted [::1] is
// a glob pattern), URL the address to open while it runs.
//
// There is one local port and one URL on purpose. Two devices reached at
// 127.0.0.1 on different ports share cookies (cookies do not keep ports
// apart), so a second port would hand one device's session cookie to the
// other. For the same reason, when the port is taken by another tunnel,
// closing it is not enough: the browser keeps that device's session cookie
// for 127.0.0.1 and would send it to this device with the link. The hint
// has the user choose Log Out there first (handleLogout revokes the
// session and clears the cookie) and close every page opened through that
// tunnel (an open desktop keeps polling and would send its cookie here),
// or, when that device cannot be reached any more, close those pages and
// open the link in a profile without cookies for 127.0.0.1 (a private
// window only after closing the private windows already open, which share
// one cookie jar).
type sshHint struct {
	Command, Arg, URL string
}

// sshOptions make the printed command fail rather than log in without
// the tunnel: ExitOnForwardFailure=yes when the local port is taken,
// ClearAllForwardings=no against a client configuration that drops every
// -L (ClearAllForwardings yes), which would otherwise log in without
// binding anything while the link goes to whatever holds the port.
const sshOptions = "-o ExitOnForwardFailure=yes -o ClearAllForwardings=no"

// sshLocalAddr is the one address the tunnel listens on, on the user's
// computer. Naming it in -L, and in the URL instead of "localhost", keeps
// the one-time key from going to another tunnel or service that holds the
// port on another loopback address; with ExitOnForwardFailure=yes, ssh
// exits instead of logging in without the tunnel when the port is taken
// on this address.
const sshLocalAddr = "127.0.0.1"

// sshForward is the tunnel that reaches the listener of sv from the
// user's computer through SSH, with the one-time path of link kept in the
// URL. The far end is a loopback address the listener takes (127.0.0.1,
// else ::1: a listener on [::1] only has nothing on 127.0.0.1), else the
// one address it is bound to. The local port is the listener's, or 8686
// for a port below 1024 (taking one needs root on the computer).
func sshForward(sv serving, link string) sshHint {
	target, port := "", ""
	for _, ip := range []string{"127.0.0.1", "::1"} {
		if p, ok := listensOn(sv.Main, ip); ok {
			target, port = ip, p
			break
		}
	}
	u, err := url.Parse(link)
	if err != nil {
		u = &url.URL{}
	}
	if target == "" {
		if h, p, err := net.SplitHostPort(sv.Main); err == nil && h != "" {
			target, port = h, p
		} else {
			target, port = u.Hostname(), u.Port()
		}
	}
	if port == "" {
		port = "80"
	}
	lp, err := strconv.Atoi(port)
	if err != nil || lp < 1024 {
		lp = 8686
	}
	remote := target
	if strings.Contains(target, ":") {
		remote = "[" + target + "]"
	}
	local := sshLocalAddr + ":" + strconv.Itoa(lp)
	arg := shellQuote(local + ":" + remote + ":" + port)
	return sshHint{Command: "ssh " + sshOptions + " -L " + arg, Arg: arg, URL: "http://" + local + u.EscapedPath()}
}

// shellQuote is s in single quotes for a POSIX shell or zsh.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// runSigninLink is `zerodesk -signin-link`.
func runSigninLink(out io.Writer) int {
	_, rc := printSigninLink(out, cliTextFor(cliLang()), false)
	return rc
}

// runHTTPSCommand is `zerodesk -https <mode> [-domain d -cloudflare-dns-token t|- -cert-server u]`:
// the same as Settings › General › Secure address. A token of "-" is read
// from standard input. The running service follows within 30 s. Its exit
// status is one of httpsExit* (cli_https.go).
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
		return httpsExitBadFlags
	}
	next, err = storeHTTPSSettings(dir, next, token)
	if err != nil {
		fmt.Fprintln(os.Stderr, "zerodesk:", err)
		return httpsExitNotStored
	}
	return applyFromCLI(out, dir, next, cliApplyWait, newHTTPSManager)
}

// cliApplyWait is how long `zerodesk -https` waits for the running service.
var cliApplyWait = 25 * time.Second

// cliApplyOutcome is what `zerodesk -https` found out about its change.
type cliApplyOutcome struct {
	Answered   bool // the running service answered (else the command applied it)
	Superseded bool // another change was saved after this one: nothing confirmed
	InForce    bool // the settings of this request are in force (httpsRequestInForce)
	Removed    []string
	Left       []cleanupView
	Error      string
	Code       int // the exit status: httpsExit*
}

// applyHTTPSChange asks the running service to apply the saved settings
// next (by their version) and waits for its answer; without one it applies
// them itself (newManager), the same way. Whether the request is in force
// is then read from the files (httpsRequestInForce), not taken from the
// answer alone: an answer can carry an error both when the change was not
// applied (the identity it leaves is still there) and when only the list
// of removals could not be read.
func applyHTTPSChange(dir string, next httpsSettings, wait time.Duration, newManager func(string) *httpsManager) cliApplyOutcome {
	ans, ok := askServiceToApply(dir, next.Version, wait)
	if !ok {
		m := newManager(dir)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		ans, _ = m.applyVersion(ctx, next.Version, nil)
		cancel()
	}
	o := cliApplyOutcome{Answered: ok, Superseded: ans.Version != next.Version, Removed: ans.Removed, Left: ans.Left, Error: ans.Error}
	if !o.Superseded {
		var why string
		o.InForce, why = httpsRequestInForce(dir, next.Version)
		if !o.InForce && why == "superseded" {
			o.Superseded = true
		}
	}
	o.Code = o.exitCode()
	return o
}

// applyFromCLI is applyHTTPSChange, printed; it returns the exit status
// (httpsExit*).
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
	case !o.InForce:
		e := o.Error
		if e == "" {
			e = t.unknown
		}
		fmt.Fprintf(out, t.failed+"\n", e)
	case o.Error != "":
		fmt.Fprintf(out, t.unchecked+"\n", o.Error)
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

// runClaim is `zerodesk -claim`: it stores the claim code read from r (one
// line) in https/claim.json. It is the supported way to arm a claim; the
// installer pipes the code to it (never on a command line) as the account
// ZeroDesk runs as. It writes under claim.lock, which the running service
// holds while it reads or consumes a claim, so a claim written during a
// sign-in with the one before is neither overwritten nor deleted by it.
// Exit status:
//
//	0  the claim is stored
//	1  it is not stored: claim.lock cannot be taken (the file is not
//	   written without it) or the file cannot be written
//	2  what was read is not a claim code (16 Crockford characters)
func runClaim(r io.Reader) int {
	return runClaimIn(httpsDir(), r, os.Stderr, time.Now())
}

func runClaimIn(dir string, r io.Reader, errOut io.Writer, now time.Time) int {
	b, _ := io.ReadAll(io.LimitReader(r, 256))
	err := writeClaim(dir, strings.TrimSpace(string(b)), now)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errNotAClaim):
		fmt.Fprintln(errOut, "zerodesk:", err)
		return 2
	}
	fmt.Fprintln(errOut, "zerodesk:", err)
	return 1
}
