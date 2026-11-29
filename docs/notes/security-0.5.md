# ZeroDesk 0.5: sign-in and security changes

[中文](#中文) | **English**

ZeroDesk 0.5 changes how browsers sign in. If you signed in before, connect again once.

## Why

Up to 0.4, every browser signed in with the same device access token, kept in a cookie:

- Signing out only removed the cookie from that browser. The device never forgot it, so a copied cookie kept working.
- Pairing was approved by pressing Enter on the CardputerZero, whoever had asked. Anyone on the same Wi-Fi could start a request, and one stray Enter gave them full access: Terminal, files, administrator actions.
- The device answered to any host name, so a web page on another site could reach it through your browser.

## What changed

- **Each browser has its own sign-in.** Settings › General › Signed-In Browsers lists them. Sign out one, or click **Sign Out All** to sign out every other browser at once: the browser you use stays signed in, and the access token is replaced.
- **Pairing asks for the code.** The browser shows four digits; type them on the CardputerZero keyboard and press OK. If you prefer, Settings › General › Confirm Connections › Press OK shows the same four digits on the device instead, to compare before pressing OK. Either way the device shows which browser and system is asking (e.g. Chrome · macOS), plus the address over IPv4. Next to the prompt is a QR code: scan it with a phone to sign that phone in. One request waits at a time, and repeated requests from one address are slowed down.
- **ZeroDesk answers only to its own names**: the device's address, `<name>.local`, and names you add in Settings › General › Names (for a reverse proxy or your own domain). Requests that change something must come from ZeroDesk's own pages.
- **Signing out closes what that browser had open**, such as Terminal windows and web apps.
- **Files that would run as a web page** (HTML, SVG, scripts) are downloaded instead of opened.
- **App Store**: a package without a checksum is not installed, and the checksum is checked again just before installing. Administrator rights are used only for the install step.
- **Zagent's page (`zagent.local`)** needs a ZeroDesk sign-in.

## What you need to do

Open ZeroDesk and connect again: type the code shown in the browser on the CardputerZero, then press OK. Or use the access token. Scripts that send the access token in the `X-ZeroDesk-Token` header keep working, until the token is replaced (**Sign Out All**); give them the new token from Settings › Devices then. Such a script can do what a signed-in browser can, except show the access token, open windows of connected devices, move a browser to the HTTPS address and add the device to zerodesk.cc's Your devices. Without a sign-in or the token, the device answers only its pages' files (the sign-in page among them), `/api/hello` (the kind of device, and whether it offers pairing), the sign-in requests and app windows whose address holds the capability ZeroDesk handed out for them.

Since 0.5, a device can have an HTTPS address that browsers trust, also on a local network: by default a name under zerodesk.cc, or under your own domain, or from your own issuing server (Settings › General › Secure Address; see [the README](../../README.md#install) and [docs/PRIVACY.md](../PRIVACY.md)). Three things are separate here:

- **What the device serves.** Once the device has its certificate, port 8686 answers both HTTPS and HTTP. With **Off** it has no certificate and answers HTTP only.
- **What this browser tab uses.** A mode being on does not mean the tab uses HTTPS. A browser signed in over HTTP moves to the HTTPS address with a one-time key once that address answers from this browser; if it does not (some routers block public names that point to local addresses), the tab stays on HTTP, and reloading the page checks again. Only an `https://` address in the address bar is encrypted.
- **A tunnel or proxy in between.** Behind Cloudflare Tunnel, or a reverse proxy that serves HTTPS, the browser's connection is encrypted up to Cloudflare or the proxy in every mode, **Off** included; Cloudflare or the proxy decrypts it and passes it on to the device.

A plain HTTP connection can be read by anyone on the network between the browser and the device: use it only on networks you trust.

---

## 中文

ZeroDesk 0.5 改变了浏览器的登录方式。之前登录过的浏览器需要重新连接一次。

### 为什么

0.4 及以前，所有浏览器都用同一个设备访问口令登录，保存在 cookie 里：

- 退出登录只删掉这个浏览器里的 cookie，设备本身并不知道，被复制走的 cookie 依然有效。
- 配对时，只要在 CardputerZero 上按回车就算同意，不管是谁发起的请求。同一个 Wi-Fi 里的任何人都能发起请求，一次误按回车就会让对方拿到全部权限：终端、文件、管理员操作。
- 设备对任何主机名都应答，其他网站的网页可以借你的浏览器访问它。

### 改了什么

- **每个浏览器单独登录。** 在「设置 › 通用 › 已登录的浏览器」里可以看到全部，可以单独退出，也可以点 **全部退出**，一次退出其他所有浏览器：你正在使用的浏览器保持登录，访问口令同时更换。
- **配对需要输入连接码。** 浏览器上显示 4 位数字，在 CardputerZero 的键盘上输入后按 OK。也可以在「设置 › 通用 › 连接确认方式」中改为「按 OK」：设备屏幕上显示同样的 4 位数字，核对一致后按 OK。两种方式下，设备屏幕都会显示发起请求的浏览器和系统（如 Chrome · macOS），用 IPv4 连接时还会显示地址。提示旁边还有一个二维码，用手机扫码即可直接登录这台手机。同一时间只处理一个请求，同一地址反复发起会被限速。
- **只应答 ZeroDesk 自己的名称**：设备的地址、`<名称>.local`，以及在「设置 › 通用 › 名称」里添加的名称（用于反向代理或自己的域名）。会改动设备的请求必须来自 ZeroDesk 自己的页面。
- **退出登录会关闭这个浏览器打开的内容**，例如终端窗口和网页应用。
- **会作为网页运行的文件**（HTML、SVG、脚本）改为下载，不在浏览器里直接打开。
- **App Store**：没有校验值的软件包不再安装；安装前会再校验一次。管理员权限只在安装那一步使用。
- **Zagent 的页面（`zagent.local`）** 需要先登录 ZeroDesk。

### 你需要做什么

打开 ZeroDesk 重新连接：把浏览器上显示的连接码输入 CardputerZero，再按 OK；也可以改用访问口令。用 `X-ZeroDesk-Token` 请求头发送访问口令的脚本不受影响，直到访问口令被更换（**全部退出**）；之后请从「设置 › 设备」取得新的访问口令交给它们。这样的脚本能做已登录浏览器能做的事，但不能显示访问口令、打开已连接设备的窗口、把浏览器转到 HTTPS 地址，也不能把设备添加到 zerodesk.cc 的「你的设备」。既未登录也没有访问口令时，设备只响应它的页面文件（包括登录页面）、`/api/hello`（设备类型以及是否提供配对）、登录请求，以及地址中带有 ZeroDesk 所发凭据的 App 窗口。

从 0.5 起，设备可以获得浏览器信任的 HTTPS 地址，局域网里也一样：默认是 zerodesk.cc 下的名字，也可以使用自有域名或自建签发服务器（设置 › 通用 › 安全地址；见 [README](../../README.zh-CN.md#安装) 和 [docs/PRIVACY.zh-CN.md](../PRIVACY.zh-CN.md)）。这里有三件不同的事：

- **设备提供什么。** 设备拿到证书后，8686 端口同时接受 HTTPS 和 HTTP。选择「关闭」时没有证书，只接受 HTTP。
- **这个浏览器标签页使用什么。** 开启了某种方式，并不等于标签页正在使用 HTTPS。通过 HTTP 登录的浏览器，要等 HTTPS 地址能从这个浏览器访问后，才会用一次性密钥转到该地址；无法访问时（有些路由器会拦截指向内网地址的公网域名），标签页继续使用 HTTP，刷新页面会再检查一次。只有地址栏里是 `https://` 地址时，连接才是加密的。
- **中间的隧道或代理。** 经由 Cloudflare Tunnel 或提供 HTTPS 的反向代理访问时，浏览器到 Cloudflare 或代理这一段在任何方式下都是加密的，包括「关闭」；Cloudflare 或代理解密后再转给设备。

普通 HTTP 连接可以被浏览器和设备之间网络上的任何人读到，请只在你信任的网络里使用。
