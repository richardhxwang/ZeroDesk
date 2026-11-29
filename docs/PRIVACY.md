# Privacy

[简体中文](PRIVACY.zh-CN.md) | **English**

ZeroDesk has no accounts and no tracking. Your files, terminal, access token and certificate keys stay on your devices and in your browser. Two optional services run at zerodesk.cc: HTTPS names for devices, and signing in with a short code. They handle random device IDs and encrypted data only. Every statement on this page points to the code that implements it, so you can check it.

## What never leaves your devices

- Files, terminal sessions, app data and everything else you do in ZeroDesk.
- The device's access token (`~/.config/zerodesk/token`).
- The private key of the device's certificate. It is made on the device, and the service receives only a certificate request (CSR).
- The full sign-in code and claim key. The service receives a value derived from them (`lookup`) that cannot be turned back into the code.

## What zerodesk.cc sees and keeps

| Data | Why | How long | Code |
|---|---|---|---|
| Random device ID, e.g. `k3x9m2q7p4ab` | The device's name | Until the device is removed, or 180 days without contact | [`names.go`](../services/cert/names.go), [`server.go`](../services/cert/server.go) |
| SHA-256 of the device's secret (the secret itself stays on the device) | Recognising the same device | Same as above | [`store.go`](../services/cert/store.go) |
| The device's reported addresses | Writing its DNS records | Only as the current DNS records | [`server.go`](../services/cert/server.go) |
| Certificate request (CSR) | Getting the certificate from Let's Encrypt | Not stored | [`issuer.go`](../services/cert/issuer.go) |
| `lookup` and an encrypted blob from a sign-in code or claim key | First sign-in | In memory, 10 minutes (claim keys: up to 24 hours), deleted on first read | [`codes.go`](../services/cert/codes.go) |
| Encrypted "Your devices" list (optional) | Opening your device list in another browser | Until you delete it, or two years without use | [`vault.go`](../services/cert/vault.go), [`passkey.go`](../services/cert/passkey.go) |

The service also:
- uses the address your request comes from (`CF-Connecting-IP`) for rate limits, and to decide whether to publish a record for the device's public address. It does not store it;
- connects once to the device's public address on the ZeroDesk port when the device asks whether it can be reached from the internet ([`probe.go`](../services/cert/probe.go));
- logs only the method, the route template, the status and the time taken for each request, with no addresses, secrets or request bodies ([`server.go`](../services/cert/server.go), `ServeHTTP`).

zerodesk.cc loads no third-party scripts, fonts or images, and sets no cookies. Its content security policy only allows files from zerodesk.cc itself ([`page.go`](../services/cert/page.go)).

## How signing in with a code works

1. The device makes the code (8 characters on its screen, or the 16-character claim key in an install command made by your browser).
2. From the code, the device derives three values with PBKDF2 (600,000 rounds): `lookup`, an encryption key and a proof. It encrypts its own address with the key and posts only `lookup` and the encrypted address to zerodesk.cc.
3. Your browser derives the same three values from the code you type, fetches the encrypted address with `lookup` and decrypts it.
4. The browser opens the device's address with the proof in the part of the URL after `#`. Browsers never send that part to any server. The device checks the proof and signs the browser in.

The service never has the code or the proof, so it cannot read the device's address and cannot sign in to it. Test vectors shared by the device and the site are in [`services/cert/testdata`](../services/cert/testdata); the device side is in [`agent/signincode.go`](../agent/signincode.go).

## What is visible to others

- **DNS records.** Device names are public DNS records, so a LAN address shows up in public DNS, e.g. `192-168-1-23.k3x9m2q7p4ab.zerodesk.cc` → `192.168.1.23`. This is how HTTPS works for devices on a local network. The record shows an address and a random ID, and nothing about who you are.
- **Certificate transparency logs.** Every certificate is published in public logs by the certificate authority. ZeroDesk certificates contain only `k3x9m2q7p4ab.zerodesk.cc` and `*.k3x9m2q7p4ab.zerodesk.cc`, with no addresses ([`names.go`](../services/cert/names.go), `parseCSR`).
- **Cloudflare.** zerodesk.cc and its DNS are served by Cloudflare. Requests to zerodesk.cc pass through Cloudflare's network. Traffic between your browser and your device does not pass through zerodesk.cc or Cloudflare, unless you set up a Cloudflare Tunnel yourself.

## Using ZeroDesk without zerodesk.cc

zerodesk.cc is optional. Choose one of these when installing (`--https=…`), or later in **Settings › General › Secure Address**:

| Mode | What contacts what |
|---|---|
| **Off** (`--https=off`) | The device contacts no ZeroDesk service. Use `http://zerodesk.local`, its IP address, or a one-time link from `sudo zerodesk -signin-link`. |
| **Own domain** (`--https=domain`) | The device gets its own certificate from Let's Encrypt and writes DNS records in your Cloudflare zone with your token. zerodesk.cc is not involved. |
| **Own issuing server** (`--https=server`) | The device uses a copy of the issuing service you run. The service is in [`services/cert`](../services/cert). |
| **ZeroDesk** (default) | As described on this page. |

If zerodesk.cc is down, certificates already issued keep working until they expire (they are renewed 30 days early), and the device stays reachable over HTTP. New devices use HTTP until the service is back.

## Other outgoing requests from a device

These have nothing to do with zerodesk.cc:

- **App Store:** the catalogue, icons, screenshots and packages of the official CardputerZero store, from GitHub or the store's mirror in China (chosen by asking ipinfo.io for the country, as the device's own store does). On Linux computers, the Flathub catalogue from flathub.org.
- **Piano:** the piano samples, from a public sample library, the first time Piano is used.
- **Connectors**, only when you set them up: 1Password, Tailscale, port forwarding on your router (UPnP or NAT-PMP), Cloudflare Tunnel.
