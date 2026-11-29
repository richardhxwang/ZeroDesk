# ZeroDesk

[English](README.md) | **简体中文**

<!-- #region intro -->

**在电脑或手机的浏览器里，给任何一台 Linux 电脑或服务器用上桌面。**

ZeroDesk 运行在 Linux 电脑、云服务器（VPS）和树莓派上，也运行在 M5Stack CardputerZero 上。电脑或手机打开浏览器就能使用：在同一个网络里直接打开，通过云服务器的公网地址打开，或在别处通过端口转发、Tailscale 或 Cloudflare Tunnel 打开；zerodesk.cc 为每台设备提供浏览器信任的 HTTPS 地址。在电脑上，它是一整套带窗口和程序坞的桌面；在手机上，它是一屏屏的 App 图标。你可以用访达管理设备上的文件，打开终端，打开设备上已安装的桌面 App 和它的 Linux 桌面，在 App Store 里安装 Flathub 的 App，听音乐、弹钢琴、录语音备忘录，修改设置。连接多台设备后，可以在同一个桌面上并排使用它们的窗口。在 CardputerZero 上，ZeroDesk 还会把它自己的商店、屏幕和硬件放进窗口，见 [CardputerZero](#cardputerzero)。打开它的电脑和手机上都不用安装任何东西；使用 Tailscale 时除外，它需要在两端都安装。

![Linux 服务器上的 ZeroDesk：访达里的个人文件夹、终端，然后是“应用”](docs/media/linux-hero.webp)

<!-- #endregion intro -->

## 目录

- [功能](#功能)
  - [桌面、程序坞和外观](#桌面程序坞和外观) · [访达](#访达) · [终端](#终端) · [应用](#应用) · [Linux 桌面](#linux-桌面) · [App Store](#app-store) · [像在 Mac 上一样安装 App](#像在-mac-上一样安装-app) · [音乐](#音乐) · [钢琴](#钢琴) · [语音备忘录](#语音备忘录) · [设置](#设置) · [一个桌面，多台设备](#一个桌面多台设备) · [在手机上使用](#在手机上使用)
- [准备](#准备)
- [安装](#安装)
  - [为什么从 zerodesk.cc 开始](#为什么从-zerodeskcc-开始) · [通过 zerodesk.cc 添加设备](#通过-zerodeskcc-添加设备) · [不经过 zerodesk.cc 安装](#不经过-zerodeskcc-安装) · [装好以后更换方式](#装好以后更换方式)
- [在局域网里登录](#在局域网里登录)
- [连接另一台设备](#连接另一台设备)
- [连接器](#连接器)
- [CardputerZero](#cardputerzero)
  - [在 CardputerZero 上安装](#在-cardputerzero-上安装) · [商店版和 GitHub 版](#商店版和-github-版) · [在 CardputerZero 上登录](#在-cardputerzero-上登录) · [CardputerZero 商店](#cardputerzero-商店) · [窗口里的硬件](#窗口里的硬件) · [CardputerZero 的屏幕](#cardputerzero-的屏幕) · [启动器里的 App](#启动器里的-app) · [CardputerZero 上还有](#cardputerzero-上还有)
- [已测试的系统](#已测试的系统)
- [键盘快捷键](#键盘快捷键)
- [常见问题](#常见问题)
- [安全与隐私](#安全与隐私)
- [更新](#更新)
- [卸载](#卸载)
- [开发者](#开发者)
- [参与贡献](#参与贡献)
- [致谢](#致谢)
- [许可证](#许可证)

<!-- #region features -->

## 功能

本节介绍的功能在 Linux 设备和 CardputerZero 上都能使用。只有 CardputerZero 才有的内容见 [CardputerZero](#cardputerzero)。

### 桌面、程序坞和外观

窗口带有熟悉的红黄绿三个按钮，四边和四角都能拖动调整大小。程序坞的用法和 Mac 一样：最左边是访达，接着是固定在程序坞里的 App，然后是正在打开的 App，最右边是废纸篓。拖动图标可以调整位置；从“应用”或访达里拖一个 App 进来就会固定在程序坞里；把它拖出去（或右键选 **从程序坞中移除**）就会移除。鼠标经过时图标会放大，屏幕变小时图标也会跟着缩小。支持浅色、深色外观，也可以按时间自动切换，界面语言有中文和英文。

![程序坞、设置和切换到深色外观](docs/media/desktop.webp)

| 浅色 | 深色 |
|---|---|
| ![桌面，浅色](docs/media/desktop-light.jpg) | ![桌面，深色](docs/media/desktop-dark.jpg) |

### 访达

以运行 ZeroDesk 的账户浏览设备上的文件。把电脑上的文件拖进窗口就能上传，也可以下载、重命名、移到废纸篓，按空格键预览；设备支持安装 `.deb` 时，双击 `.deb` 安装包即可安装（见[像在 Mac 上一样安装 App](#像在-mac-上一样安装-app)）。

![Linux 个人文件夹里的访达：打开文件夹并预览文件](docs/media/linux-finder.webp)

### 终端

设备上的完整 shell，以运行 ZeroDesk 的账户运行，支持标签页和分屏、查找、可点击的链接、内嵌图片、从 shell 复制（OSC 52）。把文件拖到窗口上，会上传到 `~/Downloads` 并自动填入路径。

**设置 → 终端** 里可以选配色（随浅色、深色外观切换）、字体（包括显示 Powerline 提示符所需的 Nerd 字体，也可以用你电脑上装的任何字体），以及 Oh My Zsh、Powerlevel10k、Starship、fzf、zoxide 等 shell 扩展。这些都不随 ZeroDesk 打包：选中时才下载，并用 ZeroDesk 里固定的校验和核对。

![Linux 上的终端：运行 uname、ls 和 df](docs/media/linux-terminal.webp)

### 应用

设备上安装的 App，按类别排列，可以搜索。直接打字就能筛选，按回车键打开。在 Linux 电脑上，这里是它已安装的桌面 App（也就是它的应用程序菜单里的那些，包括从 App Store 安装的 Flathub App）；有图形会话时，App 在这台电脑的图形会话里打开。没有图形会话的服务器显示不了它们。在 CardputerZero 上，“应用”列出的是它启动器里的 App，见[启动器里的 App](#启动器里的-app)。

![Linux 电脑上的“应用”：已安装的桌面 App，并打开其中一个](docs/media/linux-apps.webp)

### Linux 桌面

在窗口里显示设备的图形化 Linux 桌面，用鼠标和键盘操作。在 Linux 电脑上，需要运行 ZeroDesk 的账户正在运行 wlroots Wayland 会话（labwc、sway、Wayfire……），并装好 `wayvnc` 和 `wlr-randr`；暂不支持 GNOME 和 KDE Plasma 会话。ZeroDesk 只在窗口打开期间启动 `wayvnc`，它只在设备本机（127.0.0.1）上监听，再经已登录的连接转给浏览器。

![Linux 桌面窗口：labwc 里运行着一个 App，并在键盘输入](docs/media/linux-desktop.webp)

### App Store

按 Mac App Store 的样子排列：发现、类别、搜索和更新（有更新时会显示角标），每个 App 都有自己的页面。在 Linux 电脑上，App Store 显示 [Flathub](https://flathub.org) 的 App，用 `flatpak` 为运行 ZeroDesk 的账户安装，不需要管理员权限；只有第一次用 **安装 Flatpak** 装 `flatpak` 本身时需要。装好的 App 可以更新和卸载，也会出现在 **应用** 里。第一个 App 可能要等一会儿：它还要下载共用的运行时，可能有几百 MB。安装在设备上进行：关掉窗口不会中断，再打开窗口时会继续显示进度。连接了几台设备时，在侧边栏顶部选一台设备，就能看到它的商店。在 CardputerZero 上，App Store 显示的是 CardputerZero 商店，见 [CardputerZero 商店](#cardputerzero-商店)。

![Flathub 的 App Store：发现、App 页面、获取、安装并打开](docs/media/linux-appstore.webp)

### 像在 Mac 上一样安装 App

把电脑上的 `.deb` 拖到 ZeroDesk 的任意位置，或者在访达里双击它，它会像磁盘映像一样打开：左边是 App，右边是“应用程序”。把 App 拖到“应用程序”上，输入密码，就连同依赖一起装好了。如果已经装有这个 App，只有在你确认后才会替换。用 dpkg 和 apt 安装 `.deb` 的 Linux 电脑（Debian、Ubuntu 及其衍生版）和 CardputerZero 都支持。

![把 .deb 拖进 ZeroDesk，再拖到“应用程序”](docs/media/install.webp)

### 音乐

播放设备 `~/Music` 文件夹里的歌曲：带搜索的资料库、带随机播放和重复播放的播放栏，拖进来就能添加歌曲。

![音乐](docs/media/music.webp)

### 钢琴

88 键钢琴，用的是真实三角钢琴的采样。可以用鼠标弹（在琴键上滑过就是刮奏），也可以用键盘弹；延音踏板和八度切换在工具栏里。

![钢琴](docs/media/piano.webp)

### 语音备忘录

用设备的麦克风录音：Linux 电脑的声卡，或 CardputerZero 自带的麦克风。设备有麦克风时才会出现语音备忘录。可以在波形上拖动定位、前后跳 15 秒、重命名和删除录音。在普通的 `http://` 地址上，浏览器会停用麦克风，见[为什么从 zerodesk.cc 开始](#为什么从-zerodeskcc-开始)。

![语音备忘录](docs/media/voicememos.webp)

### 设置

在 Linux 电脑上：网络、设备、连接器、通用（名称、已登录的浏览器、安全地址）、外观（浅色和深色、墙纸：自带图片（各有浅色和深色版）或自己的照片、语言）、终端，以及日期与时间。CardputerZero 还有几个与它的硬件有关的面板，见 [CardputerZero 上还有](#cardputerzero-上还有)。

![Linux 上的设置：通用 › 安全地址、网络和关于本机](docs/media/linux-settings.webp)

### 一个桌面，多台设备

在 **设置 → 设备** 里把你的 ZeroDesk 设备互相连接起来，例如两台 Linux 服务器，或一台 Linux 电脑和一台 CardputerZero，就能在同一个桌面上并排使用它们。所有设备一视同仁：**设置 → 设备** 和菜单栏的 **设备** 菜单都把每台设备并列出来，带上它的窗口（访达、终端、设置、关于本机……，以及设备具备的 Linux 桌面、App Store 和 CardputerZero 的屏幕）。有多台设备时，每个窗口的标题都带着所属设备的名字，程序坞里的图标也带着所属设备的小图标。如果你打开的那台设备没有某种窗口，例如没有 CardputerZero 的屏幕或没有 Linux 桌面，程序坞里对应的图标会打开已连接的、具备这种窗口的设备上的窗口。见[连接另一台设备](#连接另一台设备)。

![一个桌面上的两台 Linux 设备：各自的窗口和“设备”菜单](docs/media/linux-devices.webp)

### 在手机上使用

在手机上，ZeroDesk 是一个 iPhone 风格的主屏幕：一页页的 App 图标，一个显示设备名称、系统、地址和剩余空间的小组件（设备有电池和温度传感器时还显示电量和温度），底部的程序坞，打开 App 时全屏显示。在 HTTPS 地址上添加到主屏幕后，它就像一个全屏 App。在手机上登录时，打开设备给出的一次性登录链接，或在 zerodesk.cc 输入登录码（见[在局域网里登录](#在局域网里登录)）；CardputerZero 的屏幕上还会显示二维码，用手机相机扫一下即可。

![连接 CardputerZero 时手机上的 ZeroDesk：主屏幕、App Store 和指南针](docs/media/phone.webp)

<!-- #endregion features -->

<!-- #region install -->

## 准备

本文用两个词区分两类机器：

- **设备**：装有 ZeroDesk 的机器，例如云服务器（VPS）、家里的一台 Linux 电脑、树莓派或 CardputerZero。
- **电脑**：你用来打开 ZeroDesk 的那台机器，只需要浏览器，不用安装任何东西。手机也可以。

设备的要求：

- **Linux 设备：** 64 位 x86 或 ARM，使用 systemd 或 OpenRC 的发行版（Debian、Ubuntu、Fedora、openSUSE、Arch、Alpine 等）。不一定要有图形桌面。要在 **应用** 里打开设备上的桌面 App，设备需要有图形会话，以及 `gio` 或 `gtk-launch`；大多数装了桌面的系统已经自带，最小化安装的 Debian 或 Ubuntu 可以执行例如 `sudo apt install libglib2.0-bin` 来装上 `gio`。两者都没有时，打开 App 会提示设备没有桌面启动器。0.5.0 起支持 Linux 设备，目前是预发布版（0.5.0-beta）；哪些已经测试、哪些尚未测试，见[已测试的系统](#已测试的系统)。
- **CardputerZero：** 标准系统（带 APPLaunch 启动器的 Debian 13 镜像），见 [CardputerZero](#cardputerzero)。
- **网络：** 设备和电脑在同一个网络里；或者设备在别处时，使用云服务器的公网地址，或[连接器](#连接器)里的 Tailscale、端口转发或 Cloudflare Tunnel。

电脑上用较新版本的 Chrome、Edge、Safari 或 Firefox 均可。

## 安装

有两种方式：

- **通过 zerodesk.cc（推荐）：** 设备会得到一个浏览器信任的 HTTPS 地址，装好后浏览器自动登录。全程只需要一台电脑。
- **不经过 zerodesk.cc：** 设备不联系任何 ZeroDesk 服务，用局域网地址或你自己的域名访问。见[不经过 zerodesk.cc 安装](#不经过-zerodeskcc-安装)。

### 为什么从 zerodesk.cc 开始

zerodesk.cc 解决三个设备自己解决不了的问题：

1. **HTTPS。** 浏览器只信任挂在公共域名下、由公共证书机构签发的证书。局域网里的设备和刚装好的云服务器没有这样的域名，只能用 HTTP。使用 HTTP 时，同一网络里的人能截获你的访问口令，浏览器也会停用麦克风（语音备忘录要用）、剪贴板和「添加到主屏幕」。zerodesk.cc 给每台设备分配一个名字，例如 `192-168-1-23.k3x9m2q7p4ab.zerodesk.cc`，并替它申请证书。证书的私钥在设备上生成，只保存在设备上。
2. **第一次登录。** 刚装好的设备通常没有屏幕和键盘，你也不必知道它的地址或访问口令：zerodesk.cc 在你的浏览器里生成一条带认领钥匙的安装命令，设备装好后会主动报到，浏览器随即自动登录。
3. **一个入口。** 添加过的设备会出现在 zerodesk.cc 的「你的设备」里，下次点一下即可进入。

zerodesk.cc 没有账号，不收集个人信息。对每台设备，它保存随机 ID、设备密钥的摘要、设备的注册日期和最后联系日期、DNS 记录（也就是设备的地址）以及最近一张证书。用账户密钥同步「你的设备」时，它保存加密后的列表、访问值的摘要、列表的版本和最后使用日期；对每个通行密钥，保存其公钥及核验它所需的数据、用它包装的账户密钥和添加日期。它能看到什么、保存多久，以及如何自己核对，见 [docs/PRIVACY.zh-CN.md](docs/PRIVACY.zh-CN.md)。zerodesk.cc 暂时不可用时，已签发的证书照常有效，设备也照常可以通过 HTTP 访问。

### 通过 zerodesk.cc 添加设备

下面的步骤在电脑上进行。示例里的认领钥匙、登录码、设备 ID 和 IP 地址都只是示例，你看到的会是你自己的值。

#### Linux 设备或云服务器

![zerodesk.cc/add：选择 Linux / VPS，复制安装命令，以及“选项”](docs/media/linux-add.webp)

1. 在电脑的浏览器里打开 <https://zerodesk.cc/add>，选 **Linux / VPS**。
2. 页面显示一条安装命令，点 **复制**。命令形如：

   ```bash
   curl -fsSL https://zerodesk.cc/install | sudo sh -s -- --claim K7M2-Q9PX-4TB8-W3NA
   ```

   `--claim` 后面是这次添加用的认领钥匙（例如上面这串），由你的浏览器当场生成，只能让一个浏览器登录，不要分享给别人。这条命令只需粘贴一次。复制后页面显示 **正在等待你的设备**。**保持这个页面打开。** 从生成认领钥匙起，页面最多可以等待设备 24 小时；从安装程序把它保存到设备上起，设备在 24 小时内接受它。各项期限见 [docs/PRIVACY.zh-CN.md](docs/PRIVACY.zh-CN.md#用短码登录)。

   页面上的 **选项** 里可以顺便填上 Tailscale 身份验证密钥或 Cloudflare Tunnel 令牌（见[连接器](#连接器)）。页面把它们写进命令，不会发给 zerodesk.cc，也不会保存在浏览器的存储里。它们和认领钥匙一样，会留在你粘贴命令的那个终端的历史记录里；如何删除这一行，以及如何改为装好后在设备上填写，见[连接器](#连接器)。

3. 在电脑的终端里登录设备，例如：

   ```bash
   ssh root@203.0.113.10
   ```

   也可以使用云服务商网页控制台里的终端。粘贴刚才复制的命令，回车。设备上没有 `curl` 时（Kali、Alpine 等精简系统），先安装它：`sudo apt install -y curl`（Debian、Ubuntu、Kali）、`sudo dnf install -y curl`（Fedora、RHEL）、`sudo apk add curl`（Alpine）、`sudo pacman -S curl`（Arch）、`sudo zypper install curl`（openSUSE）。

4. 等 1 到 2 分钟（主要是等证书签发，通常 30 秒左右）。安装完成时终端的输出形如：

   ```text
   zerodesk: downloading https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/zerodesk-linux-amd64.tar.gz
   zerodesk: runs as 'alice' (change it in /etc/systemd/system/zerodesk.service.d/user.conf)
   zerodesk: stored for 'alice': claim
   zerodesk: running as 'alice'
   zerodesk: open http://zerodesk.local:8686 (if another ZeroDesk on this network has that name: http://my-server:8686); the access token is in /home/alice/.config/zerodesk/token
   生成安装命令的 zerodesk.cc 页面将自动完成登录。
   在电脑浏览器中打开 zerodesk.cc，输入登录码 5XEG-2FE0
   或在电脑浏览器中打开一次性登录链接（10 分钟内有效，仅可使用一次）：https://k3x9m2q7p4ab.zerodesk.cc:8686/q/…
   installed /usr/local/bin/zerodesk 0.5.0-beta; remove with: sudo /usr/local/lib/zerodesk/uninstall.sh
   ZERODESK_STATUS=ok
   ZERODESK_SIGNIN_URL=https://k3x9m2q7p4ab.zerodesk.cc:8686/q/…
   ZERODESK_CODE=5XEG-2FE0
   ZERODESK_REACHABLE=yes
   ZERODESK_ERROR=
   ```

   以 `zerodesk:` 开头的是安装过程的记录，始终是英文；其余提示按设备的系统语言显示。最后五行供脚本和 AI 助手读取。`ZERODESK_REACHABLE` 表示能否从互联网访问：云服务器上是 `yes` 或 `no`，家里和局域网里的设备是 `unknown`。

5. 回到浏览器：等待中的页面会自动打开这台设备的 ZeroDesk 桌面，并已登录。

**终端显示「无法从互联网访问端口 8686」**（`ZERODESK_REACHABLE=no`）：云服务商的防火墙（安全组）没有放行这个端口。到服务商控制台找到这台服务器的安全组，添加入站规则「TCP 8686」，然后在设备上执行 `sudo zerodesk -signin-link`，在浏览器里打开它打印的新链接。设备自己的防火墙（ufw、firewalld）由安装程序放行，不用另外处理。

**选择运行账户：** ZeroDesk 以执行 `sudo` 的那个账户运行，只能看到这个账户的文件和 App。以 root 登录时，安装程序会选用一个有登录会话的普通账户，或者编号最小的普通账户。在同一台设备上再次执行安装命令时，沿用它当前运行的账户。要指定账户，在命令末尾加上 `--user <账户名>`，例如 `--user alice`。

#### 树莓派

> 树莓派这条路径的打包和首次启动脚本已经完成，但还没有在真机上验证过。

1. 在 <https://zerodesk.cc/add> 选 **Raspberry Pi**，点 **下载 zerodesk.txt** 和 **下载 vendor-data**，得到两个文件。保持这个页面打开。
2. 在电脑上安装并打开 [Raspberry Pi Imager](https://www.raspberrypi.com/software/)：设备选你的树莓派型号；系统选 **Raspberry Pi OS Lite (64-bit)**；存储选你的存储卡。在 **操作系统自定义** 里填好 Wi-Fi 名称和密码，设置用户名和密码，然后写入。
3. 写完后把存储卡重新插回电脑，打开名为 `bootfs` 的分区，把 `zerodesk.txt` 和 `vendor-data` 两个文件复制进去，然后推出存储卡。
4. 把存储卡插进树莓派，接通电源。第一次开机时，树莓派会把 `zerodesk.txt` 里的值移到只有 root 能读取的文件夹并删除这个文件，然后联网，用上面同样的安装命令安装 ZeroDesk，再主动报到。通常需要 3 到 5 分钟。
5. 电脑上等待中的页面会自动打开树莓派的桌面，地址形如 `https://192-168-1-23.k3x9m2q7p4ab.zerodesk.cc:8686`。

树莓派启动后会寻找网络约 20 分钟。此后页面仍在等待时：确认 Wi-Fi 名称和密码填写无误，树莓派和电脑在同一个网络里。可以接上显示器，或用 `ssh <用户名>@<树莓派地址>` 登录，查看 `/var/log/zerodesk-firstboot.log`。树莓派联网后，在它上面执行 `sudo sh /var/lib/zerodesk-firstboot/zerodesk-firstboot.sh`。它只完成安装中剩下的部分（给了 Cloudflare Tunnel 令牌时，包括在装好之前继续安装 `cloudflared`，这一步不需要访问 GitHub），已经保存过的认领钥匙不会再保存第二次；之后等待中的页面如果没有自动打开桌面，请在树莓派上执行 `sudo zerodesk -signin-link`，打开它打印的链接。

#### CardputerZero 设备

在 <https://zerodesk.cc/add> 选 **CardputerZero**，页面会显示两步：从设备的商店安装 ZeroDesk，再输入它屏幕上的登录码。具体步骤见[在 CardputerZero 上安装](#在-cardputerzero-上安装)。

#### 让 AI 助手代为安装

如果你在电脑上使用 Claude Code、Codex 这类 AI 助手，可以让它通过 SSH 替你在 Linux 设备上安装：

1. 在 <https://zerodesk.cc/add> 选 **Linux / VPS**，在 **设备的 SSH 地址** 里填写设备的登录地址，例如 `root@203.0.113.10`。
2. 点 **复制给 AI 助手的提示**，把复制的内容原样发给 AI 助手。内容形如：

   ```text
   帮我在服务器 root@203.0.113.10 上安装 ZeroDesk。先运行 `curl -fsSL https://zerodesk.cc/install/agent.md`，严格按输出的内容操作。通过 SSH 登录那台服务器来安装，不要安装在你正在运行的这台电脑上。认领钥匙是 K7M2-Q9PX-4TB8-W3NA。完成后告诉我 ZERODESK_SIGNIN_URL，以及端口能否从互联网访问。
   ```

3. AI 助手会用 `curl` 读取 [安装说明](https://zerodesk.cc/install/agent.md)（仓库里的副本是 [docs/AGENT-SETUP.md](docs/AGENT-SETUP.md)），通过 SSH 在设备上执行安装，再把登录链接和端口检查结果告诉你。说明里规定了它不得打印或保存认领钥匙和令牌、不得关闭防火墙、不得重启设备。设备的 SSH 需要密码时，它会把安装命令交给你自己执行。

#### 以后怎么打开

在任何电脑上打开 <https://zerodesk.cc>，**你的设备** 里列出了添加过的设备，点 **打开** 即进入。

这份列表默认只保存在当前浏览器里。要在其他浏览器里使用，打开 **账户**：

- **创建账户密钥：** 页面显示一串账户密钥，只显示这一次，请存进密码管理器或打印出来。在另一个浏览器里选 **使用我的账户密钥**，输入它即可取回列表。
- **添加通行密钥：** 创建账户密钥后，可以再添加一个通行密钥（passkey），以后用指纹、面容或设备密码代替输入账户密钥。

这个浏览器把列表（每台设备的名称、地址和访问口令）以未加密形式保存在本地存储中；创建或输入账户密钥后，账户密钥也保存在这里。请只在你自己的浏览器配置里使用。同步到 zerodesk.cc 的副本在你的浏览器里加密后才上传，账户密钥本身从不发送，所以服务读不到列表的内容。页面在浏览器里保存的全部内容见 [docs/PRIVACY.zh-CN.md](docs/PRIVACY.zh-CN.md#zerodeskcc-页面保存在你浏览器里的内容)。

### 不经过 zerodesk.cc 安装

在 Linux 设备上，安装命令改为直接从 GitHub 下载：

```bash
curl -fsSL https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/install.sh | sudo sh -s -- <参数>
```

装好后，终端会打印一个一次性登录链接（10 分钟内有效，只能使用一次），在电脑的浏览器里打开即可登录，不用查找访问口令。

CardputerZero 从它的商店安装，或用 GitHub 版的安装包安装（见 [CardputerZero](#cardputerzero)）；装好后用[装好以后更换方式](#装好以后更换方式)里的命令更换方式。

#### 只用 HTTP

参数：`--https=off`。设备从此不联系任何 ZeroDesk 服务（之前有 HTTPS 地址的设备只会继续完成删除旧名字）。终端最后打印的内容形如：

```text
在电脑浏览器中打开一次性登录链接（10 分钟内有效，仅可使用一次）：http://192.168.1.50:8686/q/…
installed /usr/local/bin/zerodesk 0.5.0-beta; remove with: sudo /usr/local/lib/zerodesk/uninstall.sh
ZERODESK_STATUS=ok
ZERODESK_SIGNIN_URL=http://192.168.1.50:8686/q/…
ZERODESK_CODE=
ZERODESK_REACHABLE=unknown
ZERODESK_ERROR=
```

之后在同一个网络里打开 `http://zerodesk.local:8686` 或设备的 IP 地址，见[在局域网里登录](#在局域网里登录)。

这种方式下认领钥匙不起作用：用 `--claim` 给出的认领钥匙会保存在设备上，但设备从不发布它，等待它的 zerodesk.cc 页面会一直等待。请不要加 `--claim`，改用上面的链接登录。

适合局域网里的设备。云服务器用这种方式时，链接经过互联网时不加密，终端会提示经 ZeroDesk 监听的地址和端口建立 SSH 隧道，例如：先在电脑上执行 `ssh -o ExitOnForwardFailure=yes -o ClearAllForwardings=no -L '127.0.0.1:8686:127.0.0.1:8686' root@203.0.113.10`，保持它运行，再在浏览器里打开 `http://127.0.0.1:8686/q/…`（把链接里的地址部分换成 `127.0.0.1:8686`）。请复制终端打印的那条命令：其中写的是 ZeroDesk 实际监听的地址（例如只监听 `[::1]` 时就是它），引号可避免 zsh 误解析，端口小于 1024 时，电脑这一端使用 8686 端口。若 ssh 因本地端口已被占用而退出，请勿打开该链接：这个端口正被其他程序占用，通常是另一条隧道，浏览器也可能在当前或其他窗口里为这个地址保留着那台设备的登录状态。先查明是谁占用（例如 macOS 上执行 `lsof -nP -iTCP:8686 -sTCP:LISTEN`，Linux 上执行 `ss -ltnp 'sport = :8686'`）。如果是另一条隧道，关闭通过它打开的所有页面并关闭该隧道；否则在可以的情况下停止那个程序。然后重新运行这条命令，然后在从未打开过 `127.0.0.1` 的浏览器配置文件中打开链接，或先关闭所有已打开的无痕窗口，再在新的无痕窗口中打开。

#### 使用自有域名

适合在 Cloudflare 上托管了自己域名的人。设备自己向 Let's Encrypt 申请证书，自己在你的域名下建立 DNS 记录，全程不经过 zerodesk.cc。

1. 在 Cloudflare 控制台打开 **我的个人资料 → API 令牌 → 创建令牌**，使用模板 **编辑区域 DNS**，**区域资源** 只选你的域名（例如 `example.com`），创建后复制令牌。
2. 安装时加参数（域名和令牌换成你自己的）：

   ```bash
   … | sudo sh -s -- --https=domain --domain example.com --cloudflare-dns-token <你的令牌>
   ```

3. 终端最后打印的登录链接形如 `https://k3x9m2q7p4ab.example.com:8686/q/…`。

设备的每个地址都在 `k3x9m2q7p4ab.example.com` 下有一个名字，例如 `192-168-1-23.k3x9m2q7p4ab.example.com`。`k3x9m2q7p4ab.example.com` 本身指向设备的公网地址：设备自己的公网地址（例如公网 IPv6 地址），以及开启端口转发时路由器的公网地址。路由器转发的端口与 ZeroDesk 监听的端口不同时，它只指向设备自己的公网地址（如果有）。

令牌只保存在设备上（权限为 0600 的文件里），不会打印到终端或日志。

#### 使用自建签发服务器

适合想用自己的域名给很多台设备统一发证书的人：

1. 按 [services/cert/README.md](services/cert/README.md) 在你的服务器上部署签发服务，其中说明了 Cloudflare 令牌的权限和 systemd 配置。
2. 安装每台设备时加参数（地址换成你自己的）：

   ```bash
   … | sudo sh -s -- --https=server --cert-server https://cert.example.com
   ```

之后的流程和默认方式相同，名字和证书都来自你自己的服务。

#### 用安装包手动安装

在 **Releases** 页面下载对应发行版和处理器的安装包（大多数电脑选 `amd64`/`x86_64`，树莓派 4、5 和其他 ARM 板子选 `arm64`/`aarch64`），然后：

| 发行版 | 命令 |
|---|---|
| Debian、Ubuntu、Raspberry Pi OS | `sudo apt install ./zerodesk-linux_<版本>-<修订号>_<架构>.deb` |
| Fedora、RHEL、Rocky、Alma | `sudo dnf install ./zerodesk-linux-<版本>-<修订号>.<架构>.rpm` |
| openSUSE | `sudo zypper install --allow-unsigned-rpm ./zerodesk-linux-<版本>-<修订号>.<架构>.rpm` |
| Arch Linux | `sudo pacman -U ./zerodesk-linux-<版本>-<修订号>-<架构>.pkg.tar.zst` |
| Alpine | `sudo apk add --allow-untrusted ./zerodesk-linux_<版本>-r<修订号>_<架构>.apk` |
| 其他使用 systemd 或 OpenRC 的系统 | 解压 `zerodesk-linux-<版本>-<修订号>-linux-<架构>.tar.gz`，运行 `sudo ./install.sh` |

ZeroDesk 以执行 `sudo` 的那个账户运行，在 8686 端口启动服务，开机后也会自动启动。用安装包安装时默认使用 zerodesk.cc 的 HTTPS 地址；装好后执行 `sudo zerodesk -signin-code` 获取登录码或一次性登录链接，或用下一节的命令更换方式。在用安装命令装好的设备上再装安装包时，安装包会取代原来的安装，并沿用原来的运行账户设置。

### 装好以后更换方式

- **已经登录：** 在 **设置 › 通用 › 安全地址** 的 **证书** 里选择 ZeroDesk、自有域名、自建签发服务器或关闭。如果当前页面打开的是新方式不再提供的 HTTPS 地址，页面会转到设备的普通地址，并保持登录。该地址在互联网上时，卡片会先询问，提供 **打开** 按钮，因为那里的连接没有加密。设备无法确定这个浏览器能通过它的哪个其他地址访问时，卡片会在做任何更改之前先询问：**取消** 保持原方式不变；**仍然更改** 执行更改，之后页面会提示在同一网络中通过设备的本地地址打开。
- **无法登录时：** 在设备的终端里执行以下命令之一，30 秒内生效：

  ```bash
  sudo zerodesk -https off
  sudo zerodesk -https zerodesk
  sudo zerodesk -https domain -domain example.com -cloudflare-dns-token -   # 令牌从标准输入读取
  sudo zerodesk -https server -cert-server https://cert.example.com
  ```

  每条命令都会说明从原来的服务或域名删除了哪些内容。它的退出状态：0 表示该方式已生效且没有待删除的内容；3 表示该方式已生效，但删除旧名字尚未完成或未获确认（见[卸载](#卸载)）；4 表示该方式未生效，原因是之后又保存了其他更改，或应用失败（请再次执行该命令）；1 表示无法保存设置；2 表示参数有误。从「关闭」切换回 ZeroDesk 时，设备会得到一个新的名字，之前的地址和链接随之失效；证书通常在切换后 1 分钟内就绪。

- **需要新的登录链接或登录码：** `sudo zerodesk -signin-link` 打印一次性登录链接；`sudo zerodesk -signin-code` 打印 zerodesk.cc 的登录码，以及一次性登录链接。

CardputerZero 上的命令名是 `zerodesk-cp0`。

<!-- #endregion install -->

<!-- #region signin -->

## 在局域网里登录

不使用 zerodesk.cc 的登录码时，可以在同一个网络里直接登录。

最简单的方法是在设备的终端里执行 `sudo zerodesk -signin-link`，在电脑或手机的浏览器里打开它打印的链接。

也可以打开 `http://zerodesk.local:8686`，它会跳转到设备自己的地址（网络里另一台 ZeroDesk 已经在用这个名字，或者页面打不开时，改用 `http://<设备名或 IP 地址>:8686`），输入访问口令。访问口令在运行 ZeroDesk 的那个账户的 `~/.config/zerodesk/token` 里，在设备上以该账户执行：

```bash
cat ~/.config/zerodesk/token
```

Linux 设备没有自己的屏幕来确认验证码，所以不提供四位数验证码配对。CardputerZero 提供这种配对，还会显示可用手机扫描的二维码，见[在 CardputerZero 上登录](#在-cardputerzero-上登录)。

<!-- #endregion signin -->

<!-- #region connect -->

## 连接另一台设备

连接后，另一台设备的窗口会出现在当前桌面菜单栏的 **设备** 菜单里。是你正在用的这台设备去连接另一台，所以另一台只要能被这台设备访问到即可，不需要能被你的浏览器直接访问。

**在同一个网络里：** 打开 **设置 → 设备**，**本网络中的设备** 列出了网络里其他的 ZeroDesk。点 **连接**；需要时输入那台设备给出的登录码（在 Linux 设备上执行 `sudo zerodesk -signin-code` 得到的码，或 CardputerZero 屏幕上的码）。

**通过 zerodesk.cc：** 在 **你的设备** 里有两台以上设备时，点 **互相连接**。zerodesk.cc 只会建立能连通的方向：同一个网络里的设备双向连接；家里的设备可以连接云服务器，云服务器连不到家里的设备，除非两边都装了 Tailscale。

**手动输入：**

1. 在要添加的那台设备上打开 **设置 → 设备**，复制它的 **访问口令**（或者在那台设备上读取 `~/.config/zerodesk/token`）。
2. 在你正在用的桌面上打开 **设置 → 设备**（或菜单栏的 **设备 → 连接设备…**），输入那台设备的地址（例如 `192.168.1.50`、`my-server` 或 `cardputerzero.local`，也可以写成 `名称:端口`，默认端口 8686）和访问口令，点 **连接**。
3. 它的窗口就出现在 **设备** 菜单里了。在 设置 → 设备 里点一台设备会打开它的访达；用 ⋯ 按钮可以重命名或移除。

### 在另一个网络里

不在同一个局域网的设备（云服务器、别处的电脑）有四种连接方式：

- **Tailscale：** 两台设备都装好 Tailscale 并登录同一个账户（见[连接器](#tailscale)），然后输入对方的 Tailscale 地址（`100.x.y.z`）或 MagicDNS 名称。
- **HTTPS 地址：** 对方使用 zerodesk.cc 或自有域名的 HTTPS 地址，或者放在 Cloudflare Tunnel、反向代理后面时，输入它的 `https://` 地址。
- **SSH：** 把 **连接方式** 选成 **SSH**，输入 `user@host`（或 `user@host:2222`）。你正在用的这台设备会用它自己账户的 SSH 密钥和 `known_hosts` 建立一条到对方的 SSH 隧道，连接期间一直保持。它不会询问密码，也不接受未知的主机密钥，所以先在这台设备的终端里用 `ssh user@host` 连接一次。**ZeroDesk 端口** 是对方 ZeroDesk 监听的端口（8686）。**访问口令** 留空时会通过 SSH 读取：用对方运行 ZeroDesk 的账户登录，就不用手动复制任何内容。对方除了 SSH 之外不需要开放任何端口。
- **zerodesk.cc 的「互相连接」**，见上文。

不在局域网、Tailscale 或本机上的 `http://` 地址会被拒绝，因为访问口令会以明文经过互联网。

<!-- #endregion connect -->

<!-- #region connectors -->

## 连接器

**设置 → 连接器** 把 ZeroDesk 和它替你使用的服务连起来。安装软件时会要求输入设备账户的密码（就是你用 `sudo` 时输入的那个），设备允许免密码 `sudo` 时除外；软件包从厂商的官方软件源下载，签名密钥先与厂商公布的指纹核对。密钥和令牌保存在设备上权限为 0600 的文件里，不会写进日志或发到浏览器。ZeroDesk 把它们交给其他程序时，通过环境变量、标准输入或权限为 0600 的文件传递，不作为命令行参数。

**安装命令里的值。** 交给安装程序的认领钥匙、Tailscale 身份验证密钥、Cloudflare Tunnel 令牌或 Cloudflare DNS 令牌，都在你粘贴的那一条命令里。安装程序只读取一次，就把每个值移入运行 ZeroDesk 的账户下权限为 0600 的文件。但它无法从你粘贴命令的那个终端的历史记录中删除这条命令：粘贴到 SSH 会话或网页控制台时，记录在设备上；在电脑上执行时，记录在电脑上。在 bash 中删除这一行：`history | tail` 显示这一行的编号，`history -d <编号>` 删除它，`history -w` 保存更改；在 zsh 中，从 `~/.zsh_history` 里删除这一行。如果不想让密钥或令牌进入历史记录，就不要把它写进命令，装好后在设备上按下表的位置填写。

| 值 | 在哪里填写 | 设备保存在哪里 |
|---|---|---|
| 认领钥匙 | 由 <https://zerodesk.cc/add> 在你的浏览器里生成，写在安装命令里（`--claim`），树莓派则写在 `zerodesk.txt` 里 | `~/.config/zerodesk/https/claim.json`；有浏览器用它登录后即删除。从安装程序保存它起，设备在 24 小时内接受它；此后在设备下次读取它时删除（[详情](docs/PRIVACY.zh-CN.md#用短码登录)） |
| Cloudflare DNS 令牌（自有域名） | `--cloudflare-dns-token`；或 **设置 › 通用 › 安全地址** 中的 **自有域名**，填在 **Cloudflare 令牌** 一栏；或执行 `sudo zerodesk -https domain -domain example.com -cloudflare-dns-token -`，令牌从标准输入读取 | `~/.config/zerodesk/https/cloudflare-token`；令牌在该域名下用成功后，还与记录所写入区域的 ID 一起保存在 `~/.config/zerodesk/https/device.json` 里，以便换到其他域名后仍能删除设备的记录 |
| Cloudflare Tunnel 令牌 | `--cloudflare-tunnel-token`；zerodesk.cc/add 的 **选项**；或 **设置 → 连接器 → Cloudflare Tunnel** 的 **隧道令牌** 一栏 | `~/.config/zerodesk/connectors/cloudflare-tunnel.json` |
| Tailscale 身份验证密钥 | `--tailscale-authkey`；zerodesk.cc/add 的 **选项**；或 **设置 → 连接器 → Tailscale** 的 **身份验证密钥** 一栏 | 安装时提供的：`~/.config/zerodesk/connectors/tailscale.json`，设备加入后删除。在设置里粘贴的：只在登录时写入一个权限为 0600 的临时文件 |

树莓派下载的 `zerodesk.txt` 里也有这些值。树莓派会删除存储卡上的那一份，电脑下载文件夹里的那一份请自己删除。

### 1Password

ZeroDesk 把设备的访问口令存在 1Password 里，不用再去设备上查：

1. 在每台设备上打开 **设置 → 连接器**。如果没有 1Password CLI，点 **安装**（从 1Password 官方软件源安装：Debian、Ubuntu、Raspberry Pi OS、Fedora、RHEL、openSUSE；其他系统点 **下载** 打开 1Password 的下载页面）。
2. 粘贴一个 [1Password 服务账号](https://developer.1password.com/docs/service-accounts/) 令牌，点 **连接**，选一个该服务账号可以写入的保险库。
3. 设备会把自己的访问口令存进这个保险库，是一个名为 `ZeroDesk — <主机名>` 的登录项目，带 `zerodesk` 标签和一个按设备 ID 区分的标签（同名的两台设备不会互相覆盖），并保存设备能被访问的地址（HTTPS 地址，以及局域网的 IPv4 和 IPv6 地址）；地址变化时会自动更新。选 **全部退出** 后会把新口令存进去。
4. 在你正在用的桌面上，**设置 → 设备 → 1Password → 显示设备** 会列出保险库里的设备。点 **连接** 时由设备自己从 1Password 读取访问口令，口令不会到达浏览器。

登录页面也可以配合 1Password 浏览器扩展使用，由它从这个项目填入访问口令。

### Tailscale

让设备在任何网络里都能访问，不用开放端口。你的电脑也要安装 Tailscale，并登录同一个账户。

**安装时加入：** 在 Tailscale 管理控制台的 **Settings → Keys** 里点 **Generate auth key**，建议勾选一次性（不勾 Reusable）和预批准（Pre-approved），复制以 `tskey-` 开头的密钥。在 zerodesk.cc 添加设备时，把它填进 **选项 → Tailscale 身份验证密钥**；不经过 zerodesk.cc 时，在安装命令末尾加 `--tailscale-authkey <你的密钥>`。

**装好以后加入：** 在 **设置 → 连接器 → Tailscale** 里点 **安装**，输入设备账户的密码，然后任选一种：

- 点 **登录**，再点出现的 **登录链接**，在电脑的浏览器里登录 Tailscale。页面显示 **等待在浏览器中完成登录**，登录后自动更新；
- 在 **身份验证密钥** 里粘贴密钥，点 **登录**。

卡片里分两行显示 **账户**（是否已登录）和 **连接**（已连接、正在启动或已停止）；连接已停止时点 **连接** 即可恢复。连上后，卡片里还显示 Tailnet 名称、设备的 `100.x.y.z` 地址和 MagicDNS 名称，用这个地址就能从任何地方打开 ZeroDesk。使用 zerodesk.cc 的 HTTPS 地址时，这个地址也会得到一个 HTTPS 名字，例如 `https://100-64-1-2.k3x9m2q7p4ab.zerodesk.cc:8686`。

### 端口转发

让家里的设备可以直接从互联网访问。在 **设置 → 连接器 → 端口转发** 打开 **互联网访问**，ZeroDesk 会通过 UPnP 或 NAT-PMP 请求路由器把 8686 端口转发到这台设备，并定时续约；关闭开关或 ZeroDesk 退出时撤销转发。卡片显示路由器的公网地址和 **可访问性**。

- 路由器不支持 UPnP 或 NAT-PMP 时，卡片会给出手动设置的步骤：登录路由器管理页面，在「端口转发」或「虚拟服务器」里把 TCP 8686 转发到这台设备的局域网 IP。
- 显示「运营商级 NAT」时，你的网络和其他用户共用公网地址，端口转发无法让设备从互联网访问，请改用 Tailscale。

### Cloudflare Tunnel

用你自己在 Cloudflare 上的域名发布 ZeroDesk，不用开放任何端口。

1. 在 Cloudflare 控制台打开 **Zero Trust → Networks → Tunnels**，点 **Create a tunnel**，类型选 **Cloudflared**，起个名字，复制页面上安装命令里 `eyJ` 开头的那段令牌。
2. 在设备上：**设置 → 连接器 → Cloudflare Tunnel** 点 **安装**，在 **隧道令牌** 里粘贴令牌，点 **连接**。也可以在安装 ZeroDesk 时加 `--cloudflare-tunnel-token <你的令牌>`，或在 zerodesk.cc 的 **选项** 里填写。
3. 回到 Cloudflare 的这个隧道，在 **Published application routes**（旧版控制台叫 **Public Hostname**）里添加一个主机名（例如 `desk.example.com`），服务填卡片上 **服务** 一栏显示的地址（`http://localhost:8686`）。
4. 在卡片的 **公共主机名** 里填同一个主机名并保存，ZeroDesk 就会接受这个地址。之后打开 `https://desk.example.com` 即可。Cloudflare 以 HTTPS 提供这个地址，再经隧道转到设备上的 `http://localhost:8686`，与安全地址选择哪种方式无关。

<!-- #endregion connectors -->

<!-- #region cardputerzero -->

## CardputerZero

ZeroDesk for CP0 运行在使用标准系统（带 APPLaunch 启动器的 Debian 13 镜像）的 M5Stack CardputerZero 上。[功能](#功能)里介绍的内容在它上面都能使用。本节介绍它特有的内容：从它的商店安装、两个版本、在设备上登录、CardputerZero 商店、窗口里的硬件、它自己的屏幕和启动器里的 App。

![CardputerZero 上的 ZeroDesk：从程序坞和“应用”打开访达和钢琴](docs/media/hero.webp)

### 在 CardputerZero 上安装

1. 在 CardputerZero 上打开 **Store**，搜索 **ZeroDesk for CP0** 或分享码 **ZDCP**，安装后从启动器打开 **ZeroDesk**。
2. 屏幕上显示登录码，例如：

   ```text
   zerodesk.cc · 7K3M-Q2PX
   ```

3. 在电脑上打开 <https://zerodesk.cc>，点 **输入登录码**，输入屏幕上的 8 位登录码，短横线可以省略。浏览器随即进入 CardputerZero 的桌面。

登录码 10 分钟内有效，只能用一次，过期后屏幕会换一个新的。手边有手机的话，也可以直接扫屏幕上的二维码。

ZeroDesk 装好后立即启动，以后设备每次开机也会自动启动。没有人连接时，它大约占用 6 MB 内存。设备启动器里的 ZeroDesk 入口会显示它是否在运行，以及要打开的地址。

### 商店版和 GitHub 版

<a id="cardputerzero-的-github-版"></a>

ZeroDesk for CP0 有两个版本，用同一份源代码构建：

| | 商店版 | GitHub 版 |
|---|---|---|
| 获取方式 | CardputerZero 商店 | 本仓库的 **Releases** 页面 |
| 文件 | `zerodesk-cp0_<version>-<rev>_arm64.deb` | `zerodesk-cp0_<version>-<rev>+full_arm64.deb` |
| 本文介绍的所有 App 和功能 | ✓ | ✓ |
| 安装软件包、手动设置时间、ADB | 每次都要输入密码 | 要输入密码；如果设备允许免密码 `sudo`，则直接执行 |
| 打开启动器以管理员身份运行的设备 App（在 ZeroDesk 的“应用”里） | 请从设备的启动器打开 | `sudo` 免密码时可以打开 |

安装 GitHub 版：在 **Releases** 页面下载最新的 `zerodesk-cp0_<version>-<rev>+full_arm64.deb`，用 `scp` 或 U 盘复制到 CardputerZero 上，然后在它的终端里执行：

```bash
sudo apt install ./zerodesk-cp0_<version>-<rev>+full_arm64.deb
```

**从 0.2.8 及更早版本升级：** 安装包原来叫 `zerodesk`，现在改名为 `zerodesk-cp0`（商店里另有一个 App 用了 `zerodesk` 这个名字）。照常安装新包即可，它会接替旧版，并在几秒后自动卸掉旧包；你的设置、已登录的浏览器和 App 数据都会保留。如果页面断开连接，刷新一下就好。

### 在 CardputerZero 上登录

除了 zerodesk.cc 的登录码和[在局域网里登录](#在局域网里登录)里的命令（把 `zerodesk` 换成 `zerodesk-cp0`），CardputerZero 还可以在自己的屏幕上确认浏览器。

在手机上最快的方法：在设备的启动器里打开 **ZeroDesk**，用手机相机扫屏幕上的二维码。这个二维码只能用一次，每两分钟会换一个。

1. **打开地址。** 在电脑的浏览器里访问 **http://zerodesk.local**（CardputerZero 也在 80 端口提供服务）。同一个网络里有不止一台 ZeroDesk 时，只有其中一台用这个名字，其他的仍用自己的名字，比如 **http://cardputerzero.local**。页面会先跳转到设备自己的地址（例如 `http://192.168.1.23`），再开始登录，所以不会在 `zerodesk.local` 这个共用名字上登录。启动器里的 ZeroDesk 会显示这台设备用的是哪个地址。如果打不开，就改用设备的 IP 地址（启动器里的 **IP Panel** App 会显示）：`http://<IP 地址>`。
2. **看验证码。** 浏览器会显示一个四位数验证码。

   ![浏览器提示在设备上确认](docs/media/pair-browser.jpg)

3. **在设备上确认。** CardputerZero 会显示是哪个浏览器在请求连接。60 秒内在它的键盘上输入这四位数字，再按 **OK**。（如果你在 设置 → 通用 → 连接确认方式 里选了 **按 OK**，设备会显示同样的四位数字，核对后按 OK 即可。）按其他任何键都会拒绝。

   ![CardputerZero 屏幕上的确认提示](docs/media/pair-device.png)

4. **完成。** 桌面打开了。这个浏览器会一直保持登录，直到你退出登录（在菜单栏，或 设置 → 通用 → 退出登录）。

暂时没法用设备的键盘？选 **改用访问口令**，输入设备上 `~/.config/zerodesk/token` 里保存的访问口令（比如通过 SSH 执行 `cat ~/.config/zerodesk/token`）。

![用访问口令连接](docs/media/pair-token.jpg)

0.5 之前登录过？需要重新连接一次，变化见 [docs/notes/security-0.5.md](docs/notes/security-0.5.md)。

### CardputerZero 商店

在 CardputerZero 上，App Store 显示 CardputerZero 商店里的全部 App，按 Mac App Store 的样子排列：发现、类别、搜索和更新（有更新时会显示角标）。每个 App 都有自己的页面，展示截图、所需权限、大小和源代码链接。点 **获取**，设备会下载安装包，用商店提供的校验值核对，然后连同依赖一起装好；按钮会先变成进度环，再变成 **打开**。电脑和手机上都能用。在连接了 CardputerZero 的桌面上，在 App Store 侧边栏顶部选它即可。

![CardputerZero 上的 App Store：发现、App 页面、类别和更新](docs/media/appstore.webp)

### 窗口里的硬件

CardputerZero 的硬件 App 以原生窗口运行，带有真正的控件：摄像头、指南针、键盘指南、红外遥控、红外聊天，以及 LoRa、GPS、NFC 和 SubG Chat 扩展模块。它们直接和同一颗芯片通信，使用和原版 App 相同的无线格式和文件，所以 ZeroDesk 的窗口可以和使用设备自带 App 的人互相聊天。详见 [docs/HARDWARE-APPS.md](docs/HARDWARE-APPS.md)。

![窗口里的指南针和键盘指南](docs/media/hardware.webp)

### CardputerZero 的屏幕

**Cardputer** 窗口实时显示设备自己的屏幕，用起来和手机一样：在主屏幕上点一个 App 就能打开，点两侧的箭头翻页；滑动或滚动来移动；右键返回。屏幕黑着或锁着时点一下，就会点亮并解锁；不管在哪个 App 里（包括 CLI 和 Python），点 **主屏幕** 都能回到主屏幕。用电脑键盘打字，效果和设备自带的键盘一样；点一下就能调出设备键盘的屏幕版。选 **像素显示** 可以得到清晰、精确的像素格，选 **平滑显示** 则会放大画面铺满窗口。

![Cardputer 窗口和键盘输入](docs/media/cardputer.webp)

### 启动器里的 App

在 CardputerZero 上，**应用** 列出它启动器里的所有 App，按类别排列，可以搜索。在它上面安装的 App（从它的商店，或者用 `.deb` 文件）也会出现在这里：

- 自带 ZeroDesk 窗口的 App，会和内置 App 一样以普通窗口打开（下图中的 Level 是一个示例 App）。
- 其他 App 在电脑上以窗口形式运行，窗口里显示它的画面；可以用键盘、鼠标滚轮操作，App 支持的话也能用鼠标。如果想让它在设备上运行，选 **在 Zero 上打开**。

![CardputerZero 上的“应用”：类别和搜索](docs/media/launchpad.webp)

| 浅色 | 深色 |
|---|---|
| ![应用，浅色](docs/media/apps-light.jpg) | ![应用，深色](docs/media/apps-dark.jpg) |

![Level 和红外遥控在窗口里运行](docs/media/apps.webp)

### CardputerZero 上还有

- **设置** 里多了 Wi-Fi、电池、显示器（亮度和休眠）、声音和扩展接口（给扩展模块供电）；**通用** 里多了 ADB 调试、80 端口的网址、登录后打开 Cardputer 窗口、连接确认方式和重新启动。
- **Linux 桌面** 显示设备自己的图形桌面，标准镜像会自动启动它。
- **语音备忘录** 用它自带的麦克风录音。
- **网络：** ZeroDesk 还在 80 端口提供服务，所以 `http://zerodesk.local` 和 `http://cardputerzero.local` 不用写端口号。
- **命令** 的名字是 `zerodesk-cp0`，例如 `sudo zerodesk-cp0 -signin-code`。

<!-- #endregion cardputerzero -->

<!-- #region tested -->

## 已测试的系统

下表是在 x86-64（amd64）测试容器里的结果，测试内容包括安装、服务启动、开机自启、升级、卸载和登录接口应答。

| 系统 | 安装包 | 结果 |
|---|---|---|
| Debian 13 | `.deb` | 通过 |
| Ubuntu 22.04 | `.deb`，以及 `.tar.gz` 安装脚本 | 通过 |
| Fedora 45 | `.rpm`（dnf5） | 通过 |
| AlmaLinux 9 | `.rpm`（dnf4） | 通过 |
| openSUSE Tumbleweed | `.rpm`（zypper） | 通过 |
| Arch Linux | `.pkg.tar.zst`（pacman） | 通过 |
| Alpine 3.24（OpenRC） | `.apk`，以及 `.tar.gz` 安装脚本 | 通过 |
| Kali Rolling 2026.3 | `.deb` | 通过 |
| CardputerZero（arm64） | 商店 `.deb` | 0.4.3 真机通过，0.5.0 待真机验证 |

尚未验证：Debian 12 和 Ubuntu 24.04 的安装包（这两个系统只做过运行测试）；Rocky Linux、openSUSE Leap；树莓派等 arm64 电脑上的 Linux 安装包和首次启动流程；开启 SELinux 强制模式的系统；在真实路由器上的端口转发、真实的 Cloudflare Tunnel 连接和完整的 Tailscale 登录；有图形桌面时在电脑桌面上打开 App 和显示 Linux 桌面窗口。在未列出的系统上遇到问题，欢迎提 issue，并附上 `sudo journalctl -u zerodesk -n 100` 的输出。

<!-- #endregion tested -->

<!-- #region shortcuts -->

## 键盘快捷键

| 位置 | 按键 | 作用 |
|---|---|---|
| 应用 | 直接打字 | 搜索 |
| 应用 | 回车 / Esc | 打开第一个结果 / 关闭 |
| 访达 | ↑ ↓ | 选择 |
| 访达 | 回车 | 重命名 |
| 访达 | 空格 | 快速查看 |
| 访达 | ⌘⌫ 或 Delete | 移到废纸篓 |
| 访达 | ⌘↑ / ⌘↓ 或 ⌘O | 上一级文件夹 / 打开 |
| 音乐 | 空格 | 播放 / 暂停 |
| 音乐 | 回车 | 播放选中的歌曲 |
| 音乐 | ⌘← / ⌘→ | 上一首 / 下一首 |
| 音乐 | ⌘F | 搜索 |
| 音乐 | ⌘⌫ | 把选中的歌曲移到废纸篓 |
| 语音备忘录 | 空格 | 播放 / 暂停 |
| 语音备忘录 | 回车 / ⌘⌫ | 重命名 / 删除选中的录音 |
| 钢琴 | A S D F G H J K L ; ' | 白键（W E T Y U O P 是黑键） |
| 钢琴 | Z / X | 降低 / 升高一个八度 |
| 钢琴 | Tab | 延音踏板 |
| Cardputer 和 App 窗口（CardputerZero） | 任意键 | 发送到设备（⌘ 组合键仍由电脑处理） |
| Cardputer 和 App 窗口（CardputerZero） | 滚动 | 方向键，上下左右都可以 |
| 菜单、弹出面板 | Esc | 关闭 |

<!-- #endregion shortcuts -->

<!-- #region troubleshooting -->

## 常见问题

**zerodesk.cc 的页面一直显示「正在等待你的设备」。** 先看设备终端最后的 `ZERODESK_STATUS` 和 `ZERODESK_ERROR`。安装成功时，在设备上执行 `sudo zerodesk -signin-link`，用打印的链接直接登录；也可以执行 `sudo journalctl -u zerodesk -n 50` 查看错误。

**页面提示登录码无效。** 登录码 10 分钟内有效，只能用一次。Linux 设备上执行 `sudo zerodesk -signin-code` 获取新码；CardputerZero 的屏幕会自动换新码。

**能打开 `http://zerodesk.local`，HTTPS 地址却打不开。** 有些路由器会拦截「指向内网 IP 的公网域名」（DNS 重绑定保护）。这时 ZeroDesk 会继续使用 HTTP。可以在路由器设置里为 `zerodesk.cc` 关闭这项保护，或者继续使用 `http://zerodesk.local`。

**终端显示「无法从互联网访问端口 8686」。** 云服务商的防火墙（安全组）没有放行这个端口，见[Linux 设备或云服务器](#linux-设备或云服务器)。家里的设备想从外网访问，使用[端口转发](#端口转发)或 [Tailscale](#tailscale)。

**换了浏览器，「你的设备」列表是空的。** 在 zerodesk.cc 打开 **账户**，选 **使用通行密钥** 或 **使用我的账户密钥**。两样都没有设置过的话，在设备上执行 `sudo zerodesk -signin-code`，用登录码重新登录一次（设备本身不受影响）。

**打不开 `zerodesk.local` 或设备的名字。** 先确认电脑和设备在同一个网络里，然后改用 IP 地址。`zerodesk.local` 同一时间只属于网络里的一台 ZeroDesk：有两台时，它可能指向另一台，那台会要求你登录。设备自己的名字（例如 `my-server` 或 `cardputerzero.local`）和 IP 地址总是指向这台设备。有些网络和 VPN 会屏蔽设备名，IP 地址总是能用的。如果 IP 地址也打不开，请关掉电脑上的 VPN 再试。

**Linux 桌面窗口一直显示“正在启动”。** 设备需要运行图形桌面：在 Linux 电脑上，需要运行 ZeroDesk 的账户正在运行 wlroots Wayland 会话（labwc、sway、Wayfire……），并装好 `wayvnc` 和 `wlr-randr`；CardputerZero 的标准镜像会自动启动它的桌面。网络慢的时候可能要等几秒。

**在 Linux 设备上，“应用”里的 App 打不开。** 桌面 App 要在设备的图形会话里打开；没有图形会话的服务器显示不了它们。ZeroDesk 里的提示会说明是哪种情况。

**钢琴一开始听起来像简单的合成器。** 第一次使用时，设备会下载钢琴采样（约 6 MB），下载完之前用的是内置合成器。

**ZeroDesk 要我输入密码。** 安装软件包、手动设置时间、安装连接器都需要管理员权限，在 CardputerZero 上打开或关闭 ADB 也需要。输入设备账户的密码（就是你用 `sudo` 时输入的那个）；密码只用于这一次操作，不会保存。设备允许免密码 `sudo` 时，Linux 设备和 CardputerZero 的 GitHub 版不会询问；商店版每次都会询问。

**ZeroDesk 会改变设备本身的用法吗？** 不会。在 Linux 设备上，安装程序添加 `zerodesk` 服务，并在 ufw 或 firewalld 里放行 8686 端口（加 `--no-firewall` 时不放行）；系统的其他部分不变。在 CardputerZero 上，启动器和它的 App 照常使用。

**已连接的设备显示“无法连接”。** 你正在用的桌面连不上它：检查它是否开着、ZeroDesk 是否在运行，以及从连接它的那台设备上这个地址是否还能访问。如果有人在那台设备上选了 **全部退出**，它的访问口令已经换了：在 设置 → 设备 里把它移除，再用新的访问口令重新连接。

**在 CardputerZero 上：**

- **按了 OK 却没反应。** 确认请求只在 60 秒内有效。点 **重新连接**，趁设备屏幕上还显示验证码时再按 OK。
- **Cardputer 窗口模糊或太小。** 在窗口工具栏里选 **像素显示** 可以得到清晰的像素格，选 **平滑显示** 可以铺满窗口；把窗口拉大，画面也会跟着变大。
- **在 Cardputer 窗口里打字没反应。** 先点一下屏幕，屏幕周围出现一圈边框，就表示它在接收你的按键了。
- **有的 App 在设备上运行，没有出现在窗口里。** 启动器里的有些 App 需要只有设备本身才能提供的硬件权限；在“应用”里选中它，再选 **在 Zero 上打开**。

<!-- #endregion troubleshooting -->

<!-- #region security -->

## 安全与隐私

隐私的完整说明（服务能看到什么、保存多久、哪些内容是公开的、如何自己核对）见 [docs/PRIVACY.zh-CN.md](docs/PRIVACY.zh-CN.md)。

- **网络上开放了什么：** ZeroDesk 在 8686 端口提供服务，在 CardputerZero 上还在 80 端口提供服务。8686 端口接受 HTTP，设备有证书后也接受 HTTPS（见 **加密**）；80 端口只接受 HTTP。网络里没有其他 ZeroDesk 使用 `zerodesk.local` 时，它会通过 mDNS 公布这个名字，并以 `_zerodesk._tcp` 公布自己，供同一网络里的其他 ZeroDesk 发现（avahi 在运行时交给 avahi，否则自己用 5353 端口）；用 `-lan-name=` 启动可以关闭名字公布，用 `-lan-name=<名称>.local` 启动则公布另一个名字。在这类共用名字上不能登录：在那里打开的页面会先跳转到设备自己的地址。
- **哪些需要登录：** 未登录时，浏览器或脚本只能访问 ZeroDesk 页面的文件（包括登录页面）、`/api/hello`（说明设备类型以及是否提供配对）、登录请求本身（配对、访问口令、一次性链接和登录码，以及携带设备访问口令的 **互相连接**），以及 `/p/` 和 `/x/` 下的 App 窗口；这些窗口的地址中带有 ZeroDesk 在窗口打开时发出的凭据。其他一切都需要已登录的浏览器，或在 `X-ZeroDesk-Token` 请求头中发送设备访问口令的脚本。这样的脚本能做已登录浏览器能做的事，但不能显示访问口令、打开已连接设备的窗口、把浏览器转到 HTTPS 地址，也不能把设备添加到「你的设备」。在设置中选择 **全部退出**，会退出其他所有浏览器，保留你正在使用的这个；由脚本发出时，会退出所有浏览器。两种情况下都会更换访问口令。
- **怎么登录：** 只有在有人输入了设备的访问口令、输入了设备生成的登录码、打开了设备打印的一次性登录链接，或者在 CardputerZero 上按了 OK、扫了它屏幕上的一次性二维码之后，浏览器才能进入。之后浏览器会保存一个会话 Cookie，网页脚本读不到它，也不会发给其他网站。退出登录就会删除它；在设备的 HTTP 地址或 HTTPS 地址任一处退出，同一个浏览器在另一个地址也会随之退出。
- **加密：** 连接是否加密取决于三点。
  - **设备提供什么。** 使用 zerodesk.cc、自有域名或自建签发服务器时，证书就绪后 8686 端口接受 HTTPS，同时也接受 HTTP；证书私钥只在设备上。选择「关闭」时没有证书，只能使用 HTTP。
  - **这个浏览器标签页使用的地址。** 选好方式并不会让标签页自动改用 HTTPS。在 `http://` 地址登录的浏览器，要等 HTTPS 名字能从这个浏览器访问后，才会用一次性密钥转到该名字。一直无法访问时（有些路由器会拦截指向内网地址的公网域名），标签页继续使用 HTTP，刷新页面会再检查一次。看地址栏即可判断：只有 `https://` 地址是加密的。
  - **中间的隧道或代理。** 使用 Cloudflare Tunnel 或提供 HTTPS 的反向代理时，浏览器到 Cloudflare 或代理这一段是加密的，任何方式下都是如此，包括「关闭」。Cloudflare 或代理解密后再转给设备（Cloudflare Tunnel 经隧道转到 `http://localhost:8686`）。

  使用普通 HTTP 时，浏览器和设备之间网络上的任何人都能读到通信内容，请只在你信任的网络里使用。连接其他设备时，经过互联网的 `http://` 地址会被拒绝。
- **已连接的设备：** 你登录的那个桌面会保存所连接设备的访问口令（在 `~/.config/zerodesk/peers.json` 里，只有它的账户能读），并替你去访问这些设备；它从不把这些访问口令发给浏览器。（zerodesk.cc 的 **互相连接** 会从你浏览器里的列表把其他设备的访问口令交给每台设备。）登录了这个桌面的人都能使用已连接的设备，所以只连接你愿意让这个桌面的用户进入的设备。在某台设备上选 **全部退出** 会更换它的访问口令，用旧口令连接它的所有桌面都会断开。
- **连接器：** 1Password 服务账号令牌、Tailscale 身份验证密钥、Cloudflare 令牌保存在 `~/.config/zerodesk/` 下权限为 0600 的文件里，不会发到浏览器，交给其他程序时通过环境变量、标准输入或权限为 0600 的文件传递，不作为命令行参数。写在安装命令里的值会留在那个终端的历史记录中，直到你删除这一行，见[连接器](#连接器)。Tailscale 身份验证密钥在加入成功后即删除。登录了这台设备的人都能使用连接器能访问的内容，所以给 1Password 服务账号只开放 ZeroDesk 用的那个保险库。
- **权限：** ZeroDesk 以设备的普通账户运行，从不使用 root。需要管理员权限的操作每次都会要求输入密码，设备允许免密码 `sudo` 时除外（Linux 设备，或 CardputerZero 的 GitHub 版；商店版每次都会询问）；密码只用一次，不会保存。
- **带有自己窗口的 App** 运行在隔离的框架里：除了它们声明过的权限，它们读不到你的会话，也调用不了 ZeroDesk 的功能。

<!-- #endregion security -->

<!-- #region update -->

## 更新

下面每种更新方式都会保留你的设置、已登录的浏览器、已连接的设备和 App 数据。要查看设备运行的版本，打开 **关于本机**，或执行 `zerodesk -version`（CardputerZero 上为 `zerodesk-cp0 -version`）。

ZeroDesk 0.5.0 目前是预发布版（0.5.0-beta，只在 GitHub 上发布），也是第一个支持 Linux 设备的版本。

**用安装命令安装的 Linux 设备**（通过 zerodesk.cc 或从 GitHub 安装，以及用 `zerodesk.txt` 设置的树莓派）：在设备上再执行一次安装命令，不用加 `--claim` 或其他值：

```bash
curl -fsSL https://zerodesk.cc/install | sudo sh
```

`https://zerodesk.cc/install` 会跳转到当前版本的安装脚本，目前是 `https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/install.sh`；这个 GitHub 地址始终安装 0.5.0-beta。再次执行安装命令时：

- 替换程序和服务文件，沿用 ZeroDesk 当前运行的账户（用 `--user <账户名>` 可以更换）；
- 保留安全地址的方式和之前保存的所有内容，不用再写 `--https`、`--domain`、`--cert-server` 或各项令牌；写了的值会替换已保存的值；
- 不需要认领钥匙：已登录的浏览器保持登录；
- 正在运行的 ZeroDesk 会在安装完成后以新版本重新启动，终端打印新的一次性登录链接（以及登录码，和第一次安装时一样）和 `ZERODESK_*` 各行。原来已停止的 ZeroDesk 保持停止，命令最后显示 `ZERODESK_ERROR=service_failed`；加 `--start` 即可启动它。

如果 ZeroDesk 是用安装包安装的，这条命令会以 `ZERODESK_ERROR=package_installed` 停止，不做任何更改：请改为更新安装包。

**用安装包安装的 Linux 设备：** 在 **Releases** 页面下载新的安装包，用第一次安装时的命令安装：

| 发行版 | 命令 |
|---|---|
| Debian、Ubuntu、Raspberry Pi OS | `sudo apt install ./zerodesk-linux_<版本>-<修订号>_<架构>.deb` |
| Fedora、RHEL、Rocky、Alma | `sudo dnf install ./zerodesk-linux-<版本>-<修订号>.<架构>.rpm` |
| openSUSE | `sudo zypper install --allow-unsigned-rpm ./zerodesk-linux-<版本>-<修订号>.<架构>.rpm` |
| Arch Linux | `sudo pacman -U ./zerodesk-linux-<版本>-<修订号>-<架构>.pkg.tar.zst` |
| Alpine | `sudo apk add --allow-untrusted ./zerodesk-linux_<版本>-r<修订号>_<架构>.apk` |

安装包会保留运行账户和安全地址的方式，正在运行的 ZeroDesk 会在包管理器完成后以新版本重新启动。安装包不打印登录链接，需要时执行 `sudo zerodesk -signin-link`。

**CardputerZero 商店版：** 在 0.5.0 正式发布之前，CardputerZero 商店提供的是 0.4.3；0.5.0 的 beta 版不在商店里。商店里有比已安装版本更新的版本时，在 ZeroDesk 的 **App Store → 更新** 里，或在设备上的商店里，像更新其他 App 一样更新。

**CardputerZero GitHub 版：** 在 **Releases** 页面下载新的 `zerodesk-cp0_<version>-<rev>+full_arm64.deb`（0.5.0-beta 是 `zerodesk-cp0_0.5.0-beta-1+full_arm64.deb`），复制到设备上，在它的终端里执行 `sudo apt install ./zerodesk-cp0_<version>-<rev>+full_arm64.deb`。商店版可以取代它：商店里的版本比已安装的版本新时，App Store → 更新 会提供它，在那里安装后设备就改用商店版。

<!-- #endregion update -->

<!-- #region uninstall -->

## 卸载

使用 zerodesk.cc、自有域名或自建签发服务器的 HTTPS 地址时，请在卸载**之前**在设备的终端里执行：

- Linux 设备：`sudo zerodesk -https off`
- CardputerZero：`sudo zerodesk-cp0 -https off`

它会请正在运行的 ZeroDesk 删除这台设备的名字和 DNS 记录，并说明删除了哪些。还有未删除的内容时，它会列出剩下的内容并以状态 3 退出；再次执行即可重试。状态 4 表示「关闭」尚未生效（之后又保存了其他更改，或应用失败），请再次执行。ZeroDesk 运行期间也会自动重试，第一次在 1 分钟后，之后间隔最长 1 小时，最长 7 天。连续失败满 7 天的删除，或因服务不接受设备密钥而被拒绝的删除，不再自动重试；它们仍会列出，再次执行这条命令会再试一次。列出的删除只有成功后才会消失；当前版本无法读取的条目会列出，但从不执行。要去掉某一条（例如已自己删除记录之后），请以运行 ZeroDesk 的账户从 `~/.config/zerodesk/https/cleanup.json` 中删除该条目。编辑前先停止 ZeroDesk，否则它可能重新写入该文件，把条目写回去：`sudo systemctl stop zerodesk`（Alpine 上为 `sudo rc-service zerodesk stop`；CardputerZero 上为 `sudo systemctl stop zerodesk-cp0`），编辑完成后用同一命令把 `stop` 换成 `start` 重新启动。

不执行这一步的话，zerodesk.cc 上的记录会在设备 180 天没有联系后自动删除。你自己域名下的记录不在这项清理之内：如果命令仍列出这些记录，请在 Cloudflare 控制台中删除这台设备的记录（例如 `k3x9m2q7p4ab.example.com` 及其下的名字）。

Linux 设备：

- 用安装命令或 `.tar.gz` 安装的：`sudo /usr/local/lib/zerodesk/uninstall.sh`
- 用安装包安装的：用包管理器卸载 `zerodesk-linux`，例如 `sudo apt remove zerodesk-linux`、`sudo dnf remove zerodesk-linux`。

CardputerZero：

```bash
sudo apt remove zerodesk-cp0
```

如果还想删除访问口令、证书、已连接的设备和 App 数据，以运行 ZeroDesk 的账户执行：`rm -rf ~/.config/zerodesk ~/.local/share/zerodesk`。

<!-- #endregion uninstall -->

<!-- #region developers -->

## 开发者

**给你的 CardputerZero App 做一个 ZeroDesk 窗口。** 这样，在电脑或手机上打开 ZeroDesk 的人看到的就是一个真正的窗口，支持鼠标、键盘、浅色和深色外观以及手机布局，比一张 320×170 的设备屏幕画面好用得多。只需要一个网页、一个 `manifest.webmanifest` 和 ZeroDesk SDK；硬件类 App 再加一个以设备用户身份运行的小后端即可。把窗口放进你平常的 CardputerZero `.deb` 里（文件放在 `/usr/share/<your-package>/` 下，在启动器入口里加一行 `X-ZeroDesk-Web=`），ZeroDesk 就会自动识别；没装 ZeroDesk 的设备上一切照旧。

- [docs/APP-SPEC.md](docs/APP-SPEC.md)：怎样给 CardputerZero App 做一个 ZeroDesk 窗口（manifest、沙盒、JavaScript SDK），示例见 [examples/level](examples/level)。
- [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md)：ZeroDesk 的架构、构建、打包和部署。
- [docs/HARDWARE-APPS.md](docs/HARDWARE-APPS.md)：指南针、摄像头、键盘指南、红外、LoRa、GPS、NFC 和 SubG Chat 的原生窗口，以及它们怎样和原版 App 共用硬件和文件。

<!-- #endregion developers -->

## 参与贡献

欢迎参与贡献，修一个错别字也好，给某个 App 做一个新窗口也好。小的修改可以直接提 pull request；改动比较大的话，请先开一个 issue，商量好做法再动手，免得白费功夫。

**报告问题或提建议。** 开一个 [issue](https://github.com/richardhxwang/ZeroDesk/issues)，写清楚你做了什么、期望的结果和实际发生了什么，附上 ZeroDesk 的版本（见 **关于本机**，或运行 `zerodesk -version` / `zerodesk-cp0 -version`）和你用的浏览器。有截图或一小段录屏会很有帮助。请不要贴出你的访问口令、登录二维码和网络地址。

**提交 pull request。**

1. Fork 本仓库，从 `main` 新建一个分支。
2. 在电脑上运行界面，连接你自己的设备：`cd ui && pnpm install && ZERODESK_DEVICE=http://<device-host>:8686 pnpm dev`。要把你的构建装到 CardputerZero 上，运行 `./deploy.sh pi@<device-host>`。[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) 介绍了代码结构、构建方法和界面规范。
3. 提交前，在 `ui/` 里运行 `pnpm check`，在 `agent/` 里运行 `go test ./...`，并在浅色和深色外观、宽窗口和手机宽度下都看一看你的改动。
4. 一个 pull request 只做一件事，说明改了什么、在设备上是怎么测试的。

issue、pull request 和提交信息用你习惯的语言写就行，中文、英文都可以。

**其他参与方式。** 把 ZeroDesk 翻译成你的语言（每种语言一个文件，在 [ui/src/state/i18n/](ui/src/state/i18n/) 里），给你自己的 CardputerZero App 做一个 ZeroDesk 窗口（见 [开发者](#开发者)），或者在设备上试用 ZeroDesk，告诉我们哪里用着不顺手。

## 致谢

ZeroDesk 的灵感来自 PuruVJ 的 [macOS Web](https://github.com/PuruVJ/macos-web)。ZeroDesk 用到了 [Svelte](https://svelte.dev)、[neodrag](https://github.com/PuruVJ/neodrag)、[wavesurfer.js](https://wavesurfer.xyz)、[smplr](https://github.com/danigb/smplr)（以及属于公有领域的 Splendid Grand Piano 采样）、[Framework7 Icons](https://framework7.io/icons/)、[xterm.js](https://xtermjs.org)、[noVNC](https://novnc.com)、[WebSR](https://github.com/sb2702/websr)、[popmotion](https://popmotion.io)、[coder/websocket](https://github.com/coder/websocket)、[creack/pty](https://github.com/creack/pty)，以及 Go 的 x/image 和 x/text，并用 [nfpm](https://nfpm.goreleaser.com) 打包。它们的许可证和版权声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## 许可证

ZeroDesk 以 MIT 许可证发布，详见 [LICENSE](LICENSE)。
