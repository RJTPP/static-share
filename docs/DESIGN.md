# StaticShare design

The design for the first version. The app is called **StaticShare**; the repo, the image and the commands are `static-share`.

## 1. Goal and scope

**Goal:** upload a small static website, get a link, send it to someone.

They are small static websites: a greeting for a birthday, an event page, a photo page, a project preview, a set of notes. Nothing on them is important. A light gate keeps casual visitors out; it is not meant to protect secrets.

In this document a shared upload is called a **site**, whether it has one page or many.

**Principles**

1. **No setup per site.** No new repo, hostname, DNS record or deploy.
2. **Self-contained.** Everything works on its own behind any reverse proxy.
3. **Easy for a non-technical owner.** Once it is installed, everything is done in the browser.
4. **Sites keep working.** Ordinary exported sites should run without being changed.
5. **No quiet changes.** The app changes an uploaded file only when the owner presses a button that says so.
6. **Small enough to understand in one sitting.** When a feature and simplicity conflict, simplicity wins.

**In the first version**

- Owner login
- Create a site from a `.zip` or a single `.html` file
- Replace a site's files and keep its link
- Check an upload for likely problems, with a one-click fix for common ones
- Optional gate: a prompt and an answer
- Optional alias: a readable link that forwards to the site
- An icon for each site, and a QR code of its link
- Copy a link, get a new link, turn a site off or on, delete it

**Left out:** visitor accounts, several owners, a page editor, templates, analytics, version history, object storage, a database server, and any Cloudflare-specific code.

## 2. Overview

```text
              Reverse proxy (any)
     share.example.com      share-admin.example.com
             |                        |
      +------v------+          +------v------+
      |   client    |          |    admin    |
      | gate, files |          | login, edit |
      +------+------+          +------+------+
             | read-only              | read and write
             v                        v
      data/shares/  <------------  data/shares/
                                   data/admin/
```

| | Client | Admin |
|---|---|---|
| Job | Check the gate, serve files | Upload, edit, manage links |
| Reached by | Visitors | The owner |
| Data access | `data/shares/`, read-only | All of `data/` |
| Writes anything | No | Yes, and it is the only writer |

The client has no write access and never sees the owner's login data. The two containers do not call each other; they share only files on disk.

### 2.1 Addresses

Sites live at `https://share.example.com/s/<token>/`. Every site uses the same hostname.

The admin needs a **different hostname** from the client. A site can contain any JavaScript, and a browser lets scripts act freely within their own origin. If both were on one address, opening a bad site while logged in could let it use the admin. Separate containers do not change this; only the address does.

Either of these works:

- **A second fixed hostname**, such as `share-admin.example.com`, set up once.
- **A private address**, reachable only on the home network or VPN. No public admin hostname is needed.

A different port on the same hostname is not enough, because browsers share cookies between ports. The admin refuses to start if `ADMIN_URL` and `SHARE_URL` have the same hostname. For local development, use `localhost` and `admin.localhost`.

## 3. Sites

### 3.1 Links

A token is 12 random characters from a 57-character alphabet: letters and digits without the look-alikes `0 O 1 l I`, generated with a secure random source. That is about 70 bits: short enough to paste, far too many to guess.

These all show the same "This page isn't available" page with status 404: an unknown token, an old token, a removed alias, and a site that is turned off.

### 3.2 Aliases

A site can have one alias, a readable name that forwards to its permanent link:

```text
/s/mum-birthday  ->  /s/k7QmXr4vTn9d/
```

- **Format:** 3 to 40 lowercase letters, digits and hyphens. Capitals typed by a visitor still work. A name that matches an existing token is refused.
- **Lookup:** tokens are checked first, then aliases.
- **Only a forward:** it is a `302` with `Cache-Control: no-store`, so a change takes effect at once. The gate, cookie and files use the permanent link only.
- **Changing it:** adding, renaming or removing an alias never affects the permanent link.
- **Moving it:** an alias can move to another site, so `/s/christmas` can show a new site each year. The admin names the site that will lose it and asks first. If the alias has moved again by then, it asks once more.
- **Guessing:** a readable name is easy to guess, so the admin suggests a gate when an alias is added. It is not required.

The permanent link shows in the address bar after the forward. Removing an alias does not lock out someone who already has that link; a new link or turning the site off does.

An alias follows its site to a new link. "New link" therefore offers to remove the alias too, ticked by default, because someone who should lose access may know the alias.

### 3.3 Serving files

- `/s/<token>` redirects to `/s/<token>/`, so relative links resolve correctly.
- A missing file shows the site's own `404.html`, if it has one.
- A folder serves its `index.html`. `/about` falls back to `about.html`.
- Range requests are supported, because Safari needs them to play video.
- Only `GET` and `HEAD` are allowed on site paths.
- Other spellings of a site's address, such as `/s%2F<token>/`, redirect to the usual one. A rule in a proxy then sees every request to the site.
- The file path is decoded once, normalised, and must stay inside the site's current folder.

### 3.4 Root links

Many exported sites use links such as `/assets/app.js`, which would miss the site's folder. The client handles this without touching any files:

> When a request falls outside `/s/`, look at its `Referer`. If it came from a site on this same origin, redirect to the same path inside that site.

So `/assets/app.js`, requested by a page in `/s/k7Qm.../`, redirects to `/s/k7Qm.../assets/app.js`. The site's gate still applies to the redirected request.

The redirect is a `302` with `Cache-Control: no-store`. If it were cached, one site's `/assets/app.js` could send another site to the wrong file.

**What was tested** (16 December 2026, first with throwaway servers and a gated site, then with the real client):

| Engine | Result |
|---|---|
| Chromium 145 | Stylesheets, images, CSS backgrounds, JavaScript modules and their imports, dynamic imports, `fetch`, audio, video and page links all worked |
| WebKit on macOS, in the view that apps embed | The same, with range requests for audio and video |

**Still to test:** an iPhone, the built-in browsers of chat apps, and Firefox.

**Known limits**

- Apps that choose a page by reading the URL path need to be built for a sub-path, or use hash routing.
- A page that sets a stricter referrer policy of its own loses this help, and so does a browser that drops the header.

The redirect is therefore the safety net. The upload check in section 6.2 finds root links and offers to fix them, so a fixed site does not depend on it.

### 3.5 Sites share one origin

Because sites share a hostname, they share browser storage such as `localStorage`. A script in one site could also read another site, if it knows that site's link and the visitor has already unlocked it.

This is accepted: the owner uploads every site, and nothing on them is important. The owner should still only upload files they trust.

Isolating sites with `Content-Security-Policy: sandbox` was tested and rejected. It blocked `localStorage`, the site's own `fetch` calls and its gate cookie, which breaks ordinary sites.

## 4. The gate

A gate is an optional **prompt and answer**. The owner sees three choices:

- Anyone with the link
- Anyone with a password
- Anyone who can answer a question

Password and question are the same mechanism. A password is a gate whose prompt is "Password".

```text
GET /s/<token>/            no valid cookie -> gate page (403)
POST /unlock/<token>       wrong -> gate page with "That's not it"
                           right -> set cookie, redirect to the site
```

- **Matching** ignores case, leading and trailing spaces, and repeated spaces. Text is normalised to Unicode NFKC first, so accented and non-Latin answers match however they were typed.
- **Storage:** the answer is hashed with scrypt. The owner can set a new answer but cannot see the old one.
- **Coverage:** the gate protects every file in the site, not only its first page.
- **Privacy:** the gate page shows the prompt only. The site's name is the owner's private label and is never shown to visitors.

### 4.1 Remembering a visitor

Each site has its own random `unlockKey`. After a right answer, the client sets a cookie holding an expiry time and its HMAC signature made with that key.

- It lasts 30 days, is limited to `Path=/s/<token>/`, and is `HttpOnly`, `SameSite=Lax` and `Secure`.
- The client stores no sessions, so it can stay read-only.
- The admin replaces `unlockKey` whenever the gate or the link changes. Every earlier unlock stops working at once.

### 4.2 Limiting guesses

Limits are kept in the client's memory and reset on restart, which is enough here.

| Limit | Value |
|---|---|
| Wrong answers per visitor address, per site | 10 in 15 minutes |
| Wrong answers per site, all visitors | 100 in an hour |
| Answer checks running at once | 4 |

Past a limit, the gate page asks the visitor to try later. Visitors who already unlocked the site are not affected. IPv6 visitors are grouped by `/64`.

The visitor's address comes from `X-Forwarded-For` only when the request arrives from a proxy listed in `TRUST_PROXY`. Without that setting, everyone behind the proxy would look like one visitor, so the app logs a warning when it sees the header from an unlisted address.

## 5. The admin

### 5.1 Login

There is one owner and one password, with no username.

- **First visit:** the admin shows a "Create your password" page, then logs the owner in. Once a password exists, that page is gone.
- **Changing it:** on the Settings screen, with the current password.
- **Forgotten:** run `forget-password` on the server, which deletes `data/admin/owner.json`. The next visit shows "Create your password" again, and the sites are untouched. There is no email reset, because that would need a mail service.
- **Password:** at least 8 characters, hashed with scrypt.
- **Session:** a signed cookie that lasts 30 days. It is `HttpOnly`, `SameSite=Strict` and `Secure`, with the `__Host-` prefix so a site cannot overwrite it.
- **Logging out** replaces the signing key, which logs out every device. Changing the password does the same.
- **Limits:** 5 wrong passwords per address in 15 minutes.

**Accepted risk:** until the password is created, anyone who finds the admin address could create it first. The owner would notice, because they would see a login page instead, and no sites exist yet to lose. `forget-password` takes the admin back; any site they did not make should be deleted too. The install guide says to open the admin straight after starting it. If two people submit the page together, only the first is accepted.

**Protecting requests**

- **Every change** must be a `POST` whose `Origin` matches the admin's address. `SameSite` alone is not enough, because the two hostnames belong to the same site.
- **Headers:** a strict `Content-Security-Policy` with no inline scripts, and `frame-ancestors 'none'`.

Plain HTTP is allowed only when `ADMIN_URL` starts with `http://`, for use on a private network. The cookie then loses `Secure` and its `__Host-` prefix, and the app logs a warning.

### 5.2 Screens

| Screen | What it has |
|---|---|
| **Create password** | New password, typed twice; first visit only |
| **Login** | Password |
| **Sites** | Name, on or off, gated or open, last changed, copy link; a "New site" button |
| **New site** | Drop a file, name it, choose who can open it, optionally add an alias, create |
| **Check** | Only when an upload has warnings: what was found, "Fix links for me", "Copy details for AI", "Publish as is", "Cancel" |
| **Site** | Link with open, copy and share; a list that leads to the pages below |
| **Site settings** | One small page each: files (replace, check), who can open it, readable link, name, icon, turn off, new link, delete |
| **QR code** | The code and its link, the icon in the middle, download |
| **Settings** | Change password; log out |

Creating a site takes one form and ends with the link ready. "Open site" is the main button there, so the owner sees the real result before sending it. "Share" opens the phone's own share menu where the browser supports it. StaticShare's own icon is only on the owner's pages, and in a QR code if the owner chooses it; visitors see no branding on the gate. "New link" and "Delete" ask for confirmation and say what will stop working.

**Look:** flat and pastel, with white panels on a pale background and one deep teal for buttons. Corners are squircles where the browser can draw them, and ordinary round ones elsewhere. Each site has a tile in one of six pastels, with its icon or its first letter. The one picture, a display window, is open on the first visit, has its curtains drawn at a gate and its blind down when a link does not work. There is a light and a dark version, and the device decides. The dark one is a neutral charcoal, so the pastels stand out.

On a computer, a site's page has its link and main buttons on the left and its settings on the right. Other pages are one centred column.

A new page or layout gets a mockup before it is built.

### 5.3 Routes

| Method and path | Action |
|---|---|
| `GET /setup`, `POST /setup` | Create the password; only while none exists |
| `GET /login`, `POST /login`, `POST /logout` | Session |
| `GET /` | List of sites |
| `GET /sites/new`, `POST /sites` | Create |
| `GET /sites/:id` | Site page |
| `GET /sites/:id/files`, `/who`, `/alias`, `/name`, `/off`, `/new-link`, `/delete` | Pages for one setting |
| `GET /sites/:id/icon`, `POST /sites/:id/icon` | Choose or upload the icon |
| `GET /sites/:id/icons/:sum` | The icon's image |
| `GET /sites/:id/qr` | QR code; `?icon=site`, `app` or `none` |
| `POST /sites/:id/files` | Replace files |
| `POST /sites/:id/check` | Check the current files again |
| `GET /uploads/:id` | Check screen for a waiting upload |
| `POST /uploads/:id/fix`, `/publish`, `/cancel` | The choices on that screen |
| `POST /sites/:id/settings` | Name, gate, alias, on or off |
| `GET /settings`, `POST /settings/password` | Change the password |
| `POST /sites/:id/new-link` | New token |
| `POST /sites/:id/delete` | Delete |
| `GET /healthz` | Health check; the client has one too |

### 5.4 Site icons

| Choice | Meaning |
|---|---|
| **From the site** (default) | The icon that `index.html` names, then usual names such as `apple-touch-icon.png` and `favicon.svg` |
| **Your own image** | PNG, JPG, WebP or SVG, up to 2 MB. It stays when the files are replaced |
| **Letter** | The first letter of the name. Also used when the site has no usable icon |

- Home screen icons come first, because they are large and made for a tile. Pictures under 48 pixels or over 8 million are not used, nor damaged files.
- A full picture fills the tile. A logo, which has see-through corners, sits on the tile's pastel with space around it.
- The browser draws a chosen photo again at a small size before it is sent, so a phone's photo works and its location is not uploaded.
- The state holds the version of the files that were searched. If the app stops between new files and their icon, the next start looks again.
- Images are kept in `data/admin/icons/`, which the client cannot see. They are served with a policy that lets nothing in them run.

### 5.5 QR code

The code holds the same link as "Copy": the alias if there is one, otherwise the permanent link. A site that is off has no code.

- **Icon in the middle:** site icon, StaticShare or none. It starts with the site's icon, or with StaticShare when there is none; then "Add an icon" leads to the Icon page.
- With an icon the code uses the strongest error correction, which recovers 30%. The icon covers less than 9%. A long link uses the next level, 25%, when that avoids a larger code with a scanner mark under the icon.
- The code is always black on white, because some scanners cannot read inverted ones.
- The server makes the shapes. The browser paints them as a PNG of about 2,000 pixels, because it can draw every kind of icon.
- Changing the link breaks printed codes. The page says so, and so do the pages that change a link.

## 6. Uploads

An upload is a `.zip`, or one `.html` file that becomes `index.html`.

1. Stream the upload to a temporary file, stopping at the size limit.
2. Extract into a staging folder that the client cannot see, applying the rules below.
3. Make sure there is an `index.html` at the top.
4. Check the files for likely problems (section 6.2).
5. No warnings: publish. Otherwise show the Check screen and wait for the owner.
6. Publish by moving the folder into the site and pointing the site at it.
7. Delete the old folder.

Until step 6 finishes, a site being replaced keeps its old files. An upload that fails shows the reason. A visitor loading a site at the moment of a replacement may need to refresh.

A waiting upload is deleted after 24 hours. Before extracting, the admin checks that the disk has room for the largest allowed site, and refuses the upload if not.

### 6.1 Rules and limits

**Rules**

| Rule | Reason |
|---|---|
| Reject absolute paths, `..`, backslashes and null bytes | Files must not escape the folder |
| Reject symlinks and anything that is not a file or folder | Same |
| Reject encrypted ZIPs | They cannot be read |
| Count bytes while extracting; never trust the ZIP's stated sizes | ZIP bombs |
| Skip `__MACOSX/`, `.DS_Store` and other dotfiles | Clutter, or private files such as `.env` and `.git` |
| If everything sits in one folder, use that folder as the top | Common when zipping a folder |
| Normalise names to Unicode NFC, and reject duplicates | Names from a Mac may not match links on Linux |

**Limits**

| Limit | Default |
|---|---|
| Upload size | 95 MB, set with `MAX_UPLOAD_MB` |
| Extracted size | 300 MB |
| Number of files, and of folders | 2,000 |
| Folders inside folders | 20 levels |

The upload default stays under the 100 MB request limit on Cloudflare's Free and Pro plans, for owners who put the admin behind it.

### 6.2 Checking and fixing

Warnings never block publishing.

| Found | Warning | Can be fixed for the owner |
|---|---|---|
| HTML or CSS has a root link to a file in the upload | This site may not look right on every phone | Yes |
| JavaScript contains the root path of a file in the upload | Same | No |
| HTML or CSS points to a file that is not in the upload | A file is missing | No |

**Not detected:** links that JavaScript builds from pieces, and apps that choose a page by reading the URL path. Opening the site is the real test.

**"Fix links for me"** changes root links in HTML and CSS to relative ones, for example `/photo.jpg` to `photo.jpg`.

- A link changes only if its file is in the upload.
- Only the link text is replaced; every other byte stays the same.
- A stylesheet with an `integrity` value is left alone, because the browser would block it after a change.
- The screen then says what was changed and lists anything that is left.
- The fix works on a copy. If it stops halfway, the upload stays as it was.
- If a page is too large to check (over 16 MB), stylesheets are left alone, because that page could hold an `integrity` value for them.

**"Copy details for AI"** copies plain text that the owner can paste into any AI assistant. It explains the situation, so the owner does not have to:

```text
I'm sharing a small website as a ZIP file. It is served from a subfolder,
like https://example.com/s/abc/, not from the top of the domain.
The app that shares it found these problems:

1. index.html, line 42: uses "/photo2.jpg", but that file is not in the ZIP.
   <img src="/photo2.jpg">
2. assets/app.js, line 1: contains "/assets/music.mp3". Paths starting
   with "/" do not work in a subfolder.

Files in the ZIP: index.html, photo1.jpg, assets/app.js, assets/music.mp3

Please help me fix this. I may not be technical, so go step by step.
If you need a file, tell me which one to send. If this was made with a
build tool such as Vite, tell me which setting to change. I need to end
up with a new ZIP that has index.html at the top.
```

It lists at most 20 problems and 100 file names, with long lines shortened. It never includes the site's link, alias, prompt or answer. Nothing is sent anywhere by the app.

"Check files" on the site page runs the same check on a published site. A fix made there is published as a new version, so the link stays the same. It is refused if the site got newer files in the meantime.

## 7. Data

### 7.1 Files on disk

```text
data/
  admin/
    owner.json            password hash, session signing key
    staging/<id>/         uploads waiting to be published
    icons/<site id>/      the icon choice and its images
  shares/
    links/
      k7QmXr4vTn9d        holds the site's id
    aliases/
      mum-birthday        holds the site's id
    sites/
      <id>/
        site.json
        files/<version>/  the current files
```

`site.json`:

```json
{
  "id": "b3f1c2d4",
  "name": "Mum's birthday",
  "token": "k7QmXr4vTn9d",
  "alias": "mum-birthday",
  "enabled": true,
  "version": "20261216T101500Z-4f2a",
  "gate": {
    "prompt": "Where did we first meet?",
    "answerHash": "scrypt$..."
  },
  "unlockKey": "base64...",
  "createdAt": "2026-12-16T10:15:00Z",
  "updatedAt": "2026-12-16T10:15:00Z"
}
```

`gate` is `null` for an open site, and `alias` is left out when there is none.

### 7.2 Why not a database

There is one writer, a few dozen sites, and one kind of lookup: token to site. Plain files cover that, and they let the client mount its data read-only. SQLite's usual WAL mode makes that awkward, because readers normally need to write a shared-memory file. A backup is also just a copy of the folder.

Move to SQLite if the app ever needs several owners, search across many sites, or visit history.

### 7.3 Keeping files consistent

- `site.json` is the source of truth. A link works only if the token in the URL equals the token in `site.json`; the file in `links/` is just an index. Aliases work the same way, with `aliases/` as the index.
- Every JSON write goes to a temporary file in the same folder, is flushed to disk, then renamed over the old one. Readers see the old or the new version, never half of one.
- The admin handles one change at a time, so two sites cannot claim the same alias.
- **New link:** write the new index file, update `site.json`, delete the old index file. The old link stops working at the second step.
- **Moving an alias:** clear it on the old site, write the index file, then set it on the new site.
- **Delete:** remove the index files, then `site.json`, then the files.
- On startup the admin removes leftovers: unfinished uploads, unused versions and index files that point nowhere. It also restores index files that are missing.

The client reads the index and `site.json` on each request and keeps no cache, so every change takes effect at once.

## 8. Response headers

Every site file is sent with:

| Header | Value | Reason |
|---|---|---|
| `Cache-Control` | `private, no-cache` | Browsers recheck each time; shared caches do not keep a copy |
| `ETag` | from the version and file | Makes the recheck cheap |
| `Referrer-Policy` | `same-origin` | Keeps the link from leaking to other websites, and makes section 3.4 work |
| `X-Robots-Tag` | `noindex, nofollow` | Keeps sites out of search engines |
| `X-Content-Type-Options` | `nosniff` | Files are used only as their declared type |

The gate page and the "isn't available" page use `Cache-Control: no-store` and the last three headers above. They are the app's own pages, so they also get a strict `Content-Security-Policy`.

The gate is always checked before a `304 Not Modified` is sent.

Service worker scripts are refused, by checking for the `Service-Worker: script` request header. Otherwise a site exported as an installable app could keep showing its old version after being replaced or turned off.

Someone who has already opened a site may keep a copy. Turning it off stops new visits; it cannot take back what was seen.

## 9. Optional: Cloudflare Access

The app has no Cloudflare code and behaves the same without it. An owner who uses Cloudflare can add Access in front of either side:

| Put Access on | Effect |
|---|---|
| The admin hostname | Strangers never reach the login page |
| The whole client hostname | Only people on the owner's list can open any site |
| One site's path | Only that site needs a sign-in |

It adds to the built-in login and gate; it does not replace them. A site can use either, both or neither.

- **New links need a new rule.** A rule for one site's path does not follow the site when it gets a new link. A rule on the whole hostname avoids this.
- **Cover the permanent link, not the alias.** A rule on the alias alone can be passed by opening the permanent link.
- **The server must not be reachable around Cloudflare**, or Access can be bypassed. A Cloudflare Tunnel takes care of this.
- **Do not force caching on the client hostname.** A "Cache Everything" rule that overrides the app's headers could serve gated files to anyone.
- **Link previews** in chat apps will not work for sites behind Access.

## 10. Technology

| Part | Choice | Reason |
|---|---|---|
| Language | Go, current stable release | Builds one small program with few outside packages to keep updated |
| Server | Standard library `net/http` | Routing, range requests and `ETag` checks are built in |
| File access | Standard library `os.Root` | Keeps every file access inside the site's folder, including through symlinks |
| Pages | Standard library `html/template` | Escapes output by itself; a few forms do not need a front-end framework |
| Styles | Tailwind's standalone program, with the built files committed | Keeps spacing, colours and corners consistent; building the app needs neither Node nor Tailwind |
| Font | Plus Jakarta Sans, served by the app itself | No request to another website |
| Browser code | A little plain JavaScript, embedded in the program | Drag and drop, upload progress, copy and share |
| ZIP reading | Standard library `archive/zip` | Reads entry by entry, so limits apply during extraction |
| Hashing | `golang.org/x/crypto/scrypt` | Maintained by the Go team |
| Checking files | `golang.org/x/net/html` and a small CSS lexer such as `tdewolff/parse` | Both give the original text of each piece, so a fix changes only the links |
| QR codes | `rsc.io/qr` | Small, and makes the code without any outside service |
| Data | JSON files | Section 7.2 |

TypeScript was the other candidate. It would need packages for serving files, uploads and ZIPs, and a larger image. Next.js, the original choice, is more than a few forms and file serving need.

```text
main.go            picks the command: client, admin, healthcheck or forget-password
styles/            the source of the two stylesheets
internal/
  admin/           routes, pages, uploads, login
  client/          routes, gate, file serving
  check/           finding and fixing links
  icon/            finding and checking icons
  store/           sites, links, aliases
  auth/            hashing, signed cookies, guess limits
  config/          settings
  web/             page layout, shared headers, starting and stopping
```

- Uploads are streamed straight to the staging folder, not through Go's default form parser, which writes to `/tmp`.
- Both servers set header and idle timeouts, because Go has none by default. Uploads and downloads get long limits so slow connections and video still work.

Both apps ship as **one program in one image, with two start commands**, so they are always the same version. The image holds only that program and runs as a non-root user.

## 11. Deployment

The setup is in [compose.yaml](../compose.yaml), and [INSTALL.md](./INSTALL.md) explains it.

- One Docker volume holds `data/`. The admin mounts all of it. The client mounts only its `shares` folder, read-only. This needs Docker Engine 26 or newer.
- A volume is used instead of a folder on the server, because Docker gives it the right owner by itself.
- The client starts after the admin, which makes the `shares` folder.
- Both containers have a read-only file system, no extra privileges and no shell.
- The ports are open only on the server itself, for the proxy to reach.

`TRUST_PROXY` should be narrowed to the proxy's real address where possible.

- Both containers run as the same non-root user.
- Uploads are written under `data/admin/staging/`, not `/tmp`, so publishing is a rename on one disk. `data/` must be a single mount in the admin container.
- The proxy handles HTTPS and must allow request bodies as large as `MAX_UPLOAD_MB`.
- Health checks run `healthcheck` from the same program, because the image has no shell or `curl`.
- The image builds for both AMD64 and ARM64, so a small home server works.
- **Backup:** copy `data/` out of the volume. **Restore:** put it back, give the files to the app's user and start the containers. Sites deleted and links replaced since that backup will work again, so check the list of sites afterwards.
- **Logs** never contain links, aliases, prompts, answers or passwords; sites appear by their internal id. The proxy keeps its own logs, which may contain links.

| Setting | Used by | Meaning |
|---|---|---|
| `SHARE_URL` | Both | Public address of the client |
| `ADMIN_URL` | Admin | Address of the admin |
| `TRUST_PROXY` | Both | Proxy addresses allowed to state the visitor's address |
| `MAX_UPLOAD_MB` | Admin | Upload limit, default 95 |
| `LISTEN` | Both | Address and port inside the container, default `:8080` |
| `DATA_DIR` | Both | The data folder, default `/data` |

## 12. What this protects against

| Situation | Outcome |
|---|---|
| Someone guesses links | Not practical |
| A search engine finds a site | Asked not to index it |
| A link reaches the wrong person | The gate stops them, or the owner makes a new link |
| Someone guesses answers | Slowed down; an easy answer can still be guessed |
| A bad script in a site | Cannot reach the admin; could affect other sites |
| A harmful ZIP | Rejected during extraction |
| Someone breaks into the client | Can read sites and answer hashes; cannot change them or reach the owner's login |
| Someone who can open a site shares its contents | Not prevented |

## 13. Tests that matter

- **Uploads:** one test file per rule in section 6, and a failed replacement leaves the site working.
- **Checks:** each warning appears when it should; a fix changes only root links whose file exists; the copied text contains no link or answer.
- **Paths:** encoded and double-encoded `..`, and names with accents, non-Latin letters and spaces.
- **Gate:** every file is covered; a changed gate or new link ends old unlocks; one site's cookie fails on another.
- **Links:** turned-off, replaced and unknown tokens give identical responses.
- **Aliases:** forward correctly, move between sites, and stop working when removed or when the site is off.
- **Setup:** the page disappears once a password exists, and two submissions at once create only one.
- **Admin:** a request from the client's origin is refused, and the app will not start when both hostnames match.
- **Real sites in Chromium, Safari and Firefox:** a single HTML file, a multi-page site, a default Vite build and a page with video, each open and gated. Run the root-link sites both as uploaded and after the fix. Include an iPhone and the built-in browsers of chat apps, since most sites are opened from a chat.

## 14. Build order

1. **Sites can be opened.** Site store, client, file serving and root links, using a site placed by hand. Includes the remaining browser tests from section 3.4.
2. **Sites can be managed.** First password, login, upload, checks and the fix, list, replace, alias, turn off, new link, delete.
3. **Gate.** Prompt and answer, cookie and limits.
4. **Release.** Image, compose file, setup and backup guide, and a check with Cloudflare Access on both sides.

If an iPhone or a chat app fails the root-link test, the design still holds: the fix covers HTML and CSS. The warning for links in JavaScript would then need stronger wording, because nothing else would catch them.

**Possible later:** expiry dates, templates with a form to fill in, emoji as icons, several accepted answers, several aliases per site, a download of a site's files, and a check that loads the site in the owner's browser to find files that fail at run time.
