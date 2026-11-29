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
      dev_saving: "Saving to your account…", dev_unsynced: "Not saved to your account yet.", dev_retry: "Try again",
      dev_nostore: "This browser can't write to its storage. Changes to this list are kept only until this tab is reloaded or closed.",
      dev_disk_account: "This browser couldn't write the list to its storage. A reload gets it back from your account.",
      dev_disk_lost: "This browser couldn't write the change to its storage. Until it is saved to your account, reloading or closing this tab loses it.",
      dev_vault_gone: "Your saved devices were deleted from your account. This list is now kept in this browser only.",
      dev_recover_title: "Keep these devices?",
      dev_recover_text: "This browser has devices your account doesn't have, or has differently: {names}. They were added or changed here while offline, or removed in another browser.",
      dev_recover_keep: "Keep them", dev_recover_keep_sub: "Saved to your account as this browser has them",
      dev_recover_drop: "Remove them", dev_recover_drop_sub: "Your account's list stays as it is",
      dev_open_none: "Not opened. Choose Open to try again.",
      forget_failed: "This browser's storage could not be cleared. Clear this site's data in the browser's settings.",
      dev_update_title: "Update {name}?",
      dev_link_title: "Connect {peer} to {name}?", dev_link_text: "{name} will be able to open {peer}.", dev_link_go: "Connect",
      dev_link_self_title: "Add the device you came from first",
      dev_link_self_text: "The device you came from isn't in Your devices on this browser. Enter the sign-in code shown on it; once it's added, the two connect.",
      dev_link_peer_title: "Add the device it found first",
      dev_link_peer_text: "The device it found isn't in Your devices on this browser. Enter the sign-in code shown on it; once it's added, the two connect.",
      dev_link_both_title: "Add both devices first",
      dev_link_both_text: "Neither device is in Your devices on this browser. Enter the sign-in code shown on one of them; once it's added, this page asks for the other.",
      dev_link_missing_go: "Enter its sign-in code",
      back_title: "Back to the device?", back_text: "You're signed in to {host}. It isn't added to Your devices: this browser's account changed after the sign-in started.", back_go: "Go back",
      back_claim_text: "You're signed in to {host}. It isn't added to Your devices: another device setup started in this browser after this one.",
      old_title: "Add it again?", old_text: "You're signed in to {host}. This sign-in started before this site was updated, so it can't be matched to your account and wasn't added to Your devices. To add it, enter a new sign-in code from the device (sudo zerodesk -signin-code on it).",
      old_back: "Back to the device", old_code: "Enter a new sign-in code", old_code_sub: "Adds it to Your devices",
      dev_added: "Added {name}.", dev_confirm_title: "Add this device?", dev_confirm_text: "{name} at {host}",
      dev_remove_title: "Remove {name}?", dev_remove_text: "It stays on the device; only this list forgets it.",
      add_title: "Add a device", add_guide: "Guide", step1: "Choose", step2: "Set up", step3: "Sign in",
      type_linux_sub: "Any Linux computer or cloud server", type_pi_sub: "A new card with Raspberry Pi OS", type_cp0_sub: "From its Store",
      linux_run: "Run this on the device, once: over SSH from your computer, or in your provider's web console.", linux_note: "It holds a one-time claim key that expires in 24 hours. Don't share it.",
      agent_host: "Device SSH address", agent_host_example: "root@<device IP>",
      linux_curl: "No curl on the device (Kali and other minimal images)? Install it first: sudo apt install -y curl, or dnf, apk, pacman, zypper.", agent_copy: "Copy prompt for an AI agent",
      agent_prompt: "Install ZeroDesk on the server {host} for me. First run `curl -fsSL {base}/install/agent.md` and follow what it prints exactly. Log in to that server over SSH to install; do not install on the computer you are running on. The claim key is {claim}. When done, tell me ZERODESK_SIGNIN_URL and whether the port is reachable from the internet.",
      agent_mode: " This ZeroDesk uses its own issuing server: also pass --https=server --cert-server {server}.",
      agent_secret: " I also chose {what}: ask me for it right before you run the install, pass it with {flag}, and never repeat it.",
      agent_ts: "a Tailscale auth key", agent_cf: "a Cloudflare Tunnel token",
      options: "Options", opt_tailscale: "Tailscale auth key",
      opt_tailscale_hint: "To reach it from anywhere. Create a one-off, pre-approved key in the Tailscale admin console.",
      opt_cf: "Cloudflare Tunnel token", opt_cf_hint: "To publish it under your own domain.",
      opt_private: "These stay in this browser and on the device.",
      opt_bad_ts: "A Tailscale auth key starts with tskey-.", opt_bad_cf: "That token doesn't look right.",
      pi_1: "Write Raspberry Pi OS Lite to the card with Raspberry Pi Imager. Set Wi-Fi and a user in its OS customisation.",
      pi_2: "Copy zerodesk.txt and vendor-data to the card's boot partition (bootfs).", pi_3: "Put the card in the Pi and switch it on.",
      pi_download: "Download zerodesk.txt", pi_vendor: "Download vendor-data",
      cp0_1: "Install ZeroDesk from its Store and open it.", cp0_2: "Enter the sign-in code on its screen.", cp0_go: "Enter the sign-in code",
      cp0_own: "Switch it to this site: run this once in its terminal or over SSH.",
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
      working: "Checking…", opening: "Opening your device…", finding: "Finding your device…",
      pick_title: "Choose an address", pick_text: "None of your device's addresses answered from this browser. Choose one to try.",
      pick_lan: "Local network", pick_ts: "Tailscale", pick_net: "Internet", pick_other: "Address",
      pick_again: "Choose an address", pick_none: "Not opened. Choose an address to try again.",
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
      acc_nostore: "This browser can't write to its storage. You stay signed in only until this tab is reloaded or closed.",
      acc_add_passkey: "Add a passkey", acc_passkey_added: "Passkey added.",
      acc_passkey_noprf: "This passkey can't hold your key. Use the account key instead.",
      acc_passkey_fail: "The passkey didn't work.", acc_passkey_unsupported: "This browser doesn't support passkeys.",
      acc_signout: "Sign out of this browser", acc_signout_title: "Sign out of this browser?",
      acc_signout_text: "Your devices are removed from this browser. They stay saved with your account key.",
      acc_signout_unsynced: "Some changes aren't saved to your account yet. Signing out removes them from this browser.",
      acc_signout_recover: "This browser also has devices your account doesn't have: {names}. They are only here.",
      acc_signout_keep: "Save them, then sign out", acc_signout_keep_sub: "Saved to your account first",
      acc_signout_drop: "Sign out and remove them", acc_signout_drop_sub: "Deleted from this browser",
      acc_signout_kept_unsaved: "They aren't saved to your account yet, so this browser is still signed in. Try again.",
      acc_delete: "Delete saved devices", acc_delete_title: "Delete saved devices?",
      acc_delete_text: "Your saved devices and passkeys are deleted from {site}. This can't be undone.",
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
      dev_saving: "正在保存到账户…", dev_unsynced: "尚未保存到账户。", dev_retry: "重试",
      dev_nostore: "这个浏览器无法写入存储，对此列表的更改只保留到此页面刷新或关闭为止。",
      dev_disk_account: "这个浏览器无法把列表写入存储，刷新后会从账户重新取回。",
      dev_disk_lost: "这个浏览器无法把更改写入存储，保存到账户之前刷新或关闭此页面会丢失这些更改。",
      dev_vault_gone: "账户中保存的设备已被删除，此列表现在只保存在这个浏览器里。",
      dev_recover_title: "保留这些设备？",
      dev_recover_text: "这个浏览器里有账户中没有或与账户不同的设备：{names}。它们可能是离线时在此添加或更改的，也可能已在另一个浏览器中移除。",
      dev_recover_keep: "保留", dev_recover_keep_sub: "按这个浏览器中的内容保存到账户",
      dev_recover_drop: "移除", dev_recover_drop_sub: "账户中的列表保持不变",
      dev_open_none: "未打开设备。再次选择“打开”即可重试。",
      forget_failed: "无法清除这个浏览器存储的数据，请在浏览器设置中清除本站数据。",
      dev_update_title: "更新 {name}？",
      dev_link_title: "把 {peer} 连接到 {name}？", dev_link_text: "{name} 将可以打开 {peer}。", dev_link_go: "连接",
      dev_link_self_title: "请先添加发起连接的设备",
      dev_link_self_text: "这个浏览器的“你的设备”里还没有发起连接的设备。输入它显示的登录码，添加后两台设备就会连接。",
      dev_link_peer_title: "请先添加它发现的设备",
      dev_link_peer_text: "这个浏览器的“你的设备”里还没有它发现的设备。输入它显示的登录码，添加后两台设备就会连接。",
      dev_link_both_title: "请先添加这两台设备",
      dev_link_both_text: "这个浏览器的“你的设备”里两台设备都还没有。先输入其中一台显示的登录码，添加后本页会接着请你添加另一台。",
      dev_link_missing_go: "输入它的登录码",
      back_title: "返回设备？", back_text: "你已登录 {host}。由于登录开始后这个浏览器的账户已更改，它没有添加到“你的设备”。", back_go: "返回",
      back_claim_text: "你已登录 {host}。由于这个浏览器随后开始添加另一台设备，它没有添加到“你的设备”。",
      old_title: "重新添加？", old_text: "你已登录 {host}。这次登录开始于本站更新之前，无法与你的账户对应，因此没有添加到“你的设备”。如需添加，请输入设备上的新登录码（在设备上运行 sudo zerodesk -signin-code）。",
      old_back: "返回设备", old_code: "输入新的登录码", old_code_sub: "添加到“你的设备”",
      dev_added: "已添加 {name}。", dev_confirm_title: "添加这台设备？", dev_confirm_text: "{name}，地址 {host}",
      dev_remove_title: "移除 {name}？", dev_remove_text: "设备本身不受影响，只是这个列表不再记住它。",
      add_title: "添加设备", add_guide: "引导", step1: "选择", step2: "设置", step3: "登录",
      type_linux_sub: "任何 Linux 电脑或云服务器", type_pi_sub: "新卡，装 Raspberry Pi OS", type_cp0_sub: "从它的商店安装",
      linux_run: "在设备上运行一次：从你的电脑通过 SSH，或在服务商的网页控制台里。", linux_note: "命令中含一次性认领钥匙，24 小时后失效，请勿分享。",
      agent_host: "设备的 SSH 地址", agent_host_example: "root@<设备 IP>",
      linux_curl: "设备上没有 curl（Kali 等精简系统）？先安装：sudo apt install -y curl，或用 dnf、apk、pacman、zypper。", agent_copy: "复制给 AI 助手的提示",
      agent_prompt: "帮我在服务器 {host} 上安装 ZeroDesk。先运行 `curl -fsSL {base}/install/agent.md`，严格按输出的内容操作。通过 SSH 登录那台服务器来安装，不要安装在你正在运行的这台电脑上。认领钥匙是 {claim}。完成后告诉我 ZERODESK_SIGNIN_URL，以及端口能否从互联网访问。",
      agent_mode: "这个 ZeroDesk 使用自己的签发服务器：同时加上 --https=server --cert-server {server}。",
      agent_secret: "我还选择了{what}：运行安装前再向我索取，用 {flag} 传入，不要复述。",
      agent_ts: " Tailscale 身份验证密钥", agent_cf: " Cloudflare Tunnel 令牌",
      options: "选项", opt_tailscale: "Tailscale 身份验证密钥",
      opt_tailscale_hint: "用于在任何地方访问。在 Tailscale 管理后台创建一次性、预批准的密钥。",
      opt_cf: "Cloudflare Tunnel 令牌", opt_cf_hint: "用于以你自己的域名发布。",
      opt_private: "这些只留在这个浏览器和设备上。",
      opt_bad_ts: "Tailscale 身份验证密钥以 tskey- 开头。", opt_bad_cf: "这个令牌看起来不对。",
      pi_1: "用 Raspberry Pi Imager 把 Raspberry Pi OS Lite 写入存储卡，在“操作系统自定义”里设好 Wi-Fi 和用户。",
      pi_2: "把 zerodesk.txt 和 vendor-data 两个文件复制到卡的 boot 分区（bootfs）。", pi_3: "把卡插进树莓派并开机。",
      pi_download: "下载 zerodesk.txt", pi_vendor: "下载 vendor-data",
      cp0_1: "从它的商店安装 ZeroDesk 并打开。", cp0_2: "输入它屏幕上的登录码。", cp0_go: "输入登录码",
      cp0_own: "让它改用本站：在它的终端里或通过 SSH 运行一次以下命令。",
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
      working: "正在核对…", opening: "正在打开设备…", finding: "正在查找设备…",
      pick_title: "选择地址", pick_text: "设备的各个地址都没有从本浏览器得到响应。请选择一个地址尝试打开。",
      pick_lan: "局域网", pick_ts: "Tailscale", pick_net: "互联网", pick_other: "地址",
      pick_again: "选择地址", pick_none: "未打开设备。请选择一个地址再试。",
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
      acc_nostore: "这个浏览器无法写入存储，登录状态只保留到此页面刷新或关闭为止。",
      acc_add_passkey: "添加通行密钥", acc_passkey_added: "已添加通行密钥。",
      acc_passkey_noprf: "这个通行密钥无法保存你的密钥，请改用账户密钥。",
      acc_passkey_fail: "通行密钥未成功。", acc_passkey_unsupported: "这个浏览器不支持通行密钥。",
      acc_signout: "在此浏览器退出", acc_signout_title: "在此浏览器退出？",
      acc_signout_text: "你的设备会从这个浏览器移除，仍保存在账户密钥下。",
      acc_signout_unsynced: "有些更改尚未保存到账户，退出后它们会从这个浏览器中移除。",
      acc_signout_recover: "这个浏览器里还有账户中没有的设备：{names}，它们只保存在这里。",
      acc_signout_keep: "先保存再退出", acc_signout_keep_sub: "先保存到账户",
      acc_signout_drop: "退出并移除", acc_signout_drop_sub: "从这个浏览器中删除",
      acc_signout_kept_unsaved: "它们尚未保存到账户，因此这个浏览器仍保持登录，请重试。",
      acc_delete: "删除已保存的设备", acc_delete_title: "删除已保存的设备？",
      acc_delete_text: "你保存的设备和通行密钥将从 {site} 删除，无法撤销。",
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
      dev_saving: "アカウントに保存しています…", dev_unsynced: "まだアカウントに保存されていません。", dev_retry: "再試行",
      dev_nostore: "このブラウザはストレージに書き込めません。この一覧への変更は、このタブを再読み込みするか閉じるまでしか残りません。",
      dev_disk_account: "このブラウザは一覧をストレージに書き込めませんでした。再読み込みするとアカウントから取り戻します。",
      dev_disk_lost: "このブラウザは変更をストレージに書き込めませんでした。アカウントに保存される前にこのタブを再読み込みするか閉じると、変更は失われます。",
      dev_vault_gone: "アカウントに保存したデバイスは削除されました。この一覧はこのブラウザにだけ残ります。",
      dev_recover_title: "これらのデバイスを残しますか？",
      dev_recover_text: "このブラウザには、アカウントにないデバイス、またはアカウントと内容が異なるデバイスがあります：{names}。オフライン中にここで追加・変更したか、別のブラウザで削除した可能性があります。",
      dev_recover_keep: "残す", dev_recover_keep_sub: "このブラウザの内容でアカウントに保存します",
      dev_recover_drop: "削除", dev_recover_drop_sub: "アカウントの一覧はそのままです",
      dev_open_none: "開きませんでした。もう一度「開く」を選ぶと再試行します。",
      forget_failed: "このブラウザの保存データを消去できませんでした。ブラウザの設定でこのサイトのデータを消去してください。",
      dev_update_title: "{name} を更新しますか？",
      dev_link_title: "{peer} を {name} に接続しますか？", dev_link_text: "{name} から {peer} を開けるようになります。", dev_link_go: "接続",
      dev_link_self_title: "先に接続を始めたデバイスを追加してください",
      dev_link_self_text: "このブラウザの「あなたのデバイス」に、接続を始めたデバイスがまだありません。そのデバイスに表示されたサインインコードを入力すると、追加されて 2 台が接続されます。",
      dev_link_peer_title: "先に見つかったデバイスを追加してください",
      dev_link_peer_text: "このブラウザの「あなたのデバイス」に、見つかったデバイスがまだありません。そのデバイスに表示されたサインインコードを入力すると、追加されて 2 台が接続されます。",
      dev_link_both_title: "先に 2 台とも追加してください",
      dev_link_both_text: "このブラウザの「あなたのデバイス」に、どちらのデバイスもまだありません。まず一方に表示されたサインインコードを入力してください。追加されると、続けてもう一方の追加をご案内します。",
      dev_link_missing_go: "サインインコードを入力",
      back_title: "デバイスに戻りますか？", back_text: "{host} にサインインしています。サインインを始めた後にこのブラウザのアカウントが変わったため、「あなたのデバイス」には追加していません。", back_go: "戻る",
      back_claim_text: "{host} にサインインしています。その後このブラウザで別のデバイスの追加が始まったため、「あなたのデバイス」には追加していません。",
      old_title: "もう一度追加しますか？", old_text: "{host} にサインインしています。このサインインはサイトの更新前に始まったため、アカウントと照合できず、「あなたのデバイス」には追加していません。追加するには、デバイスの新しいサインインコードを入力してください（デバイスで sudo zerodesk -signin-code を実行）。",
      old_back: "デバイスに戻る", old_code: "新しいサインインコードを入力", old_code_sub: "「あなたのデバイス」に追加します",
      dev_added: "{name} を追加しました。", dev_confirm_title: "このデバイスを追加しますか？", dev_confirm_text: "{name}（{host}）",
      dev_remove_title: "{name} を削除しますか？", dev_remove_text: "デバイス自体はそのままで、この一覧から外れるだけです。",
      add_title: "デバイスを追加", add_guide: "ガイド", step1: "選ぶ", step2: "設定", step3: "サインイン",
      type_linux_sub: "Linux コンピューターやクラウドサーバー", type_pi_sub: "Raspberry Pi OS の新しいカード", type_cp0_sub: "ストアから",
      linux_run: "デバイスで一度だけ実行します：あなたのコンピューターから SSH で、またはプロバイダーの Web コンソールで。", linux_note: "24 時間で期限切れになるワンタイムの登録キーが含まれています。共有しないでください。",
      agent_host: "デバイスの SSH アドレス", agent_host_example: "root@<デバイスの IP>",
      linux_curl: "デバイスに curl がない場合（Kali などの最小構成）は先にインストールします：sudo apt install -y curl、または dnf、apk、pacman、zypper。", agent_copy: "AI エージェント用のプロンプトをコピー",
      agent_prompt: "サーバー {host} に ZeroDesk をインストールしてください。まず `curl -fsSL {base}/install/agent.md` を実行し、表示された手順にそのまま従ってください。インストールは SSH でそのサーバーにログインして行い、あなたが動いているこのコンピューターにはインストールしないでください。登録キーは {claim} です。終わったら ZERODESK_SIGNIN_URL と、ポートにインターネットから届くかどうかを教えてください。",
      agent_mode: "この ZeroDesk は独自の発行サーバーを使います。--https=server --cert-server {server} も付けてください。",
      agent_secret: "{what}も使います。インストールを実行する直前に私に尋ね、{flag} で渡し、繰り返し表示しないでください。",
      agent_ts: "Tailscale 認証キー", agent_cf: "Cloudflare Tunnel トークン",
      options: "オプション", opt_tailscale: "Tailscale 認証キー",
      opt_tailscale_hint: "どこからでも接続するため。Tailscale 管理コンソールで、1 回限り・事前承認済みのキーを作成します。",
      opt_cf: "Cloudflare Tunnel トークン", opt_cf_hint: "独自ドメインで公開する場合。",
      opt_private: "これらはこのブラウザとデバイスにだけ残ります。",
      opt_bad_ts: "Tailscale 認証キーは tskey- で始まります。", opt_bad_cf: "このトークンは正しくないようです。",
      pi_1: "Raspberry Pi Imager で Raspberry Pi OS Lite をカードに書き込み、OS のカスタマイズで Wi-Fi とユーザーを設定します。",
      pi_2: "zerodesk.txt と vendor-data の 2 つのファイルをカードの boot パーティション（bootfs）にコピーします。", pi_3: "カードを Raspberry Pi に挿して電源を入れます。",
      pi_download: "zerodesk.txt をダウンロード", pi_vendor: "vendor-data をダウンロード",
      cp0_1: "ストアから ZeroDesk をインストールして開きます。", cp0_2: "画面のサインインコードを入力します。", cp0_go: "サインインコードを入力",
      cp0_own: "このサイトを使うよう切り替えます。デバイスのターミナルか SSH で、次のコマンドを一度実行します。",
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
      working: "確認しています…", opening: "デバイスを開いています…", finding: "デバイスを探しています…",
      pick_title: "アドレスを選択", pick_text: "このブラウザからは、デバイスのどのアドレスも応答しませんでした。試すアドレスを選んでください。",
      pick_lan: "ローカルネットワーク", pick_ts: "Tailscale", pick_net: "インターネット", pick_other: "アドレス",
      pick_again: "アドレスを選択", pick_none: "デバイスを開きませんでした。アドレスを選んでもう一度お試しください。",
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
      acc_nostore: "このブラウザはストレージに書き込めません。サインインは、このタブを再読み込みするか閉じるまでしか続きません。",
      acc_add_passkey: "パスキーを追加", acc_passkey_added: "パスキーを追加しました。",
      acc_passkey_noprf: "このパスキーではキーを保存できません。アカウントキーを使ってください。",
      acc_passkey_fail: "パスキーを使えませんでした。", acc_passkey_unsupported: "このブラウザはパスキーに対応していません。",
      acc_signout: "このブラウザからサインアウト", acc_signout_title: "このブラウザからサインアウトしますか？",
      acc_signout_text: "このブラウザからデバイスが消えます。アカウントキーには保存されたままです。",
      acc_signout_unsynced: "まだアカウントに保存されていない変更があります。サインアウトすると、このブラウザから消えます。",
      acc_signout_recover: "このブラウザには、アカウントにないデバイスもあります：{names}。ここにしか保存されていません。",
      acc_signout_keep: "保存してからサインアウト", acc_signout_keep_sub: "先にアカウントに保存します",
      acc_signout_drop: "サインアウトして削除", acc_signout_drop_sub: "このブラウザから削除します",
      acc_signout_kept_unsaved: "まだアカウントに保存されていないため、このブラウザはサインインしたままです。もう一度お試しください。",
      acc_delete: "保存したデバイスを削除", acc_delete_title: "保存したデバイスを削除しますか？",
      acc_delete_text: "保存したデバイスとパスキーが {site} から削除されます。元に戻せません。",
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
  var K = {
    vault: "zd.vault", account: "zd.account", version: "zd.version", claim: "zd.claim", guide: "zd.guide.add", pending: "zd.pending",
    format: "zd.format", recover: "zd.recover", tag: "zd.account.tag"
  };
  // When localStorage is disabled or full, everything continues in memory
  // for this tab (and the page says so), instead of losing each write.
  // Memory lasts until the page is reloaded or closed.
  var mem = {};
  var storageBroken = false;
  // forgetFailed: a deletion could not be confirmed; the page says so.
  var forgetFailed = false;
  function breakStorage() {
    if (storageBroken) return;
    storageBroken = true;
    Object.keys(K).forEach(function (n) {
      var k = K[n];
      if (!(k in mem)) { try { mem[k] = localStorage.getItem(k); } catch (e) { mem[k] = null; } }
    });
  }
  function rawGet(key) {
    if (!storageBroken) {
      try { return localStorage.getItem(key); } catch (e) { breakStorage(); }
    }
    return key in mem ? mem[key] : null;
  }
  function load(key, fallback) {
    var v = rawGet(key);
    if (v === null || v === undefined) return fallback;
    try { return JSON.parse(v); } catch (e) { return fallback; }
  }
  function save(key, value) {
    var str = value === null || value === undefined ? null : JSON.stringify(value);
    if (str === null) { forget(key); return; }
    if (!storageBroken) {
      try { localStorage.setItem(key, str); return; } catch (e) { breakStorage(); }
    }
    mem[key] = str;
  }
  // forget deletes key from localStorage itself, also after a write failed
  // and the page went on in memory: the copy on disk would come back on
  // the next load. Only this deletion and a read-back afterwards decide
  // whether the key is gone, never what this tab saw before: another tab
  // may have written it since. When the read-back does not show it gone,
  // or cannot be made, the key reads as gone for the rest of this page's
  // life and forgetFailed is set, for the page to tell the user.
  function forget(key) {
    var gone = false;
    try { localStorage.removeItem(key); } catch (e) { /* the read-back decides */ }
    try { gone = localStorage.getItem(key) === null; } catch (e) { gone = false; }
    if (!gone) { breakStorage(); forgetFailed = true; }
    if (storageBroken) mem[key] = null;
    return gone;
  }
  // onDisk: key's value here is the one in localStorage, so a reload
  // keeps it.
  function onDisk(key) {
    if (!storageBroken) return true;
    try { return localStorage.getItem(key) === rawGet(key); } catch (e) { return false; }
  }
  try { localStorage.setItem("zd.probe", "1"); localStorage.removeItem("zd.probe"); } catch (e) { breakStorage(); }
  function session(key, value) {
    try {
      if (arguments.length === 1) { var v = sessionStorage.getItem(key); return v === null ? null : JSON.parse(v); }
      if (value === null) sessionStorage.removeItem(key); else sessionStorage.setItem(key, JSON.stringify(value));
    } catch (e) { return null; }
  }

  // --------------------------------------------------------------- bytes
  var enc = new TextEncoder();
  // utf8Len counts bytes of UTF-8, as Go's len does.
  function utf8Len(s) { return enc.encode(String(s)).length; }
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
  // addressesOf returns a device's addresses in the order to try them: url
  // first, then the others it reported ("urls"). Only names of the same
  // device are kept (the same <id>.<domain>, any port), so a device's token
  // never goes to another host.
  function addressesOf(d) {
    var first = new URL(d.url).href, base = deviceBase(first), out = [first];
    (Array.isArray(d.urls) ? d.urls : []).forEach(function (u) {
      try { u = deviceURL(u); } catch (e) { return; }
      if (base && deviceBase(u) === base && out.length < MAX_ADDRESSES && out.indexOf(u) < 0) out.push(u);
    });
    return out;
  }
  function cleanDevice(d) {
    var c = { id: d.id, name: String(d.name || d.id).slice(0, 80), url: new URL(d.url).href, token: d.token, public: !!d.public };
    var urls = addressesOf(d);
    if (urls.length > 1) c.urls = urls;
    return c;
  }
  function mergeDevices(a, b) {
    // b wins for the same id; order: a first, then new ones from b.
    var byId = {}, order = [];
    a.concat(b).forEach(function (d) { if (validDevice(d)) { if (!(d.id in byId)) order.push(d.id); byId[d.id] = cleanDevice(d); } });
    return order.map(function (id) { return byId[id]; });
  }

  // Changes made in this browser that the vault does not have yet: the
  // devices added or replaced here, and the ids removed here. Only these
  // go into the vault; everything else comes from it. So a browser with
  // an old list cannot bring back a device removed elsewhere or put an old
  // token over a new one, and a vault deleted elsewhere is not rebuilt.
  function pending() {
    var p = load(K.pending, null);
    return {
      put: p && p.put && typeof p.put === "object" ? p.put : {},
      del: p && Array.isArray(p.del) ? p.del : []
    };
  }
  function setPending(p) { save(K.pending, Object.keys(p.put).length || p.del.length ? p : null); }
  function hasPending() { var p = pending(); return Object.keys(p.put).length > 0 || p.del.length > 0; }
  function applyPending(base, p) {
    var seen = {}, out = [];
    base.forEach(function (d) {
      if (!validDevice(d) || seen[d.id] || p.del.indexOf(d.id) >= 0) return;
      seen[d.id] = true;
      out.push(cleanDevice(validDevice(p.put[d.id]) ? p.put[d.id] : d));
    });
    Object.keys(p.put).forEach(function (id) {
      var d = p.put[id];
      if (seen[id] || !validDevice(d) || d.id !== id || p.del.indexOf(id) >= 0) return;
      seen[id] = true;
      out.push(cleanDevice(d));
    });
    return out;
  }
  // Called when the user puts this browser's list into an account.
  function markAllPending() {
    var p = pending();
    localDevices().forEach(function (d) { if (validDevice(d)) p.put[d.id] = cleanDevice(d); });
    setPending(p);
  }

  // Each sign-in, sign-out, deletion or account change starts a new
  // generation; a sync from an older one commits nothing.
  var generation = 0;
  // Until the first sync of this page load answers, a signed-in list is
  // not known to match the vault.
  var syncState = load(K.account, null) ? "saving" : "saved"; // "saving" | "saved" | "failed"
  var syncSeq = 0;
  var syncing = Promise.resolve();
  function sync(opts) {
    var seq = ++syncSeq;
    if (load(K.account, null)) { syncState = "saving"; renderDevices(); }
    var run = syncing.then(function () { return doSync(opts || {}); });
    syncing = run.then(function () {}, function () {});
    // Each sync that settles is announced, for testdata/browser-check.mjs.
    var announce = function (r) { window.dispatchEvent(new CustomEvent("zd-sync", { detail: String(r) })); };
    run.then(announce, function () { announce("error"); });
    run.then(function (r) {
      if (r === "ok") offerRecovery();
      if (seq !== syncSeq) return;
      syncState = r === "failed" ? "failed" : "saved";
      renderDevices();
    }, function () {
      if (seq !== syncSeq) return;
      syncState = "failed";
      renderDevices();
    });
    return run;
  }
  async function readRemote(v) {
    var r = await api("GET", "/v1/vaults/" + v.id, undefined, vaultHeaders(v));
    if (r.status === 404) return { devices: [], updated: 0, found: false };
    if (r.status !== 200) throw new Error("vault read " + r.status);
    var plain = await open(v.key, unb64url(r.data.blob), enc.encode(v.id));
    var doc = JSON.parse(dec.decode(plain));
    return { devices: Array.isArray(doc.devices) ? doc.devices : [], updated: r.data.updated, found: true };
  }
  // writeRemote encrypts devices and puts them in the vault, unless live()
  // has turned false by the time the encryption is done (a sign-out, a
  // deletion or another account meanwhile): then it sends nothing and
  // resolves null.
  async function writeRemote(v, devices, prev, live) {
    var blob = b64url(await seal(v.key, enc.encode(JSON.stringify({ v: 1, devices: devices })), enc.encode(v.id)));
    if (!live()) return null;
    return api("PUT", "/v1/vaults/" + v.id, { blob: blob, prev_updated: prev }, vaultHeaders(v));
  }
  // Returns "none" (no account), "ok", "stale" (superseded), "gone" (the
  // vault was deleted elsewhere); throws when the vault can't be reached.
  // opts.create: the user is creating this vault (the only time a missing
  // vault may be written).
  async function doSync(opts) {
    var key = load(K.account, null);
    if (!key) return "none";
    var gen = generation;
    var live = function () { return gen === generation && load(K.account, null) === key; };
    var v = await deriveVault(key);
    for (var attempt = 0; attempt < 4; attempt++) {
      var snap = pending();
      var remote = await readRemote(v);
      if (!live()) return "stale";
      if (!remote.found && !opts.create) { vaultGone(); return "gone"; }
      var merged = applyPending(remote.devices, snap);
      if (remote.found && JSON.stringify(merged) === JSON.stringify(applyPending(remote.devices, { put: {}, del: [] }))) {
        commitSync(merged, remote.updated, snap);
        return "ok";
      }
      var w = await writeRemote(v, merged, remote.found ? remote.updated : 0, live);
      if (!w || !live()) return "stale";
      if (w.status === 200) { commitSync(merged, w.data.updated, snap); return "ok"; }
      if (w.status === 404 && !opts.create) { vaultGone(); return "gone"; }
      if (w.status !== 409) throw new Error("vault write " + w.status);
    }
    throw new Error("vault keeps changing");
  }
  // The vault now holds merged: drop the changes it includes, keep any
  // made while the request was out, and show the result.
  function commitSync(merged, version, snap) {
    var p = pending();
    Object.keys(snap.put).forEach(function (id) {
      if (p.put[id] && JSON.stringify(p.put[id]) === JSON.stringify(snap.put[id])) delete p.put[id];
    });
    p.del = p.del.filter(function (id) { return snap.del.indexOf(id) < 0; });
    setPending(p);
    setLocalDevices(applyPending(merged, p));
    save(K.version, version);
  }
  // A sign-in or claim started here saves the device it brings back
  // without asking only into the account that was signed in when it
  // started. Each sign-in to an account gets a random tag (zd.account.tag,
  // not derived from the key); sign-out removes it, so signing out, or in
  // to another account, in this tab or another, never matches an older
  // tag. "none": no account.
  function accountTag() {
    if (!load(K.account, null)) return "none";
    var tag = load(K.tag, null);
    if (typeof tag !== "string" || !tag) { tag = b64url(randomBytes(12)); save(K.tag, tag); }
    return tag;
  }
  // setAccount signs this browser in to key with a new tag, and drops the
  // automatic save of a claim started before.
  function setAccount(key) {
    save(K.account, key); save(K.tag, b64url(randomBytes(12)));
    dropClaimAccount();
  }
  function dropClaimAccount() {
    var c = load(K.claim, null);
    if (c && typeof c === "object" && (c.account !== "" || c.owner !== "")) save(K.claim, Object.assign({}, c, { account: "", owner: "" }));
  }
  // accountId is a non-secret identifier of an account key, checked
  // against the key actually in use: the first 16 bytes of SHA-256 of
  // "zerodesk.cc/v1/account-id\n" + key, hex; "none" without a key. It
  // stays in this browser. A tag alone is not enough: a page of an older
  // version changes zd.account without knowing the tag.
  async function accountId(key) {
    if (!key) return "none";
    return hex(new Uint8Array(await crypto.subtle.digest("SHA-256", enc.encode("zerodesk.cc/v1/account-id\n" + key))).slice(0, 16));
  }
  // ownership is {tag, id} of the account signed in now, or null when it
  // changed while being worked out.
  async function ownership() {
    var key = load(K.account, null), tag = accountTag();
    var id = await accountId(key);
    return load(K.account, null) === key && accountTag() === tag ? { tag: tag, id: id } : null;
  }
  // ownerCheck returns a test, synchronous so that nothing can come
  // between it and a write, of whether o (the ownership a sign-in
  // recorded when it started) is the account in use: the same tag and the
  // same key. Missing, revoked ("") or mismatched: false.
  async function ownerCheck(o) {
    var key = load(K.account, null);
    var id = await accountId(key);
    var test = function () {
      return !!o && typeof o.tag === "string" && !!o.tag && typeof o.id === "string" && !!o.id &&
        load(K.account, null) === key && accountTag() === o.tag && id === o.id;
    };
    test.key = key;
    return test;
  }
  // signOutLocally forgets the account here. It reports false when some
  // of it could not be confirmed gone from this browser's storage.
  function signOutLocally(keepDevices) {
    generation++;
    dropClaimAccount();
    cancelOpen();
    recoveryLater = false;
    forgetFailed = false;
    if (keepDevices) {
      // The list stays in this browser only, with any copy kept for the
      // user to decide on (see migrate).
      var r = load(K.recover, null);
      if (r && Array.isArray(r.devices)) setLocalDevices(mergeDevices(localDevices(), r.devices));
    }
    save(K.account, null); save(K.tag, null); save(K.version, null); save(K.pending, null); save(K.format, null); save(K.recover, null);
    if (!keepDevices) save(K.vault, null);
    syncState = "saved";
    return !forgetFailed;
  }
  function vaultGone() {
    var ok = signOutLocally(true);
    renderAccount(); renderDevices();
    say("dev-status", ok ? t.dev_vault_gone : t.dev_vault_gone + " " + t.forget_failed, true);
  }

  // Browsers signed in with an older version kept only the list (zd.vault),
  // without zd.pending: a device added there while offline is in the list
  // and nowhere else, and so is a device removed in another browser since.
  // The two cannot be told apart. Before the first sync replaces the list
  // with the vault's, a copy is kept (zd.recover); after it, the user
  // decides about the devices only that copy has. zd.format marks a
  // browser that keeps zd.pending.
  var FORMAT = 2;
  function migrate() {
    if (!load(K.account, null) || load(K.format, 0) >= FORMAT) return;
    var list = localDevices();
    if (list.length && !load(K.recover, null)) save(K.recover, { v: 1, devices: list });
    save(K.format, FORMAT);
  }
  // recoverable: the kept devices that the list does not have as they are.
  function recoverable() {
    var r = load(K.recover, null);
    if (!r || !Array.isArray(r.devices)) return [];
    var have = {};
    localDevices().forEach(function (d) { have[d.id] = JSON.stringify(cleanDevice(d)); });
    return r.devices.filter(validDevice).map(cleanDevice).filter(function (d) { return have[d.id] !== JSON.stringify(d); });
  }
  // recoveryBinding records which account and which kept copy a question
  // about that copy was asked for; still() turns false when this tab or
  // another one has since signed out, changed account, or settled the
  // copy. Nothing is written for a question that no longer applies.
  function recoveryBinding() {
    var key = load(K.account, null), gen = generation, copy = rawGet(K.recover);
    return { still: function () { return !!key && load(K.account, null) === key && generation === gen && rawGet(K.recover) === copy; } };
  }
  // keepRecovered puts the kept devices into the account's changes and
  // syncs them; it returns the sync.
  function keepRecovered(extra) {
    var p = pending();
    extra.forEach(function (d) { p.put[d.id] = d; p.del = p.del.filter(function (id) { return id !== d.id; }); });
    setPending(p);
    setLocalDevices(applyPending(localDevices(), p));
    save(K.recover, null);
    renderDevices();
    return sync();
  }
  function recoverNames(extra) { return extra.map(function (d) { return d.name; }).join(", "); }
  var offering = false, recoveryLater = false;
  async function offerRecovery() {
    if (offering || recoveryLater || !load(K.account, null) || !load(K.recover, null)) return;
    var extra = recoverable();
    if (!extra.length) { save(K.recover, null); return; }
    offering = true;
    var bound = recoveryBinding();
    var n;
    try {
      n = await choose({
        title: t.dev_recover_title,
        text: fmt(t.dev_recover_text, { names: recoverNames(extra) }),
        choices: [{ title: t.dev_recover_keep, sub: t.dev_recover_keep_sub }, { title: t.dev_recover_drop, sub: t.dev_recover_drop_sub }]
      });
    } finally { offering = false; }
    if (!bound.still()) return; // asked for another account or copy: the next sync asks again if it applies
    if (n === 0) {
      keepRecovered(extra);
    } else if (n === 1) {
      save(K.recover, null);
    } else {
      recoveryLater = true; // the copy stays; the next visit asks again
    }
  }

  // account, when given: the account key the save was approved for; with
  // another one in use, nothing is written.
  function addDevice(d, account) {
    if (!validDevice(d)) return false;
    if (account !== undefined && load(K.account, null) !== account) return false;
    setLocalDevices(mergeDevices(localDevices(), [d]));
    if (load(K.account, null)) {
      var p = pending();
      p.put[d.id] = cleanDevice(d);
      p.del = p.del.filter(function (id) { return id !== d.id; });
      setPending(p);
      sync();
    }
    renderDevices();
    return true;
  }
  function removeDevice(id) {
    if (openState && openState.id === id) cancelOpen();
    setLocalDevices(localDevices().filter(function (d) { return d.id !== id; }));
    if (load(K.account, null)) {
      var p = pending();
      delete p.put[id];
      if (p.del.indexOf(id) < 0) p.del.push(id);
      setPending(p);
      sync();
    }
    renderDevices();
  }

  // ------------------------------------------------------------- dialog
  var dialog = $("dialog");
  // One question at a time: a second one waits until the first is answered.
  var dialogQueue = Promise.resolve();
  function queued(fn) {
    var run = dialogQueue.then(fn);
    dialogQueue = run.then(function () {}, function () {});
    return run;
  }
  function ask(opts) { return queued(function () { return askNow(opts); }); }
  function askNow(opts) {
    return new Promise(function (resolve) {
      $("dialog-title").textContent = opts.title || "";
      $("dialog-text").textContent = opts.text || "";
      $("dialog-text").hidden = !opts.text;
      $("dialog-key").hidden = !opts.key;
      $("dialog-key-text").textContent = opts.key || "";
      $("dialog-choices").hidden = true;
      $("dialog-choices").textContent = "";
      $("dialog-ok").hidden = false;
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
  // choose: the same dialog with one button per choice ({title, sub});
  // resolves with the index picked, or -1.
  function choose(opts) { return queued(function () { return chooseNow(opts); }); }
  function chooseNow(opts) {
    return new Promise(function (resolve) {
      $("dialog-title").textContent = opts.title || "";
      $("dialog-text").textContent = opts.text || "";
      $("dialog-text").hidden = !opts.text;
      $("dialog-key").hidden = true;
      var box = $("dialog-choices");
      box.textContent = "";
      opts.choices.forEach(function (c, i) {
        var b = document.createElement("button");
        b.className = "type"; b.value = "pick:" + i;
        var tt = document.createElement("span"); tt.className = "type-t"; tt.textContent = c.title;
        var ts = document.createElement("span"); ts.className = "type-s"; ts.textContent = c.sub;
        b.appendChild(tt); b.appendChild(ts);
        box.appendChild(b);
      });
      box.hidden = false;
      $("dialog-ok").hidden = true;
      $("dialog-cancel").hidden = false;
      $("dialog-cancel").textContent = t.cancel;
      dialog.returnValue = "";
      var done = function () {
        dialog.removeEventListener("close", done);
        var m = /^pick:(\d+)$/.exec(dialog.returnValue);
        resolve(m ? Number(m[1]) : -1);
      };
      dialog.addEventListener("close", done);
      if (typeof dialog.showModal === "function") dialog.showModal(); else resolve(0);
    });
  }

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
  // Before leaving for a device after a code or claim sign-in, remember
  // that one visit: the origins of the device's addresses, its id (from
  // the names), and a random one-time state that goes along in the q/code
  // fragment. The device hands the state back in "#add=". That return is
  // accepted without asking only with a matching, unused state, from one
  // of those origins, for that id, within 10 minutes; the record is then
  // gone. Anything else asks first.
  var EXPECT_FOR = 10 * 60 * 1000;
  var MAX_ADDRESSES = 8;
  function deviceIdOf(url) {
    // <label>.<id>.<domain> or <id>.<domain>; a dashed address label is
    // never 12 base32 characters.
    var labels = new URL(url).hostname.split(".");
    for (var i = 0; i < Math.min(2, labels.length); i++) if (/^[a-z2-7]{12}$/.test(labels[i])) return labels[i];
    return "";
  }
  // deviceBase is "<id>.<domain>" of a device's name, "" when it has none.
  function deviceBase(url) {
    var labels = new URL(url).hostname.split(".");
    for (var i = 0; i < Math.min(2, labels.length); i++) if (/^[a-z2-7]{12}$/.test(labels[i])) return labels.slice(i).join(".");
    return "";
  }
  // Sign-ins and connections on their way are kept in this tab's
  // sessionStorage, each with the time it started: "zd.expect" (the visits
  // above, with the claim key of a claim sign-in) for EXPECT_FOR,
  // "zd.link" (a "#connect=" waiting for a device to be added) and
  // "zd.connect" ("Connect them" under way, device ids only) for
  // PENDING_LINK_FOR. A record is erased when it is used, and when it
  // expires: at once if this site is open in the tab then, else as soon as
  // a page of this site loads in the tab again. The claim key in
  // localStorage (zd.claim) goes the same way after 24 hours.
  var PENDING_LINK_FOR = 30 * 60 * 1000;
  var CLAIM_FOR = 24 * 3600 * 1000;
  var pruneTimer = 0;
  function liveRecord(r, ttl, now) { return !!r && typeof r.at === "number" && now - r.at < ttl && now >= r.at - 60000; }
  function pruneRecords() {
    var now = Date.now(), next = Infinity;
    var until = function (at, ttl) { next = Math.min(next, at + ttl); };
    var ex = session("zd.expect");
    if (ex !== null) {
      var live = (Array.isArray(ex) ? ex : []).filter(function (e) { return liveRecord(e, EXPECT_FOR, now) && e.state && Array.isArray(e.origins); });
      if (live.length !== (Array.isArray(ex) ? ex.length : -1)) session("zd.expect", live.length ? live : null);
      live.forEach(function (e) { until(e.at, EXPECT_FOR); });
    }
    ["zd.link", "zd.connect"].forEach(function (k) {
      var r = session(k);
      if (r === null) return;
      if (liveRecord(r, PENDING_LINK_FOR, now)) until(r.at, PENDING_LINK_FOR); else session(k, null);
    });
    var c = load(K.claim, null);
    if (c !== null) {
      if (c && validCrockford(String(c.code), 16) && liveRecord({ at: c.created }, CLAIM_FOR, now)) until(c.created, CLAIM_FOR);
      else save(K.claim, null);
    }
    clearTimeout(pruneTimer);
    if (next !== Infinity) pruneTimer = setTimeout(pruneRecords, Math.min(Math.max(next - now, 0) + 50, 2147483647));
  }
  function liveExpected() {
    pruneRecords();
    return session("zd.expect") || [];
  }
  // used: the address this browser opened, which answered from here.
  // own: the ownership of the sign-in (the claim's, or that of a code
  // when it was entered), never read again here.
  function expect(urls, state, claim, used, own) {
    var list = liveExpected();
    list.push({ origins: urls.map(function (u) { return new URL(u).origin; }), id: deviceIdOf(urls[0]), state: state, claim: claim || "", used: used ? new URL(used).origin : "", account: own && own.tag || "", owner: own && own.id || "", at: Date.now() });
    session("zd.expect", list.slice(-8));
    pruneRecords();
  }
  // takeExpected returns the remembered visit the "#add=" for d with this
  // state answers, and forgets it; null when there is none.
  function takeExpected(d, state) {
    var o = new URL(d.url).origin, id = deviceIdOf(d.url);
    var list = liveExpected();
    var i = -1;
    if (typeof state === "string" && state && id && id === d.id) {
      list.forEach(function (e, n) { if (i < 0 && e.state === state && e.id === id && e.origins.indexOf(o) >= 0) i = n; });
    }
    var hit = i >= 0 ? list.splice(i, 1)[0] : null;
    session("zd.expect", list.length ? list : null);
    return hit;
  }
  // The device came back with "#add=" and was added: the claim key that
  // set it up is used up. Visits remembered for it go too.
  function returned(id, hit) {
    var list = liveExpected();
    var claims = list.filter(function (e) { return e.id === id && e.claim; }).map(function (e) { return e.claim; });
    if (hit && hit.claim) claims.push(hit.claim);
    var rest = list.filter(function (e) { return e.id !== id; });
    session("zd.expect", rest.length ? rest : null);
    var c = load(K.claim, null);
    if (c && claims.indexOf(c.code) >= 0) save(K.claim, null);
  }
  function deviceURL(raw) {
    var url = new URL(raw);
    if (url.protocol !== "https:" || url.pathname !== "/" || url.search || url.hash || url.username || url.password) throw new Error("bad address");
    return url.href;
  }
  // decryptTarget opens a code or claim blob: {"v":1,"url":…} or, from a
  // device with several HTTPS addresses, {"v":1,"url":…,"urls":[…]} with
  // the preferred one first. It returns the addresses to try, in order:
  // url first, then the others of the same device.
  function decryptTarget(encKey, blob) {
    return open(encKey, unb64url(blob)).then(function (plain) {
      var msg = JSON.parse(dec.decode(plain));
      if (msg.v !== 1) throw new Error("bad payload");
      var first = deviceURL(msg.url);
      var id = deviceIdOf(first);
      var out = [first];
      (Array.isArray(msg.urls) ? msg.urls : []).forEach(function (u) {
        try { u = deviceURL(u); } catch (e) { return; }
        if (out.length < MAX_ADDRESSES && out.indexOf(u) < 0 && deviceIdOf(u) === id) out.push(u);
      });
      return out;
    });
  }
  // answers: does the device answer at url within ms? An opaque request
  // without credentials: only whether the name resolves and TLS works.
  // signal, when given, ends the check early (false).
  function answers(url, ms, signal) {
    var ctl = new AbortController();
    var stop = function () { ctl.abort(); };
    if (signal) { if (signal.aborted) return Promise.resolve(false); signal.addEventListener("abort", stop); }
    var timer = setTimeout(stop, ms || 3000);
    return fetch(url + "api/hello", { mode: "no-cors", cache: "no-store", credentials: "omit", referrerPolicy: "no-referrer", signal: ctl.signal })
      .then(function () { return true; }, function () { return false; })
      .finally(function () { clearTimeout(timer); if (signal) signal.removeEventListener("abort", stop); });
  }
  // addressChoice describes one address for the chooser: which network it
  // is on, and the address itself (decoded from the dashed name).
  function addressChoice(url) {
    var host = new URL(url).hostname, label = host.split(".")[0];
    var v4 = /^(\d{1,3})-(\d{1,3})-(\d{1,3})-(\d{1,3})$/.exec(label);
    if (v4) {
      var a = Number(v4[1]), b = Number(v4[2]), ip = v4.slice(1).join(".");
      var lan = a === 10 || (a === 172 && b >= 16 && b < 32) || (a === 192 && b === 168);
      var ts = a === 100 && b >= 64 && b < 128;
      return { title: lan ? t.pick_lan : ts ? t.pick_ts : t.pick_net, sub: ip };
    }
    if (/^[0-9a-f-]+$/.test(label) && label.indexOf("-") >= 0 && !/^[a-z2-7]{12}$/.test(label)) {
      return { title: t.pick_net, sub: label.replace(/--/, "::").replace(/-/g, ":") };
    }
    if (label === deviceIdOf(url)) return { title: t.pick_net, sub: host };
    return { title: t.pick_other, sub: host };
  }
  // own: for a code, its ownership when it was entered; a claim's is the
  // claim's own (newClaim), as it stands now.
  function goSignIn(url, urls, proof, claim, own) {
    var state = b64url(randomBytes(16));
    var c = load(K.claim, null);
    if (claim) own = c && c.code === claim ? { tag: c.account || "", id: c.owner || "" } : null;
    expect(urls, state, claim, url, own);
    // The states this browser sent with the claim, for a receipt that
    // comes back after the visit above has expired (claimReceipt).
    if (claim && c && c.code === claim) save(K.claim, Object.assign({}, c, { states: (Array.isArray(c.states) ? c.states : []).concat([state]).slice(-8) }));
    // The fragment carries the proof and the state to the device; it never
    // reaches a server.
    location.assign(url + "q/code#p=" + proof + "&s=" + state);
  }
  // openDevice goes to the first of the device's addresses that answers
  // from this browser. One address is opened straight away; when none of
  // several answers, the user picks one. It resolves false when the user
  // cancels (nothing was opened), true when the page is leaving.
  async function openDevice(urls, proof, claim, progress, own) {
    var url = await pickAddress(urls, progress);
    if (!url) return false;
    if (progress) progress(t.opening);
    goSignIn(url, urls, proof, claim, own);
    return true;
  }
  // pickAddress returns the first of urls that answers from this browser;
  // when none of several does, the one the user picks, or "" when they
  // cancel. A single address is returned as it is. signal, when given,
  // stops it: it returns "" without asking.
  async function pickAddress(urls, progress, signal) {
    if (urls.length < 2) return urls[0];
    if (progress) progress(t.finding);
    for (var i = 0; i < urls.length; i++) {
      if (signal && signal.aborted) return "";
      if (await answers(urls[i], 3000, signal)) return signal && signal.aborted ? "" : urls[i];
    }
    if (signal && signal.aborted) return "";
    var n = await choose({ title: t.pick_title, text: t.pick_text, choices: urls.map(addressChoice) });
    return n < 0 || (signal && signal.aborted) ? "" : urls[n];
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
        openSaved(d);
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
    var state = storeState(), disk = diskState();
    var text = { local: t.dev_local, saving: t.dev_saving, failed: t.dev_unsynced, saved: t.dev_synced }[state];
    $("dev-store-text").textContent = disk === "nostore" ? t.dev_nostore : join(text, diskText(state, disk));
    $("dev-store-link").textContent = signed ? t.dev_synced_link : t.dev_local_link;
    $("dev-store-link").hidden = state === "failed";
    $("dev-store-retry").hidden = state !== "failed";
    $("dev-store").hidden = list.length === 0 && !signed && !storageBroken;
    $("dev-store").setAttribute("data-state", disk === "nostore" ? "nostore" : state);
    $("dev-store").setAttribute("data-disk", disk);
    renderAccountSync();
  }
  function join(a, b) { return b ? a + " " + b : a; }
  // storeState: where this browser's list stands, the same on Your devices
  // and Account: "local" (no account), "saving", "failed" (a sync failed or
  // a change is not in the vault yet) or "saved".
  function storeState() {
    if (!load(K.account, null)) return "local";
    if (syncState === "saving") return "saving";
    return syncState === "failed" || hasPending() ? "failed" : "saved";
  }
  // diskState: whether a reload finds in localStorage what this tab
  // holds. Two results are shown apart: this one (the write to this
  // browser's storage) and storeState (the sync with the account).
  //   "ok": nothing is held in memory only;
  //   "nostore": no account, and this browser can't write to its storage;
  //   "key": the account key itself is in memory only: a reload signs out;
  //   "list": the key is on disk, the list or the changes waiting for the
  //   account are not: a reload gets the account's list, and loses what
  //   was not saved there.
  function diskState() {
    if (!storageBroken) return "ok";
    if (!load(K.account, null)) return "nostore";
    if (!onDisk(K.account)) return "key";
    return onDisk(K.vault) && onDisk(K.pending) ? "ok" : "list";
  }
  // diskText is the sentence for disk next to the one for state.
  function diskText(state, disk) {
    if (disk === "key") return t.acc_nostore;
    if (disk === "list") return state === "saved" ? t.dev_disk_account : t.dev_disk_lost;
    return "";
  }
  function renderAccountSync() {
    var state = storeState(), disk = diskState();
    var text = { local: "", saving: t.dev_saving, failed: t.dev_unsynced, saved: t.acc_signed }[state];
    $("acc-sync-text").textContent = state === "local" ? "" : join(text, diskText(state, disk));
    $("acc-retry").hidden = state !== "failed";
    $("acc-sync").setAttribute("data-state", state);
    $("acc-sync").setAttribute("data-disk", disk);
  }
  // openSaved opens a saved device at the first of its addresses that
  // answers from here (the one that worked when it was added comes first).
  // Signing out, removing the device, or another account, in this tab or
  // another, ends it: its checks are cancelled, and right before leaving it
  // takes the token from the list as it is then, for the same account,
  // only if the address is still one of that device's.
  var opening = false, openState = null;
  function cancelOpen() {
    if (openState) openState.ctl.abort();
    openState = null;
  }
  // openCurrent: the device being opened as the list has it now, or null
  // when the open no longer applies.
  function openCurrent(st) {
    if (!st || openState !== st || st.ctl.signal.aborted || generation !== st.gen || load(K.account, null) !== st.account) return null;
    return localDevices().filter(function (x) { return validDevice(x) && x.id === st.id; })[0] || null;
  }
  window.addEventListener("storage", function (ev) {
    if (openState && (ev.key === null || ev.key === K.account || ev.key === K.vault) && !openCurrent(openState)) cancelOpen();
  });
  async function openSaved(d) {
    if (opening) return;
    opening = true;
    var st = openState = { id: d.id, gen: generation, account: load(K.account, null), ctl: new AbortController() };
    var progress = function (m) { if (openCurrent(st)) say("dev-status", m); };
    try {
      var url = await pickAddress(addressesOf(d), progress, st.ctl.signal);
      var now = openCurrent(st);
      if (!now) {
        var shown = $("dev-status").textContent;
        if (shown === t.finding || shown === t.opening) say("dev-status", "");
        return;
      }
      if (!url || addressesOf(now).indexOf(url) < 0) { say("dev-status", t.dev_open_none, true); return; }
      say("dev-status", t.opening);
      location.assign(url + "q/code#t=" + encodeURIComponent(now.token));
    } finally {
      opening = false;
      if (openState === st) openState = null;
    }
  }
  $("dev-store-retry").addEventListener("click", function () { sync(); });
  $("acc-retry").addEventListener("click", function () { sync(); });
  onShow.devices = renderDevices;

  // Connect them: visit each device with the others as peers. A device
  // takes at most 16 peers per link and at most 16 KiB of JSON, and
  // tokens of at most 256 characters (agent/https_api.go), so the peers
  // go in batches; each batch is one visit and its results are kept.
  // The device counts bytes of UTF-8 (Go's len), so this page does too.
  var LINK_MAX_PEERS = 16, LINK_MAX_JSON = 16000, LINK_MAX_TOKEN = 256;
  // Each peer goes with all its addresses ("urls", url first), so the
  // device can pick one it reaches itself: the one this browser used may
  // be on a network that device is not on. Only names of that peer go
  // with its token (addressesOf).
  function peerEntry(d) {
    var urls = addressesOf(d);
    return { id: d.id, name: d.name, url: urls[0], urls: urls, token: d.token, public: !!d.public };
  }
  function linkJSON(a, peers) {
    return JSON.stringify({ v: 1, token: a.token, peers: peers.map(peerEntry), return: location.origin + "/" });
  }
  function linkBytes(a, peers) { return enc.encode(linkJSON(a, peers)).length; }
  // planLinks returns {jobs: [{target, peers: [ids]}], skipped}.
  function planLinks(targets, peersOf) {
    var jobs = [], skipped = 0;
    targets.forEach(function (a) {
      var peers = peersOf(a);
      if (utf8Len(a.token) > LINK_MAX_TOKEN) { skipped += peers.length; return; }
      var batch = [];
      var flush = function () { if (batch.length) jobs.push({ target: a.id, peers: batch.map(function (p) { return p.id; }) }); batch = []; };
      peers.forEach(function (p) {
        if (utf8Len(p.token) > LINK_MAX_TOKEN || linkBytes(a, [p]) > LINK_MAX_JSON) { skipped++; return; }
        var next = batch.concat([p]);
        if (next.length > LINK_MAX_PEERS || linkBytes(a, next) > LINK_MAX_JSON) { flush(); batch = [p]; } else batch = next;
      });
      flush();
    });
    return { jobs: jobs, skipped: skipped };
  }
  function startLinks(plan) {
    session("zd.connect", { jobs: plan.jobs, current: null, added: 0, skipped: plan.skipped, results: [], at: Date.now() });
    pruneRecords();
    connectNext();
  }
  $("dev-connect").addEventListener("click", function () {
    var list = localDevices();
    if (list.length < 2) return;
    startLinks(planLinks(list, function (a) { return list.filter(function (d) { return d.id !== a.id; }); }));
  });
  function connectNext() {
    pruneRecords();
    var st = session("zd.connect");
    if (!st || !Array.isArray(st.jobs)) return;
    var list = localDevices();
    var byId = {};
    list.forEach(function (d) { byId[d.id] = d; });
    while (st.jobs.length) {
      var job = st.jobs.shift();
      var a = byId[job.target];
      var peers = (job.peers || []).map(function (id) { return byId[id]; }).filter(Boolean);
      st.skipped += (job.peers || []).length - peers.length;
      if (!a) { st.skipped += peers.length; continue; }
      if (!peers.length) continue;
      st.current = { target: a.id, peers: peers.map(function (p) { return p.id; }) };
      session("zd.connect", st);
      say("dev-status", fmt(t.dev_connecting, { name: a.name }));
      location.assign(a.url + "q/connect#c=" + b64url(enc.encode(linkJSON(a, peers))));
      return;
    }
    session("zd.connect", null);
    if (st.added === 0) say("dev-status", t.dev_connect_none, true);
    else say("dev-status", st.skipped ? fmt(t.dev_connect_partial, { n: st.skipped }) : t.dev_connect_done);
  }
  function linkedBack(res) {
    pruneRecords();
    var st = session("zd.connect");
    if (!st || !st.current) return; // not a visit this tab started
    var cur = st.current;
    st.current = null;
    var got = res && res.id === cur.target && Array.isArray(res.results) ? res.results : null;
    var seen = {};
    if (got) got.forEach(function (x) {
      if (!x || cur.peers.indexOf(x.id) < 0 || seen[x.id]) return;
      seen[x.id] = true;
      if (x.added) st.added++; else st.skipped++;
    });
    st.skipped += cur.peers.filter(function (id) { return !seen[id]; }).length;
    st.results.push({ target: cur.target, results: got || [] });
    session("zd.connect", st);
    connectNext();
  }

  // A device's Settings › Devices › Found on this network › Connect, opened
  // from here, sends "#connect=" with its own id and the found device's.
  // This browser holds both tokens; for each one missing, the user adds
  // that device with its sign-in code, one at a time, and the link follows.
  // The page names the missing one by its part: the device the user came
  // from, or the device it found.
  async function connectPair(aId, peerId) {
    var list = localDevices();
    var a = list.filter(function (d) { return d.id === aId; })[0];
    var b = list.filter(function (d) { return d.id === peerId; })[0];
    if (!a || !b) {
      session("zd.link", { id: aId, peer: peerId, at: Date.now() });
      pruneRecords();
      var q = !a && !b ? { title: t.dev_link_both_title, text: t.dev_link_both_text }
        : !a ? { title: t.dev_link_self_title, text: t.dev_link_self_text }
        : { title: t.dev_link_peer_title, text: t.dev_link_peer_text };
      var go = await ask({ title: q.title, text: q.text, ok: t.dev_link_missing_go, cancel: t.not_now });
      if (go) show("code", true);
      return;
    }
    session("zd.link", null);
    // The fragment is not authenticated: any page can send it, so ask.
    if (!(await ask({ title: fmt(t.dev_link_title, { name: a.name, peer: b.name }), text: fmt(t.dev_link_text, { name: a.name, peer: b.name }), ok: t.dev_link_go, cancel: t.not_now }))) return;
    startLinks(planLinks([a], function () { return [b]; }));
  }
  // resumePendingLink continues a pending "#connect=" once one of its two
  // devices has been added: it links them, or asks for the other one.
  function resumePendingLink(added) {
    pruneRecords();
    var p = session("zd.link");
    if (!p) return;
    if (added === p.id || added === p.peer) connectPair(p.id, p.peer);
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
    // account and owner: the account this claim may save its device into
    // without asking (accountTag and accountId); "" once signed out or
    // switched. The owner is worked out right after.
    var c = { code: code, type: type, created: Date.now(), account: accountTag(), owner: "" };
    save(K.claim, c);
    ownership().then(function (o) {
      var now = load(K.claim, null);
      if (o && now && now.code === code && now.account === o.tag && !now.owner) save(K.claim, Object.assign({}, now, { owner: o.id }));
    });
    return c;
  }
  function currentClaim() {
    var c = load(K.claim, null);
    if (!c || !validCrockford(String(c.code), 16) || Date.now() - c.created > CLAIM_FOR) return null;
    return c;
  }
  function shellQuote(s) { return "'" + String(s).replace(/'/g, "'\\''") + "'"; }
  // The issuing service of this deployment. Under zerodesk.cc devices use
  // it by default; any other domain is someone's own issuing server, and
  // every device set up from here must be told to use it.
  var DEPLOY_DOMAIN = (document.querySelector('meta[name="zd-domain"]') || {}).content || "zerodesk.cc";
  var OWN_SERVER = DEPLOY_DOMAIN !== "zerodesk.cc";
  // (Both are single-line inputs: the browser drops line breaks from them.)
  function options() { return { ts: $("opt-ts").value.trim(), cf: $("opt-cf").value.trim() }; }
  function installCommand(claim) {
    var cmd = "curl -fsSL https://" + location.host + "/install | sudo sh -s -- --claim " + group(claim.code);
    if (OWN_SERVER) cmd += " --https=server --cert-server " + shellQuote(location.origin);
    var o = options();
    if (o.ts) cmd += " --tailscale-authkey " + shellQuote(o.ts);
    if (o.cf) cmd += " --cloudflare-tunnel-token " + shellQuote(o.cf);
    return cmd;
  }
  function cp0Command() { return "sudo zerodesk-cp0 -https server -cert-server " + shellQuote(location.origin); }
  $("copy-cp0").addEventListener("click", function () { copyText(cp0Command(), this); });
  function piFile(claim) {
    var lines = ["# ZeroDesk first boot. Read once, then deleted.", "claim=" + group(claim.code)];
    if (OWN_SERVER) lines.push("https=server", "cert_server=" + location.origin);
    var o = options();
    if (o.ts) lines.push("tailscale_authkey=" + o.ts);
    if (o.cf) lines.push("cloudflare_tunnel_token=" + o.cf);
    return lines.join("\n") + "\n";
  }
  // The formats the device itself accepts. Tailscale: validTSKey in
  // agent/tailscale.go (an auth key, or an OAuth client secret with its
  // ?ephemeral=…&preauthorized=… options). Cloudflare Tunnel: parseCFToken
  // in agent/cftunnel.go, base64 (standard or URL alphabet, padded or not)
  // of a JSON object with an account tag "a", a secret "s" and a tunnel id
  // "t" that is a UUID. Both count bytes, as Go does; Go's JSON matches
  // field names without regard to case (and "ſ" as "s"), and the last of
  // repeated names wins. testdata/token-vectors.json holds the samples.
  var TS_KEY = /^tskey-[A-Za-z0-9_\-]+(\?[A-Za-z0-9_=&\-]*)?$/;
  function validTSKey(k) { var n = utf8Len(k); return n >= 16 && n <= 512 && TS_KEY.test(k); }
  function goBase64(str, urlAlphabet, padded) {
    str = str.replace(/[\r\n]/g, "");
    var body = str;
    if (padded) {
      var m = /^([^=]*)(=*)$/.exec(str);
      if (!m || str.length % 4 || m[2].length !== [0, -1, 2, 1][m[1].length % 4]) return null;
      body = m[1];
    } else if (str.indexOf("=") >= 0 || str.length % 4 === 1) {
      return null;
    }
    if (!(urlAlphabet ? /^[A-Za-z0-9_-]*$/ : /^[A-Za-z0-9+\/]*$/).test(body)) return null;
    if (urlAlphabet) body = body.replace(/-/g, "+").replace(/_/g, "/");
    while (body.length % 4) body += "=";
    var bin = atob(body), out = new Uint8Array(bin.length);
    for (var i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }
  var GO_SPACE = /^[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+|[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+$/g;
  var CF_UUID = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;
  // membersOf lists the members of the JSON object text as written, in
  // order and with repeated names: Go applies each in turn, so the last of
  // "t" and "T" wins, while JSON.parse keeps one value per exact name at
  // the first one's place. text is JSON that JSON.parse took as an object.
  function membersOf(text) {
    var out = [], i = 0;
    function ws() { while (/[ \t\n\r]/.test(text.charAt(i))) i++; }
    function str() {
      var start = i++;
      while (text.charAt(i) !== '"') i += text.charAt(i) === "\\" ? 2 : 1;
      return JSON.parse(text.slice(start, ++i));
    }
    function value() {
      var start = i, depth = 0;
      for (;;) {
        var ch = text.charAt(i);
        if (ch === '"') { str(); continue; }
        if (depth === 0 && (ch === "," || ch === "}")) break;
        if (ch === "{" || ch === "[") depth++;
        else if (ch === "}" || ch === "]") depth--;
        i++;
      }
      return JSON.parse(text.slice(start, i));
    }
    ws(); i++; ws();
    while (text.charAt(i) === '"') {
      var name = str();
      ws(); i++;
      out.push([name, value()]);
      if (text.charAt(i) === ",") { i++; ws(); }
    }
    return out;
  }
  function validCFToken(tok) {
    tok = String(tok).replace(GO_SPACE, ""); // strings.TrimSpace
    var n = utf8Len(tok);
    if (n < 40 || n > 4096) return false;
    var raw = null;
    [[false, true], [false, false], [true, true], [true, false]].some(function (e) { return (raw = goBase64(tok, e[0], e[1])) !== null; });
    if (!raw) return false;
    // Go's JSON reader does not skip a byte order mark; TextDecoder would.
    var text, obj;
    try { text = new TextDecoder("utf-8", { ignoreBOM: true }).decode(raw); obj = JSON.parse(text); } catch (e) { return false; }
    if (obj === null) return false; // Go: null leaves every field empty
    if (typeof obj !== "object" || Array.isArray(obj)) return false;
    var f = { a: "", t: "", s: "" }, bad = false;
    membersOf(text).forEach(function (m) {
      var name = m[0] === "\u017f" ? "s" : m[0].length === 1 ? m[0].toLowerCase() : "";
      if (!Object.prototype.hasOwnProperty.call(f, name)) return;
      if (m[1] === null) return;
      if (typeof m[1] !== "string") { bad = true; return; }
      f[name] = m[1];
    });
    return !bad && f.a !== "" && f.s !== "" && CF_UUID.test(f.t);
  }
  window.zerodeskTokenCheck = function (kind, value) { return kind === "ts" ? validTSKey(value) : validCFToken(value); };
  // Each filled-in option is checked on its own; nothing is dropped
  // silently: a wrong one blocks the command, the prompt and the file.
  function optionProblems() {
    var o = options(), out = [];
    var tsBad = !!o.ts && !validTSKey(o.ts);
    var cfBad = !!o.cf && !validCFToken(o.cf);
    $("opt-ts").setAttribute("aria-invalid", String(tsBad));
    $("opt-cf").setAttribute("aria-invalid", String(cfBad));
    if (tsBad) out.push(t.opt_bad_ts);
    if (cfBad) out.push(t.opt_bad_cf);
    return out.join(" ");
  }
  function renderCommand() {
    var problem = optionProblems();
    var st = $("opt-status");
    st.textContent = problem || " ";
    st.hidden = addType !== "pi"; // the Linux command shows the problem itself
    st.classList.toggle("hidden", !problem);
    $("pi-download").disabled = !!problem;
    renderPromptButton();
    var c = currentClaim();
    if (!c) return;
    $("install-cmd").textContent = problem ? problem : installCommand(c);
    $("copy-cmd").disabled = !!problem;
  }
  ["opt-ts", "opt-cf"].forEach(function (id) { $(id).addEventListener("input", renderCommand); });
  $("copy-cmd").addEventListener("click", function () { var c = currentClaim(); if (c && !optionProblems()) copyText(installCommand(c), this); });
  // The prompt needs the device's SSH address: the agent runs on the
  // user's computer and must install on the device, never locally.
  var SSH_ADDRESS = /^([A-Za-z0-9._-]+@)?(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9.-]+)(:\d{1,5})?$/;
  $("agent-host").placeholder = t.agent_host_example;
  function renderPromptButton() { $("copy-prompt").disabled = !SSH_ADDRESS.test($("agent-host").value.trim()) || !!optionProblems(); }
  $("agent-host").addEventListener("input", renderPromptButton);
  function agentPrompt(host, claim) {
    var text = fmt(t.agent_prompt, { host: host, base: location.origin, claim: group(claim.code) });
    if (OWN_SERVER) text += fmt(t.agent_mode, { server: location.origin });
    // The secrets themselves stay out of the prompt; the agent asks for
    // them when it runs the one install command.
    var o = options();
    if (o.ts) text += fmt(t.agent_secret, { what: t.agent_ts, flag: "--tailscale-authkey" });
    if (o.cf) text += fmt(t.agent_secret, { what: t.agent_cf, flag: "--cloudflare-tunnel-token" });
    return text;
  }
  $("copy-prompt").addEventListener("click", function () {
    var c = currentClaim();
    var host = $("agent-host").value.trim();
    if (!c || !SSH_ADDRESS.test(host) || optionProblems()) return;
    copyText(agentPrompt(host, c), this);
  });
  $("pi-download").addEventListener("click", function () {
    var c = currentClaim();
    if (!c || optionProblems()) return;
    var url = URL.createObjectURL(new Blob([piFile(c)], { type: "text/plain" }));
    var a = document.createElement("a");
    a.href = url; a.download = "zerodesk.txt";
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(function () { URL.revokeObjectURL(url); }, 1000);
  });

  renderPromptButton();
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
    if (type === "cp0") {
      // A CardputerZero from its Store uses zerodesk.cc; for this site it
      // must be switched over before its sign-in code can work here.
      $("cp0-own").hidden = !OWN_SERVER;
      $("cp0-cmd").textContent = cp0Command();
      stopPolling(); $("add-wait").hidden = true; setStep(2); return;
    }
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
        var urls = await decryptTarget(unhex(d.encKey), String(r.data.blob || ""));
        $("wait-title").textContent = t.wait_found;
        // The claim stays until the device's "#add=" comes back (or Start
        // over): if this visit does not get through, the device posts the
        // claim again and this tab tries once more.
        stopPolling();
        if (!(await openDevice(urls, d.proof, c.code, function (m) { $("wait-note").textContent = m; }))) startPolling();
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

  window.addEventListener("pageshow", function (ev) {
    if (ev.persisted && addType && addType !== "cp0" && !pollTimer && currentClaim()) startPolling();
  });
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
  // The device of the last code, kept in this tab's memory only, so a
  // cancelled choice of address can be made again (the code's blob is
  // gone from the service once read).
  var lastTarget = null;
  async function openTarget() {
    $("code-pick").hidden = true;
    var progress = function (m) { say("code-status", m); };
    if (await openDevice(lastTarget.urls, lastTarget.proof, "", progress, lastTarget.own)) return true;
    say("code-status", t.pick_none);
    $("code-pick").hidden = false;
    return false;
  }
  $("code-pick").addEventListener("click", function () { if (lastTarget) openTarget(); });
  $("code-form").addEventListener("submit", async function (ev) {
    ev.preventDefault();
    lastTarget = null;
    $("code-pick").hidden = true;
    var c = normalize(codeInput.value);
    if (!validCrockford(c, 8)) { say("code-status", t.short, true); return; }
    var button = $("code-go");
    button.disabled = true; codeInput.disabled = true;
    say("code-status", t.working);
    var leaving = false;
    try {
      var own = await ownership(); // the account this code was entered for
      var d = await deriveCode(c);
      var r;
      try { r = await api("GET", "/v1/codes/" + d.lookup); } catch (e) { say("code-status", t.offline, true); return; }
      if (r.status === 429) { say("code-status", t.busy, true); return; }
      if (r.status !== 200) { say("code-status", t.bad, true); return; }
      var urls = await decryptTarget(d.encKey, String(r.data.blob || ""));
      lastTarget = { urls: urls, proof: d.proof, own: own };
      leaving = await openTarget();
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
    renderAccountSync();
  }
  onShow.account = function () {
    renderAccount();
    handleLinkFragment();
  };

  async function signInWithKey(key, requireExisting) {
    var v = await deriveVault(key);
    var remote = await readRemote(v);
    if (requireExisting && !remote.found) return "empty";
    // This browser's list goes into the account: the user asked for it.
    generation++;
    setAccount(normalize(key)); save(K.version, null); save(K.format, FORMAT);
    markAllPending();
    var r;
    try { r = await sync(); } catch (e) { return "failed"; }
    return r === "ok" ? "ok" : r === "gone" ? "empty" : "failed";
  }

  $("acc-create").addEventListener("click", async function () {
    var key = crockford(randomBytes(15));
    try {
      generation++;
      setAccount(key); save(K.version, null); save(K.format, FORMAT);
      markAllPending();
      if ((await sync({ create: true })) !== "ok" || !load(K.version, 0)) throw new Error("not saved");
    } catch (e) {
      var gone = signOutLocally(true);
      renderDevices();
      say("acc-status", gone ? t.error : t.error + " " + t.forget_failed, true);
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
      say("acc-status", r === "ok" ? t.acc_signed_in : t.error, r !== "ok");
    } catch (e) {
      say("acc-status", t.acc_key_bad, true);
    }
  });

  // Sign out. Devices only in a kept copy (see migrate) that the user has
  // not decided on yet are named: they are saved to the account first, or
  // removed with the rest only when the user says so.
  $("acc-signout").addEventListener("click", async function () {
    var account = load(K.account, null);
    if (!account) return;
    var unsaved = hasPending() || syncState !== "saved";
    var extra = recoverable();
    if (extra.length) {
      var bound = recoveryBinding();
      var n = await choose({
        title: t.acc_signout_title,
        text: join(fmt(t.acc_signout_recover, { names: recoverNames(extra) }), unsaved ? t.acc_signout_unsynced : ""),
        choices: [{ title: t.acc_signout_keep, sub: t.acc_signout_keep_sub }, { title: t.acc_signout_drop, sub: t.acc_signout_drop_sub }]
      });
      if (n < 0 || !bound.still()) return;
      if (n === 0) {
        var r;
        try { r = await keepRecovered(extra); } catch (e) { r = "failed"; }
        if (load(K.account, null) !== account) return; // signed out or switched meanwhile
        if (r !== "ok" || storeState() !== "saved") { say("acc-status", t.acc_signout_kept_unsaved, true); return; }
      }
    } else if (!(await ask({ title: t.acc_signout_title, text: unsaved ? t.acc_signout_unsynced : t.acc_signout_text, ok: t.acc_signout }))) return;
    var gone = signOutLocally(false);
    renderAccount(); renderDevices();
    if (!gone) say("acc-status", t.forget_failed, true);
  });
  $("acc-delete").addEventListener("click", async function () {
    if (!(await ask({ title: t.acc_delete_title, text: fmt(t.acc_delete_text, { site: location.host }), ok: t.acc_delete_go }))) return;
    var key = load(K.account, null);
    if (!key) return;
    generation++; // a sync still under way must not write the vault back
    var v = await deriveVault(key);
    var r;
    try { r = await api("DELETE", "/v1/vaults/" + v.id, undefined, vaultHeaders(v)); } catch (e) { r = { status: 0 }; }
    if (r.status !== 204 && r.status !== 404) { say("acc-status", t.error, true); sync(); return; }
    var gone = signOutLocally(false);
    renderAccount(); renderDevices();
    say("acc-status", gone ? t.acc_deleted : t.acc_deleted + " " + t.forget_failed, !gone);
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
      var signed = await signInWithKey(key, false);
      renderAccount();
      say("acc-status", signed === "ok" ? t.acc_signed_in : signed === "empty" ? t.acc_key_empty : t.error, signed !== "ok");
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
            var signed = await signInWithKey(key, false);
            renderAccount();
            say("acc-status", signed === "ok" ? t.acc_link_done : signed === "empty" ? t.acc_key_empty : t.error, signed !== "ok");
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
  // A receipt ("#done=", or "#add=") that comes back after the visit this
  // tab remembered has expired can still end the wait for the claim key.
  // A device that accepted the claim's proof vouches for the sign-in
  // (agent/https_api.go):
  //   "receipt": base64url without padding of HMAC-SHA256(key: the proof
  //   as sent in #p=, message: "zerodesk/v1/signed-in\n" + id + "\n" +
  //   state)
  // Only that device and this browser (which derives the proof from the
  // claim) can make it. claimReceipt returns the claim it verified r
  // against, as it was then ({code, state, tag, owner}; see
  // claimSnapshot), or null. Everything after uses that snapshot: the
  // claim stored meanwhile may be another one.
  async function claimReceipt(r) {
    var snap = claimSnapshot(r.state);
    if (!snap || typeof r.receipt !== "string" || !/^[A-Za-z0-9_-]{43}$/.test(r.receipt)) return null;
    try {
      var proof = claimDerived && claimDerived.code === snap.code ? claimDerived.proof : (await deriveCode(snap.code)).proof;
      var key = await crypto.subtle.importKey("raw", enc.encode(proof), { name: "HMAC", hash: "SHA-256" }, false, ["verify"]);
      return (await crypto.subtle.verify("HMAC", key, unb64url(r.receipt), enc.encode("zerodesk/v1/signed-in\n" + r.id + "\n" + r.state))) ? snap : null;
    } catch (e) { return null; }
  }
  // claimSnapshot is the current claim, when state is one this browser
  // sent with it: {code, state, tag, owner} (owner undefined for a claim
  // from before owners were recorded), else null.
  function claimSnapshot(state) {
    var c = currentClaim();
    if (!c || typeof state !== "string" || !state || !Array.isArray(c.states) || c.states.indexOf(state) < 0) return null;
    return { code: c.code, state: state, tag: c.account, owner: c.owner };
  }
  // claimDone ends the wait for the claim key code, the one device id came
  // back for: it is deleted only while it is still the stored claim.
  function claimDone(id, code) {
    var c = load(K.claim, null);
    if (c && c.code === code) { save(K.claim, null); stopPolling(); }
    returned(id, null);
  }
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
      var old = localDevices().filter(function (x) { return x.id === d.id; })[0];
      // A new token, or names of another host, asks first; the same
      // device's addresses in another order or set do not.
      var changes = old && (old.token !== d.token || (deviceBase(old.url) || old.url) !== (deviceBase(d.url) || cleanDevice(d).url));
      // A matching state uses up the remembered visit, so it is never reused.
      var wanted = takeExpected(d, d.state);
      // After that visit expired, the device's receipt for this browser's
      // claim counts the same (claimReceipt).
      // vouched: the claim the receipt was verified against, as it was then.
      var vouched = !wanted && deviceIdOf(d.url) === d.id ? await claimReceipt(d) : null;
      // A late return without a receipt for a state this browser sent with
      // its claim: known to be this claim's, so its ownership counts too.
      var claimState = !wanted && !vouched ? claimSnapshot(d.state) : null;
      var snap = vouched || claimState;
      // The account the sign-in was started for (recorded then, never read
      // again from the account now), or for a return nobody started, the
      // one the user is asked about now. Without a match nothing is saved:
      // the user may only go back to the device.
      var own = wanted ? { tag: wanted.account, id: wanted.owner } : snap ? { tag: snap.tag, id: snap.owner } : await ownership();
      var ours = await ownerCheck(own);
      var settle = function () { if (wanted) returned(d.id, wanted); else if (snap) claimDone(d.id, snap.code); else returned(d.id, null); };
      // claimGone: the claim a receipt was verified against is no longer
      // the stored one (another device setup started; that one is kept).
      // Without a receipt the user confirms the save, for the claim's own
      // account, and only the claim's deletion depends on it (claimDone).
      var claimGone = function () { return !!vouched && (load(K.claim, null) || {}).code !== vouched.code; };
      var goBack = async function () {
        settle();
        if (own && (wanted || snap) && own.id === undefined) {
          // A sign-in started before owners were recorded: it can't be
          // matched to an account, so it is not saved automatically.
          var n = await choose({ title: t.old_title, text: fmt(t.old_text, { host: host }), choices: [{ title: t.old_back, sub: host }, { title: t.old_code, sub: t.old_code_sub }] });
          if (n === 0) location.replace(new URL(d.url).origin + "/");
          else if (n === 1) show("code", true);
          return;
        }
        var why = claimGone() ? t.back_claim_text : t.back_text;
        if (await ask({ title: t.back_title, text: fmt(why, { host: host }), ok: t.back_go, cancel: t.not_now })) location.replace(new URL(d.url).origin + "/");
      };
      if (!ours() || claimGone()) { await goBack(); return; }
      if ((!wanted && !vouched) || changes) {
        var title = old ? fmt(t.dev_update_title, { name: old.name }) : t.dev_confirm_title;
        var yes = await ask({ title: title, text: fmt(t.dev_confirm_text, { name: d.name || d.id, host: host }), ok: old ? t.ok : t.add, cancel: t.not_now });
        if (!yes) return;
        // The account or the claim changed while the question was open.
        if (!ours() || claimGone()) { await goBack(); return; }
      }
      // Right before the write, with nothing in between: still that account
      // and that claim.
      if (!ours() || claimGone()) { await goBack(); return; }
      settle();
      // The address this browser reached it at goes first.
      var addrs = addressesOf(d);
      var used = wanted && wanted.used ? addrs.filter(function (u) { return new URL(u).origin === wanted.used; })[0] : "";
      if (used) addrs = [used].concat(addrs.filter(function (u) { return u !== used; }));
      var keep = Object.assign({}, d, { url: addrs[0], urls: addrs });
      if (addDevice(keep, ours.key)) say("dev-status", fmt(t.dev_added, { name: d.name || d.id }));
      resumePendingLink(d.id);
      return;
    }
    if (h.indexOf("#done=") === 0) {
      // The device's receipt that a sign-in this tab started has finished,
      // when the user chose not to add it to Your devices: the claim key is
      // used up, and the browser goes back to the device. It carries no
      // token. Only a receipt for a visit this tab remembers counts.
      // After that visit expired, only the device's receipt for this
      // browser's claim ends the wait (claimReceipt); anything else changes
      // nothing.
      history.replaceState(null, "", location.pathname);
      var r;
      try { r = JSON.parse(dec.decode(unb64url(h.slice(6)))); } catch (e) { return; }
      var ru;
      try { ru = deviceURL(r.url); } catch (e) { return; }
      if (!r || r.v !== 1 || !/^[a-z2-7]{12}$/.test(String(r.id)) || deviceIdOf(ru) !== r.id) return;
      var hit = takeExpected({ id: r.id, url: ru }, r.state);
      if (hit) {
        returned(r.id, hit);
        location.replace((hit.used || new URL(ru).origin) + "/");
        return;
      }
      var done = await claimReceipt(r);
      if (!done) return;
      claimDone(r.id, done.code);
      location.replace(new URL(ru).origin + "/");
      return;
    }
    if (h.indexOf("#linked=") === 0) {
      history.replaceState(null, "", location.pathname);
      var res;
      try { res = JSON.parse(dec.decode(unb64url(h.slice(8)))); } catch (e) { res = null; }
      linkedBack(res);
      return;
    }
    if (h.indexOf("#connect=") === 0) {
      history.replaceState(null, "", location.pathname);
      var c;
      try { c = JSON.parse(dec.decode(unb64url(h.slice(9)))); } catch (e) { return; }
      var idRe = /^[a-z2-7]{12}$/;
      if (!c || c.v !== 1 || !idRe.test(String(c.id)) || !idRe.test(String(c.peer)) || c.id === c.peer) return;
      connectPair(c.id, c.peer);
    }
  }

  // ------------------------------------------------------------- start
  pruneRecords();
  migrate();
  show(ROUTES[location.pathname] || "devices", false);
  handleIncoming();
  // A device can also send the fragment to a zerodesk.cc tab already open.
  window.addEventListener("hashchange", handleIncoming);
  sync();
})();
