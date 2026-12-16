# Installing StaticShare

You need a server with Docker Engine 26 or newer, Docker Compose, and a reverse proxy that handles HTTPS. You do this once. After that, the owner only uses a browser.

## Try it on your own computer

No domain or proxy is needed for this.

1. Copy `.env.example` to `.env` and set:

   ```text
   ADMIN_URL=http://127.0.0.1:8081
   ```

2. Start it:

   ```bash
   docker compose up -d --build
   ```

3. Open <http://127.0.0.1:8081> and create the password. When the app asks where people will open your sites, type `http://localhost:8080`.

Use this only for a test on one computer.

## Install it on a server

1. **Choose two hostnames**, such as `share.example.com` for visitors and `share-admin.example.com` for the owner. Point both at your server. You never need another one for a new site.
2. **Copy `.env.example` to `.env`** and fill in the owner's address.
3. **Start it:** `docker compose up -d --build`
4. **Set up your proxy.** Send the visitor hostname to port 8080 and the owner hostname to port 8081. With Caddy:

   ```text
   share.example.com {
     encode zstd gzip
     reverse_proxy 127.0.0.1:8080
   }
   share-admin.example.com {
     reverse_proxy 127.0.0.1:8081
   }
   ```

   `encode` sends the text files of your sites packed, so they open faster. The app does this by itself for the owner's pages.

5. **Open the owner address straight away** and create the password. Until then, anyone who finds that address could create it first. The app then asks for the visitors' address and checks that it answers. You can change it later in Settings.
6. **Upload a test site** and open it on a phone.

If your proxy runs in Docker, put it on the same Docker network, forward to `client:8080` and `admin:8080`, and remove the `ports` sections from `compose.yaml`.

**Any proxy must:**

- accept uploads as large as `MAX_UPLOAD_MB` (in nginx, `client_max_body_size 100m;`)
- put the visitor's address in `X-Forwarded-For`, replacing anything the visitor sent. Caddy does this by itself. In nginx, use `proxy_set_header X-Forwarded-For $remote_addr;`
- not cache the visitor hostname on its own

Set `TRUST_PROXY` to the exact address your proxy connects from, if you can. If it is missing, all visitors share one guess limit, and the app's log says so. If it is too wide, someone inside that range could get around the limit.

### Keep the owner's pages off the internet

You can leave the owner hostname out of public DNS and open it only on your home network or VPN. The app works the same.

## Optional: Cloudflare Access

The app has its own login and gate, so this is an extra layer. Create a self-hosted application in Cloudflare Access for:

| Address | Effect |
|---|---|
| The owner hostname | Strangers never reach the login page |
| The visitor hostname | Only people you list can open any site |
| One site's permanent link, such as `share.example.com/s/k7QmXr4vTn9d` | Only people you list can open that site |

- For one site, use the permanent link, not the readable one. Update the rule after making a new link.
- For one site, also cover everything below its address, not only the address itself.
- Make sure the server cannot be reached around Cloudflare. A Cloudflare Tunnel does this.
- Do not add a "Cache Everything" rule for the visitor hostname.

## Looking after it

**Back up.** This copies everything to a folder named `backup`:

```bash
docker compose cp admin:/data ./backup
```

It holds all sites, the owner's password hash and the keys for logins. Keep it private.

**Restore** into a new install, before creating a password:

```bash
docker compose up -d --build
docker compose stop
docker compose cp ./backup/. admin:/data
docker run --rm -v static-share_data:/data alpine chown -R 65532:65532 /data
docker compose up -d
```

The `chown` line gives the files back to the app's user, because Docker copies them in as root.

Sites deleted and links replaced after the backup will work again, so check the list of sites.

**Update.** Make a backup, get the new version, then run `docker compose up -d --build`. If you keep a `compose.yaml` of your own, give the client the `opens` folder as in the new one; without it, opens are not counted. If your `.env` still has `SHARE_URL`, the app takes that address over the first time. After that it is changed in Settings, and you can remove the line.

**Forgotten password.** This removes the password and keeps the sites. Then open the owner address straight away and create a new one:

```bash
docker compose exec admin /static-share forget-password
```

**Logs:** `docker compose logs`. They never hold links, readable links, questions or answers. Your proxy's own logs may hold links.
