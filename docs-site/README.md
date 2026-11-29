# zerodesk.dev

The documentation site at https://zerodesk.dev, built with [VitePress](https://vitepress.dev) (version pinned in `package.json`). English is at `/`, Chinese at `/zh/`.

## Where the text comes from

The pages hold no copies of the documentation. Each page includes text from the repository:

- `README.md` and `README.zh-CN.md`, by region: `<!--@include: ../README.md#install-->` takes what is between `<!-- #region install -->` and `<!-- #endregion install -->`.
- `docs/PRIVACY.md`, `docs/PRIVACY.zh-CN.md`, `docs/AGENT-SETUP.md`, `docs/DEVELOPMENT.md` and `docs/notes/security-0.5.md`, whole or by line range.

Before each include, a comment names the file the text comes from:

```md
<!-- source: README.md shift=1 -->

<!--@include: ../README.md#signin-->
```

`.vitepress/repo-content.mts` uses it to make the included text work on the site:

- Images (`docs/media/…`) are bundled into the site. An image that is not in the repository yet is left out, with a warning in the build output.
- A link to a section of an included file (`#connectors`, `README.md#install-a-package-by-hand`, `PRIVACY.md#signing-in-with-a-code`) goes to the site page that shows that section. Anchors are GitHub's, so links written for GitHub work unchanged.
- A link to the other language's README or privacy page goes to the page in the current language.
- A link to any other repository file goes to GitHub, at `main`.
- `shift=1` moves headings up one level, so a README `##` section becomes the page's title.
- The language-switch line and the README's "Contents" list are left out; the site has its own.

To add a page, create a `.md` file here (and under `zh/`), include the text as above and add it to the sidebar in `.vitepress/config.mts`.

## Build and preview

Node.js 20 or later:

```sh
cd docs-site
npm ci
npx vitepress dev          # live preview at http://localhost:5173
npx vitepress build        # static site in .vitepress/dist
npx vitepress preview --port 4173
```

The build prints `[repo-content]` warnings for links to sections that are not on the site and for missing images. VitePress fails the build on a dead internal link.

## Check

With the preview running, check every page at 1440 and 375 px wide, in light and dark, in headless Chrome (installed Google Chrome is used):

```sh
node scripts/check-pages.mjs http://localhost:4173 check-screenshots
```

It reports console errors, failed requests, images that do not load, sideways scrolling, text cut off, low contrast and crowded header items, tests search in both languages, and saves a full-page screenshot of each case. Restart the preview after a rebuild; it does not pick up new files.

## Deploy

The site is served as static files by nginx on the server, on a loopback port, and published through a Cloudflare tunnel. Files in `deploy/`:

| File | On the server |
|---|---|
| `nginx-zerodesk-docs.conf` | `/etc/nginx/sites-available/zerodesk-docs`, linked from `sites-enabled` |
| `zerodesk-docs-headers.conf` | `/etc/nginx/snippets/zerodesk-docs-headers.conf` |
| `zerodesk-docs-bridge.service` | `/etc/systemd/system/`; forwards the tunnel container's network to nginx. Set `BRIDGE_ADDR` (that network's gateway address on the host) in `/etc/default/zerodesk-docs-bridge` |
| `deploy.sh` | run from your computer |

One-time setup on the server: install the files above, `mkdir -p /srv/zerodesk-docs/releases`, `nginx -t && systemctl reload nginx`, `systemctl enable --now zerodesk-docs-bridge`, and allow the tunnel container's network to reach the bridge port in the firewall. In the tunnel's configuration, route `zerodesk.dev` and `www.zerodesk.dev` to the bridge address (before the catch-all rule), and create proxied CNAME records for both names pointing to the tunnel. nginx redirects `www.zerodesk.dev` to `https://zerodesk.dev`.

Publish a new version (builds, uploads a new release, switches to it, keeps the last five):

```sh
docs-site/deploy/deploy.sh <ssh-target>
```

Go back to the previous release:

```sh
docs-site/deploy/deploy.sh <ssh-target> --rollback
```
