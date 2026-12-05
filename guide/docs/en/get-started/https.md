# HTTPS and your domain

Delos answers **http and https on the same port**: `http://box:8090` and `https://box:8090` both work, and the apps need no change. Browsers only allow in-browser playback (WebCodecs) on a secure page, so https matters for the web app. On a plain-http page the web app shows a **Switch to https** button, and your sign-in carries over.

You have three choices:

| | Good for | Browser warning? |
|---|---|---|
| **Built-in certificate** (default) | trying things out, home networks | once, until you install it on each device |
| **Let's Encrypt via Cloudflare** | your own domain — the best choice | none |
| **Your own certificate / a reverse proxy** | a server that already has one | none |

## Built-in certificate

With nothing set up, the server makes its own small certificate authority in `<data>/tls`.

- The first visit shows a browser warning: click *Advanced → Proceed* once.
- Or install the certificate so the warning never appears: open **`https://<server>:<port>/tls`** — a help page with a download button and steps for Windows, macOS, iPhone/iPad, Android, Linux and Firefox.
- It's **name-constrained** to this server's own names and IPs, so it can't be misused for other websites. The names are learned from the address you open `/admin` with and can be edited in **⚙ Settings → HTTPS** (changing them makes a new certificate that devices must install again).

## Your own domain with Let's Encrypt (Cloudflare DNS)

If your domain's DNS is on Cloudflare, Delos gets a real, trusted certificate by itself — no warning, nothing to install — and **without ports 80 or 443**, so it works on a seedbox port like `:26480`. It uses the ACME **DNS-01** challenge: a temporary `_acme-challenge` TXT record is added through the Cloudflare API, checked by Let's Encrypt and removed again.

1. **DNS record** — in Cloudflare add `media` (any name) as a **CNAME** to the seedbox's host name, or an **A** record to its IP, with the proxy **off** (grey cloud). Cloudflare's proxy can't forward a custom port, and its free plan doesn't allow streaming video.
2. **API token** — Cloudflare → *My Profile → API Tokens → Create Token* → template **Edit zone DNS**, add the permission **Zone · Zone · Read**, and limit *Zone Resources* to your domain.
3. **Dashboard** — **⚙ Settings → HTTPS → Let's Encrypt**: enter the domain and the token and press **Save & get certificate**. It takes about a minute.
4. Open `https://media.example.com:26480` (your port) in browsers and in the apps.

The certificate is used only for its own names; the IP address and other names keep the built-in certificate. It renews by itself when a third of its life is left. Wildcards (`*.example.com`) work too. To try without touching Let's Encrypt's rate limits, set `STREAMMKV_ACME_DIRECTORY=staging`.

## Your own certificate

Have one already (Let's Encrypt from elsewhere, a Cloudflare origin certificate…)? Point Delos at it:

```bash
STREAMMKV_TLS_CERT=/path/fullchain.pem STREAMMKV_TLS_KEY=/path/privkey.pem
```

It's reloaded when the file changes. To turn https off completely use `-tls off`.

## Behind a reverse proxy

If nginx already serves your domain with a certificate, you can put Delos under a path:

```nginx
location /streammkv/ {
    proxy_pass http://127.0.0.1:8090/;
    proxy_buffering off;              # required for streaming
    proxy_read_timeout 6h;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

Then open `https://your.box/streammkv/`.

!!! warning "The Discord bridge needs https"
    [Delos Bridge](../apps/discord.md#in-the-browser-delos-bridge) only works when the web app is on https (or `localhost`).
