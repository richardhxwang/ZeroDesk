package main

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"regexp"
	"strings"
)

// The two small pages zerodesk.cc (or the user's own issuing server) opens
// on a device. Both read their data from the URL fragment, clear it at
// once (history.replaceState), and hand it to this device only:
//   - /q/code#p=<proof>&s=<state>: code or claim sign-in (POST
//     /api/code-signin), then "Add to Your devices", on by default; the
//     one-time state goes back to the site in the #add= fragment, or, with
//     the switch off, in the #done= receipt (https_api.go), each with the
//     device's receipt for the proof it signed in with. The site the
//     page names is the one the device uses (site in the sign-in answer).
//   - /q/code#t=<token>: open the device from zerodesk.cc's vault (POST /api/login).
//   - /q/connect#c=<…>: "Connect them" (POST /api/link), then back to zerodesk.cc.

const qPageStyle = `:root{color-scheme:light dark;--bg:#f5f5f4;--card:#fff;--text:#1c1c1c;--muted:rgba(40,40,40,.62);--line:rgba(0,0,0,.1);--btn:#1c1c1c;--btn-text:#fafafa;--track:rgba(0,0,0,.16)}
@media (prefers-color-scheme:dark){:root{--bg:#161616;--card:#232323;--text:#efefef;--muted:rgba(239,239,239,.6);--line:rgba(255,255,255,.12);--btn:#efefef;--btn-text:#161616;--track:rgba(255,255,255,.22)}}
*{box-sizing:border-box}html,body{margin:0;height:100%}
body{display:flex;align-items:center;justify-content:center;padding:16px;background:var(--bg);color:var(--text);font:15px/1.45 -apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",system-ui,sans-serif}
main{width:100%;max-width:380px;background:var(--card);border:1px solid var(--line);border-radius:16px;padding:28px 24px}
section{display:flex;flex-direction:column;gap:16px}
h1{margin:0;font-size:19px;font-weight:600}p{margin:0;color:var(--muted)}
.row{display:flex;align-items:center;justify-content:space-between;gap:16px;padding:14px 0;border-top:1px solid var(--line);border-bottom:1px solid var(--line)}
.row p{font-size:13px;margin-top:2px}
.sw{position:relative;flex:none;width:38px;height:22px;border-radius:11px;background:var(--track);border:0;padding:0;transition:background .14s}
.sw::after{content:"";position:absolute;top:2px;left:2px;width:18px;height:18px;border-radius:50%;background:#fff;transition:transform .14s}
.sw[aria-checked=true]{background:var(--btn)}.sw[aria-checked=true]::after{transform:translateX(16px);background:var(--card)}
button.go,a.go{display:block;text-align:center;text-decoration:none;font:inherit;font-weight:600;padding:11px 16px;border-radius:10px;border:0;background:var(--btn);color:var(--btn-text);cursor:pointer}
[hidden]{display:none!important}`

// qPageText is the pages' text in en, zh and ja.
const qPageText = `var T={
en:{busy:"Signing in…",ok:"Signed in",add:"Add to Your devices",addNote:"{site} keeps this device's name, addresses and access token in this browser's storage, unencrypted. With an account key, which is kept in this browser too, this browser encrypts a copy before it is saved on {site}; the key itself is not sent there.",go:"Continue",bad:"This sign-in link has expired or was already used.",open:"Open ZeroDesk",linking:"Connecting devices…",linked:"Devices connected",linkBad:"These devices could not be connected."},
zh:{busy:"正在登录…",ok:"已登录",add:"添加到我的设备",addNote:"{site} 会将本设备的名称、地址和访问口令以未加密形式保存在本浏览器的存储中。创建账户密钥后（账户密钥同样保存在本浏览器中），本浏览器会先加密一份副本，再保存到 {site}；账户密钥本身不会发送到 {site}。",go:"继续",bad:"此登录链接已过期或已使用。",open:"打开 ZeroDesk",linking:"正在连接设备…",linked:"设备已连接",linkBad:"无法连接这些设备。"},
ja:{busy:"サインインしています…",ok:"サインインしました",add:"マイデバイスに追加",addNote:"{site} は、このデバイスの名前・アドレス・アクセストークンを暗号化せずにこのブラウザのストレージに保存します。アカウントキー（これもこのブラウザに保存されます）がある場合は、このブラウザがコピーを暗号化してから {site} に保存します。アカウントキー自体は {site} に送信されません。",go:"続ける",bad:"このサインインリンクは期限切れか、すでに使用されています。",open:"ZeroDesk を開く",linking:"デバイスを接続しています…",linked:"デバイスを接続しました",linkBad:"これらのデバイスを接続できませんでした。"}};
var L=(navigator.language||"en").toLowerCase(),t=T[L.slice(0,2)]||T.en;
document.documentElement.lang=L.slice(0,2);
document.querySelectorAll("[data-t]").forEach(function(e){e.textContent=t[e.getAttribute("data-t")]});
function $(i){return document.getElementById(i)}
function show(id){["s-busy","s-ok","s-bad"].forEach(function(x){$(x).hidden=x!==id})}
function fromCC(){try{sessionStorage.setItem("zd_from_cc","1")}catch(e){}}
function post(u,b){return fetch(u,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(b),credentials:"same-origin"})}`

const qCodeHTML = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="referrer" content="no-referrer"><title>ZeroDesk</title><style>` + qPageStyle + `</style></head><body><main>
<section id="s-busy"><h1 data-t="busy"></h1></section>
<section id="s-ok" hidden><h1 data-t="ok"></h1>
<div class="row" id="add-row" hidden><span><span data-t="add"></span><p id="add-note"></p></span><button class="sw" id="add" role="switch" aria-checked="true"></button></div>
<button class="go" id="go" data-t="go"></button></section>
<section id="s-bad" hidden><h1 data-t="bad"></h1><a class="go" href="/" data-t="open"></a></section>
</main><script>` + qPageText + `
var h=new URLSearchParams(location.hash.slice(1));history.replaceState(null,"",location.pathname);
var p=h.get("p"),tok=h.get("t"),st=h.get("s")||"";
$("add").onclick=function(){var a=$("add");a.setAttribute("aria-checked",a.getAttribute("aria-checked")==="true"?"false":"true")};
$("go").onclick=function(){
  if($("add-row").hidden){location.replace("/");return}
  post("/api/zerodesk-cc/add",{state:st,proof:p||"",save:$("add").getAttribute("aria-checked")==="true"}).then(function(r){return r.ok?r.json():Promise.reject()}).then(function(d){if(d.url)location.assign(d.url);else location.replace("/")},function(){location.replace("/")})};
if(tok){post("/api/login",{token:tok}).then(function(r){if(r.ok){fromCC();location.replace("/")}else show("s-bad")},function(){show("s-bad")})}
else if(p){post("/api/code-signin",{proof:p}).then(function(r){return r.ok?r.json():Promise.reject()}).then(function(d){fromCC();var site=String(d.site||"");$("add-note").textContent=t.addNote.split("{site}").join(site);$("add-row").hidden=!d.can_add||!site;show("s-ok")},function(){show("s-bad")})}
else show("s-bad");
</script></body></html>`

const qConnectHTML = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="referrer" content="no-referrer"><title>ZeroDesk</title><style>` + qPageStyle + `</style></head><body><main>
<section id="s-busy"><h1 data-t="linking"></h1></section>
<section id="s-ok" hidden><h1 data-t="linked"></h1><a class="go" href="/" data-t="open"></a></section>
<section id="s-bad" hidden><h1 data-t="linkBad"></h1><a class="go" href="/" data-t="open"></a></section>
</main><script>` + qPageText + `
var c=new URLSearchParams(location.hash.slice(1)).get("c");history.replaceState(null,"",location.pathname);
if(!c)show("s-bad");
else post("/api/link",{c:c}).then(function(r){return r.ok?r.json():Promise.reject()}).then(function(d){fromCC();if(d.return)location.replace(d.return);else show("s-ok")},function(){show("s-bad")});
</script></body></html>`

var inlineBlock = regexp.MustCompile(`(?s)<(script|style)>(.*?)</(?:script|style)>`)

// pageCSP allows exactly the page's own inline script and style (by hash)
// and same-origin requests.
func pageCSP(html string) string {
	var scripts, styles []string
	for _, m := range inlineBlock.FindAllStringSubmatch(html, -1) {
		sum := sha256.Sum256([]byte(m[2]))
		h := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if m[1] == "script" {
			scripts = append(scripts, h)
		} else {
			styles = append(styles, h)
		}
	}
	return "default-src 'none'; script-src " + strings.Join(scripts, " ") + "; style-src " + strings.Join(styles, " ") +
		"; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}

var (
	qCodeCSP    = pageCSP(qCodeHTML)
	qConnectCSP = pageCSP(qConnectHTML)
)

func serveQPage(w http.ResponseWriter, html, csp string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", csp)
	_, _ = w.Write([]byte(html))
}

func handleQCode(w http.ResponseWriter, r *http.Request)    { serveQPage(w, qCodeHTML, qCodeCSP) }
func handleQConnect(w http.ResponseWriter, r *http.Request) { serveQPage(w, qConnectHTML, qConnectCSP) }
