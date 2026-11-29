# Privacy

[简体中文](PRIVACY.zh-CN.md) | **English**

ZeroDesk has no accounts and no tracking. Two optional services run at zerodesk.cc: HTTPS names for devices, and signing in with a short code. This page lists what they receive, what they keep and for how long, what is visible to others, and where each part is in the code, so you can check it.

## What stays on your devices and in your browser

- Files, terminal sessions and everything else you do in ZeroDesk stay on the device. So that a window opens at once, the device's pages keep a copy of what some app windows show in the session storage of the browser tab: for example folder listings, the music library, settings, and the file paths and waveforms of voice memos ([`ui/src/lib/swr.svelte.ts`](../ui/src/lib/swr.svelte.ts), [`ui/src/state/app_preload.ts`](../ui/src/state/app_preload.ts)). That copy is only in that tab, at the device's address, until the tab is closed, and is never sent to zerodesk.cc.
- The private key of the device's certificate is made on the device and never leaves it; the service receives a certificate request (CSR) only.
- The device's access token (`~/.config/zerodesk/token`) stays on the device, with these exceptions you choose yourself:
  - **A browser signed in to the device itself** can show and copy that device's access token in **Settings → Devices** (a window of the device shown on another desktop cannot).
  - **1Password connector:** the device saves its access token, its name and its addresses in the 1Password vault you pick ([`agent/onepassword.go`](../agent/onepassword.go)).
  - **"Your devices" on zerodesk.cc:** see the next section.
  - **Connected devices:** a desktop you connect another device to keeps that device's access token in `~/.config/zerodesk/peers.json`, readable only by its account.
- **Signed-in browsers** are listed in `~/.config/zerodesk/sessions.json` (readable only by the device's account), each with a hash of its cookie, its `User-Agent`, the address it signed in from, how it signed in and its dates ([`agent/sessions.go`](../agent/sessions.go)). A sign-in handed on from another one, to the device's other address (plain or HTTPS) or to Zagent, also holds the session IDs it was handed on from (`ancestors`, `handed_from`), nothing else; such a chain is signed out together, also when a sign-in in the middle of it has expired.
- **Sign-ins with a code or claim key:** for each one it accepted, the device keeps a hash of the browser's proof in memory, for up to 24 hours and at most the last 64, so that it can vouch for a sign-in that comes back to the zerodesk.cc page late (see [Signing in with a code](#signing-in-with-a-code)). It is not written to disk; a restart of ZeroDesk clears it ([`agent/https_api.go`](../agent/https_api.go)).
- **The install command** is pasted once. The installer moves the claim key and any key or token in it into files only the account ZeroDesk runs as can read (mode 0600), but the command stays in the shell history of the terminal you pasted it into until you delete that line. The [README](../README.md#connectors) says how, and where each value can be entered on the device instead.

## What the zerodesk.cc page keeps in your browser

The page at zerodesk.cc keeps these in the browser's local storage, not encrypted ([`services/cert/web/assets/app.js`](../services/cert/web/assets/app.js)):

| Key | What it holds |
|---|---|
| `zd.vault` | **Your devices**: each device's name, address, its other addresses and its access token |
| `zd.pending` | Devices added, changed or removed in this browser that the synced copy does not have yet, with the same fields |
| `zd.recover` | In a browser that an older version signed in with an account key: a copy of the list from before the first sync, kept until you choose **Keep them** or **Remove them**, or sign out of this browser (below) |
| `zd.account` | The account key, once you created or entered one |
| `zd.account.tag` | A random sign-in tag, made at each sign-in and removed at sign-out; a claim key records it so a returning device goes only into the account it was set up from |
| `zd.version`, `zd.format` | The synced copy's version, and the storage format of this browser |
| `zd.claim` | The claim key of **Add a device**, when the page made it, and the one-time states sent to the device with it; deleted once its device has come back, when you choose **Start again**, or 24 hours after the page made it |
| `zd.guide.add` | That the guide on **Add a device** was shown |

Anyone using that browser profile can read them, and with the access tokens open those devices. When the browser cannot write to its storage, the page keeps them in memory until the tab is reloaded or closed, and says so.

The tab's session storage holds a sign-in on its way (the device's addresses, a one-time state and the claim key) and the device IDs of a connection in progress. Each is erased when used or when it expires (10 minutes for a sign-in, 30 for a connection): at once while the site is open in the tab, otherwise the next time a page of the site loads in that tab, or when the tab closes. The claim key in local storage, with the states sent with it, goes after 24 hours or once used.

**Sign out of this browser** on the **Account** page deletes `zd.vault`, `zd.pending`, `zd.recover`, `zd.account`, `zd.version` and `zd.format`. When `zd.recover` still holds devices the account does not have, it names them first and offers **Save them, then sign out** (they are saved to the account first; if that does not work, this browser stays signed in and says so) or **Sign out and remove them**. When the browser does not let the page read its storage at all, signing out says that this browser's storage could not be cleared; clear this site's data in the browser's settings then.

The page passes access tokens to a device in the part of the device's address after `#`, which browsers never send to a server; the device's page reads it there and removes it from the address bar ([`agent/https_pages.go`](../agent/https_pages.go)). **Open** passes that device's own token. **Connect them** passes each device the names, addresses and access tokens of the others, which the device then keeps in `peers.json`.

After a sign-in with a code, the device's page offers **Add to Your devices**. It names the site the device uses (zerodesk.cc, or your own issuing server), and says that the site keeps the device's name, addresses and access token in this browser unencrypted, and that with an account key, which is in this browser too, the browser encrypts a copy before it is saved on that site.

Only the copy synced with an account key leaves the browser, encrypted in the browser first (see below). The account key itself is never sent.

## What the zerodesk.cc service receives and keeps

The service keeps its data in one database file ([`services/cert/store.go`](../services/cert/store.go), [`vault.go`](../services/cert/vault.go), [`passkey.go`](../services/cert/passkey.go)) and some of it in memory only ([`codes.go`](../services/cert/codes.go), [`relay.go`](../services/cert/relay.go), [`ratelimit.go`](../services/cert/ratelimit.go)). A cleanup runs when the service starts and then every hour ([`main.go`](../services/cert/main.go)); "the next cleanup" below is within an hour.

**Requests from a device** ([`agent/https_client.go`](../agent/https_client.go)). Each carries `zerodesk/<version>` in its `User-Agent`.

| Request | What is sent | What is kept | Until |
|---|---|---|---|
| Register (`POST /v1/devices`), once for each device name | nothing else | A random device ID, e.g. `k3x9m2q7p4ab`; SHA-256 of the device secret, which the service makes and sends to the device in this answer only; the date of registration; the date of the last contact | The device removes itself (below), or the first cleanup after 180 days without contact. When that cleanup cannot remove the device's DNS records, the device's entry is kept and the next cleanup tries again |
| Report its addresses (`PUT /v1/devices/<id>/addresses`), when they or its port change and at least every 6 hours | The device secret; its addresses (LAN, Tailscale, and while port forwarding is on, the router's internet address); the port to test from the internet | The DNS records for these addresses, in the database and in zerodesk.cc's DNS at Cloudflare; the date of the last contact | Records: the next report; all of it: the device's removal |
| Get a certificate (`POST /v1/devices/<id>/certificate`) | The device secret; a CSR with the device's public key and names | When the newest certificate was issued, its expiry, the certificate chain and the CA that issued it, to hand out the same chain again if an answer was lost (certificates are public anyway, see below); the date of the last contact | The next certificate; the device's removal |
| Remove itself (`DELETE /v1/devices/<id>`), when it leaves the service | The device secret | Nothing: its entry and its DNS records are deleted | |
| Post a sign-in code (`POST /v1/codes`) | `lookup` and an encrypted blob with the device's addresses; no device ID or secret | In memory: both | Usable for 10 minutes and deleted when read; an unread one stays until the next cleanup after that. A restart deletes all. A device with an unused claim key, in ZeroDesk mode or with your own issuing server, posts it again every 9 minutes, until a browser has signed in with it or 24 hours have passed since the device stored it |

**Requests from the zerodesk.cc page in your browser.** They carry what the browser sends with any request, such as its `User-Agent`; the service neither keeps nor logs it.

| Request | What is sent | What is kept | Until |
|---|---|---|---|
| Read a sign-in code (`GET /v1/codes/<lookup>`); a device connecting another one with its code sends this too, without the ZeroDesk version | `lookup` | Nothing; the entry is deleted | |
| "Your devices" synced with an account key (`/v1/vaults/<id>`: read, write, delete) | A vault ID and an access value, both derived from the account key in the browser; for a write, the encrypted list and the version it replaces | The vault ID; SHA-256 of the access value; the encrypted list; its version (the time of its last change, in milliseconds); the date it was last read or written | **Delete saved devices** on the **Account** page, or the first cleanup two years after the last read or write |
| Add a passkey (`/v1/passkeys/register/…`) | The vault ID and access value; the passkey's registration answer; the account key wrapped by the passkey (encrypted) | The passkey's ID and public key, with what is kept to check it: the authenticator's model ID (AAGUID), its signature counter, transports and the attestation it gave; a random user handle; the wrapped account key; which vault it opens; the date it was added | The vault's removal |
| Sign in with a passkey (`/v1/passkeys/login/…`) | The passkey's sign-in answer | The new signature counter; the sign-in counts as a use of the vault that day | |
| Link another browser by QR code or link (`/v1/relay`) | The new browser opens a slot; the signed-in one puts in the account key, encrypted to a one-time key that only the new browser has | In memory: the encrypted account key | Usable for 10 minutes after the slot was opened and deleted when read; an unread one stays until the next cleanup after that. A restart deletes it |

Between the two steps of adding a passkey or signing in with one, the service holds the WebAuthn challenge in memory. The second step must come within 5 minutes; the challenge is deleted at that step, or, when the step does not come, at the next cleanup after the 5 minutes ([`passkey.go`](../services/cert/passkey.go)).

**Rate limits** ([`ratelimit.go`](../services/cert/ratelimit.go)) count requests in memory, per hour:

| Requests | Counted by |
|---|---|
| Register, post a sign-in code, read a sign-in code, "Your devices" (read, write, delete), passkeys, linking another browser | the address the request comes from (`CF-Connecting-IP`) |
| Writes of "Your devices" | also the vault ID |
| Address reports | the device ID |
| The page and its files (`vendor-data` too), the AI guides, `/install`, certificates, a device's removal | not counted |

Each count is kept for the hour it covers and deleted at the next cleanup after that hour. For an address report, the service uses the address it comes from without counting it: it compares it with the reported addresses, to decide whether the device may publish a record for its public address, and returns it to the device.

**Logged** ([`server.go`](../services/cert/server.go)): for each request the method, the route template, the status and the time taken. Errors in DNS updates, issuance and cleanup are logged with the device ID and, for certificates, the names involved. No addresses, secrets or request bodies are logged.

The service also connects once to a device's public address on its ZeroDesk port when the device asks whether it can be reached from the internet ([`probe.go`](../services/cert/probe.go)).

zerodesk.cc loads no third-party scripts, fonts or images, sets no cookies, and its content security policy allows only files from zerodesk.cc itself ([`page.go`](../services/cert/page.go)). It also allows the page to contact device names under zerodesk.cc, used only to check which of a device's addresses answers; those requests go to the device, never to zerodesk.cc, and carry no cookies or referrer.

## Signing in with a code

1. The code comes from one of two places: the device makes an 8-character sign-in code, shown on its screen or in the install output; or the zerodesk.cc page makes a 16-character claim key in your browser and puts it into the install command.
2. From the code, the device derives three values with PBKDF2 (600,000 rounds): `lookup`, an encryption key and a proof. It encrypts its addresses (home network, Tailscale and others) with the key and posts `lookup` and the encrypted addresses to zerodesk.cc.
3. Your browser derives the same values from the code, fetches the blob with `lookup`, decrypts it, and opens the first of the device's addresses that answers, with the proof and a one-time state in the part of the URL after `#`, which browsers never send to a server. The device checks the proof and signs the browser in.

What this protects, and its limits:
- The service never receives the code or the proof through this protocol, so in normal operation it cannot read the encrypted addresses or sign in to your device.
- An 8-character code has 40 bits of randomness. Someone holding the service's data could test candidate codes against `lookup` offline; PBKDF2 makes each guess slow, and a code is only usable for 10 minutes and only once. A claim key has 80 bits.
- The service knows the device's addresses anyway, from its DNS records.
- The code is typed into a page served by zerodesk.cc, and that page's script does the derivation in your browser. Trusting the service not to read codes includes trusting the script it serves. Running your own issuing server (below) moves that trust to you.

**How long a claim key lasts.** The claim key has three limits, each counted from a different moment:

- **The zerodesk.cc page that made it** looks for the device for 30 minutes after you choose **Linux / VPS** or **Raspberry Pi** (or open the page again), and for another 30 minutes each time you click **Check again**, for as long as the claim key is valid in this browser: 24 hours from when the page made it.
- **The device** accepts the claim key for 24 hours from when the installer stored it on the device, in `~/.config/zerodesk/https/claim.json`. In ZeroDesk mode or with your own issuing server it posts the claim key, as above. With `--https=off` or `--https=domain` it never posts it, so the page never finds the device; sign in with the one-time link the install prints instead.
- **The sign-in coming back.** After the device signed the browser in, its page sends the browser back to the zerodesk.cc page when you click **Continue**: with the device to add, or, with **Add to Your devices** cleared, only with word that the sign-in finished. For 10 minutes after the zerodesk.cc page sent the browser to the device, it matches that answer to this sign-in and ends the wait. After the 10 minutes, it does so only when the answer carries the device's receipt: a value made from the proof, which only the device that accepted the proof and this browser can make. The device gives one for up to 24 hours after the sign-in, until ZeroDesk restarts. Without a receipt from the device, the page asks before adding it, and the claim key is removed only if it is still the one the sign-in was made with; a claim key started for another device meanwhile stays. A sign-in whose record has no account owner (one an earlier version of the page started) is never added automatically: the page offers to go back to the device or to add it again with a new sign-in code. A device that comes back is saved only into the account that was signed in on the zerodesk.cc page when this sign-in started. While signed in, this browser keeps a random sign-in tag (`zd.account.tag`), removed when you sign out. A claim key keeps with it that tag and a short one-way identifier of the account key (the first 16 bytes of a SHA-256 hash), so a device coming back is saved only into the account it was set up from. Neither leaves this browser; both go when the claim key is used or expires, or when you sign out or switch accounts. If the account changed, or the return cannot be matched to the sign-in it came from, the page saves nothing and only offers to go back to the device. A return the page cannot match to any sign-in it started (for example after the device restarted) still asks before adding.

`claim.json` is deleted when a browser signs in with it. After its 24 hours, it is deleted the next time the device reads it: within half a minute while the device has its HTTPS address from zerodesk.cc or your own issuing server; in the other modes it can stay until the device reads it again, for example after a switch to one of those two. To delete it yourself, for example after an install with `--https=off`, run `rm ~/.config/zerodesk/https/claim.json` as the account ZeroDesk runs as.

Test vectors shared by the device and the site are in [`services/cert/testdata`](../services/cert/testdata); the device side is [`agent/signincode.go`](../agent/signincode.go).

## What is visible to others

- **DNS records.** Device names are public DNS records, so a LAN address appears in public DNS, e.g. `192-168-1-23.k3x9m2q7p4ab.zerodesk.cc` → `192.168.1.23`. The record shows an address and a random ID.
- **Certificate transparency logs.** The certificate authority publishes every certificate. ZeroDesk certificates contain only `k3x9m2q7p4ab.zerodesk.cc` and `*.k3x9m2q7p4ab.zerodesk.cc`, no addresses ([`names.go`](../services/cert/names.go), `parseCSR`).
- **Cloudflare.** zerodesk.cc and its DNS are served by Cloudflare, so requests to zerodesk.cc pass through Cloudflare. Traffic between your browser and your device does not pass through zerodesk.cc or Cloudflare, unless you set up a Cloudflare Tunnel yourself; Cloudflare then decrypts that traffic at its edge and passes it to the device through the tunnel.

## Changing the mode, or not using zerodesk.cc

Choose at install time (`--https=…`), in **Settings › General › Secure Address**, or with `sudo zerodesk -https <mode>` (on a CardputerZero: `sudo zerodesk-cp0 -https <mode>`):

| Mode | What contacts what |
|---|---|
| **Off** (`--https=off`) | The device contacts no ZeroDesk service, except to finish removing names it had before (see below). |
| **Own domain** (`--https=domain`) | The device gets its certificate from Let's Encrypt and writes DNS records in your Cloudflare zone with your token. zerodesk.cc is not involved. |
| **Own issuing server** (`--https=server`) | The device uses a copy of the issuing service you run, from [`services/cert`](../services/cert). |
| **ZeroDesk** (default) | As described on this page. |

When you change the mode, the device removes its names and DNS records from the old service or zone ([`agent/https_cleanup.go`](../agent/https_cleanup.go)):

- Until that has worked, it keeps what it needs for the removal (the old device secret, or the old zone's Cloudflare token and zone ID) in `~/.config/zerodesk/https/cleanup.json`, readable only by its account, and retries while it runs: after 1 minute, then 2, 4 and so on, at most an hour apart.
- In own-domain mode, the Cloudflare token that last worked for the zone, and the ID of the zone the records were written to, are also kept in `~/.config/zerodesk/https/device.json`, so the old zone's records can still be removed after a new token replaced the one in `https/cloudflare-token`. Records are removed from that zone only: finding no records in another zone does not count as removed.
- A removal that kept failing for 7 days, or that the service refuses because it does not accept the device's secret (as it does for a device it has already removed, and for a wrong secret), is no longer retried by itself. It stays listed in **Settings › General › Secure Address** as no longer retried, and `sudo zerodesk -https <mode>` on the device tries it again.
- An entry in `cleanup.json` that this version cannot use (an unknown kind, or a field missing or damaged) is kept as it is and listed, and never tried. A listed removal goes only once it has worked; to drop one yourself, for example after deleting the records by hand, delete its entry from `cleanup.json` as the account ZeroDesk runs as. Stop ZeroDesk before you edit the file, or it may write the file again and put the entry back: `sudo systemctl stop zerodesk` (on CardputerZero `sudo systemctl stop zerodesk-cp0`; on Alpine `sudo rc-service zerodesk stop`), edit, then start it with the same command and `start`.
- `sudo zerodesk -https <mode>` waits for the running service and says what was removed and what is left. Its exit status: 0 the mode is in force and nothing is left to remove; 3 the mode is in force, and removing the old names is still to do or could not be confirmed (run it again to retry); 4 the mode is not in force, because another change was saved after it or applying it failed; 1 it could not be stored; 2 wrong options.
- zerodesk.cc's 180-day cleanup covers only names under zerodesk.cc. Records under your own domain are removed only by the device: if a removal there stays listed, delete the device's records (`<id>.<your domain>` and the names under it) in Cloudflare yourself.

To stop using an HTTPS address before uninstalling, run `sudo zerodesk -https off` on a Linux device or `sudo zerodesk-cp0 -https off` on a CardputerZero.

If zerodesk.cc is down, certificates already issued keep working until they expire (they are renewed 30 days early), and the device stays reachable over HTTP. New devices use HTTP until the service is back.

## Other outgoing requests from a device

These have nothing to do with zerodesk.cc:

- **App Store:** the catalogue, icons, screenshots and packages of the official CardputerZero store, from GitHub or the store's mirror in China (chosen by asking ipinfo.io for the country, as the device's own store does). On Linux devices, the Flathub catalogue from flathub.org.
- **Piano:** the piano samples, from a public sample library, the first time Piano is used.
- **Connectors**, only when you set them up: 1Password, Tailscale, port forwarding on your router (UPnP or NAT-PMP), Cloudflare Tunnel.
