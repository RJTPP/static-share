# StaticShare design

The design of the app. It is called **StaticShare**; the repo, the image and the commands are `static-share`.

## 1. Goal and scope

**Goal:** put a small static website online, get a link, send it to someone.

They are small static websites: a greeting for a birthday, an event page, a photo page, a project preview, a set of notes. Nothing on them is important. A light gate keeps casual visitors out; it is not meant to protect secrets.

In this document a shared website is called a **site**, whether it has one page or many.

**Principles**

1. **No setup per site.** No new repo, hostname, DNS record or deploy.
2. **Self-contained.** Everything works on its own behind any reverse proxy, with no request to another website.
3. **Easy for a non-technical owner.** Once it is installed, everything is done in the browser.
4. **Sites keep working.** Ordinary exported sites should run without being changed.
5. **No quiet changes.** The app changes a site's files only when the owner does something that says so.
6. **Each part is small and separate.** A part can be understood on its own. When a feature and simplicity conflict, simplicity wins.
7. **Nothing about a visitor is kept.** The app counts opens, not people.

**What it does**

- One owner, with a password
- Create a site in three ways: fill in a template, upload a `.zip` or an `.html` file, or paste code
- Edit a site afterwards: its answers if it came from a template, its files if not
- Check a site for likely problems, with a one-click fix for common ones
- See a live preview of every site and every change before visitors do
- Optional gate: a password or a question, and the name of who sent it
- A permanent link, an optional readable link, a QR code and an icon
- Groups, search, sorting; turn a site off or on, get a new link, download its files, delete it
- Templates of the owner's own: upload, write, copy, change, delete
- How often each site was opened, by day

**Left out:** visitor accounts, several owners, a drag-and-drop page builder, tags, sharing a whole group, renaming a site's files, tracking visitors, a history of versions, object storage, a database server, right-to-left languages, automatic translation, and any Cloudflare-specific code.

## 2. Overview

```text
              Reverse proxy (any)
     share.example.com      share-admin.example.com
             |                        |
      +------v------+          +------v------+
      |   client    |          |    admin    |
      | gate, files |          | login, edit |
      +------+------+          +------+------+
   read-only |   | counts             | read and write
             v   v                    v
   data/shares/  data/opens/        data/
```

| | Client | Admin |
|---|---|---|
| Job | Check the gate, serve files, count opens | Everything the owner does |
| Reached by | Visitors | The owner |
| Reads | `data/shares/` | All of `data/` |
| Writes | `data/opens/`, which holds only counts | All of `data/` |

The client cannot change a site and never sees the owner's login data. The two containers do not call each other; they share only files on disk.

### 2.1 Addresses

Sites live at `https://share.example.com/s/<token>/`. Every site uses the same hostname.

The admin needs a **different hostname** from the client. A site can contain any JavaScript, and a browser lets scripts act freely within their own origin. If both were on one address, opening a bad site while logged in could let it use the admin. Separate containers do not change this; only the address does.

Either of these works:

- **A second fixed hostname**, such as `share-admin.example.com`, set up once.
- **A private address**, reachable only on the home network or VPN. No public admin hostname is needed.

A different port on the same hostname is not enough, because browsers share cookies between ports. The admin refuses a share address with the same hostname as its own. For local development, use `localhost` and `admin.localhost`.

**The share address is a setting, not a part of the installation.** The owner types it on the first visit and can change it in Settings. A link is made from it, so a change also changes every link and printed QR code; the page says so and asks first. "Test" opens `/healthz` on that address from the owner's browser, because that is the side that has to reach it. An address that does not answer can still be saved, for an owner who sets up the domain later.

An installation from before this setting existed has `SHARE_URL` in its `.env`. The admin copies that value into the settings once, when there is none yet.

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

The redirect is therefore the safety net. The check in section 6.3 finds root links and offers to fix them, so a fixed site does not depend on it.

### 3.5 Sites share one origin

Because sites share a hostname, they share browser storage such as `localStorage`. A script in one site could also read another site, if it knows that site's link and the visitor has already unlocked it.

This is accepted: the owner makes every site, and nothing on them is important. The owner should still only share files they trust.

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

- **Matching** ignores leading and trailing spaces, and repeated spaces. Capitals count in a password. In an answer to a question they do not, unless the owner turns on "Capitals must match". Passwords set before version 0.2.0 go on ignoring them until they are set again, because only their hash is known. Text is normalised to Unicode NFKC first, so accented and non-Latin answers match however they were typed.
- **Storage:** the answer is hashed with scrypt. The owner can set a new answer but cannot see the old one.
- **Coverage:** the gate protects every file in the site, not only its first page.
- **Who sent it:** the owner can add a name, and the page then says "Mira sent you a private page". It is empty at first, because the app never shows a name by itself.
- **Privacy:** the gate page shows only that name and the prompt. The site's name is the owner's private label and is never shown to visitors.

### 4.1 Remembering a visitor

Each site has its own random `unlockKey`. After a right answer, the client sets a cookie holding an expiry time and its HMAC signature made with that key.

- It lasts 30 days, is limited to `Path=/s/<token>/`, and is `HttpOnly`, `SameSite=Lax` and `Secure`.
- The client stores no sessions.
- The admin replaces `unlockKey` whenever the gate or the link changes. Every earlier unlock stops working at once.

### 4.2 Limiting guesses

Limits are kept in the client's memory and reset on restart, which is enough here.

| Limit | Value |
|---|---|
| Wrong answers per visitor address, per site | 10 in 15 minutes (`GATE_TRIES`) |
| Wrong answers per site, all visitors | 100 in an hour (`GATE_SITE_TRIES`), then only one try per address in 15 minutes |
| Answer checks running at once | 4 |

Past the first limit, the gate page asks that visitor to try later. **The second one never closes the site,** because then anyone could lock out everybody else on purpose: each address still gets one try, and a right answer does not use it up. IPv6 visitors are grouped by `/64`. During a flood, a whole `/48` also gets only as many tries as one address does otherwise.

Visitors who already unlocked the site are not affected. The counts start again with a new password, answer or link, and when the owner chooses "Let everyone try again". Someone with very many addresses can still guess an easy answer, and a flood of requests can still make the gate slow.

The visitor's address comes from `X-Forwarded-For` only when the request arrives from a proxy listed in `TRUST_PROXY`. Without that setting, everyone behind the proxy would look like one visitor, so the app logs a warning when it sees the header from an unlisted address.

## 5. The admin

### 5.1 Login

There is one owner and one password, with no username.

- **First visit:** the admin asks for a new password, logs the owner in, then asks for the share address. Once a password exists, that page is gone.
- **Changing it:** on the Settings screen, with the current password.
- **Forgotten:** run `forget-password` on the server, which deletes `data/admin/owner.json`. The next visit shows "Create your password" again, and the sites are untouched. There is no email reset, because that would need a mail service.
- **Password:** at least 8 characters, hashed with scrypt.
- **Session:** a signed cookie that lasts 30 days. It is `HttpOnly`, `SameSite=Strict` and `Secure`, with the `__Host-` prefix so a site cannot overwrite it.
- **Logging out** replaces the signing key, which logs out every device. Changing the password does the same.
- **Limits:** 5 wrong passwords per address in 15 minutes, and 25 from one large IPv6 network (a /48). Someone who is not logged in has 30 seconds to finish a request.

**Accepted risk:** until the password is created, anyone who finds the admin address could create it first. The owner would notice, because they would see a login page instead, and no sites exist yet to lose. `forget-password` takes the admin back; any site they did not make should be deleted too. The install guide says to open the admin straight after starting it. If two people submit the page together, only the first is accepted.

**Protecting requests**

- **Every change** needs an `Origin` that matches one of the admin's addresses. `SameSite` alone is not enough, because the two hostnames belong to the same site.
- **Headers:** a strict `Content-Security-Policy` with no inline scripts or styles, and `frame-ancestors 'none'`. The only outside address in it is the share address, for previews.
- **Text:** the browser app builds every page with one function that escapes what it is given. A name or an answer can never become part of the page.

**Several addresses:** `ADMIN_URL` can hold more than one, such as one at home and one from outside. A change counts only with the cookie of the kind that its own address uses, so a page at an `http://` address cannot use the login of an `https://` one. The share address must have a different hostname from all of them.

Plain HTTP is allowed only for an address in `ADMIN_URL` that starts with `http://`, for use on a private network. Its cookie has no `Secure` and no `__Host-` prefix, and the app logs a warning. Someone who reads the password or the login there can use it at every address.

### 5.2 Pages

The owner's side is one small app in the browser. The server sends the same empty page for every address, and the app asks the server for data as JSON. It needs JavaScript, because most of it does: previews, editors, undo. The visitor's pages do not.

| Page | What it has |
|---|---|
| **Create password, Share address** | First visit only |
| **Log in** | Password |
| **Home** | An unfinished site, opens by day, each site's share of them, recent sites |
| **Sites** | Groups, search, live or off, sorting; name, who can open it, opens, last change, size, copy link |
| **New site** | Use a template, upload a site, paste your code |
| **Upload** | The file, its name, readable link, who can open it |
| **Check** | Only when an upload has problems: what was found, "Fix links for me", "Copy details for AI", "Publish anyway", "Discard" |
| **Site** | Live preview, link with copy, share and QR code, on or off, opens, then files, who can open it, link, name, icon, delete |
| **Files** | The list, check, download as ZIP, replace all; each file leads to the editor |
| **Editor** | Section 6.4 |
| **Templates, Fill in, Edit template** | Section 7 |
| **Settings** | Light or dark, share address, password, storage, log out of all devices, the version and a link to the source on GitHub |

Small questions are dialogs on the page they belong to. Deleting a site and making a new link ask first and say what will stop working. A change that can be taken back does not ask; it offers "Undo".

**Look:** flat and pastel, with white panels on a pale blue page and one soft blue for buttons. Corners are squircles where the browser can draw them, and ordinary round ones elsewhere. Dark mode is a neutral charcoal. The owner chooses light, dark, or the same as the device. Each site has a tile in one of six pastels, with its icon or its first letter.

**The picture** is a laptop that shows the site itself. Curtains close in front of it when a site is off, and open when it goes live. Visitors see the same curtains at a gate.

**The star** comes from the icon, where `static` reads a little like "star-tic". It is quiet:

- The small one in the header blinks now and then, looks towards the mouse and laughs when pointed at.
- A large one appears only where something happens: logging in, where it closes its eyes while the password is typed, the first visit, uploading, going live, nothing found, an error. Never more than one, and never on pages for working or on a warning.
- A visitor never sees it. Their pages have no branding.
- It stays still when the device asks for less motion.

**Sizes do not jump.** A panel keeps its size when its numbers change.

### 5.3 Addresses on the admin

| Path | What it is |
|---|---|
| `/api/...` | Everything below, as JSON |
| `/static/<version>/...` | The app's own files. Browsers keep them until the version changes |
| `/frame` | The locked-down page for template previews (section 5.6). Browsers keep it until the version changes |
| `/reach` | Asks the share address whether it answers. It is locked down like `/frame`, and may only do this |
| `/healthz` | Health check; the client has one too |
| anything else | The browser app |

| Method and path under `/api` | Action |
|---|---|
| `GET /session` | Whether to show the first visit, the login or the app. With a login it also sends what `/state` does |
| `POST /setup`, `/login`, `/logout`, `/password` | The owner's password |
| `GET /state` | Settings, sites, groups, templates, opens and waiting uploads: all that the lists show |
| `PUT /settings` | Share address, time zone |
| `POST /uploads` | The file of a new site. Its name, link and gate come when it is published |
| `PATCH /sites/:id` | Name, readable link, gate, on or off |
| `POST /sites/:id/new-link`, `DELETE /sites/:id` | New token; delete |
| `GET`, `POST /sites/:id/files` | List; replace all |
| `POST /sites/:id/check`, `/undo` | Check again; back to the version before |
| `GET /sites/:id/download` | Its files as a ZIP |
| `GET`, `POST /sites/:id/icon`, `GET /sites/:id/icons/:sum` | Icon |
| `GET /sites/:id/qr` | The shapes of the QR code |
| `GET /uploads/:id`, `POST /uploads/:id/fix`, `/publish`, `DELETE /uploads/:id` | Publish a new site, and the choices on the Check page |
| `GET /templates`, `GET /sites/:id/made`, `PUT /drafts/:id/made` | Templates with their text; how a site was made |
| `POST /drafts`, `GET`, `PUT` and `DELETE /drafts/:id/files/*`, `POST /drafts/:id/check`, `/publish`, `DELETE /drafts/:id` | The editor |
| `POST /groups`, `PATCH` and `DELETE /groups/:id`, `PUT /sites/:id/group` | Groups; put a site in one |
| `POST /templates`, `PUT` and `DELETE /templates/:id`, `POST /templates/:id/copy` | The owner's own templates |
| `POST /templates/upload` | A template as a ZIP. With `?pending` it waits until the editor saves it |
| `GET /templates/:id/download`, `GET /templates/:id/pictures/*` | A template as a ZIP; its example pictures |

Every address except `/session`, `/setup` and `/login` needs the login. An error is a short sentence for the owner, ready to show.

**The first load is quick on a slow line.** The page names every module, so the browser asks for all of them at once. Scripts, styles and words are sent packed with gzip. The lists come with the answer to `/session`. Answers under `/api` are not packed.

### 5.4 Site icons

| Choice | Meaning |
|---|---|
| **From the site** (default) | The icon that `index.html` names, then usual names such as `apple-touch-icon.png` and `favicon.svg` |
| **Your own image** | PNG, JPG, WebP or SVG, up to 2 MB. It stays when the files are replaced |
| **Letter** | The first letter of the name. Also used when the site has no usable icon |

- Home screen icons come first, because they are large and made for a tile. Pictures under 48 pixels or over 8 million are not used, nor damaged files.
- A full picture fills the tile. A logo, which has see-through corners, sits on the tile's pastel with space around it.
- Go cannot look into a WebP. For one with see-through parts the browser looks at its corners, to tell a full picture from a logo.
- The browser draws a chosen photo again at a small size before it is sent, so a phone's photo works and its location is not uploaded.
- The state holds the version of the files that were searched. If the app stops between new files and their icon, the next start looks again.
- Images are kept in `data/admin/icons/`, which the client cannot see. They are served with a policy that lets nothing in them run.

### 5.5 QR code

The code holds the same link as "Copy": the alias if there is one, otherwise the permanent link. A site that is off has no code.

- **Icon in the middle:** site icon, StaticShare or none. It starts with the site's icon, or with StaticShare when there is none; then "Add an icon" leads to the icon.
- With an icon the code uses the strongest error correction, which recovers 30%. The icon covers less than 9%. A long link uses the next level, 25%, when that avoids a larger code with a scanner mark under the icon.
- The code is always black on white, because some scanners cannot read inverted ones.
- The server makes the shapes. The browser paints them as a PNG of about 2,000 pixels, because it can draw every kind of icon.
- Changing the link breaks printed codes. The page says so, and so do the pages that change a link.

### 5.6 Previews

A preview shows something the owner did not write line by line, so it must never run as part of the owner's pages. **Nothing that was uploaded, pasted or put in a template ever runs on the admin's address.** There are two kinds.

**A site, or a change to one,** is shown through the client, at a preview address on the share address:

```text
https://share.example.com/p/<what>.<until>.<signature>/
```

- The admin signs the address with a key that both sides can read in `data/shares/settings.json`. It works for at most two days and only for that site or draft. The gate and "off" do not apply to it.
- The client serves it with the same code as a real visit, including root links. What works there works for visitors.
- It is another address than the admin, so the browser keeps the two apart. The frame is also not allowed to move the owner's tab to another page.
- It is never counted as an open.
- A site that is being uploaded is shown as soon as its file has arrived, before it is live.
- If the share address does not answer, the laptop shows a drawing.

**A template that is being filled in or written** exists only in the browser, and has to follow the typing. It is shown in `/frame`:

- The page has a policy of its own: `sandbox allow-scripts`, and it may load nothing. The browser gives it an origin that belongs to nobody. It has no cookies, cannot read the page around it and cannot ask the server for anything.
- A template can name any picture or file, so a name never becomes an address by itself. The app sends only example pictures that the server listed, and writes every name in an address so that it cannot lead elsewhere.
- A browser still has ways out that no policy closes, such as video-call connections. A script in a template that somebody else made could therefore send out what is typed into that template, and nothing more.
- The app sends it the finished page, the style, the script and the pictures as a message. Only the body changes while typing, so it does not flash.

**What was tested** (16 December 2026, throwaway servers with these headers and a `SameSite=Strict` login cookie, in Chromium 145 and in WebKit on macOS): in both kinds, scripts ran, pictures and styles loaded, reading the admin page was blocked, and no login cookie was sent. For a site, JavaScript modules, `fetch`, `localStorage` and root links worked, and moving the owner's tab was blocked.

A sandboxed frame on the admin's own address was the first idea. It was dropped because such a frame sends no cookies, so a login or Cloudflare Access in front of the admin would block the site's files.

### 5.7 Groups

A site is in one group or in none. There are no groups inside groups.

- Groups are sections of the list that fold. Search looks in all of them, and sorting applies inside each.
- They are for the owner only. They do not change a link or who can open a site.
- Deleting a group keeps its sites.
- Two groups cannot have the same name, because nothing else would tell them apart.
- They are kept in `data/admin/groups.json`. Which ones are folded is remembered by the browser.

### 5.8 Words

All words that the app shows are in one file, `internal/words/en.json`. The browser app, the visitor's pages and the messages of the server use the same file. Only English is included. Another language is another file with the same keys; the choice of language appears once there is one. Right-to-left languages would need more than words, and are left out.

## 6. Files

### 6.1 From an upload to a site

An upload is a `.zip`, or one `.html` file that becomes `index.html`.

1. Stream the upload to a temporary file, stopping at the size limit.
2. Extract into a draft folder, applying the rules below.
3. Make sure there is an `index.html` at the top.
4. Check the files for likely problems (section 6.3).
5. No problems: publish. Otherwise show the Check page and wait for the owner.
6. Publish by giving the files a place in the site and pointing the site at it. The draft is removed only after that, so a stop halfway loses nothing.

Until step 6 finishes, a site being replaced keeps its old files. An upload that fails shows the reason. A visitor loading a site at the moment of a replacement may need to refresh.

**Undo.** The version before stays on disk until the next change, for at most a day. "Undo" points the site back at it.

A waiting upload is deleted after 24 hours. Before extracting, the admin checks that the disk has room for the largest allowed site, and refuses the upload if not.

### 6.2 Rules and limits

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

### 6.3 Checking and fixing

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

"Check links" on the Files page runs the same check on a published site. A fix made there is published as a new version, so the link stays the same. It is refused if the site got newer files in the meantime.

### 6.4 The editor

"Paste your code" and "Edit files" are the same editor: a list of files, a text box and a preview of the whole site.

- **A draft** is a copy of the site's files that the owner works on. Files are only ever replaced, never changed in place, so the copy shares them with the site and takes no time or room. A new site starts with a small page that works. Every change is saved to the draft, and the preview shows the draft. Its pages get a few lines of script there, so that the preview stays at the same place when it loads again. They are not in the files.
- **"Publish changes"** runs the check, then puts all of it live at once. A file that a page needs and that is not there is named; the owner can add it or publish anyway.
- If the site got other files in the meantime, the owner is told. Their draft stays, and they can choose to replace those files. That can be undone like any change.
- **Files** can be added, replaced and deleted, except `index.html`. The rules and limits for uploads apply. There is no renaming.
- **Text files** up to 1 MB can be edited. Pictures and the rest can only be replaced.
- The text box is an ordinary one, with colours for HTML, CSS, JavaScript and JSON drawn behind it. The colouring is about 3 KB of our own code. Above 40,000 characters it stays plain, so typing stays fast.
- Marks such as ```` ```html ````, which AI assistants put around code, are removed when pasting.
- A site that was made from a template has no "Edit files". The next change to its answers would undo such an edit.

## 7. Templates

A template turns answers into a site. Seven are included, with sixteen designs: Event, Birthday, Trip, Photo album, Portfolio, Project page and Links.

### 7.1 What a template is

A folder, or a ZIP of one:

| File | What it holds |
|---|---|
| `template.json` | Name, a short description, the designs, and the questions in groups |
| `index.html` | The page, with places for the answers |
| `style.css` | Its style |
| `page.js` | Optional: a script of its own |
| other text files | Optional: filled with answers too, such as a calendar entry |
| pictures | Optional: examples for the photo questions |

A question has a type: `text`, `long`, `date`, `time`, `list`, `choice`, `photo`, `place`, `phone`, `url`, `email`, or `rows` for a list of things that each have several parts.

The page uses a very small language: `{{name}}` is an answer, `{{#name}}...{{/name}}` is shown if there is an answer or once for each row, and `{{^name}}...{{/name}}` if there is none. The words on the page belong to the template, so they are changed in a copy of it. Every answer is escaped. A link in an answer is kept only if it starts with `http`, `https`, `mailto` or `tel`.

### 7.2 Filling one in

- **The browser makes the page,** with one small renderer. The preview and the published site therefore cannot differ. The finished files go through the same check and publishing as an upload.
- Photos are made smaller in the browser first, which also removes where they were taken.
- What the owner typed for a new site is kept in the browser until it is published, photos too. The page says when a browser cannot keep it, and then asks before the owner leaves. "Start over" goes back to the example.
- Example pictures are drawings, and are marked as examples while editing. **What the preview shows is what gets published:** a site gets its own copy of each example that the owner leaves in, under `photos/example/`. The first own photo in a list clears the examples from it.
- Each site made from a template keeps **its own copy of that template** and the answers, in `data/admin/made/`. Changing or deleting the template never touches the site, and its answers can always be edited. They are stored before that version goes live and belong to it, so "Undo" also brings back the answers from before, and uploading other files turns it into an ordinary site.
- If the site got other files while its answers were open, the owner is asked before those are replaced.

### 7.3 The owner's own

- Upload a ZIP, start from a simple page in the editor, or copy any template. Below the upload box, one line says to add only templates from people the owner trusts, because they can run their own code.
- "Help" in the editor opens at the part that is being written, and shows each piece of the format with an example to copy. A test puts all of those examples into one template and checks it.
- "Copy instructions" gives text for any AI assistant that explains the format above.
- The name is only a label. A template is known by its id, and two can have the same name.
- The editor has three parts: page, style and questions. A mistake is named with its line, the preview keeps the last version that worked, and saving waits until it is fixed.
- The seven that are included cannot be changed, because an update would undo it. A copy can.
- They are kept in `data/admin/templates/<id>/`, up to 20 MB each with pictures and 2 MB without. A change is put in place as a whole; if it stops halfway, the template from before comes back.

## 8. Opens

The app shows how often each site was opened, by day or week, over 7 days, 30 days or 3 months, and compares that with the time before. The list of sites shows the last 7 days.

- **What counts:** a page of the site that is opened from outside it, after the gate. Moving between its pages does not count, nor do its other files. A right answer at the gate counts once.
- **What does not:** previews by the owner, and programs that say they are one, such as the link previews of chat apps.
- **What is kept:** a number per site and day, and when the site was last opened. No address, place, device or anything else about a visitor. The same person opening a site twice counts twice.
- Days follow the owner's time zone, which the browser tells the admin.
- Counts are kept for 190 days, to compare three months with the three before.

The client counts in memory and writes `data/opens/<site id>.json` every few seconds and when it stops. A crash can lose those seconds. The admin only reads these files and deletes those of deleted sites. The client is the side that strangers talk to, so the admin does not trust what is in them: a file that is too large or does not fit the format counts as empty. If the client cannot write there, visitors still see the sites and the log says that nothing is counted.

## 9. Data

### 9.1 Files on disk

```text
data/
  admin/
    owner.json             password hash, key that signs logins
    groups.json            the groups and the sites in each
    uploads/<id>.json      what is known about an upload or draft
    icons/<site id>/       the icon choice and its images
    made/<site id>/        answers and template copy, for each version
    templates/<id>/        the owner's own templates
  shares/
    settings.json          share address, time zone, key that signs previews
    drafts/<id>/           files of an upload or draft
    links/
      k7QmXr4vTn9d         holds the site's id
    aliases/
      mum-birthday         holds the site's id
    sites/
      <id>/
        site.json
        files/<version>/   the current files, and the ones before for a day
  opens/
    <site id>.json         counts, written by the client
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
  "previous": "20261215T180000Z-91bc",
  "gate": {
    "prompt": "Where did we first meet?",
    "answerHash": "scrypt$...",
    "from": "Mira"
  },
  "unlockKey": "base64...",
  "createdAt": "2026-12-16T10:15:00Z",
  "updatedAt": "2026-12-16T10:15:00Z"
}
```

`gate` is `null` for an open site. `alias`, `previous` and `from` are left out when there is none.

Drafts are in `shares/` so that the client can show a preview of them. Without a signed preview address it never serves one.

### 9.2 Why not a database

There is one writer for each folder, a few dozen sites, and one kind of lookup: token to site. Plain files cover that, and they let the client mount its data read-only. SQLite's usual WAL mode makes that awkward, because readers normally need to write a shared-memory file. A backup is also just a copy of the folder.

Move to SQLite if the app ever needs several owners or thousands of sites.

### 9.3 Keeping files consistent

- `site.json` is the source of truth. A link works only if the token in the URL equals the token in `site.json`; the file in `links/` is just an index. Aliases work the same way, with `aliases/` as the index.
- Every JSON write goes to a temporary file in the same folder, is flushed to disk, then renamed over the old one. Readers see the old or the new version, never half of one.
- The admin handles one change at a time, so two sites cannot claim the same alias.
- **New link:** write the new index file, update `site.json`, delete the old index file. The old link stops working at the second step.
- **Moving an alias:** clear it on the old site, write the index file, then set it on the new site.
- **Delete:** remove the index files, then `site.json`, then the files.
- On startup the admin removes leftovers: unfinished uploads, versions that are neither current nor the one before, and index files that point nowhere. It also restores index files that are missing.

The client reads the index and `site.json` on each request and keeps no cache, so every change takes effect at once.

## 10. Response headers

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

## 11. Optional: Cloudflare Access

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
- **Previews for the owner** come from the client hostname. If Access is on both, they work when both hostnames are under the same domain.

## 12. Technology

| Part | Choice | Reason |
|---|---|---|
| Language | Go, current stable release | Builds one small program with few outside packages to keep updated |
| Server | Standard library `net/http` | Routing, range requests and `ETag` checks are built in |
| File access | Standard library `os.Root` | Keeps every file access inside the site's folder, including through symlinks |
| Owner's pages | Plain JavaScript modules, embedded in the program | The pages are mostly previews, dialogs and editors. A framework would need a build step and weigh more than the app |
| Visitor's pages | Standard library `html/template` | Two small pages that work without JavaScript |
| Styles | Plain CSS, two files | Current CSS does what a tool used to be needed for |
| Font | Plus Jakarta Sans, served by the app itself | No request to another website |
| ZIP files | Standard library `archive/zip` | Reads entry by entry, so limits apply during extraction |
| Hashing | `golang.org/x/crypto/scrypt` | Maintained by the Go team |
| Checking files | `golang.org/x/net/html` and a small CSS lexer, `tdewolff/parse` | Both give the original text of each piece, so a fix changes only the links |
| QR codes | `rsc.io/qr` | Small, and makes the code without any outside service |
| Data | JSON files | Section 9.2 |

Building the app needs Go and nothing else.

```text
main.go            picks the command: client, admin, healthcheck or forget-password
internal/
  admin/           login, routes, uploads, drafts, groups
    app/           the browser app: pages, dialogs, editor, star, styles
  client/          routes, gate, file serving, previews, counting
  templates/       the seven templates
  check/           finding and fixing links
  icon/            finding and checking icons
  store/           sites, links, aliases, settings
  opens/           writing and reading the counts
  auth/            hashing, signed values, guess limits
  config/          what comes from the environment
  words/           every word that the app shows
  web/             visitor pages, shared headers, starting and stopping
```

- Uploads are streamed straight to a draft folder, not through Go's default form parser, which writes to `/tmp`.
- Both servers set header and idle timeouts, because Go has none by default. Uploads and downloads get long limits so slow connections and video still work.

Both apps ship as **one program in one image, with two start commands**, so they are always the same version. The image holds only that program and runs as a non-root user.

## 13. Deployment

The setup is in [compose.yaml](../compose.yaml), and [INSTALL.md](./INSTALL.md) explains it. It uses the image that each release publishes at `ghcr.io/rjtpp/static-share`. [compose.build.yaml](../compose.build.yaml) builds the image from the source instead.

- One Docker volume holds `data/`. The admin mounts all of it. The client mounts only two of its folders: `shares`, read-only, and `opens`, which it can write. This needs Docker Engine 26 or newer.
- A volume is used instead of a folder on the server, because Docker gives it the right owner by itself.
- The client starts after the admin, which makes both folders.
- Both containers have a read-only file system, no extra privileges and no shell.
- The ports are open only on the server itself, for the proxy to reach.

`TRUST_PROXY` should be narrowed to the proxy's real address where possible.

- Both containers run as the same non-root user.
- Uploads are written under `data/shares/drafts/`, not `/tmp`, so publishing is a rename on one disk. `data/` must be a single mount in the admin container.
- The proxy handles HTTPS and must allow request bodies as large as `MAX_UPLOAD_MB`.
- Health checks run `healthcheck` from the same program, because the image has no shell or `curl`.
- The image builds for both AMD64 and ARM64, so a small home server works.
- **Backup:** copy `data/` out of the volume. **Restore:** put it back, give the files to the app's user and start the containers. Sites deleted and links replaced since that backup will work again, so check the list of sites afterwards.
- **Logs** never contain links, aliases, prompts, answers or passwords; sites appear by their internal id. The proxy keeps its own logs, which may contain links.

| Setting | Used by | Meaning |
|---|---|---|
| `VERSION` | `compose.yaml` | The release to run, such as `0.1.0`; default `latest` |
| `ADMIN_URL` | Admin | Address of the admin, or several separated by commas |
| `TRUST_PROXY` | Both | Proxy addresses allowed to state the visitor's address |
| `MAX_UPLOAD_MB` | Admin | Upload limit, default 95 |
| `GATE_TRIES`, `GATE_SITE_TRIES` | Client | Limits for wrong answers (section 4.2) |
| `LISTEN` | Both | Address and port inside the container, default `:8080` |
| `DATA_DIR` | Both | The data folder, default `/data` |
| `SHARE_URL` | Admin | Only for older installations: the first value of the share address |

- **Updating** from a version before this design needs the new `compose.yaml`, because of the `opens` folder. The share address is taken over from `.env`, and the sites and links stay as they are. An upload that was never finished is dropped.

## 14. What this protects against

| Situation | Outcome |
|---|---|
| Someone guesses links | Not practical |
| A search engine finds a site | Asked not to index it |
| A link reaches the wrong person | The gate stops them, or the owner makes a new link |
| Someone guesses answers | Slowed down; an easy answer can still be guessed |
| A bad script in a site | Cannot reach the admin, not even in a preview; could affect other sites |
| A bad script in a template | Cannot reach the admin. It could send out what is typed into that template; on the published site it is like any script |
| A harmful ZIP | Rejected during extraction |
| Someone breaks into the client | Can read sites, drafts and answer hashes, and write wrong counts; cannot change sites or reach the owner's login |
| Someone who can open a site shares its contents | Not prevented |

## 15. Tests that matter

- **Interrupted work:** typing, photos, drafts, templates and counts survive a reload, a failed write, a second tab and a stop halfway.
- **Uploads:** one test file per rule in section 6.2, and a failed replacement leaves the site working.
- **Checks:** each warning appears when it should; a fix changes only root links whose file exists; the copied text contains no link or answer.
- **Paths:** encoded and double-encoded `..`, and names with accents, non-Latin letters and spaces.
- **Gate:** every file is covered; a changed gate or new link ends old unlocks; one site's cookie fails on another.
- **Links:** turned-off, replaced and unknown tokens give identical responses.
- **Aliases:** forward correctly, move between sites, and stop working when removed or when the site is off.
- **Setup:** the page disappears once a password exists, and two submissions at once create only one.
- **Admin:** a request from the client's origin is refused, every address needs the login, and a share address with the hostname of one of the admin's addresses is refused. With several addresses, each kind of login works only where it belongs.
- **Previews:** an expired or changed address fails; one site's address does not open another; a preview is not counted.
- **Drafts:** file names follow the upload rules; a draft is not published over newer files; undo brings back files, icon and answers.
- **Templates:** answers with HTML, scripts and unsafe links come out harmless, in every design; a hostile template gets nothing from the admin and changes nothing there; a changed or deleted template leaves its sites as they were.
- **Opens:** what counts and what does not; a damaged or huge counts file is ignored.
- **The browser app:** every page at phone, tablet and computer size, light and dark, by keyboard, and without a single breach of its `Content-Security-Policy`.
- **Updating:** the data of an older version opens with nothing lost.
- **Real sites in Chromium, Safari and Firefox:** a single HTML file, a multi-page site, a default Vite build and a page with video, each open and gated. Run the root-link sites both as uploaded and after the fix. Include an iPhone and the built-in browsers of chat apps, since most sites are opened from a chat.

**Not tested yet with real devices:** an iPhone, Firefox, the built-in browsers of chat apps, and Cloudflare Access on both sides. If an iPhone or a chat app fails the root-link test, the design still holds: the fix covers HTML and CSS. The warning for links in JavaScript would then need stronger wording, because nothing else would catch them.
