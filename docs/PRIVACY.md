# Privacy

[简体中文](PRIVACY.zh-CN.md) | **English**

ZeroDesk has no accounts and no tracking. Two optional services run at zerodesk.cc: HTTPS names for devices, and signing in with a short code. This page lists what they receive, what they keep and for how long, what is visible to others, and where each part is in the code, so you can check it.

## What stays on your devices and in your browser

- Files, terminal sessions, app data and everything else you do in ZeroDesk stay on the device.
- The private key of the device's certificate is made on the device and never leaves it; the service receives a certificate request (CSR) only.
- The device's access token (`~/.config/zerodesk/token`) stays on the device, with these exceptions you choose yourself:
  - **1Password connector:** the device saves its access token, its name and its addresses in the 1Password vault you pick ([`agent/onepassword.go`](../agent/onepassword.go)).
  - **"Your devices" on zerodesk.cc:** the list in your browser holds each device's address and access token. It is kept in that browser's local storage as it is (not encrypted), so anyone using that browser profile can open those devices. Only the copy synced with an account key is encrypted (see below).
  - **Connected devices:** a desktop you connect another device to keeps that device's access token in `~/.config/zerodesk/peers.json`, readable only by its account.

## What the zerodesk.cc service receives and keeps

**Kept on disk** ([`services/cert/store.go`](../services/cert/store.go), [`vault.go`](../services/cert/vault.go), [`passkey.go`](../services/cert/passkey.go)):

| Data | Why | How long |
|---|---|---|
| Random device ID, e.g. `k3x9m2q7p4ab` | The device's name | Until the device is removed, or 180 days without contact |
| SHA-256 of the device secret. The service makes the secret at registration and sends it to the device once; the device sends it with every request after that | Recognising the same device | Same as above |
| The device's DNS records: the addresses it reported (LAN, Tailscale, and while port forwarding is on, the router's internet address) | Answering for its names | While the device reports them; removed with the device |
| Time of the newest certificate, its expiry, the certificate chain itself and which CA issued it | Renewal limits, and handing the same chain out again if a reply was lost. Certificates are public anyway (see below) | Replaced by the next certificate; removed with the device |
| For "Your devices" synced with an account key: a vault ID, SHA-256 of an access value, and the encrypted list | Opening the list in another browser | Until you delete it, or two years without use |
| For passkeys: the passkey's public key and ID, a random user handle, and the account key wrapped by the passkey (encrypted) | Opening the list with a passkey | Same as the vault |

**Held in memory only** ([`codes.go`](../services/cert/codes.go), [`relay.go`](../services/cert/relay.go), [`ratelimit.go`](../services/cert/ratelimit.go)):

- A sign-in code's `lookup` value and an encrypted blob with the device's addresses: usable for 10 minutes (a claim key's for up to 24 hours), removed when read or when the next sweep finds it expired. A restart removes all of them.
- Linking another browser by QR code: one encrypted message, for at most 10 minutes, removed when read.
- The address requests come from (`CF-Connecting-IP`), as a rate-limit key, and to decide whether a device may publish a record for its public address.

**Logged** ([`server.go`](../services/cert/server.go)): for each request the method, the route template, the status and the time taken. Errors in DNS updates, issuance and cleanup are logged with the device ID and, for certificates, the names involved. No addresses, secrets or request bodies are logged.

**Sent with requests, not stored:** every device request carries the ZeroDesk version in its `User-Agent`.

The service also connects once to a device's public address on its ZeroDesk port when the device asks whether it can be reached from the internet ([`probe.go`](../services/cert/probe.go)).

zerodesk.cc loads no third-party scripts, fonts or images, sets no cookies, and its content security policy allows only files from zerodesk.cc itself ([`page.go`](../services/cert/page.go)). It also allows the page to contact device names under zerodesk.cc, used only to check which of a device's addresses answers; those requests go to the device, never to zerodesk.cc, and carry no cookies or referrer.

## Signing in with a code

1. The device makes the code: 8 characters on its screen or in the install output, or the 16-character claim key that your browser put into the install command.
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
- **Cloudflare.** zerodesk.cc and its DNS are served by Cloudflare, so requests to zerodesk.cc pass through Cloudflare. Traffic between your browser and your device does not pass through zerodesk.cc or Cloudflare, unless you set up a Cloudflare Tunnel yourself.

## Changing the mode, or not using zerodesk.cc

Choose at install time (`--https=…`), in **Settings › General › Secure Address**, or with `sudo zerodesk -https <mode>`:

| Mode | What contacts what |
|---|---|
| **Off** (`--https=off`) | The device contacts no ZeroDesk service, except to finish removing names it had before (see below). |
| **Own domain** (`--https=domain`) | The device gets its certificate from Let's Encrypt and writes DNS records in your Cloudflare zone with your token. zerodesk.cc is not involved. |
| **Own issuing server** (`--https=server`) | The device uses a copy of the issuing service you run, from [`services/cert`](../services/cert). |
| **ZeroDesk** (default) | As described on this page. |

When you change the mode, the device removes its names and DNS records from the old service or zone. Until that has worked, it keeps what it needs for the removal (the old device secret, or the old zone's Cloudflare token) in `~/.config/zerodesk/https/cleanup.json`, readable only by its account, and retries for up to 7 days while it runs. `sudo zerodesk -https off` waits for the running service and says what was removed and what is left ([`agent/https_cleanup.go`](../agent/https_cleanup.go)).

If zerodesk.cc is down, certificates already issued keep working until they expire (they are renewed 30 days early), and the device stays reachable over HTTP. New devices use HTTP until the service is back.

## Other outgoing requests from a device

These have nothing to do with zerodesk.cc:

- **App Store:** the catalogue, icons, screenshots and packages of the official CardputerZero store, from GitHub or the store's mirror in China (chosen by asking ipinfo.io for the country, as the device's own store does). On Linux devices, the Flathub catalogue from flathub.org.
- **Piano:** the piano samples, from a public sample library, the first time Piano is used.
- **Connectors**, only when you set them up: 1Password, Tailscale, port forwarding on your router (UPnP or NAT-PMP), Cloudflare Tunnel.
