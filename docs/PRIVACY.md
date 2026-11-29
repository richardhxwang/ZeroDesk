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
- **The install command:** a claim key and any key or token you add to the command are used once. The installer moves them into files only the account ZeroDesk runs as can read (mode 0600), but the command stays in the shell history of the terminal you pasted it into until you delete that line. The [README](../README.md#connectors) says how, and where each value can be entered on the device instead.

## What the zerodesk.cc page keeps in your browser

The page at zerodesk.cc keeps these in the browser's local storage, not encrypted ([`services/cert/web/assets/app.js`](../services/cert/web/assets/app.js)):

| Key | What it holds |
|---|---|
| `zd.vault` | **Your devices**: each device's name, address, its other addresses and its access token |
| `zd.pending` | Devices added, changed or removed in this browser that the synced copy does not have yet, with the same fields |
| `zd.recover` | In a browser that an older version signed in with an account key: a copy of the list from before the first sync, kept until you choose **Keep them** or **Remove them** |
| `zd.account` | The account key, once you created or entered one |
| `zd.version`, `zd.format` | The synced copy's version, and the storage format of this browser |
| `zd.claim` | The claim key of **Add a device**, until its device has been added or you choose **Start again**; it is not used after 24 hours |
| `zd.guide.add` | That the guide on **Add a device** was shown |

Anyone using that browser profile can read them, and with the access tokens open those devices. When the browser cannot write to its storage, the page keeps them in memory until the tab is reloaded or closed, and says so. The tab's session storage also holds, for up to 10 minutes, a sign-in on its way (the device's addresses, a one-time state and the claim key), and the device IDs of a connection between devices in progress.

The page passes access tokens to a device in the part of the device's address after `#`, which browsers never send to a server; the device's page reads it there and removes it from the address bar ([`agent/https_pages.go`](../agent/https_pages.go)). **Open** passes that device's own token. **Connect them** passes each device the names, addresses and access tokens of the others, which the device then keeps in `peers.json`.

After a sign-in with a code, the device's page offers **Add to Your devices**. It names the site the device uses (zerodesk.cc, or your own issuing server), and says that the site keeps the device's name, addresses and access token in this browser unencrypted, and that with an account key, which is in this browser too, the browser encrypts a copy before it is saved on that site.

Only the copy synced with an account key leaves the browser, encrypted in the browser first (see below). The account key itself is never sent.

## What the zerodesk.cc service receives and keeps

The service keeps its data in one database file ([`services/cert/store.go`](../services/cert/store.go), [`vault.go`](../services/cert/vault.go), [`passkey.go`](../services/cert/passkey.go)) and some of it in memory only ([`codes.go`](../services/cert/codes.go), [`relay.go`](../services/cert/relay.go), [`ratelimit.go`](../services/cert/ratelimit.go)). A cleanup runs when the service starts and then every hour ([`main.go`](../services/cert/main.go)); "the next cleanup" below is within an hour.

**Requests from a device** ([`agent/https_client.go`](../agent/https_client.go)). Each carries `zerodesk/<version>` in its `User-Agent`.

| Request | What is sent | What is kept | Until |
|---|---|---|---|
| Register (`POST /v1/devices`), once for each device name | nothing else | A random device ID, e.g. `k3x9m2q7p4ab`; SHA-256 of the device secret, which the service makes and sends to the device in this answer only; the date of registration; the date of the last contact | The device removes itself (below), or the first cleanup after 180 days without contact |
| Report its addresses (`PUT /v1/devices/<id>/addresses`), when they or its port change and at least every 6 hours | The device secret; its addresses (LAN, Tailscale, and while port forwarding is on, the router's internet address); the port to test from the internet | The DNS records for these addresses, in the database and in zerodesk.cc's DNS at Cloudflare; the date of the last contact | Records: the next report; all of it: the device's removal |
| Get a certificate (`POST /v1/devices/<id>/certificate`) | The device secret; a CSR with the device's public key and names | When the newest certificate was issued, its expiry, the certificate chain and the CA that issued it, to hand out the same chain again if an answer was lost (certificates are public anyway, see below); the date of the last contact | The next certificate; the device's removal |
| Remove itself (`DELETE /v1/devices/<id>`), when it leaves the service | The device secret | Nothing: its entry and its DNS records are deleted | |
| Post a sign-in code (`POST /v1/codes`) | `lookup` and an encrypted blob with the device's addresses; no device ID or secret | In memory: both | Usable for 10 minutes and deleted when read; an unread one stays until the next cleanup after that. A restart deletes all. A device with an unused claim key posts it again every 9 minutes, until a browser has signed in with it or it is 24 hours old |

**Requests from the zerodesk.cc page in your browser.** They carry what the browser sends with any request, such as its `User-Agent`; the service neither keeps nor logs it.

| Request | What is sent | What is kept | Until |
|---|---|---|---|
| Read a sign-in code (`GET /v1/codes/<lookup>`); a device connecting another one with its code sends this too, without the ZeroDesk version | `lookup` | Nothing; the entry is deleted | |
| "Your devices" synced with an account key (`/v1/vaults/<id>`: read, write, delete) | A vault ID and an access value, both derived from the account key in the browser; for a write, the encrypted list and the version it replaces | The vault ID; SHA-256 of the access value; the encrypted list; its version (the time of its last change, in milliseconds); the date it was last read or written | **Delete saved devices** on the **Account** page, or the first cleanup two years after the last read or write |
| Add a passkey (`/v1/passkeys/register/…`) | The vault ID and access value; the passkey's registration answer; the account key wrapped by the passkey (encrypted) | The passkey's ID and public key, with what is kept to check it: the authenticator's model ID (AAGUID), its signature counter, transports and the attestation it gave; a random user handle; the wrapped account key; which vault it opens; the date it was added | The vault's removal |
| Sign in with a passkey (`/v1/passkeys/login/…`) | The passkey's sign-in answer | The new signature counter; the sign-in counts as a use of the vault that day | |
| Link another browser by QR code or link (`/v1/relay`) | The new browser opens a slot; the signed-in one puts in the account key, encrypted to a one-time key that only the new browser has | In memory: the encrypted account key | Usable for 10 minutes after the slot was opened and deleted when read; an unread one stays until the next cleanup after that. A restart deletes it |

Between the two steps of adding a passkey or signing in with one, the service holds the WebAuthn challenge in memory for up to 5 minutes.

**For every request**, the address it comes from (`CF-Connecting-IP`) is used in memory as a rate-limit key, for the hour the limit counts. For an address report, the service also compares it with the reported addresses, to decide whether the device may publish a record for its public address, and returns it to the device.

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

- Until that has worked, it keeps what it needs for the removal (the old device secret, or the old zone's Cloudflare token) in `~/.config/zerodesk/https/cleanup.json`, readable only by its account, and retries while it runs.
- In own-domain mode, the Cloudflare token that last worked for the zone is also kept in `~/.config/zerodesk/https/device.json`, so the old zone's records can still be removed after a new token replaced the one in `https/cloudflare-token`.
- A removal that kept failing for 7 days, or that the service refuses because it does not accept the device's secret (as it does for a device it has already removed, and for a wrong secret), is no longer retried by itself. It stays listed in **Settings › General › Secure Address** as no longer retried, and `sudo zerodesk -https <mode>` on the device tries it again.
- `sudo zerodesk -https <mode>` waits for the running service and says what was removed and what is left. It exits with status 3 when a removal is not confirmed; run it again to retry.
- zerodesk.cc's 180-day cleanup covers only names under zerodesk.cc. Records under your own domain are removed only by the device: if a removal there stays listed, delete the device's records (`<id>.<your domain>` and the names under it) in Cloudflare yourself.

To stop using an HTTPS address before uninstalling, run `sudo zerodesk -https off` on a Linux device or `sudo zerodesk-cp0 -https off` on a CardputerZero.

If zerodesk.cc is down, certificates already issued keep working until they expire (they are renewed 30 days early), and the device stays reachable over HTTP. New devices use HTTP until the service is back.

## Other outgoing requests from a device

These have nothing to do with zerodesk.cc:

- **App Store:** the catalogue, icons, screenshots and packages of the official CardputerZero store, from GitHub or the store's mirror in China (chosen by asking ipinfo.io for the country, as the device's own store does). On Linux devices, the Flathub catalogue from flathub.org.
- **Piano:** the piano samples, from a public sample library, the first time Piano is used.
- **Connectors**, only when you set them up: 1Password, Tailscale, port forwarding on your router (UPnP or NAT-PMP), Cloudflare Tunnel.
