# zerodesk-cert

The issuing service behind ZeroDesk's HTTPS device names, and the
`https://zerodesk.cc` entry page.

- Every device registers once and gets a random id. It is then known as
  `<dashed-ip>.<id>.<domain>` for each address it reports, and as
  `<id>.<domain>` when it holds a public address itself.
- The device sends a CSR. The service runs ACME DNS-01 against Let's
  Encrypt with that CSR (lego's `ObtainForCSR`), so it never sees a
  private key.
- DNS records live in a Cloudflare zone, managed with a token limited to
  that zone.
- Sign-in codes and claim codes pass through it as ciphertext it cannot
  read.
- "Your devices" can be kept as an encrypted vault, reached with an
  account key, a passkey (WebAuthn PRF) or a link from a signed-in
  browser. The service holds only ciphertext and opaque ids.

The same binary serves ZeroDesk's own instance at `cert.zerodesk.cc` and
any user who runs it with their own domain ("own issuing server" in
Settings › General › Secure address).

## API

All answers are JSON; every error is `{"error":"…"}`.

| Route | Auth | What it does |
|---|---|---|
| `POST /v1/devices` | none | `201 {"id","secret"}`. 10 per source address per hour. |
| `PUT /v1/devices/{id}/addresses` | Bearer | Body `{"addresses":[…], "port":8686}` (≤ 8 addresses, `port` optional). Replaces the device's A/AAAA records exactly. `200 {"names":{addr:name}, "public":"<id>.<domain>"\|"", "seen":"<source ip>", "reachable":true\|false}`. 30 per device per hour. |
| `POST /v1/devices/{id}/certificate` | Bearer | Body `{"csr":"<PEM>"}`. `200 {"certificate":"<PEM chain, leaf first>","not_after":"RFC3339"}`, `429 {"error","retry_after"}`, `502 {"error"}`. |
| `DELETE /v1/devices/{id}` | Bearer | Removes the device and every record under `<id>.<domain>`. `204`. |
| `POST /v1/codes` | none | Body `{"lookup","blob","ttl"}`. Stores an opaque sign-in blob. `201 {"expires_in"}`. 20 per source address per hour. |
| `GET /v1/codes/{lookup}` | none | `200 {"blob"}` once, then `404`. 900 per source address per hour. |
| `GET/PUT/DELETE /v1/vaults/{id}` | `Vault <auth>` | The encrypted device list. `PUT {blob, prev_updated}` with optimistic concurrency (`409` on conflict); `prev_updated: 0` creates; at most 64 KiB. A missing vault, a wrong auth and a malformed id answer the same `404` on every method. |
| `POST /v1/passkeys/register/{begin,finish}` | `Vault <auth>` | Adds a passkey that holds the account key, wrapped with the passkey's PRF output. At most 10 per vault (`409`). |
| `POST /v1/passkeys/login/{begin,finish}` | none | `{vault_id, wrapped}` after a valid assertion. |
| `POST /v1/relay`, `PUT/GET /v1/relay/{slot}` | none | One ciphertext (≤ 2 KiB) from a signed-in browser to a new one; 10 minutes, deleted on read. |
| `GET /healthz` | none | `200 {"status":"ok"}`; `503` when the DNS token is missing. |
| `GET /`, `/add`, `/code`, `/account`, `/link` | none | The web app (static, strict CSP, no inline code). |
| `GET /install` | none | `302` to the Linux install script. |
| `GET /install/agent.md`, `/llms.txt` | none | Install instructions for AI agents, and a short index. |

The full contract, including the rules the device follows, is kept with
the device-side design notes. Details of this implementation:

- **Bearer auth:** a wrong secret, an unknown id and a malformed id all
  get the same `401 {"error":"unauthorized"}`, and a hash comparison runs
  in every case.
- **Addresses:** loopback, multicast, unspecified, link-local, zoned,
  IPv4-mapped and `0.0.0.0/8` addresses are refused, and IPv6 addresses
  whose dashed form would start or end with `-` (such as `::5`). Up to 8
  entries; duplicates are merged. `names` is keyed by the canonical form
  of each address (`2001:db8::1`, not `2001:0DB8::1`).
- **Apex record:** `<id>.<domain>` points at the source address only when
  that address is in the reported list and is a public address (not
  private, shared 100.64/10 or ULA: a self-hosted service on a LAN or
  tailnet sees those). `reachable` is present only then,
  and only when `port` was sent: one TLS handshake attempt to
  `<source>:<port>` with a 3 s limit. A TLS alert also counts as
  reachable; nothing is logged.
- **CSR:** its names (DNS SANs and the subject CN) must be a non-empty
  subset of `*.<id>.<domain>` and `<id>.<domain>`, in lower case. The raw
  subjectAltName extension may hold only dNSName entries (no IP, email,
  URI, otherName, registeredID or any other type). Keys: ECDSA P-256, or RSA 2048 to 4096 bits (Let's
  Encrypt refuses larger RSA keys).
- **Reissue rule:** refused with `429` while the newest certificate is
  less than 7 days old and has more than 30 days left. `retry_after` is in
  seconds, and the `Retry-After` header carries the same value. A second
  request for the same device while one is running also gets `429`
  (`retry_after` 60).
- **Re-delivery:** the newest chain is kept. A request with the same
  public key and the same names (SANs and CN, sorted) gets that chain
  again with `200`, without asking the CA, as long as it came from the
  current `CERT_ACME_DIRECTORY` and has more than 30 days left. So a
  device whose answer was lost is not locked out for 7 days; its new CSR
  bytes do not matter.
- **Time limit:** a certificate request is cut off after 90 s
  (`CERT_ISSUE_TIMEOUT`) with a `502`, because Cloudflare's proxy gives up
  at 100 s. A certificate that arrives after that does not count against
  the reissue rule; it is kept for re-delivery to the same key and counts
  once handed out. A request that gives up (time limit, or the device
  disconnects) while still waiting for one of the 4 ACME slots is never
  sent to the CA. Issuance normally takes 25 to 30 s.
- **Cleanup:** devices not seen for 180 days are removed, hourly, with
  every record under their id. When the DNS API fails, the device stays
  for the next run.
- **Codes:** `lookup` is 32 lower-case hex characters, `blob` unpadded
  base64url of at most 512 characters, `ttl` 60 to 86400 seconds (default
  600; claim codes made by the page use up to a day). Entries live in
  memory only, are deleted on first read, and are lost on restart.
- **Vaults:** a missing vault, a wrong auth and a malformed id get the
  same `404` on every method. Vaults neither read nor written for two
  years are deleted with their passkeys.
- **Passkeys:** discoverable, user verification required, user name
  "ZeroDesk" and a random handle; at most 10 per vault. The page never
  sends PRF outputs to the service.

The exact formats (derivations, encryption, fragments) are fixed by
`testdata/code-vectors.json` and `testdata/vault-vectors.json`, which the
Go tests, the page and the device all check against.

## Running it with your own domain

1. Put the domain (or a parent of it) on Cloudflare.
2. Create a Cloudflare API token with exactly these permissions, limited
   to that one zone:
   - Zone › DNS › Edit
   - Zone › Zone › Read (lego and the service use it to find the zone)
3. Build: `CGO_ENABLED=0 go build -trimpath -o zerodesk-cert .`
4. Configure through the environment, or a `KEY=VALUE` file given with
   `-config` (the environment wins):

| Variable | Default | Meaning |
|---|---|---|
| `CERT_DOMAIN` | (required) | Names are issued under this domain, e.g. `home.example.com`. |
| `CF_DNS_API_TOKEN` | (empty) | The token above. Without it the service starts, but DNS and certificate routes answer 503. |
| `CF_ZONE_ID` | looked up | The zone id; looked up from the domain when empty. |
| `CERT_ACME_DIRECTORY` | `staging` | `staging`, `production` (Let's Encrypt), or any ACME directory URL. Test with staging first. |
| `CERT_ACME_EMAIL` | (empty) | Optional contact for the ACME account. |
| `CERT_LISTEN` | `127.0.0.1:8740` | Listen address. |
| `CERT_DATA_DIR` | `/var/lib/zerodesk-cert` | Device store (`devices.db`) and ACME account keys. Mode 0700. |
| `CERT_CLIENT_IP_HEADER` | `CF-Connecting-IP` | Header holding the client address; `none` uses the TCP peer. |
| `CERT_DNS_TTL` | `120` | TTL of device records, in seconds (≥ 60). |
| `CERT_DNS_RESOLVERS` | `1.1.1.1:53,8.8.8.8:53` | Resolvers for the DNS-01 propagation check. |
| `CERT_ISSUE_TIMEOUT` | `90s` | Limit for one certificate request. |
| `CERT_INSTALL_URL` | ZeroDesk's latest release `install.sh` | Target of `GET /install`; `none` disables it. |
| `CERT_RP_ID` | `CERT_DOMAIN` | WebAuthn relying-party id for passkeys. |
| `CERT_RP_ORIGINS` | `https://CERT_DOMAIN` | Page origins allowed in passkey ceremonies, comma-separated. The first one is the site: the page, `/install/agent.md` and `/llms.txt` are served there and name it. Requests to the others, except the API under `/v1/` and `/healthz`, are redirected (308) to the same path on the first. |

Starting the service registers an ACME account in the data directory,
which accepts the CA's subscriber agreement.

### It must sit behind TLS

The service speaks plain HTTP. Put it behind a TLS-terminating proxy or
tunnel (Cloudflare Tunnel, Caddy, nginx) and keep it on a loopback
address.

The source address comes from `CF-Connecting-IP` (or the header you
configure). It is trusted only because nothing but the proxy can reach
the listener. If the port is reachable from anywhere else, anyone can
forge the header and get an apex record pointing at an address of their
choice. The service logs a warning when it listens on a non-loopback
address while trusting a header.

### systemd

`deploy/zerodesk-cert.service` is a hardened example unit:
- runs as its own system user;
- `ProtectSystem=strict`, with only the state directory writable (0700);
- `NoNewPrivileges`, no capabilities, `PrivateTmp`, a system-call filter.

```sh
sudo useradd --system --no-create-home --shell /usr/sbin/nologin zerodesk-cert
sudo install -D -m 0755 zerodesk-cert /opt/zerodesk-cert/zerodesk-cert
sudo install -m 0600 /dev/stdin /etc/zerodesk-cert.env <<'EOF'
CERT_DOMAIN=home.example.com
CERT_ACME_DIRECTORY=staging
CF_DNS_API_TOKEN=…
EOF
sudo install -m 0644 deploy/zerodesk-cert.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now zerodesk-cert
curl -s 127.0.0.1:8740/healthz
```

While the service uses staging, every device that tests it must accept
staging certificates as well, which browsers do not trust. Set
`ZERODESK_ACME_DIRECTORY=staging` in the device service's environment:

```sh
sudo systemctl edit zerodesk        # on a CardputerZero: zerodesk-cp0
# add, then save:
#   [Service]
#   Environment=ZERODESK_ACME_DIRECTORY=staging
sudo systemctl restart zerodesk     # on a CardputerZero: zerodesk-cp0
```

Without it the device receives the staging chain, refuses to load it and
asks for it again at its next check, so it stays on HTTP.

The device's test variables are `ZERODESK_ACME_DIRECTORY`,
`ZERODESK_CERT_SERVER` (in ZeroDesk mode, the issuing service to register
with instead of zerodesk.cc) and `ZERODESK_ENTRY_PAGE` (in ZeroDesk mode, the
page a sign-in returns to). Set them only in the service's environment, as
above. The service records them in `~/.config/zerodesk/https/testbed.json`
when it starts, and `zerodesk -signin-code`, `-signin-link`, `-claim`,
`-https` and the CardputerZero screen take them from there once the service
has run with them, so the installer and commands run by hand need nothing
extra. A variable set in a command's own environment wins over the recorded
one.

Switch `CERT_ACME_DIRECTORY` to `production` once a staging certificate
works, and remove that line from the test devices (`sudo systemctl edit
zerodesk`, then restart). At that start the service writes `testbed.json`
again, or deletes it when none of these variables is set. Each directory
gets its own account file.

## Let's Encrypt limits

- **New certificates:** at most 50 per registered domain per week.
  Renewals of the same set of names are exempt. Every device under one
  domain shares this limit.
- **Public Suffix List:** listing `zerodesk.cc` on the PSL makes each
  `<id>.zerodesk.cc` its own registered domain, so devices stop sharing
  the limit. Browsers also stop treating different devices as the same
  site, so cookies cannot be shared between them. ZeroDesk plans to submit
  `zerodesk.cc`; nothing has been submitted yet. Use the same approach
  with your own domain if you issue for many devices.
- **Duplicates:** at most 5 certificates for the same set of names per
  week. The 7-day reissue rule keeps a device well under that.

## Privacy

The service stores, per device:
- the id;
- SHA-256 of its secret;
- created and last-seen dates, at day precision;
- the time and expiry of its newest certificate, and that certificate
  chain (public, as in the Certificate Transparency logs) with the CA
  directory it came from;
- the A/AAAA records it wrote.

There are no accounts, emails, names or hostnames.

- **Logs:** the access log holds the method, the route template (no ids
  or lookups), the status and the duration. Errors name the device id
  where needed, and anything that looks like an IP address is removed
  from error text.
- **Source addresses:** used to answer, to decide the apex record, and
  as rate-limit keys held in memory for an hour.
- **Sign-in codes:** stored as anonymous `lookup → blob` pairs, in memory
  only, never linked to a device and never logged. The blob is encrypted
  with a key derived from the code, which the service never sees.
- **Vaults:** `vault_id → {SHA-256(auth), ciphertext, version, last-used
  day}`. The key that decrypts a vault is derived from the account key in
  the browser; the service never receives it. Passkey records hold the
  credential's public key and the wrapped account key.
- **The page** loads nothing from other origins and runs no analytics.
  Cloudflare's proxy adds its own Network Error Logging headers unless
  that is turned off for the zone.
- **Inherent to the design:**
  - DNS names reveal a device's LAN addresses: anyone who knows a name
    can look up the private address it points to.
  - Cloudflare carries the traffic to this service (tunnel and proxy) and
    hosts the DNS zone.

## Tests

```sh
go test ./...
```

The tests drive the HTTP API with a fake DNS provider and a fake ACME
issuer. They cover:
- address and CSR validation;
- that authentication failures look the same;
- rate limits;
- exact record replacement and the apex rule;
- the reissue rule, re-delivery to the same key, issuer failure and
  timeout, and queued jobs dropped when their request gives up;
- raw subjectAltName checks (otherName, registeredID);
- address updates racing a delete, and private sources never public;
- cleanup;
- code relay and expiry;
- that logs hold no addresses or secrets;
- the page's CSP and assets;
- vault auth, versions, size, idle deletion (also against a read
  during cleanup) and rate limits;
- the 10-passkey limit under concurrent registrations;
- the deployment's domain in the page;
- the relay, and the passkey endpoints' auth and single-use sessions.

`testdata/code-vectors.json` holds the sign-in code derivation vectors
shared with the device and the page. Regenerate it only on purpose:
`go test -run TestCodeVectors -update`.

`testdata/browser-check.mjs` checks the app in headless Chrome against a
running service:
- both vector files, computed with WebCrypto;
- a typed code, and a claim from "Add a device" that the waiting tab
  completes by itself, with nothing secret sent to the service;
- the copy actions, with every request recorded from the first
  navigation;
- `#add=` from an expected and an unexpected device, and a second one
  from the same device; the addresses it keeps and Open falling back to
  the next one; the `#done=` receipt of a sign-in not added;
- a self-hosted deployment's install command, `zerodesk.txt` and
  CardputerZero steps, and option validation for the Raspberry Pi file
  against `testdata/token-vectors.json` (the formats the device parses);
- `#connect=` with both tokens, with either or both missing, and
  "Connect them" with 18 devices in batches and token limits in UTF-8
  bytes;
- vault sync: sign-out during a read and during the encryption of a
  write, a removal and a deletion made in another browser, a failed save
  (on Your devices and Account), storage that cannot be written or fills
  up (sign-out still clears it), and a list from an older version;
- an account key, a passkey with PRF on a virtual authenticator (and that
  no PRF output is sent), the link relay between two browsers, sign-out
  and deletion;
- the guide;
- layout in light/dark at 1440 and 375 px in English, Chinese and
  Japanese: no overflow, contrast at least 4.5:1, no element closer than
  12 px to its neighbour, and at least 20 px inside cards.

```sh
CERT_DOMAIN=zerodesk.cc CERT_RP_ID=localhost CERT_RP_ORIGINS=http://localhost:18740 \
  CERT_DATA_DIR=$(mktemp -d) CERT_LISTEN=127.0.0.1:18740 ./zerodesk-cert &
node testdata/browser-check.mjs http://localhost:18740
```

It needs `playwright-core` and Chrome; set `PLAYWRIGHT_CORE_PATH` and
`CHROME_PATH` if they are not found.

## Third-party code and assets

- `github.com/go-acme/lego/v4` (MIT): ACME and the Cloudflare DNS-01 provider.
- `github.com/cloudflare/cloudflare-go/v6` (Apache-2.0): DNS records.
- `go.etcd.io/bbolt` (MIT): the device and vault store.
- `github.com/go-webauthn/webauthn` (BSD-3-Clause): passkeys.
- driver.js 1.14.0 (MIT), in `web/assets/driver.js` and `driver.css`, with
  its licence in `web/assets/LICENSE-driver.js.txt`: the guide.
- qrcode-generator 2.0.4 (MIT, licence in the file header), in
  `web/assets/qrcode.js`: the optional link QR code.
- Sora (SIL Open Font License 1.1), in `web/fonts/`, with its licence in
  `web/fonts/OFL-Sora.txt`.
