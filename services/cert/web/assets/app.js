// zerodesk.cc: add devices, enter codes, keep "Your devices", link them.
//
// Everything secret stays in this browser: codes, claim codes, device
// tokens, the account key and PRF outputs. The service only ever sees
// lookups derived with a slow KDF, vault ids, hashes of auth values and
// ciphertext. Formats are fixed by testdata/code-vectors.json and
// testdata/vault-vectors.json, which the device and the Go tests share.
"use strict";
(function () {
  // ---------------------------------------------------------------- text
  var TEXT = {
    en: {
      nav_devices: "Devices", nav_add: "Add a device", nav_add_short: "Add", nav_code: "Sign-in code", nav_account: "Account",
      dev_title: "Your devices", dev_empty: "Nothing here yet.", dev_add: "Add a device", dev_code: "Enter a sign-in code",
      dev_open: "Open", dev_remove: "Remove", dev_public: "public", dev_connect: "Connect them",
      dev_connect_note: "Devices at home can open your servers. Servers can't open devices at home.",
      dev_connect_none: "These devices can't reach each other. Put them on the same network, or use Tailscale.",
      dev_connect_done: "Connected.", dev_connect_partial: "Connected where possible. {n} link(s) can't work.",
      dev_connecting: "Connecting {name}…",
      dev_local: "Saved in this browser only.", dev_local_link: "Keep them on every browser",
      dev_synced: "Saved with your account key.", dev_synced_link: "Account",
      dev_added: "Added {name}.", dev_confirm_title: "Add this device?", dev_confirm_text: "{name} at {host}",
      dev_remove_title: "Remove {name}?", dev_remove_text: "It stays on the device; only this list forgets it.",
      add_title: "Add a device", add_guide: "Guide", step1: "Choose", step2: "Set up", step3: "Sign in",
      type_linux_sub: "Any Linux computer or cloud server", type_pi_sub: "A new card with Raspberry Pi OS", type_cp0_sub: "From its Store",
      linux_run: "Run this on the device, once: over SSH from your computer, or in your provider's web console.", linux_note: "It holds a one-time claim key that expires in 24 hours. Don't share it.",
      agent_host: "Device SSH address", agent_host_example: "root@<device IP>",
      linux_curl: "No curl on the device (Kali and other minimal images)? Install it first: sudo apt install -y curl, or dnf, apk, pacman, zypper.", agent_copy: "Copy prompt for an AI agent",
      agent_prompt: "Install ZeroDesk on the server {host} for me. First run `curl -fsSL {base}/install/agent.md` and follow what it prints exactly. Log in to that server over SSH to install; do not install on the computer you are running on. The claim key is {claim}. When done, tell me ZERODESK_SIGNIN_URL and whether the port is reachable from the internet.",
      options: "Options", opt_tailscale: "Tailscale auth key",
      opt_tailscale_hint: "To reach it from anywhere. Create a one-off, pre-approved key in the Tailscale admin console.",
      opt_cf: "Cloudflare Tunnel token", opt_cf_hint: "To publish it under your own domain.",
      opt_private: "These stay in this browser and on the device.",
      opt_bad_ts: "A Tailscale auth key starts with tskey-.", opt_bad_cf: "That token doesn't look right.",
      pi_1: "Write Raspberry Pi OS Lite to the card with Raspberry Pi Imager. Set Wi-Fi and a user in its OS customisation.",
      pi_2: "Copy zerodesk.txt and vendor-data to the card's boot partition (bootfs).", pi_3: "Put the card in the Pi and switch it on.",
      pi_download: "Download zerodesk.txt", pi_vendor: "Download vendor-data",
      cp0_1: "Install ZeroDesk from its Store and open it.", cp0_2: "Enter the sign-in code on its screen.", cp0_go: "Enter the sign-in code",
      wait_title: "Waiting for your device", wait_note: "This tab signs you in by itself. Keep it open.",
      wait_long: "Still waiting. The claim key works for 24 hours; come back to this page any time.",
      wait_again: "Check again", wait_found: "Found it. Signing in…", wait_expired: "This claim key has expired. Start again.",
      start_over: "Start again",
      guide_1_t: "Choose your device", guide_1_d: "Pick what you're adding.",
      guide_2_t: "Set it up", guide_2_d: "Run the command, or copy the file to the card. It all happens on this computer.",
      guide_3_t: "Signed in by itself", guide_3_d: "Keep this tab open. When the device is ready, it opens here.",
      guide_next: "Next", guide_prev: "Back", guide_done: "Done", guide_progress: "{{current}} of {{total}}",
      code_title: "Enter the sign-in code", code_lead: "It's on your device's screen or in its install message.", code_go: "Continue",
      code_note: "Your device checks the sign-in code. This site only passes along an encrypted address.",
      working: "Checking…", opening: "Opening your device…",
      bad: "That sign-in code didn't work. Check it on your device.", short: "Enter all 8 characters.",
      busy: "Too many attempts. Wait a few minutes and try again.",
      offline: "Can't reach this site. Check your connection and try again.",
      acc_title: "Account", acc_lead_none: "Optional. Keep your devices on every browser, with no email or name.",
      acc_create: "Create an account key", acc_use_passkey: "Use a passkey", acc_use_key: "Use my account key", acc_key_go: "Continue",
      acc_link: "Link from another browser",
      acc_link_note: "Open this link in a browser where you're signed in, or scan it with your phone.",
      acc_link_wait: "Waiting…", acc_link_done: "Signed in.", acc_link_unsupported: "This browser can't do this. Use your account key.",
      acc_key_bad: "That key didn't work. Check it and try again.", acc_key_empty: "Nothing is saved under this key.",
      acc_show_title: "Your account key",
      acc_show_note: "Save it in your password manager or print it. It's shown once, and nobody can recover it.",
      acc_saved: "I've saved it", acc_signed: "Your devices are saved with your account key.",
      acc_add_passkey: "Add a passkey", acc_passkey_added: "Passkey added.",
      acc_passkey_noprf: "This passkey can't hold your key. Use the account key instead.",
      acc_passkey_fail: "The passkey didn't work.", acc_passkey_unsupported: "This browser doesn't support passkeys.",
      acc_signout: "Sign out of this browser", acc_signout_title: "Sign out of this browser?",
      acc_signout_text: "Your devices are removed from this browser. They stay saved with your account key.",
      acc_delete: "Delete saved devices", acc_delete_title: "Delete saved devices?",
      acc_delete_text: "Your saved devices and passkeys are deleted from zerodesk.cc. This can't be undone.",
      acc_delete_go: "Delete", acc_deleted: "Deleted.", acc_signed_in: "Signed in.",
      acc_retention: "Saved devices untouched for 2 years may be deleted.",
      send_title: "Send your account key?",
      send_text: "The browser that showed this link signs in to your devices. Only continue if it's yours.",
      send_go: "Send", send_done: "Sent. The other browser signs in by itself.",
      send_need_signin: "Sign in on this browser first, then open the link again.",
      send_failed: "The link has expired. Show a new one on the other browser.",
      copy: "Copy", copied: "Copied", cancel: "Cancel", ok: "OK", add: "Add", not_now: "Not now", remove: "Remove",
      error: "Something went wrong. Try again.",
      foot_privacy: "No accounts, no tracking.", foot_docs: "Help & docs"
    },
    zh: {
      nav_devices: "设备", nav_add: "添加设备", nav_add_short: "添加", nav_code: "输入登录码", nav_account: "账户",
      dev_title: "你的设备", dev_empty: "还没有设备。", dev_add: "添加设备", dev_code: "输入登录码",
      dev_open: "打开", dev_remove: "移除", dev_public: "公网", dev_connect: "互相连接",
      dev_connect_note: "家里的设备可以打开你的服务器，服务器打不开家里的设备。",
      dev_connect_none: "这些设备互相连不上。把它们放到同一网络，或使用 Tailscale。",
      dev_connect_done: "已连接。", dev_connect_partial: "已尽量连接，有 {n} 条连接无法建立。",
      dev_connecting: "正在连接 {name}…",
      dev_local: "只保存在这个浏览器里。", dev_local_link: "在所有浏览器上使用",
      dev_synced: "已用账户密钥保存。", dev_synced_link: "账户",
      dev_added: "已添加 {name}。", dev_confirm_title: "添加这台设备？", dev_confirm_text: "{name}，地址 {host}",
      dev_remove_title: "移除 {name}？", dev_remove_text: "设备本身不受影响，只是这个列表不再记住它。",
      add_title: "添加设备", add_guide: "引导", step1: "选择", step2: "设置", step3: "登录",
      type_linux_sub: "任何 Linux 电脑或云服务器", type_pi_sub: "新卡，装 Raspberry Pi OS", type_cp0_sub: "从它的商店安装",
      linux_run: "在设备上运行一次：从你的电脑通过 SSH，或在服务商的网页控制台里。", linux_note: "命令中含一次性认领钥匙，24 小时后失效，请勿分享。",
      agent_host: "设备的 SSH 地址", agent_host_example: "root@<设备 IP>",
      linux_curl: "设备上没有 curl（Kali 等精简系统）？先安装：sudo apt install -y curl，或用 dnf、apk、pacman、zypper。", agent_copy: "复制给 AI 助手的提示",
      agent_prompt: "帮我在服务器 {host} 上安装 ZeroDesk。先运行 `curl -fsSL {base}/install/agent.md`，严格按输出的内容操作。通过 SSH 登录那台服务器来安装，不要安装在你正在运行的这台电脑上。认领钥匙是 {claim}。完成后告诉我 ZERODESK_SIGNIN_URL，以及端口能否从互联网访问。",
      options: "选项", opt_tailscale: "Tailscale 身份验证密钥",
      opt_tailscale_hint: "用于在任何地方访问。在 Tailscale 管理后台创建一次性、预批准的密钥。",
      opt_cf: "Cloudflare Tunnel 令牌", opt_cf_hint: "用于以你自己的域名发布。",
      opt_private: "这些只留在这个浏览器和设备上。",
      opt_bad_ts: "Tailscale 身份验证密钥以 tskey- 开头。", opt_bad_cf: "这个令牌看起来不对。",
      pi_1: "用 Raspberry Pi Imager 把 Raspberry Pi OS Lite 写入存储卡，在“操作系统自定义”里设好 Wi-Fi 和用户。",
      pi_2: "把 zerodesk.txt 和 vendor-data 两个文件复制到卡的 boot 分区（bootfs）。", pi_3: "把卡插进树莓派并开机。",
      pi_download: "下载 zerodesk.txt", pi_vendor: "下载 vendor-data",
      cp0_1: "从它的商店安装 ZeroDesk 并打开。", cp0_2: "输入它屏幕上的登录码。", cp0_go: "输入登录码",
      wait_title: "正在等待你的设备", wait_note: "这个页面会自动帮你登录，请保持打开。",
      wait_long: "仍在等待。认领钥匙 24 小时内有效，可随时回到此页。",
      wait_again: "再检查", wait_found: "找到了，正在登录…", wait_expired: "认领钥匙已过期，请重新开始。",
      start_over: "重新开始",
      guide_1_t: "选择设备", guide_1_d: "选择你要添加的设备类型。",
      guide_2_t: "设置", guide_2_d: "运行命令，或把文件复制到存储卡。全部在这台电脑上完成。",
      guide_3_t: "自动登录", guide_3_d: "保持此页打开，设备就绪后会在这里打开。",
      guide_next: "下一步", guide_prev: "上一步", guide_done: "完成", guide_progress: "{{current}} / {{total}}",
      code_title: "输入登录码", code_lead: "登录码显示在设备屏幕上，或安装完成时的提示里。", code_go: "继续",
      code_note: "登录码由你的设备核对，本站只转交一段加密的地址。",
      working: "正在核对…", opening: "正在打开设备…",
      bad: "这个登录码无效，请在设备上核对。", short: "请输入完整的 8 位登录码。",
      busy: "尝试次数过多，请几分钟后再试。", offline: "连不上本站，请检查网络后重试。",
      acc_title: "账户", acc_lead_none: "可选。无需邮箱或姓名，在所有浏览器上使用你的设备。",
      acc_create: "创建账户密钥", acc_use_passkey: "使用通行密钥", acc_use_key: "使用我的账户密钥", acc_key_go: "继续",
      acc_link: "从另一个浏览器关联",
      acc_link_note: "在已登录的浏览器中打开此链接，或用手机扫描。",
      acc_link_wait: "等待中…", acc_link_done: "已登录。", acc_link_unsupported: "这个浏览器无法使用此方式，请使用账户密钥。",
      acc_key_bad: "这个密钥无效，请核对后重试。", acc_key_empty: "这个密钥下没有保存任何内容。",
      acc_show_title: "你的账户密钥",
      acc_show_note: "请保存到密码管理器或打印出来。只显示这一次，任何人都无法找回。",
      acc_saved: "我已保存", acc_signed: "你的设备已用账户密钥保存。",
      acc_add_passkey: "添加通行密钥", acc_passkey_added: "已添加通行密钥。",
      acc_passkey_noprf: "这个通行密钥无法保存你的密钥，请改用账户密钥。",
      acc_passkey_fail: "通行密钥未成功。", acc_passkey_unsupported: "这个浏览器不支持通行密钥。",
      acc_signout: "在此浏览器退出", acc_signout_title: "在此浏览器退出？",
      acc_signout_text: "你的设备会从这个浏览器移除，仍保存在账户密钥下。",
      acc_delete: "删除已保存的设备", acc_delete_title: "删除已保存的设备？",
      acc_delete_text: "你保存的设备和通行密钥将从 zerodesk.cc 删除，无法撤销。",
      acc_delete_go: "删除", acc_deleted: "已删除。", acc_signed_in: "已登录。",
      acc_retention: "2 年未使用的保存内容可能会被删除。",
      send_title: "发送你的账户密钥？",
      send_text: "显示此链接的浏览器将登录你的设备。只有它是你自己的才继续。",
      send_go: "发送", send_done: "已发送，另一浏览器会自动登录。",
      send_need_signin: "请先在此浏览器登录，再重新打开链接。",
      send_failed: "链接已过期，请在另一浏览器显示新链接。",
      copy: "复制", copied: "已复制", cancel: "取消", ok: "好", add: "添加", not_now: "暂不", remove: "移除",
      error: "出了点问题，请重试。",
      foot_privacy: "无需账号，不做追踪。", foot_docs: "帮助与文档"
    },
    ja: {
      nav_devices: "デバイス", nav_add: "デバイスを追加", nav_add_short: "追加", nav_code: "コード入力", nav_account: "アカウント",
      dev_title: "あなたのデバイス", dev_empty: "まだありません。", dev_add: "デバイスを追加", dev_code: "サインインコードを入力",
      dev_open: "開く", dev_remove: "削除", dev_public: "公開", dev_connect: "相互に接続",
      dev_connect_note: "自宅のデバイスからサーバーは開けますが、サーバーから自宅のデバイスは開けません。",
      dev_connect_none: "これらのデバイスは互いに接続できません。同じネットワークに置くか、Tailscale を使ってください。",
      dev_connect_done: "接続しました。", dev_connect_partial: "できる範囲で接続しました。{n} 件の接続はできません。",
      dev_connecting: "{name} を接続しています…",
      dev_local: "このブラウザにだけ保存されています。", dev_local_link: "すべてのブラウザで使う",
      dev_synced: "アカウントキーで保存されています。", dev_synced_link: "アカウント",
      dev_added: "{name} を追加しました。", dev_confirm_title: "このデバイスを追加しますか？", dev_confirm_text: "{name}（{host}）",
      dev_remove_title: "{name} を削除しますか？", dev_remove_text: "デバイス自体はそのままで、この一覧から外れるだけです。",
      add_title: "デバイスを追加", add_guide: "ガイド", step1: "選ぶ", step2: "設定", step3: "サインイン",
      type_linux_sub: "Linux コンピューターやクラウドサーバー", type_pi_sub: "Raspberry Pi OS の新しいカード", type_cp0_sub: "ストアから",
      linux_run: "デバイスで一度だけ実行します：あなたのコンピューターから SSH で、またはプロバイダーの Web コンソールで。", linux_note: "24 時間で期限切れになるワンタイムの登録キーが含まれています。共有しないでください。",
      agent_host: "デバイスの SSH アドレス", agent_host_example: "root@<デバイスの IP>",
      linux_curl: "デバイスに curl がない場合（Kali などの最小構成）は先にインストールします：sudo apt install -y curl、または dnf、apk、pacman、zypper。", agent_copy: "AI エージェント用のプロンプトをコピー",
      agent_prompt: "サーバー {host} に ZeroDesk をインストールしてください。まず `curl -fsSL {base}/install/agent.md` を実行し、表示された手順にそのまま従ってください。インストールは SSH でそのサーバーにログインして行い、あなたが動いているこのコンピューターにはインストールしないでください。登録キーは {claim} です。終わったら ZERODESK_SIGNIN_URL と、ポートにインターネットから届くかどうかを教えてください。",
      options: "オプション", opt_tailscale: "Tailscale 認証キー",
      opt_tailscale_hint: "どこからでも接続するため。Tailscale 管理コンソールで、1 回限り・事前承認済みのキーを作成します。",
      opt_cf: "Cloudflare Tunnel トークン", opt_cf_hint: "独自ドメインで公開する場合。",
      opt_private: "これらはこのブラウザとデバイスにだけ残ります。",
      opt_bad_ts: "Tailscale 認証キーは tskey- で始まります。", opt_bad_cf: "このトークンは正しくないようです。",
      pi_1: "Raspberry Pi Imager で Raspberry Pi OS Lite をカードに書き込み、OS のカスタマイズで Wi-Fi とユーザーを設定します。",
      pi_2: "zerodesk.txt と vendor-data の 2 つのファイルをカードの boot パーティション（bootfs）にコピーします。", pi_3: "カードを Raspberry Pi に挿して電源を入れます。",
      pi_download: "zerodesk.txt をダウンロード", pi_vendor: "vendor-data をダウンロード",
      cp0_1: "ストアから ZeroDesk をインストールして開きます。", cp0_2: "画面のサインインコードを入力します。", cp0_go: "サインインコードを入力",
      wait_title: "デバイスを待っています", wait_note: "このタブが自動でサインインします。開いたままにしてください。",
      wait_long: "まだ待っています。登録キーは 24 時間有効です。いつでもこのページに戻れます。",
      wait_again: "もう一度確認", wait_found: "見つかりました。サインインしています…", wait_expired: "この登録キーは期限切れです。最初からやり直してください。",
      start_over: "最初から",
      guide_1_t: "デバイスを選ぶ", guide_1_d: "追加するデバイスの種類を選びます。",
      guide_2_t: "設定する", guide_2_d: "コマンドを実行するか、ファイルをカードにコピーします。すべてこのコンピューターで完結します。",
      guide_3_t: "自動でサインイン", guide_3_d: "このタブを開いたままにしておくと、準備ができたデバイスがここで開きます。",
      guide_next: "次へ", guide_prev: "戻る", guide_done: "完了", guide_progress: "{{current}} / {{total}}",
      code_title: "サインインコードを入力", code_lead: "デバイスの画面か、インストール完了時のメッセージに表示されています。", code_go: "続ける",
      code_note: "サインインコードはデバイスが確認します。このサイトは暗号化されたアドレスを中継するだけです。",
      working: "確認しています…", opening: "デバイスを開いています…",
      bad: "このサインインコードは使えませんでした。デバイスで確認してください。", short: "8 文字すべて入力してください。",
      busy: "試行回数が多すぎます。数分待ってからもう一度お試しください。",
      offline: "このサイトに接続できません。接続を確認してもう一度お試しください。",
      acc_title: "アカウント", acc_lead_none: "任意です。メールや名前なしで、すべてのブラウザでデバイスを使えます。",
      acc_create: "アカウントキーを作成", acc_use_passkey: "パスキーを使う", acc_use_key: "アカウントキーを使う", acc_key_go: "続ける",
      acc_link: "別のブラウザから連携",
      acc_link_note: "サインイン済みのブラウザでこのリンクを開くか、スマートフォンでスキャンしてください。",
      acc_link_wait: "待っています…", acc_link_done: "サインインしました。", acc_link_unsupported: "このブラウザでは使えません。アカウントキーを使ってください。",
      acc_key_bad: "このキーは使えませんでした。確認してもう一度お試しください。", acc_key_empty: "このキーには何も保存されていません。",
      acc_show_title: "あなたのアカウントキー",
      acc_show_note: "パスワードマネージャーに保存するか印刷してください。表示は一度だけで、誰も復元できません。",
      acc_saved: "保存しました", acc_signed: "デバイスはアカウントキーで保存されています。",
      acc_add_passkey: "パスキーを追加", acc_passkey_added: "パスキーを追加しました。",
      acc_passkey_noprf: "このパスキーではキーを保存できません。アカウントキーを使ってください。",
      acc_passkey_fail: "パスキーを使えませんでした。", acc_passkey_unsupported: "このブラウザはパスキーに対応していません。",
      acc_signout: "このブラウザからサインアウト", acc_signout_title: "このブラウザからサインアウトしますか？",
      acc_signout_text: "このブラウザからデバイスが消えます。アカウントキーには保存されたままです。",
      acc_delete: "保存したデバイスを削除", acc_delete_title: "保存したデバイスを削除しますか？",
      acc_delete_text: "保存したデバイスとパスキーが zerodesk.cc から削除されます。元に戻せません。",
      acc_delete_go: "削除", acc_deleted: "削除しました。", acc_signed_in: "サインインしました。",
      acc_retention: "2 年間使われていない保存内容は削除されることがあります。",
      send_title: "アカウントキーを送りますか？",
      send_text: "このリンクを表示したブラウザがあなたのデバイスにサインインします。自分のものである場合だけ続けてください。",
      send_go: "送信", send_done: "送信しました。もう一方のブラウザは自動でサインインします。",
      send_need_signin: "先にこのブラウザでサインインしてから、リンクをもう一度開いてください。",
      send_failed: "リンクの期限が切れました。もう一方のブラウザで新しいリンクを表示してください。",
      copy: "コピー", copied: "コピーしました", cancel: "キャンセル", ok: "OK", add: "追加", not_now: "今はしない", remove: "削除",
      error: "問題が発生しました。もう一度お試しください。",
      foot_privacy: "アカウント不要、トラッキングなし。", foot_docs: "ヘルプとドキュメント"
    }
  };

  function pickLang() {
    var list = navigator.languages && navigator.languages.length ? navigator.languages : [navigator.language || "en"];
    for (var i = 0; i < list.length; i++) {
      var l = String(list[i]).toLowerCase();
      if (l.indexOf("zh") === 0) return "zh";
      if (l.indexOf("ja") === 0) return "ja";
      if (l.indexOf("en") === 0) return "en";
    }
    return "en";
  }
  var lang = pickLang();
  var t = TEXT[lang];
  function fmt(s, vars) {
    return String(s).replace(/\{(\w+)\}/g, function (m, k) { return vars && k in vars ? vars[k] : m; });
  }
  document.documentElement.lang = lang === "zh" ? "zh-Hans" : lang;
  document.querySelectorAll("[data-t]").forEach(function (el) {
    var k = el.getAttribute("data-t");
    if (t[k]) el.textContent = t[k];
  });

  var $ = function (id) { return document.getElementById(id); };
  var reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  // ------------------------------------------------------------- storage
  // localStorage keys. Values are this browser's own; the service never
  // receives them in clear.
  var K = { vault: "zd.vault", account: "zd.account", version: "zd.version", claim: "zd.claim", guide: "zd.guide.add" };
  function load(key, fallback) {
    try { var v = localStorage.getItem(key); return v === null ? fallback : JSON.parse(v); } catch (e) { return fallback; }
  }
  function save(key, value) {
    try {
      if (value === null || value === undefined) localStorage.removeItem(key);
      else localStorage.setItem(key, JSON.stringify(value));
    } catch (e) { /* storage unavailable: work in memory only */ }
  }
  function session(key, value) {
    try {
      if (arguments.length === 1) { var v = sessionStorage.getItem(key); return v === null ? null : JSON.parse(v); }
      if (value === null) sessionStorage.removeItem(key); else sessionStorage.setItem(key, JSON.stringify(value));
    } catch (e) { return null; }
  }

  // --------------------------------------------------------------- bytes
  var enc = new TextEncoder();
  var dec = new TextDecoder();
  function hex(b) { var s = ""; for (var i = 0; i < b.length; i++) s += (b[i] < 16 ? "0" : "") + b[i].toString(16); return s; }
  function unhex(s) { var out = new Uint8Array(s.length / 2); for (var i = 0; i < out.length; i++) out[i] = parseInt(s.substr(i * 2, 2), 16); return out; }
  function b64url(b) {
    b = new Uint8Array(b);
    var s = ""; for (var i = 0; i < b.length; i++) s += String.fromCharCode(b[i]);
    return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }
  function unb64url(s) {
    s = String(s).replace(/-/g, "+").replace(/_/g, "/");
    while (s.length % 4) s += "=";
    var bin = atob(s), out = new Uint8Array(bin.length);
    for (var i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }
  function concat() {
    var n = 0, i; for (i = 0; i < arguments.length; i++) n += arguments[i].length;
    var out = new Uint8Array(n), o = 0;
    for (i = 0; i < arguments.length; i++) { out.set(arguments[i], o); o += arguments[i].length; }
    return out;
  }
  function randomBytes(n) { return crypto.getRandomValues(new Uint8Array(n)); }

  // ----------------------------------------------------- crockford codes
  var ALPHABET = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
  function normalize(code) {
    return String(code).toUpperCase().replace(/[-\s]/g, "").replace(/[IL]/g, "1").replace(/O/g, "0");
  }
  function validCrockford(c, len) {
    if (c.length !== len) return false;
    for (var i = 0; i < c.length; i++) if (ALPHABET.indexOf(c[i]) < 0) return false;
    return true;
  }
  function crockford(bytes) {
    var out = "", acc = 0, bits = 0;
    for (var i = 0; i < bytes.length; i++) {
      acc = (acc << 8) | bytes[i]; bits += 8;
      while (bits >= 5) { bits -= 5; out += ALPHABET[(acc >> bits) & 31]; }
      acc &= (1 << bits) - 1;
    }
    if (bits > 0) out += ALPHABET[(acc << (5 - bits)) & 31];
    return out;
  }
  function group(s) { return s.match(/.{1,4}/g).join("-"); }

  // -------------------------------------------------------- derivations
  var CODE_SALT = "zerodesk.cc/v1/code";
  async function deriveCode(code) {
    var c = normalize(code);
    var base = await crypto.subtle.importKey("raw", enc.encode(c), "PBKDF2", false, ["deriveBits"]);
    var m = new Uint8Array(await crypto.subtle.deriveBits(
      { name: "PBKDF2", hash: "SHA-256", salt: enc.encode(CODE_SALT), iterations: 600000 }, base, 512));
    return { code: c, lookup: hex(m.slice(0, 16)), encKey: m.slice(16, 48), proof: b64url(m.slice(48, 64)) };
  }
  async function hkdf(ikm, info, bytes) {
    var base = await crypto.subtle.importKey("raw", ikm, "HKDF", false, ["deriveBits"]);
    return new Uint8Array(await crypto.subtle.deriveBits(
      { name: "HKDF", hash: "SHA-256", salt: new Uint8Array(0), info: enc.encode(info) }, base, bytes * 8));
  }
  async function deriveVault(accountKey) {
    var m = await hkdf(enc.encode(normalize(accountKey)), "zerodesk.cc/v1/vault", 64);
    return { id: hex(m.slice(0, 16)), key: m.slice(16, 48), auth: m.slice(48, 64) };
  }
  async function seal(keyBytes, plain, aad, nonce) {
    nonce = nonce || randomBytes(12);
    var key = await crypto.subtle.importKey("raw", keyBytes, "AES-GCM", false, ["encrypt"]);
    var p = { name: "AES-GCM", iv: nonce };
    if (aad) p.additionalData = aad;
    return concat(nonce, new Uint8Array(await crypto.subtle.encrypt(p, key, plain)));
  }
  async function open(keyBytes, sealed, aad) {
    if (sealed.length < 28) throw new Error("short");
    var key = await crypto.subtle.importKey("raw", keyBytes, "AES-GCM", false, ["decrypt"]);
    var p = { name: "AES-GCM", iv: sealed.slice(0, 12) };
    if (aad) p.additionalData = aad;
    return new Uint8Array(await crypto.subtle.decrypt(p, key, sealed.slice(12)));
  }
  async function x25519Shared(priv, pubBytes) {
    var pub = await crypto.subtle.importKey("raw", pubBytes, { name: "X25519" }, false, []);
    return new Uint8Array(await crypto.subtle.deriveBits({ name: "X25519", public: pub }, priv, 256));
  }
  async function linkSeal(receiverPub, slot, accountKey) {
    var eph = await crypto.subtle.generateKey({ name: "X25519" }, true, ["deriveBits"]);
    var ephPub = new Uint8Array(await crypto.subtle.exportKey("raw", eph.publicKey));
    var k = await hkdf(await x25519Shared(eph.privateKey, receiverPub), "zerodesk.cc/v1/link", 32);
    return b64url(concat(ephPub, await seal(k, enc.encode(accountKey), enc.encode(slot))));
  }
  async function linkOpen(priv, slot, blob) {
    var raw = unb64url(blob);
    var k = await hkdf(await x25519Shared(priv, raw.slice(0, 32)), "zerodesk.cc/v1/link", 32);
    return dec.decode(await open(k, raw.slice(32), enc.encode(slot)));
  }
  // Exposed for testdata/browser-check.mjs (cross-implementation vectors).
  window.zerodeskDerive = function (code) {
    return deriveCode(code).then(function (d) { return { code: d.code, lookup: d.lookup, enc_key: hex(d.encKey), proof: d.proof }; });
  };
  window.zerodeskVaultCheck = async function (v) {
    var d = await deriveVault(v.account.inputs[0]);
    var blob = b64url(await seal(d.key, enc.encode(v.vault.plaintext), enc.encode(d.id), unhex(v.vault.nonce)));
    var wk = await hkdf(unhex(v.wrap.prf_output), "zerodesk.cc/v1/wrap", 32);
    var wrapped = b64url(await seal(wk, enc.encode(v.account.key), null, unhex(v.wrap.nonce)));
    var recvPriv = await importX25519Private(unhex(v.link.receiver_private));
    var linked = await linkOpen(recvPriv, v.link.slot, v.link.blob);
    return {
      key: crockford(unhex(v.account.random_bytes)), vault_id: d.id, vault_key: hex(d.key), auth: b64url(d.auth),
      blob: blob, wrap_key: hex(wk), wrapped: wrapped, linked: linked
    };
  };
  async function importX25519Private(raw) {
    // WebCrypto imports raw X25519 private keys as PKCS#8 only.
    var pkcs8 = concat(unhex("302e020100300506032b656e04220420"), raw);
    return crypto.subtle.importKey("pkcs8", pkcs8, { name: "X25519" }, false, ["deriveBits"]);
  }

  // ----------------------------------------------------------------- api
  async function api(method, path, body, headers) {
    var init = { method: method, cache: "no-store", credentials: "omit", headers: headers || {} };
    if (body !== undefined) { init.body = JSON.stringify(body); init.headers["Content-Type"] = "application/json"; }
    var res = await fetch(path, init);
    var data = null;
    try { data = await res.json(); } catch (e) { data = null; }
    return { status: res.status, data: data || {} };
  }
  function vaultHeaders(v) { return { Authorization: "Vault " + b64url(v.auth) }; }

  // --------------------------------------------------------------- vault
  // The document: {"v":1,"devices":[{"id","name","url","token","public"}]}
  function localDevices() { var d = load(K.vault, null); return d && Array.isArray(d.devices) ? d.devices : []; }
  function setLocalDevices(list) { save(K.vault, { v: 1, devices: list }); }
  function validDevice(d) {
    if (!d || typeof d !== "object") return false;
    try {
      var u = new URL(d.url);
      return /^[a-z2-7]{12}$/.test(String(d.id || "")) && u.protocol === "https:" && u.pathname === "/" && !u.search && !u.hash &&
        typeof d.token === "string" && d.token.length > 0 && d.token.length < 4096;
    } catch (e) { return false; }
  }
  function cleanDevice(d) {
    return { id: d.id, name: String(d.name || d.id).slice(0, 80), url: new URL(d.url).href, token: d.token, public: !!d.public };
  }
  function mergeDevices(a, b) {
    // b wins for the same id; order: a first, then new ones from b.
    var byId = {}, order = [];
    a.concat(b).forEach(function (d) { if (validDevice(d)) { if (!(d.id in byId)) order.push(d.id); byId[d.id] = cleanDevice(d); } });
    return order.map(function (id) { return byId[id]; });
  }

  var syncing = Promise.resolve();
  function sync(removedIds) {
    syncing = syncing.then(function () { return doSync(removedIds || []); }).catch(function () {});
    return syncing;
  }
  async function readRemote(v) {
    var r = await api("GET", "/v1/vaults/" + v.id, undefined, vaultHeaders(v));
    if (r.status === 404) return { devices: [], updated: 0, found: false };
    if (r.status !== 200) throw new Error("vault read " + r.status);
    var plain = await open(v.key, unb64url(r.data.blob), enc.encode(v.id));
    var doc = JSON.parse(dec.decode(plain));
    return { devices: Array.isArray(doc.devices) ? doc.devices : [], updated: r.data.updated, found: true };
  }
  async function writeRemote(v, devices, prev) {
    var blob = b64url(await seal(v.key, enc.encode(JSON.stringify({ v: 1, devices: devices })), enc.encode(v.id)));
    return api("PUT", "/v1/vaults/" + v.id, { blob: blob, prev_updated: prev }, vaultHeaders(v));
  }
  async function doSync(removedIds) {
    var key = load(K.account, null);
    if (!key) return;
    var v = await deriveVault(key);
    for (var attempt = 0; attempt < 4; attempt++) {
      var remote = await readRemote(v);
      var merged = mergeDevices(remote.devices, localDevices()).filter(function (d) { return removedIds.indexOf(d.id) < 0; });
      setLocalDevices(merged);
      if (remote.found && JSON.stringify(merged) === JSON.stringify(mergeDevices(remote.devices, []))) {
        save(K.version, remote.updated);
        renderDevices();
        return;
      }
      var w = await writeRemote(v, merged, remote.updated);
      if (w.status === 200) { save(K.version, w.data.updated); renderDevices(); return; }
      if (w.status !== 409) throw new Error("vault write " + w.status);
    }
  }

  function addDevice(d) {
    if (!validDevice(d)) return false;
    setLocalDevices(mergeDevices(localDevices(), [d]));
    sync();
    renderDevices();
    return true;
  }
  function removeDevice(id) {
    setLocalDevices(localDevices().filter(function (d) { return d.id !== id; }));
    sync([id]);
    renderDevices();
  }

  // ------------------------------------------------------------- dialog
  var dialog = $("dialog");
  function ask(opts) {
    return new Promise(function (resolve) {
      $("dialog-title").textContent = opts.title || "";
      $("dialog-text").textContent = opts.text || "";
      $("dialog-text").hidden = !opts.text;
      $("dialog-key").hidden = !opts.key;
      $("dialog-key-text").textContent = opts.key || "";
      $("dialog-ok").textContent = opts.ok || t.ok;
      $("dialog-cancel").textContent = opts.cancel || t.cancel;
      $("dialog-cancel").hidden = opts.cancel === false;
      dialog.returnValue = "";
      var done = function () { dialog.removeEventListener("close", done); resolve(dialog.returnValue === "ok"); };
      dialog.addEventListener("close", done);
      if (typeof dialog.showModal === "function") dialog.showModal(); else resolve(window.confirm(opts.title));
    });
  }
  $("dialog-key-copy").addEventListener("click", function () { copyText($("dialog-key-text").textContent, this); });

  function copyText(text, button) {
    navigator.clipboard.writeText(text).then(function () {
      var old = button.textContent;
      button.textContent = t.copied;
      setTimeout(function () { button.textContent = old; }, 1600);
    }, function () {});
  }

  // ------------------------------------------------------------- status
  var timers = {};
  function say(id, msg, isError) {
    var el = $(id);
    clearTimeout(timers[id]);
    el.classList.add("hidden");
    timers[id] = setTimeout(function () {
      el.textContent = msg || " ";
      el.classList.toggle("error", !!isError);
      if (msg) el.classList.remove("hidden");
    }, 140);
  }

  // ------------------------------------------------------------ routing
  var ROUTES = { "/": "devices", "/add": "add", "/code": "code", "/account": "account", "/link": "account" };
  var PATHS = { devices: "/", add: "/add", code: "/code", account: "/account" };
  var current = null;
  var onShow = {};
  function reveal(screen) {
    var m = screen.querySelector(".motif");
    if (!m) return;
    m.classList.remove("in");
    void m.getBoundingClientRect();
    m.classList.add("in");
  }
  function show(name, push) {
    var next = document.querySelector('[data-screen="' + name + '"]');
    if (!next) return;
    if (push && location.pathname !== PATHS[name]) history.pushState(null, "", PATHS[name]);
    document.querySelectorAll(".nav a[data-route]").forEach(function (a) {
      if (a.getAttribute("data-route") === name) a.setAttribute("aria-current", "page"); else a.removeAttribute("aria-current");
    });
    if (next === current) { if (onShow[name]) onShow[name](); return; }
    var prev = current;
    current = next;
    var enter = function () {
      document.querySelectorAll("[data-screen]").forEach(function (sc) { if (sc !== next) sc.hidden = true; });
      next.hidden = false;
      if (!reduced) {
        next.classList.add("entering");
        requestAnimationFrame(function () { requestAnimationFrame(function () { next.classList.remove("entering"); }); });
      }
      reveal(next);
      if (onShow[name]) onShow[name]();
    };
    if (prev && !reduced) {
      prev.classList.add("leaving");
      setTimeout(function () { prev.classList.remove("leaving"); enter(); }, 140);
    } else {
      enter();
    }
  }
  document.addEventListener("click", function (ev) {
    var a = ev.target.closest && ev.target.closest("a[data-route]");
    if (!a || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.button) return;
    ev.preventDefault();
    show(a.getAttribute("data-route"), true);
  });
  window.addEventListener("popstate", function () { show(ROUTES[location.pathname] || "devices", false); });

  // ----------------------------------------------- going to a device
  // Before leaving for a device, remember its origin, so the "#add="
  // that comes back from it is accepted without asking.
  function expect(url) {
    var list = (session("zd.expect") || []).filter(function (e) { return Date.now() - e.at < 30 * 60 * 1000; });
    list.push({ origin: new URL(url).origin, at: Date.now() });
    session("zd.expect", list);
  }
  function expected(url) {
    var o = new URL(url).origin;
    return (session("zd.expect") || []).some(function (e) { return e.origin === o && Date.now() - e.at < 30 * 60 * 1000; });
  }
  function decryptTarget(encKey, blob) {
    return open(encKey, unb64url(blob)).then(function (plain) {
      var msg = JSON.parse(dec.decode(plain));
      var url = new URL(msg.url);
      if (msg.v !== 1 || url.protocol !== "https:" || url.pathname !== "/" || url.search || url.hash) throw new Error("bad payload");
      return url.href;
    });
  }
  function goSignIn(url, proof) {
    expect(url);
    // The fragment carries the proof to the device; it never reaches a server.
    location.assign(url + "q/code#p=" + proof);
  }

  // --------------------------------------------------------- devices
  function renderDevices() {
    var list = localDevices();
    var ul = $("dev-list");
    ul.textContent = "";
    list.forEach(function (d) {
      var li = document.createElement("li");
      var main = document.createElement("div"); main.className = "row-main";
      var title = document.createElement("span"); title.className = "row-title"; title.textContent = d.name;
      var sub = document.createElement("span"); sub.className = "row-sub"; sub.textContent = new URL(d.url).host;
      if (d.public) { var tag = document.createElement("span"); tag.className = "tag"; tag.textContent = t.dev_public; sub.appendChild(tag); }
      main.appendChild(title); main.appendChild(sub);
      var acts = document.createElement("div"); acts.className = "row-actions";
      var openBtn = document.createElement("a"); openBtn.className = "btn btn-dark btn-small"; openBtn.textContent = t.dev_open;
      openBtn.href = d.url;
      openBtn.addEventListener("click", function (ev) {
        ev.preventDefault();
        location.assign(d.url + "q/code#t=" + encodeURIComponent(d.token));
      });
      var rm = document.createElement("button"); rm.type = "button"; rm.className = "text-link"; rm.textContent = t.dev_remove;
      rm.addEventListener("click", function () {
        ask({ title: fmt(t.dev_remove_title, { name: d.name }), text: t.dev_remove_text, ok: t.remove }).then(function (yes) { if (yes) removeDevice(d.id); });
      });
      acts.appendChild(openBtn); acts.appendChild(rm);
      li.appendChild(main); li.appendChild(acts);
      ul.appendChild(li);
    });
    ul.hidden = list.length === 0;
    $("dev-empty").hidden = list.length > 0;
    $("dev-code").hidden = list.length > 0;
    $("dev-connect").hidden = list.length < 2;
    $("dev-connect-note").hidden = list.length < 2;
    var signed = !!load(K.account, null);
    $("dev-store-text").textContent = signed ? t.dev_synced : t.dev_local;
    $("dev-store-link").textContent = signed ? t.dev_synced_link : t.dev_local_link;
    $("dev-store").hidden = list.length === 0 && !signed;
  }
  onShow.devices = renderDevices;

  // Connect them: visit each device in turn with the others as peers.
  $("dev-connect").addEventListener("click", function () {
    var list = localDevices();
    if (list.length < 2) return;
    session("zd.connect", { queue: list.map(function (d) { return d.id; }), added: 0, skipped: 0 });
    connectNext();
  });
  function connectNext() {
    var st = session("zd.connect");
    if (!st) return;
    var list = localDevices();
    var id = st.queue.shift();
    var a = list.filter(function (d) { return d.id === id; })[0];
    if (!a) {
      session("zd.connect", null);
      if (st.added === 0) say("dev-status", t.dev_connect_none, true);
      else say("dev-status", st.skipped ? fmt(t.dev_connect_partial, { n: st.skipped }) : t.dev_connect_done);
      return;
    }
    session("zd.connect", st);
    var peers = list.filter(function (d) { return d.id !== a.id; }).map(function (d) {
      return { id: d.id, name: d.name, url: d.url, token: d.token, public: !!d.public };
    });
    var c = { v: 1, token: a.token, peers: peers, return: location.origin + "/" };
    say("dev-status", fmt(t.dev_connecting, { name: a.name }));
    location.assign(a.url + "q/connect#c=" + b64url(enc.encode(JSON.stringify(c))));
  }

  // ------------------------------------------------------ add a device
  var addType = null;
  var pollTimer = 0;
  var pollStarted = 0;
  var POLL_FOR = 30 * 60 * 1000;
  var claimDerived = null;

  function setStep(n) {
    for (var i = 1; i <= 3; i++) {
      var li = $("step-" + i);
      li.classList.toggle("on", i === n);
      li.classList.toggle("done", i < n);
    }
  }
  function newClaim(type) {
    var code = crockford(randomBytes(10)); // 16 characters, 80 bits
    var c = { code: code, type: type, created: Date.now() };
    save(K.claim, c);
    return c;
  }
  function currentClaim() {
    var c = load(K.claim, null);
    if (!c || !validCrockford(c.code, 16) || Date.now() - c.created > 24 * 3600 * 1000) return null;
    return c;
  }
  function shellQuote(s) { return "'" + String(s).replace(/'/g, "'\\''") + "'"; }
  function installCommand(claim) {
    var cmd = "curl -fsSL https://" + location.host + "/install | sudo sh -s -- --claim " + group(claim.code);
    var ts = $("opt-ts").value.trim(), cf = $("opt-cf").value.trim();
    if (ts) cmd += " --tailscale-authkey " + shellQuote(ts);
    if (cf) cmd += " --cloudflare-tunnel-token " + shellQuote(cf);
    return cmd;
  }
  function optionsValid() {
    var ts = $("opt-ts").value.trim(), cf = $("opt-cf").value.trim();
    if (ts && !/^tskey-[A-Za-z0-9_-]+$/.test(ts)) return t.opt_bad_ts;
    if (cf && !/^[A-Za-z0-9._=+\/-]{20,4096}$/.test(cf)) return t.opt_bad_cf;
    return "";
  }
  function renderCommand() {
    var c = currentClaim();
    if (!c) return;
    var problem = optionsValid();
    $("install-cmd").textContent = problem ? problem : installCommand(c);
    $("copy-cmd").disabled = !!problem;
  }
  ["opt-ts", "opt-cf"].forEach(function (id) { $(id).addEventListener("input", renderCommand); });
  $("copy-cmd").addEventListener("click", function () { copyText(installCommand(currentClaim()), this); });
  // The prompt needs the device's SSH address: the agent runs on the
  // user's computer and must install on the device, never locally.
  var SSH_ADDRESS = /^([A-Za-z0-9._-]+@)?(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9.-]+)(:\d{1,5})?$/;
  $("agent-host").placeholder = t.agent_host_example;
  function renderPromptButton() { $("copy-prompt").disabled = !SSH_ADDRESS.test($("agent-host").value.trim()); }
  $("agent-host").addEventListener("input", renderPromptButton);
  renderPromptButton();
  $("copy-prompt").addEventListener("click", function () {
    var c = currentClaim();
    var host = $("agent-host").value.trim();
    if (!c || !SSH_ADDRESS.test(host)) return;
    copyText(fmt(t.agent_prompt, { host: host, base: location.origin, claim: group(c.code) }), this);
  });
  $("pi-download").addEventListener("click", function () {
    var c = currentClaim();
    if (!c) return;
    var lines = ["# ZeroDesk first boot. Read once, then deleted.", "claim=" + group(c.code)];
    var ts = $("opt-ts").value.trim(), cf = $("opt-cf").value.trim();
    if (ts && !optionsValid()) lines.push("tailscale_authkey=" + ts);
    if (cf && !optionsValid()) lines.push("cloudflare_tunnel_token=" + cf);
    var url = URL.createObjectURL(new Blob([lines.join("\n") + "\n"], { type: "text/plain" }));
    var a = document.createElement("a");
    a.href = url; a.download = "zerodesk.txt";
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
  });

  function chooseType(type, keepClaim) {
    addType = type;
    document.querySelectorAll(".type").forEach(function (b) { b.setAttribute("aria-pressed", String(b.getAttribute("data-type") === type)); });
    var claim = keepClaim ? currentClaim() : null;
    if (type !== "cp0" && (!claim || claim.type !== type)) claim = newClaim(type);
    $("add-setup").hidden = false;
    document.querySelectorAll("#add-setup [data-for]").forEach(function (el) { el.hidden = el.getAttribute("data-for") !== type; });
    // The Raspberry Pi file takes the same options as the Linux command.
    var opts = document.querySelector(".opts");
    var piPanel = document.querySelector('[data-for="pi"]');
    var linuxPanel = document.querySelector('[data-for="linux"]');
    if (type === "pi" && opts.parentNode !== piPanel) piPanel.insertBefore(opts, piPanel.lastElementChild);
    if (type === "linux" && opts.parentNode !== linuxPanel) linuxPanel.appendChild(opts);
    if (type === "cp0") { stopPolling(); $("add-wait").hidden = true; setStep(2); return; }
    renderCommand();
    $("add-wait").hidden = false;
    setStep(3);
    startPolling();
  }
  document.querySelectorAll(".type").forEach(function (b) {
    b.addEventListener("click", function () { chooseType(b.getAttribute("data-type"), true); });
  });
  $("start-over").addEventListener("click", function () {
    save(K.claim, null);
    stopPolling();
    addType = null;
    $("add-setup").hidden = true;
    $("add-wait").hidden = true;
    document.querySelectorAll(".type").forEach(function (b) { b.setAttribute("aria-pressed", "false"); });
    setStep(1);
  });
  $("wait-again").addEventListener("click", function () { startPolling(); });

  function stopPolling() { clearTimeout(pollTimer); pollTimer = 0; }
  function startPolling() {
    stopPolling();
    pollStarted = Date.now();
    $("wait-again").hidden = true;
    $("wait-title").textContent = t.wait_title;
    $("wait-note").textContent = t.wait_note;
    poll();
  }
  async function poll() {
    var c = currentClaim();
    if (!c) {
      $("wait-note").textContent = t.wait_expired;
      return;
    }
    if (!claimDerived || claimDerived.code !== c.code) {
      var full = await deriveCode(c.code); // slow on purpose; done once per claim
      claimDerived = { code: c.code, lookup: full.lookup, encKey: hex(full.encKey), proof: full.proof };
    }
    var d = claimDerived;
    try {
      var r = await api("GET", "/v1/codes/" + d.lookup);
      if (r.status === 200) {
        var url = await decryptTarget(unhex(d.encKey), String(r.data.blob || ""));
        $("wait-title").textContent = t.wait_found;
        save(K.claim, null);
        goSignIn(url, d.proof);
        return;
      }
    } catch (e) { /* offline or a bad blob: keep waiting */ }
    if (Date.now() - pollStarted > POLL_FOR) {
      $("wait-note").textContent = t.wait_long;
      $("wait-again").hidden = false;
      return;
    }
    var elapsed = Date.now() - pollStarted;
    pollTimer = setTimeout(poll, elapsed < 2 * 60 * 1000 ? 3000 : 5000);
  }

  onShow.add = function () {
    var c = currentClaim();
    if (c && !addType) chooseType(c.type, true);
    else if (!c) setStep(addType ? 2 : 1);
    if (!load(K.guide, false)) setTimeout(function () { runGuide(); }, reduced ? 0 : 700);
  };

  // Guide: three steps, shown once, replayable.
  function runGuide() {
    if (!window.driver || !window.driver.js) return;
    save(K.guide, true);
    var d = window.driver.js.driver({
      showProgress: true,
      animate: !reduced,
      smoothScroll: !reduced,
      allowClose: true,
      overlayOpacity: 0.35,
      stagePadding: 8,
      stageRadius: 14,
      popoverClass: "zd-pop",
      nextBtnText: t.guide_next,
      prevBtnText: t.guide_prev,
      doneBtnText: t.guide_done,
      progressText: t.guide_progress,
      steps: [
        { element: "#add-types", popover: { title: t.guide_1_t, description: t.guide_1_d } },
        { element: "#step-2", popover: { title: t.guide_2_t, description: t.guide_2_d } },
        { element: "#step-3", popover: { title: t.guide_3_t, description: t.guide_3_d } }
      ]
    });
    d.drive();
  }
  $("guide").addEventListener("click", runGuide);

  // ------------------------------------------------------- code entry
  var codeInput = $("code");
  codeInput.addEventListener("input", function () {
    var raw = codeInput.value.toUpperCase().replace(/[^0-9A-Z]/g, "").slice(0, 8);
    codeInput.value = raw.length > 4 ? raw.slice(0, 4) + "-" + raw.slice(4) : raw;
    if (!$("code-status").classList.contains("hidden")) say("code-status", "");
  });
  $("code-form").addEventListener("submit", async function (ev) {
    ev.preventDefault();
    var c = normalize(codeInput.value);
    if (!validCrockford(c, 8)) { say("code-status", t.short, true); return; }
    var button = $("code-go");
    button.disabled = true; codeInput.disabled = true;
    say("code-status", t.working);
    var leaving = false;
    try {
      var d = await deriveCode(c);
      var r;
      try { r = await api("GET", "/v1/codes/" + d.lookup); } catch (e) { say("code-status", t.offline, true); return; }
      if (r.status === 429) { say("code-status", t.busy, true); return; }
      if (r.status !== 200) { say("code-status", t.bad, true); return; }
      var url = await decryptTarget(d.encKey, String(r.data.blob || ""));
      say("code-status", t.opening);
      leaving = true;
      goSignIn(url, d.proof);
    } catch (e) {
      say("code-status", t.bad, true);
    } finally {
      if (!leaving) { button.disabled = false; codeInput.disabled = false; }
    }
  });
  onShow.code = function () {
    if (window.matchMedia("(pointer: fine)").matches) codeInput.focus();
  };

  // ---------------------------------------------------------- account
  function renderAccount() {
    var signed = !!load(K.account, null);
    $("acc-out").hidden = signed;
    $("acc-in").hidden = !signed;
    var pk = !!(window.PublicKeyCredential && navigator.credentials);
    $("acc-passkey").hidden = !pk;
    $("acc-add-passkey").hidden = !pk;
  }
  onShow.account = function () {
    renderAccount();
    handleLinkFragment();
  };

  async function signInWithKey(key, requireExisting) {
    var v = await deriveVault(key);
    var remote = await readRemote(v);
    if (requireExisting && !remote.found) return "empty";
    save(K.account, normalize(key));
    await sync();
    return "ok";
  }

  $("acc-create").addEventListener("click", async function () {
    var key = crockford(randomBytes(15));
    try {
      save(K.account, key);
      await sync();
      if (!load(K.version, 0)) throw new Error("not saved");
    } catch (e) {
      save(K.account, null);
      say("acc-status", t.error, true);
      return;
    }
    renderAccount();
    renderDevices();
    await ask({ title: t.acc_show_title, text: t.acc_show_note, key: group(key), ok: t.acc_saved, cancel: false });
  });

  $("acc-key-form").addEventListener("submit", async function (ev) {
    ev.preventDefault();
    var key = normalize($("acc-key").value);
    if (!validCrockford(key, 24)) { say("acc-status", t.acc_key_bad, true); return; }
    try {
      var r = await signInWithKey(key, true);
      if (r === "empty") { say("acc-status", t.acc_key_empty, true); return; }
      $("acc-key").value = "";
      renderAccount();
      say("acc-status", t.acc_signed_in);
    } catch (e) {
      say("acc-status", t.acc_key_bad, true);
    }
  });

  $("acc-signout").addEventListener("click", async function () {
    if (!(await ask({ title: t.acc_signout_title, text: t.acc_signout_text, ok: t.acc_signout }))) return;
    save(K.account, null); save(K.version, null); save(K.vault, null);
    renderAccount(); renderDevices();
  });
  $("acc-delete").addEventListener("click", async function () {
    if (!(await ask({ title: t.acc_delete_title, text: t.acc_delete_text, ok: t.acc_delete_go }))) return;
    var key = load(K.account, null);
    if (!key) return;
    var v = await deriveVault(key);
    var r = await api("DELETE", "/v1/vaults/" + v.id, undefined, vaultHeaders(v));
    if (r.status !== 204 && r.status !== 404) { say("acc-status", t.error, true); return; }
    save(K.account, null); save(K.version, null); save(K.vault, null);
    renderAccount(); renderDevices();
    say("acc-status", t.acc_deleted);
  });

  // Passkeys with PRF. The PRF output never leaves this browser: it is
  // used only to wrap and unwrap the account key, and is stripped from
  // what is sent to the service.
  var PRF_SALT = enc.encode("zerodesk.cc/v1/vault");
  function toCreateOptions(o) {
    var pk = Object.assign({}, o);
    pk.challenge = unb64url(o.challenge);
    pk.user = Object.assign({}, o.user, { id: unb64url(o.user.id) });
    pk.excludeCredentials = (o.excludeCredentials || []).map(function (c) { return Object.assign({}, c, { id: unb64url(c.id) }); });
    pk.extensions = Object.assign({}, o.extensions || {}, { prf: { eval: { first: PRF_SALT } } });
    return pk;
  }
  function toGetOptions(o) {
    var pk = Object.assign({}, o);
    pk.challenge = unb64url(o.challenge);
    pk.allowCredentials = (o.allowCredentials || []).map(function (c) { return Object.assign({}, c, { id: unb64url(c.id) }); });
    pk.extensions = Object.assign({}, o.extensions || {}, { prf: { eval: { first: PRF_SALT } } });
    return pk;
  }
  function prfOutput(cred) {
    var ext = cred.getClientExtensionResults ? cred.getClientExtensionResults() : {};
    var first = ext && ext.prf && ext.prf.results && ext.prf.results.first;
    return { enabled: !!(ext && ext.prf && (ext.prf.enabled || first)), first: first ? new Uint8Array(first) : null };
  }
  function attestationJSON(cred) {
    var r = cred.response;
    return {
      id: cred.id, rawId: b64url(cred.rawId), type: cred.type,
      response: {
        clientDataJSON: b64url(r.clientDataJSON), attestationObject: b64url(r.attestationObject),
        transports: r.getTransports ? r.getTransports() : []
      },
      clientExtensionResults: {}
    };
  }
  function assertionJSON(cred) {
    var r = cred.response;
    return {
      id: cred.id, rawId: b64url(cred.rawId), type: cred.type,
      response: {
        clientDataJSON: b64url(r.clientDataJSON), authenticatorData: b64url(r.authenticatorData),
        signature: b64url(r.signature), userHandle: r.userHandle ? b64url(r.userHandle) : null
      },
      clientExtensionResults: {}
    };
  }

  $("acc-add-passkey").addEventListener("click", async function () {
    var key = load(K.account, null);
    if (!key) return;
    try {
      var v = await deriveVault(key);
      var b = await api("POST", "/v1/passkeys/register/begin", { vault_id: v.id }, vaultHeaders(v));
      if (b.status !== 200) throw new Error("begin " + b.status);
      var created = await navigator.credentials.create({ publicKey: toCreateOptions(b.data.options) });
      var prf = prfOutput(created);
      var out = prf.first;
      if (!out && prf.enabled) {
        // Some authenticators give PRF results only on an assertion. This
        // one runs locally; its signature is not sent anywhere.
        var got = await navigator.credentials.get({ publicKey: {
          challenge: randomBytes(32), rpId: b.data.options.rp.id, userVerification: "required",
          allowCredentials: [{ type: "public-key", id: created.rawId }],
          extensions: { prf: { eval: { first: PRF_SALT } } }
        } });
        out = prfOutput(got).first;
      }
      if (!out) { say("acc-status", t.acc_passkey_noprf, true); return; }
      var wk = await hkdf(out, "zerodesk.cc/v1/wrap", 32);
      var wrapped = b64url(await seal(wk, enc.encode(normalize(key))));
      var f = await api("POST", "/v1/passkeys/register/finish", { session: b.data.session, credential: attestationJSON(created), wrapped: wrapped }, vaultHeaders(v));
      if (f.status !== 200) throw new Error("finish " + f.status);
      say("acc-status", t.acc_passkey_added);
    } catch (e) {
      say("acc-status", window.PublicKeyCredential ? t.acc_passkey_fail : t.acc_passkey_unsupported, true);
    }
  });

  $("acc-passkey").addEventListener("click", async function () {
    try {
      var b = await api("POST", "/v1/passkeys/login/begin", {});
      if (b.status !== 200) throw new Error("begin " + b.status);
      var got = await navigator.credentials.get({ publicKey: toGetOptions(b.data.options) });
      var out = prfOutput(got).first;
      if (!out) { say("acc-status", t.acc_passkey_noprf, true); return; }
      var f = await api("POST", "/v1/passkeys/login/finish", { session: b.data.session, credential: assertionJSON(got) });
      if (f.status !== 200) throw new Error("finish " + f.status);
      var wk = await hkdf(out, "zerodesk.cc/v1/wrap", 32);
      var key = dec.decode(await open(wk, unb64url(f.data.wrapped)));
      if ((await deriveVault(key)).id !== f.data.vault_id) throw new Error("vault mismatch");
      await signInWithKey(key, false);
      renderAccount();
      say("acc-status", t.acc_signed_in);
    } catch (e) {
      say("acc-status", t.acc_passkey_fail, true);
    }
  });

  // Link from another browser (optional). This browser makes a one-time
  // X25519 key and a relay slot, and waits for the signed-in browser to
  // send the account key encrypted to it.
  var linkTimer = 0;
  $("acc-link").addEventListener("click", async function () {
    try {
      var kp = await crypto.subtle.generateKey({ name: "X25519" }, false, ["deriveBits"]);
      var pub = new Uint8Array(await crypto.subtle.exportKey("raw", kp.publicKey));
      var r = await api("POST", "/v1/relay");
      if (r.status !== 201) throw new Error("relay " + r.status);
      var slot = r.data.slot;
      var url = location.origin + "/link#s=" + slot + "&k=" + b64url(pub);
      $("acc-link-url").textContent = url;
      drawQR($("acc-qr"), url);
      $("acc-link-panel").hidden = false;
      var until = Date.now() + 10 * 60 * 1000;
      var tick = async function () {
        if (Date.now() > until) { $("acc-link-panel").hidden = true; return; }
        try {
          var g = await api("GET", "/v1/relay/" + slot);
          if (g.status === 200) {
            var key = await linkOpen(kp.privateKey, slot, g.data.blob);
            $("acc-link-panel").hidden = true;
            await signInWithKey(key, false);
            renderAccount();
            say("acc-status", t.acc_link_done);
            return;
          }
        } catch (e) { /* keep waiting */ }
        linkTimer = setTimeout(tick, 3000);
      };
      clearTimeout(linkTimer);
      tick();
    } catch (e) {
      say("acc-status", t.acc_link_unsupported, true);
    }
  });
  $("acc-link-copy").addEventListener("click", function () { copyText($("acc-link-url").textContent, this); });

  function drawQR(box, text) {
    box.textContent = "";
    if (typeof window.qrcode !== "function") return;
    var qr = window.qrcode(0, "M");
    qr.addData(text);
    qr.make();
    var n = qr.getModuleCount(), d = "";
    for (var y = 0; y < n; y++) for (var x = 0; x < n; x++) if (qr.isDark(y, x)) d += "M" + x + " " + y + "h1v1h-1z";
    var ns = "http://www.w3.org/2000/svg";
    var svg = document.createElementNS(ns, "svg");
    svg.setAttribute("viewBox", "0 0 " + n + " " + n);
    svg.setAttribute("shape-rendering", "crispEdges");
    var path = document.createElementNS(ns, "path");
    path.setAttribute("d", d);
    path.setAttribute("fill", "#1c1b19");
    svg.appendChild(path);
    box.appendChild(svg);
  }

  // The signed-in browser opens /link#s=<slot>&k=<public key>.
  async function handleLinkFragment() {
    if (location.pathname !== "/link") return;
    var p = new URLSearchParams(location.hash.slice(1));
    var slot = p.get("s") || "", k = p.get("k") || "";
    history.replaceState(null, "", "/account");
    if (!/^[0-9a-f]{32}$/.test(slot) || !/^[A-Za-z0-9_-]{43}$/.test(k)) return;
    var key = load(K.account, null);
    if (!key) { say("acc-status", t.send_need_signin, true); return; }
    if (!(await ask({ title: t.send_title, text: t.send_text, ok: t.send_go }))) return;
    try {
      var blob = await linkSeal(unb64url(k), slot, key);
      var r = await api("PUT", "/v1/relay/" + slot, { blob: blob });
      if (r.status !== 204) { say("acc-status", t.send_failed, true); return; }
      say("acc-status", t.send_done);
    } catch (e) {
      say("acc-status", t.send_failed, true);
    }
  }

  // ------------------------------------------- fragments from devices
  // "#add=<b64(JSON)>" after a sign-in; "#linked=<b64(JSON)>" after a
  // device handled "Connect them". Both are read and cleared at once.
  async function handleIncoming() {
    var h = location.hash;
    if (h.indexOf("#add=") === 0) {
      history.replaceState(null, "", location.pathname);
      var d;
      try { d = JSON.parse(dec.decode(unb64url(h.slice(5)))); } catch (e) { return; }
      if (!d || d.v !== 1 || !validDevice(d)) return;
      var host = new URL(d.url).host;
      if (!expected(d.url)) {
        var yes = await ask({ title: t.dev_confirm_title, text: fmt(t.dev_confirm_text, { name: d.name || d.id, host: host }), ok: t.add, cancel: t.not_now });
        if (!yes) return;
      }
      if (addDevice(d)) say("dev-status", fmt(t.dev_added, { name: d.name || d.id }));
      return;
    }
    if (h.indexOf("#linked=") === 0) {
      history.replaceState(null, "", location.pathname);
      var res;
      try { res = JSON.parse(dec.decode(unb64url(h.slice(8)))); } catch (e) { res = null; }
      var st = session("zd.connect");
      if (st && res && Array.isArray(res.results)) {
        res.results.forEach(function (x) { if (x && x.added) st.added++; else st.skipped++; });
        session("zd.connect", st);
      }
      connectNext();
    }
  }

  // ------------------------------------------------------------- start
  show(ROUTES[location.pathname] || "devices", false);
  handleIncoming();
  sync();
})();
