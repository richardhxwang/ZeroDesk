# 隐私

**简体中文** | [English](PRIVACY.md)

ZeroDesk 没有账号，也不做任何跟踪统计。zerodesk.cc 上有两项可选服务：给设备分配 HTTPS 地址，以及用短码登录。本页列出这两项服务收到什么、保存什么、保存多久，哪些内容别人看得到，以及每一部分对应的代码位置，你可以自己核对。

## 留在你的设备和浏览器里的内容

- 文件、终端会话、App 数据，以及你在 ZeroDesk 里做的其他一切，都只在设备上。
- 设备证书的私钥在设备上生成，从不离开设备；服务只收到证书申请（CSR）。
- 设备的访问口令（`~/.config/zerodesk/token`）留在设备上，但以下几种由你自己选择的情况除外：
  - **1Password 连接器：** 设备会把自己的访问口令、名称和地址保存到你选定的 1Password 保险库里（[`agent/onepassword.go`](../agent/onepassword.go)）。
  - **zerodesk.cc 的「你的设备」：** 浏览器里的这份列表包含每台设备的地址和访问口令，以原样（未加密）保存在该浏览器的本地存储中，使用这个浏览器配置的人都能打开这些设备。只有通过账户密钥同步的那份副本是加密的（见下文）。
  - **已连接的设备：** 你把另一台设备连接到某个桌面后，这个桌面会把对方的访问口令保存在 `~/.config/zerodesk/peers.json` 中，只有它的账户能读取。

## zerodesk.cc 服务收到和保存的内容

**保存在磁盘上**（[`services/cert/store.go`](../services/cert/store.go)、[`vault.go`](../services/cert/vault.go)、[`passkey.go`](../services/cert/passkey.go)）：

| 数据 | 用途 | 保存多久 |
|---|---|---|
| 随机设备 ID，例如 `k3x9m2q7p4ab` | 作为设备的名字 | 直到设备被移除，或连续 180 天没有联系 |
| 设备密钥的 SHA-256 摘要。密钥由服务在注册时生成，只下发给设备一次，之后设备在每次请求中携带它 | 确认是同一台设备 | 同上 |
| 设备的 DNS 记录，即设备上报的地址：局域网地址、Tailscale 地址；开启端口转发时还包括路由器的公网地址 | 解析设备的名字 | 设备上报期间；随设备一并删除 |
| 最近一张证书的签发时间、到期时间、证书链本身及签发机构 | 续期限制；回复丢失时重新下发同一份证书链。证书本来就是公开的（见下文） | 被下一张证书替换；随设备一并删除 |
| 用账户密钥同步「你的设备」时：保险库 ID、访问值的 SHA-256 摘要和加密后的列表 | 在另一个浏览器里打开列表 | 直到你删除，或连续两年未使用 |
| 通行密钥：通行密钥的公钥和 ID、一个随机用户标识，以及用通行密钥包装（加密）后的账户密钥 | 用通行密钥打开列表 | 同保险库 |

**只保存在内存中**（[`codes.go`](../services/cert/codes.go)、[`relay.go`](../services/cert/relay.go)、[`ratelimit.go`](../services/cert/ratelimit.go)）：

- 登录码对应的 `lookup` 值和一段包含设备地址的密文：10 分钟内可用（认领钥匙最长 24 小时），被读取后、或过期后在下一次清扫时删除。服务重启会清空全部内容。
- 用二维码关联另一个浏览器时：一段密文，最长保存 10 分钟，被读取后删除。
- 请求的来源地址（`CF-Connecting-IP`）：作为频率限制的键，并用来判断设备能否为自己的公网地址建立记录。

**日志**（[`server.go`](../services/cert/server.go)）：每个请求记录请求方法、路由模板、状态码和耗时。DNS 更新、证书签发和清理出错时，日志会包含设备 ID，证书相关的错误还会包含涉及的名字。日志不记录地址、密钥和请求内容。

**随请求发送、不保存：** 设备的每个请求都在 `User-Agent` 中带有 ZeroDesk 的版本号。

设备询问「能否从互联网访问」时，服务会向设备的公网地址和 ZeroDesk 端口发起一次连接（[`probe.go`](../services/cert/probe.go)）。

zerodesk.cc 不加载任何第三方脚本、字体或图片，不设置 Cookie，页面的内容安全策略只允许加载 zerodesk.cc 自己的文件（[`page.go`](../services/cert/page.go)）。此外，策略允许页面访问 zerodesk.cc 下的设备名字，只用于检查设备的哪个地址能够连通；这些请求发往设备本身，不经过 zerodesk.cc，也不携带 Cookie 和来源信息。

## 用短码登录

1. 码由设备生成：设备屏幕或安装输出中的 8 位登录码；或者由你的浏览器生成、写在安装命令里的 16 位认领钥匙。
2. 设备用 PBKDF2（60 万轮）从码推导出三个值：查找值 `lookup`、加密密钥和登录凭证。设备用密钥加密自己的各个地址（家庭网络、Tailscale 等），把 `lookup` 和加密后的地址发给 zerodesk.cc。
3. 你的浏览器从码推导出同样的三个值，用 `lookup` 取回密文并在本地解密，再打开设备第一个能连通的地址，登录凭证和一次性状态值放在网址中 `#` 后面的部分，浏览器从不把这部分发给任何服务器。设备核对凭证后让浏览器登录。

这套机制能保护什么，以及它的限度：
- 按这套协议，服务收不到码和登录凭证，所以正常运行时既读不到加密的地址，也无法登录你的设备。
- 8 位登录码的随机性为 40 位。掌握服务数据的人可以离线拿候选码与 `lookup` 比对；PBKDF2 让每一次尝试都很慢，而且登录码只在 10 分钟内有效、只能用一次。认领钥匙的随机性为 80 位。
- 服务本来就从 DNS 记录知道设备的地址。
- 登录码输入在 zerodesk.cc 提供的页面里，推导由这个页面的脚本在你的浏览器中完成。相信服务不会读取登录码，也就包括相信它提供的脚本。自建签发服务器（见下文）可以把这份信任留在你自己手里。

设备和网站共用的测试数据在 [`services/cert/testdata`](../services/cert/testdata)，设备端实现在 [`agent/signincode.go`](../agent/signincode.go)。

## 别人能看到的内容

- **DNS 记录。** 设备的名字是公开的 DNS 记录，所以局域网地址会出现在公共 DNS 里，例如 `192-168-1-23.k3x9m2q7p4ab.zerodesk.cc` 指向 `192.168.1.23`。记录里只有地址和随机 ID。
- **证书透明度日志。** 证书机构会公开记录每一张证书。ZeroDesk 的证书只包含 `k3x9m2q7p4ab.zerodesk.cc` 和 `*.k3x9m2q7p4ab.zerodesk.cc`，不包含任何地址（[`names.go`](../services/cert/names.go) 中的 `parseCSR`）。
- **Cloudflare。** zerodesk.cc 和它的 DNS 由 Cloudflare 提供，访问 zerodesk.cc 的请求会经过 Cloudflare。你的浏览器和设备之间的通信不经过 zerodesk.cc，也不经过 Cloudflare，除非你自己设置了 Cloudflare Tunnel。

## 更换方式或不使用 zerodesk.cc

安装时用参数 `--https=…` 选择，或在 **设置 › 通用 › 安全地址** 里切换，也可以执行 `sudo zerodesk -https <方式>`：

| 方式 | 会联系哪里 |
|---|---|
| **关闭**（`--https=off`） | 设备不联系任何 ZeroDesk 服务，只会继续完成删除之前的名字（见下文）。 |
| **自有域名**（`--https=domain`） | 设备用你的 Cloudflare 令牌在你的域名下建立 DNS 记录，并自己向 Let's Encrypt 申请证书，不经过 zerodesk.cc。 |
| **自建签发服务器**（`--https=server`） | 设备使用你自己部署的签发服务器，代码在 [`services/cert`](../services/cert)。 |
| **ZeroDesk**（默认） | 即本页所述。 |

更换方式后，设备会从原来的服务或域名中删除自己的名字和 DNS 记录。删除完成之前，它把删除所需的信息（原来的设备密钥，或原域名的 Cloudflare 令牌）保存在 `~/.config/zerodesk/https/cleanup.json` 中，只有它的账户能读取，并在运行期间重试最长 7 天。`sudo zerodesk -https off` 会等待正在运行的服务完成，并说明哪些已删除、哪些还未删除（[`agent/https_cleanup.go`](../agent/https_cleanup.go)）。

zerodesk.cc 暂时不可用时，已经签发的证书在到期前照常有效（设备会在到期前 30 天续期），设备也照常可以通过 HTTP 访问。新设备在服务恢复之前改用 HTTP。

## 设备的其他对外请求

以下请求与 zerodesk.cc 无关：

- **App Store：** 从 GitHub 或商店的中国镜像读取官方 CardputerZero 商店的目录、图标、截图和安装包（和设备自带的商店一样，通过 ipinfo.io 查询所在国家来选择）。在 Linux 设备上，从 flathub.org 读取 Flathub 的目录。
- **钢琴：** 第一次使用钢琴时，从公开的采样库下载钢琴采样。
- **连接器**，只在你设置之后：1Password、Tailscale、路由器端口转发（UPnP 或 NAT-PMP）、Cloudflare Tunnel。
