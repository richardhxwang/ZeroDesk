# Browser checks

Playwright checks that drive ZeroDesk in Chrome against an arm64 container standing in for a CardputerZero (a `pi` user, home folders and a small git project; no device hardware).

```bash
tests/e2e/run.sh                 # build, (re)start the container, run split and terminal
tests/e2e/run.sh terminal t3     # only terminal.mjs, tests whose name starts with t3
```

`run.sh` builds the UI and the arm64 agent, builds the `zd-demo` image from `Dockerfile` the first time, copies the new binary into the `zd-demo` container (port 18700) and restarts it. Needs Docker, Go, Node and Google Chrome (`channel: 'chrome'`). Set `ZD_E2E_SKIP_BUILD=1` to test the binary already in the container.

| File | Covers |
|---|---|
| `split.mjs` | splitting and closing panes keeps the other panes' shells and scrollback |
| `desk-r6.mjs` | Finder treats a cut-off web-app list, JSON that is not a list, a list of something else, a bare `<`, a gateway's sign-in page or any other HTML as unreadable (asked again, nothing opens, a banner), and only ZeroDesk's own page (what an agent from before web apps answers) as no web apps; Flathub reads no page the device did not serve as asked; removing the scheme in use does not cancel another scheme picked and downloading meanwhile. Device replies are mocked: run it like `desk.mjs`, `node desk-r6.mjs 18791 [prefix]`; a prefix that matches no test fails |
| `store.mjs` | App Store: a second Get waits (Waiting) while one installs, clicking Waiting cancels it, installs run one after another, a failed install shows an alert that does not move the page. Catalogue and install responses are mocked in the page |
| `desk.mjs` | The first-run tour and the move to the HTTPS address: a hand-off key that comes while the tour plays does not move the page (`tour_starts_during_handoff`; once the tour is closed the page moves with a new key); Secure Address: a read answered after a save does not set the form or the setting back (`t_r7_stale_read_after_save`), and a change that takes away this page's address with no other address known asks first, Cancel sending nothing more and **Change Anyway** sending the same change with `leave: true` (`t16_no_way_back_asks`); Finder opens a virtual screen only for a device without web apps (a failed list request opens nothing); Update All asks for the password once and hands every update over; every failed install shows its alert in turn and is cleared on the device; Flathub shows a failed update check with Retry and reads a category page by page; an SVG app icon reaches another desktop as a PNG; a scheme download ending after another choice does not take over, a failed Remove keeps the scheme, the Shell setting names the login shell. All device replies are mocked: run it against an agent in CardputerZero mode, e.g. `go run . -addr 127.0.0.1:18791 -also '' -no-auth -platform cp0` then `node desk.mjs 18791` |
| `terminal.mjs` | tab and pane closing and where the keyboard goes, the find bar (count, highlights, Next/Previous from a selection), fit of the last row, closing a pane while xterm loads, ⌘D from the find bar |

Each test prints `PASS` or `FAIL` with what it saw; the exit code is non-zero if any failed. Checks that a fix depends on were first run against the build before the fix and seen to fail.

Not covered here: the App Store waiting on an install started from another browser (409 from the agent) and a real download and dpkg run; DeviceApp and Voice Memos replies that arrive after their window closed (they need controlled device responses), and anything on real hardware.
