# Installing ZeroDesk: instructions for AI agents

ZeroDesk is a desktop for Linux computers and the M5Stack CardputerZero that the user opens in a web browser.
It is installed on a **device** (a server, VPS, Raspberry Pi or PC); the user opens it from **their computer**, which only runs the browser.

Follow these steps exactly. Ask the user before doing anything this page does not cover.

## Where to install: never on the machine you run on

- You run on the user's computer. **Never install ZeroDesk on the machine you are running on**, even if it is Linux.
- Install on the device the user names, by logging in to it over SSH.
- The SSH address has the form `root@<device IP>` (or another user name). If the user did not give one, ask for it. Do not guess.
- **SSH key:** if `ssh -o BatchMode=yes root@<device IP> true` succeeds, a key works; go ahead.
- **SSH password:** if SSH asks for a password, stop. Do not ask for the password and do not try to type it. Give the user the install command from below and ask them to run it themselves, either in their own SSH session or in their provider's **web console** (the browser terminal most cloud providers offer). Then continue with "Verify" once they paste the output.

## What you need from the user

- **The device's SSH address**, as above.
- **A claim:** a one-time code that the "Add a device" page (https://zerodesk.cc/add) generated in the user's browser. It is 16 characters, shown as four groups of four. Use only the claim the user gives you. It signs in one browser: the tab that made it. The device accepts it for 24 hours from when the installer stores it there, and that tab waits for the device for up to 24 hours from when it made the claim, so run the install command once, soon after you get the claim. If the user has none, ask them to open https://zerodesk.cc/add, choose "Linux / VPS", and copy the prompt or command from there.
- **Optional secrets**, only if the user gives them: a Tailscale auth key, a Cloudflare Tunnel token, or a Cloudflare DNS token.

## Install

The installer runs on the device, as root (or with `sudo`). Replace `root@<device IP>` with the device's SSH address and `<claim>` with the user's claim:

```sh
ssh -t root@<device IP> 'curl -fsSL https://zerodesk.cc/install | sudo sh -s -- --claim <claim> --yes'
```

Type it directly; do not save it in a script or file. When logged in as root, `sudo` can be left out.

The claim and any key or token in this command stay in the shell history wherever an interactive shell ran it: on the device, when the user pastes it into an SSH session or web console; on the user's computer, when it is typed into a terminal there. (A command you run through a non-interactive shell is not saved in a history.) The installer moves the values into files only the ZeroDesk account can read, but it cannot remove that line. Tell the user so, and how to clear it in bash: `history | tail` shows the line's number, `history -d <number>` deletes it, and `history -w` saves the change. In zsh, delete the line from `~/.zsh_history`.

`https://zerodesk.cc/install` redirects to the installer in ZeroDesk's latest GitHub release. If https://zerodesk.cc cannot be reached, use that URL directly:

```sh
ssh -t root@<device IP> 'curl -fsSL https://github.com/richardhxwang/ZeroDesk/releases/download/v0.5.0-beta/install.sh | sudo sh -s -- --claim <claim> --yes'
```

Minimal images (Kali, Alpine, many VPS images) may have neither `curl` nor `wget`, and the command then fails with `curl: command not found`. Check first with `ssh root@<device IP> 'command -v curl'`; if it prints nothing, install curl with the device's package manager, then run the install command:

```sh
sudo apt install -y curl            # Debian, Ubuntu, Kali, Raspberry Pi OS
sudo dnf install -y curl            # Fedora, RHEL, Rocky, Alma
sudo apk add curl                   # Alpine
sudo pacman -S --noconfirm curl     # Arch
sudo zypper -n install curl         # openSUSE
```

### Flags

| Flag | Meaning |
|---|---|
| `--claim <claim>` | The one-time claim from the user's "Add a device" page. The browser tab that made it signs the user in when the install finishes. Only with `--https=zerodesk` (the default) or `--https=server`: with `--https=off` or `--https=domain` the device stores the claim but never posts it, so the tab keeps waiting; leave `--claim` out then and report `ZERODESK_SIGNIN_URL`. |
| `--yes` | Do not ask questions; use the defaults. |
| `--https=zerodesk` | Default. The device gets an HTTPS name under zerodesk.cc. |
| `--https=off` | HTTP only. On a fresh install the device never contacts any ZeroDesk service. A device leaving an earlier HTTPS mode keeps contacting that mode's service (or Cloudflare, for an own domain) until its old names are removed: after 1 minute, then at most an hour apart, for up to 7 days. |
| `--https=domain --domain <zone> --cloudflare-dns-token <token>` | HTTPS names under the user's own Cloudflare zone. The token must be limited to that zone (Zone › DNS › Edit). |
| `--https=server --cert-server <https url>` | Use the user's own issuing server instead of zerodesk.cc. |
| `--tailscale-authkey <key>` | Join the user's tailnet during the install, so the device can be reached from anywhere. |
| `--cloudflare-tunnel-token <token>` | Run the user's Cloudflare Tunnel, to publish ZeroDesk under their own hostname. |
| `--user <account>` | The account ZeroDesk runs as. Default: on a device where ZeroDesk is already installed, the account it runs as; on a new install, the account that ran `sudo`, else one with a login session, else the regular account with the lowest UID. |

## Verify

On the device (over the same SSH connection):

```sh
systemctl is-active zerodesk        # systemd hosts
rc-service zerodesk status          # OpenRC hosts (Alpine)
curl -fsS http://127.0.0.1:8686/api/hello
```

`/api/hello` answers with a small JSON document when ZeroDesk is running.

## Result lines

The installer always ends with these five lines, in this order, on standard output:

```text
ZERODESK_STATUS=ok
ZERODESK_SIGNIN_URL=https://<name>:8686/q/<key>
ZERODESK_CODE=<XXXX-XXXX>
ZERODESK_REACHABLE=yes
ZERODESK_ERROR=
```

- `ZERODESK_STATUS` is `ok` or `error`.
- `ZERODESK_SIGNIN_URL` is a one-time sign-in link to the device, valid for 10 minutes, usable once. It may be empty on failure.
- `ZERODESK_CODE` is a sign-in code for https://zerodesk.cc, or empty (for example with `--https=off`).
- `ZERODESK_REACHABLE` is `yes`, `no` or `unknown`: whether port 8686 answers from the internet. It is `unknown` for hosts without a public address (home networks).
- `ZERODESK_ERROR` is empty on success, otherwise one of the codes below. A human-readable message is printed above the lines.

The values in angle brackets above are placeholders. Read the real values from the installer's output.

### Exit status

| Status | `ZERODESK_ERROR` | Meaning | What to do |
|---|---|---|---|
| 0 | (empty) | Running; sign-in printed | Report back |
| 1 | `not_root` | Not run as root | Run it with `sudo` |
| 2 | `bad_flags` / `bad_user` | A flag is wrong (a flag given an empty value, such as `--https=`, counts as wrong), or the account named with `--user` cannot be used | Fix the command; do not guess values |
| 3 | `no_user` | The device has no regular user account for ZeroDesk to run as | Ask the user which account to use, or to create one |
| 4 | `download_failed` | Download or install failed | Report the message above the lines |
| 4 | `package_installed` | ZeroDesk is already installed from a distribution package (`zerodesk-linux`) | Do not force it; tell the user to upgrade with the package manager |
| 5 | `service_failed` | Installed, but the service did not start | Run `journalctl -u zerodesk -n 50` on the device and report it |
| 6 | `cert_timeout` | Running, but HTTPS was not ready in time; an HTTP link is printed | Report the link; HTTPS usually follows within minutes |
| 7 | `signin_failed` | Running, but no sign-in link could be made | Run `sudo zerodesk -signin-link` on the device once (on a CardputerZero: `sudo zerodesk-cp0 -signin-link`); if it fails too, report its message |
| 8 | `options_failed` | The values given (`--https`, `--claim`, keys or tokens) could not be stored for the account: a key or token this device refuses, a claim the agent could not store, or a secure address mode that is not in force (another change replaced it, or applying it failed); ZeroDesk was not started | Report the message above the lines; do not retry with the values printed anywhere |
| 9 | `tunnel_failed` | The service runs and a sign-in link was made, but `cloudflared` (needed for `--cloudflare-tunnel-token`) could not be installed | Report it, with the sign-in link; the user can install it later in Settings › Connectors › Cloudflare Tunnel |

`ZERODESK_STATUS=ok` comes only with exit status 0.

## Report back to the user

Tell the user, in a few lines:

1. Whether the install worked (`ZERODESK_STATUS`).
2. The sign-in link (`ZERODESK_SIGNIN_URL`), and that it works once within 10 minutes. If they used a claim, the browser tab they left open on https://zerodesk.cc/add signs them in by itself.
3. Reachability. If `ZERODESK_REACHABLE=no` on a cloud server, the provider's firewall (security group) blocks the port. Tell the user to allow **inbound TCP 8686** in their provider's console. You cannot do this from inside the server.
4. Any `ZERODESK_ERROR` code and the message above it.

## Later: a new sign-in link or code

If the user needs to sign in again (the link expired, or they are on another computer), run on the device:

```sh
ssh -t root@<device IP> 'sudo zerodesk -signin-link'    # a one-time link, 10 minutes, works once
ssh -t root@<device IP> 'sudo zerodesk -signin-code'    # a code for https://zerodesk.cc, and a one-time link
```

On a CardputerZero the command is `zerodesk-cp0` instead of `zerodesk`; logged in as root, `sudo` can be left out. Run as root (or with `sudo`), these act for the account ZeroDesk runs as; run without `sudo` by another account, they do not. Give the user the link or code; do not open it yourself.

## Safety rules

- Never print, log, echo back or store the claim, auth keys or tokens anywhere except in the single install command. Do not put them in files, scripts, commit messages or your summary. The install command itself stays in the shell history (see "Install").
- Do not disable a firewall. The installer opens only TCP 8686 in ufw or firewalld when they are active; do not open anything else.
- Do not reboot the host, and do not stop or remove other services, without asking the user first.
- Do not change SSH settings, users or passwords.
- If something fails, report the error; do not retry more than once without asking.
