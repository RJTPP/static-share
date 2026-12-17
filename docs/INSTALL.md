# Installing StaticShare

For a local trial, you need Docker Engine 26 or newer and Docker Compose. For a public installation, you also need a server, two hostnames and a reverse proxy that handles HTTPS. Once setup is complete, the owner uses a browser.

In a new, empty folder, download the two files that StaticShare needs. Run every command in this guide from that folder.

```bash
curl -fsSLO https://raw.githubusercontent.com/RJTPP/static-share/main/compose.yaml
curl -fsSL -o .env https://raw.githubusercontent.com/RJTPP/static-share/main/.env.example
```

`.env` holds your settings. If you already have one, keep it and download only `compose.yaml`.

## Try it on your own computer

No domain or proxy is needed for this.

1. In `.env`, set:

   ```text
   ADMIN_URL=http://127.0.0.1:8081
   ```

2. Start it:

   ```bash
   docker compose up -d
   ```

3. Open <http://127.0.0.1:8081> and create the password. When the app asks where people will open your sites, type `http://localhost:8080`.

[Publish a small test page](./USAGE.md#publish-your-first-site) and open the copied link in another browser on this computer. On a phone, `localhost` points to the phone itself.

## Install it on a server

The owner signs in at one address. Visitors open sites at the other. The two hostnames keep scripts on a shared site separate from the owner’s session. Use different hostnames even when both point to the same server.

```mermaid
flowchart LR
    O[Owner] -->|HTTPS| A[share-admin.example.com]
    V[Visitor] -->|HTTPS| B[share.example.com]
    subgraph Proxy[Reverse proxy]
        A
        B
    end
    A -->|8081| Admin[Admin]
    B -->|8080| Client[Client]
    Admin -->|Publishes| Sites[(Shared sites)]
    Client -->|Reads| Sites
```

1. **Choose two hostnames**, such as `share.example.com` for visitors and `share-admin.example.com` for the owner. Point both at your server. You never need another one for a new site.
2. **Open `.env`** and fill in the owner's address.
3. **Start it:** `docker compose up -d`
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
6. **[Publish a test site](./USAGE.md#publish-your-first-site)** and run through the checks below before sending a link.

If your proxy runs in Docker, put it on the same Docker network, forward to `client:8080` and `admin:8080`, and remove the `ports` sections from `compose.yaml`.

**Any proxy must:**

- accept uploads as large as `MAX_UPLOAD_MB` (in nginx, `client_max_body_size 100m;`)
- put the visitor's address in `X-Forwarded-For`, replacing anything the visitor sent. Caddy does this by itself. In nginx, use `proxy_set_header X-Forwarded-For $remote_addr;`
- not cache the visitor hostname on its own

Set `TRUST_PROXY` to the exact address your proxy connects from, if you can. If it is missing, all visitors share one guess limit, so one of them can make all the others wait, and the app's log says so. If it is too wide, someone inside that range could get around the limit.

### Keep the owner's pages off the internet

You can leave the owner hostname out of public DNS and open it only on your home network or VPN. The app works the same.

### Log in at more than one address

You may want one address at home and another from outside. This needs version 0.2.0 or newer. List them in `.env`, separated by commas, and run `docker compose up -d` again:

```text
ADMIN_URL=https://share-admin.example.com,https://share-admin.home.example.com
```

- Send each address through your proxy to port 8081. The app's own ports are open only on the server itself, so other devices cannot use them directly.
- You log in once at each hostname. **Log out of all devices** covers all of them.
- The visitors' address needs a hostname that differs from every address in the list.
- Do not list one hostname with both `http` and `https`; the app then does not start.
- An address can start with `http://`, such as your server's address at home. Your password then travels unencrypted, so use it only on a network you trust. The app's log warns about it.

If one hostname can lead to your server both at home and from outside, you do not need a second address.

## Check the installation

- [ ] Run `docker compose ps`. Both `admin` and `client` should be healthy.
- [ ] Sign in at the owner address and check **Settings → Share address**. It should be the visitor address, without a site path.
- [ ] Copy the test site’s link. On a server installation, open it on a phone using the network your visitors will use. Check that the page and pictures load.
- [ ] If you plan to restrict a site, set a question and try the link in a fresh private window. Check that the prompt appears before the page.
- [ ] Turn off the test site when you’re done.

## Troubleshooting

| Symptom | First checks |
| --- | --- |
| A service isn’t healthy | Run `docker compose logs admin` first. The client waits for the admin to prepare the shared folders. Then check `docker compose logs client`. |
| The visitor address fails its test | Open the visitor address with `/healthz` appended from the owner’s browser. Check DNS, the HTTPS certificate and the proxy route to the client. |
| The copied link opens the owner login | Check the visitor hostname in **Settings** and its proxy destination. The visitor hostname should go to the client. Changing the share address affects existing links and QR codes. |
| The site works on the server but fails on a phone | Check that the link uses a hostname the phone can reach. A loopback address such as `localhost` or `127.0.0.1` works only on the machine running the app. |
| A large ZIP fails | Check the proxy request limit and `MAX_UPLOAD_MB` (95 MB by default). Also check the [unpacked limits](./DESIGN.md#62-rules-and-limits). |
| The page loads without its styles or pictures | Follow the [file and link checks](./USAGE.md#upload-a-site-with-several-files). |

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
docker compose up -d
docker compose stop
docker compose cp ./backup/. admin:/data
docker run --rm -v static-share_data:/data alpine chown -R 65532:65532 /data
docker compose up -d
```

The `chown` line gives the files back to the app's user, because Docker copies them in as root.

Sites deleted and links replaced after the backup will work again, so check the list of sites.

**Update.** Make a backup, then run:

```bash
docker compose pull
docker compose up -d
```

This gets the latest version. To choose one yourself, set `VERSION` in `.env`, such as `VERSION=0.1.0`. Settings shows which version is running. If you keep a `compose.yaml` of your own, give the client the `opens` folder as in the new one; without it, opens are not counted. If your `.env` still has `SHARE_URL`, the app takes that address over the first time. After that it is changed in Settings, and you can remove the line.

**Forgotten password.** This removes the password and keeps the sites. Then open the owner address straight away and create a new one:

```bash
docker compose exec admin /static-share forget-password
```

**Logs:** `docker compose logs`. They never hold links, readable links, questions or answers. Your proxy's own logs may hold links.
