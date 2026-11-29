# 隐私

**简体中文** | [English](PRIVACY.md)

ZeroDesk 没有账号，也不做任何跟踪统计。你的文件、终端、访问口令和证书私钥都只在你自己的设备和浏览器里。zerodesk.cc 上有两项可选服务：给设备分配 HTTPS 地址，以及用短码登录。这两项服务经手的只有随机生成的设备 ID 和加密后的数据。本页每一条说明都附有对应的代码位置，你可以自己核对。

## 不会离开你设备的内容

- 文件、终端会话、App 数据，以及你在 ZeroDesk 里做的其他一切。
- 设备的访问口令（`~/.config/zerodesk/token`）。
- 设备证书的私钥。私钥在设备上生成，服务只收到证书申请（CSR）。
- 完整的登录码和认领钥匙。服务只收到由它们推导出的查找值（`lookup`），无法从查找值还原出码本身。

## zerodesk.cc 能看到什么、保存多久

| 数据 | 用途 | 保存多久 | 代码 |
|---|---|---|---|
| 随机设备 ID，例如 `k3x9m2q7p4ab` | 作为设备的名字 | 直到设备被移除，或连续 180 天没有联系 | [`names.go`](../services/cert/names.go)、[`server.go`](../services/cert/server.go) |
| 设备密钥的 SHA-256 摘要（密钥本身只在设备上） | 确认是同一台设备 | 同上 | [`store.go`](../services/cert/store.go) |
| 设备上报的地址 | 生成它的 DNS 记录 | 只以当前 DNS 记录的形式存在 | [`server.go`](../services/cert/server.go) |
| 证书申请（CSR） | 向 Let's Encrypt 申请证书 | 不保存 | [`issuer.go`](../services/cert/issuer.go) |
| 登录码或认领钥匙推导出的 `lookup` 与一段密文 | 第一次登录 | 只在内存里，10 分钟（认领钥匙最长 24 小时），第一次读取后即删除 | [`codes.go`](../services/cert/codes.go) |
| 加密后的「你的设备」列表（可选） | 在另一个浏览器里打开设备列表 | 直到你删除，或连续两年未使用 | [`vault.go`](../services/cert/vault.go)、[`passkey.go`](../services/cert/passkey.go) |

此外，服务还会：
- 用请求的来源地址（`CF-Connecting-IP`）做频率限制，并据此判断是否为设备的公网地址建立记录；这个地址不保存；
- 设备询问「能否从互联网访问」时，向设备的公网地址和 ZeroDesk 端口发起一次连接（[`probe.go`](../services/cert/probe.go)）；
- 每个请求只记录请求方法、路由模板、状态码和耗时，不记录地址、密钥和请求内容（[`server.go`](../services/cert/server.go) 中的 `ServeHTTP`）。

zerodesk.cc 不加载任何第三方脚本、字体或图片，也不设置 Cookie。页面的内容安全策略只允许加载 zerodesk.cc 自己的文件（[`page.go`](../services/cert/page.go)）。

## 用短码登录的原理

1. 码由设备生成：设备屏幕上的 8 位登录码；或者由你的浏览器生成、写在安装命令里的 16 位认领钥匙。
2. 设备用 PBKDF2（60 万轮）从码推导出三个值：查找值 `lookup`、加密密钥和登录凭证。设备用密钥加密自己的地址，只把 `lookup` 和加密后的地址发给 zerodesk.cc。
3. 你的浏览器从你输入的码推导出同样的三个值，用 `lookup` 取回加密地址，在本地解密。
4. 浏览器打开设备的地址，登录凭证放在网址中 `#` 后面的部分。浏览器从不把这部分发给任何服务器。设备核对凭证后让浏览器登录。

服务始终拿不到码和登录凭证，所以既读不到设备的地址，也无法登录你的设备。设备和网站共用的测试数据在 [`services/cert/testdata`](../services/cert/testdata)，设备端实现在 [`agent/signincode.go`](../agent/signincode.go)。

## 别人能看到的内容

- **DNS 记录。** 设备的名字是公开的 DNS 记录，所以局域网地址会出现在公共 DNS 里，例如 `192-168-1-23.k3x9m2q7p4ab.zerodesk.cc` 指向 `192.168.1.23`。局域网设备要用 HTTPS，只能这样做。记录里只有地址和随机 ID，看不出你是谁。
- **证书透明度日志。** 证书机构会把每一张证书公开记录在日志里。ZeroDesk 的证书只包含 `k3x9m2q7p4ab.zerodesk.cc` 和 `*.k3x9m2q7p4ab.zerodesk.cc`，不包含任何地址（[`names.go`](../services/cert/names.go) 中的 `parseCSR`）。
- **Cloudflare。** zerodesk.cc 和它的 DNS 由 Cloudflare 提供，访问 zerodesk.cc 的请求会经过 Cloudflare 的网络。你的浏览器和设备之间的通信不经过 zerodesk.cc，也不经过 Cloudflare，除非你自己设置了 Cloudflare Tunnel。

## 不使用 zerodesk.cc

zerodesk.cc 是可选的。安装时用参数 `--https=…` 选择，或者装好后在 **设置 › 通用 › 安全地址** 里切换：

| 方式 | 会联系哪里 |
|---|---|
| **关闭**（`--https=off`） | 设备不联系任何 ZeroDesk 服务。使用 `http://zerodesk.local`、设备的 IP 地址，或 `sudo zerodesk -signin-link` 打印的一次性登录链接。 |
| **自有域名**（`--https=domain`） | 设备用你的 Cloudflare 令牌，在你的域名下建立 DNS 记录，并自己向 Let's Encrypt 申请证书，不经过 zerodesk.cc。 |
| **自建签发服务器**（`--https=server`） | 设备使用你自己部署的签发服务器，代码在 [`services/cert`](../services/cert)。 |
| **ZeroDesk**（默认） | 即本页所述。 |

zerodesk.cc 暂时不可用时，已经签发的证书在到期前照常有效（设备会在到期前 30 天续期），设备也照常可以通过 HTTP 访问。新设备在服务恢复之前改用 HTTP。

## 设备的其他对外请求

以下请求与 zerodesk.cc 无关：

- **App Store：** 从 GitHub 或商店的中国镜像读取官方 CardputerZero 商店的目录、图标、截图和安装包（和设备自带的商店一样，通过 ipinfo.io 查询所在国家来选择）。在 Linux 电脑上，从 flathub.org 读取 Flathub 的目录。
- **钢琴：** 第一次使用钢琴时，从公开的采样库下载钢琴采样。
- **连接器**，只在你设置之后：1Password、Tailscale、路由器端口转发（UPnP 或 NAT-PMP）、Cloudflare Tunnel。
