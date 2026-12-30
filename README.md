<p align="center">
  <img src="docs/images/readme-icon.svg" width="88" align="absmiddle" alt="">&nbsp;&nbsp;<picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/title-dark.svg">
    <img src="docs/images/title-light.svg" width="176" align="absmiddle" alt="StaticShare">
  </picture>
</p>

<p align="center">
  <strong>Share a website as easily as a file.</strong>
</p>

<div align="center"><img src="docs/images/divider.svg" width="90%" height="1" align="top" alt=""></div>

<p align="center"><a href="#try-it-locally">Try it locally</a> &nbsp; · &nbsp; <a href="./docs/INSTALL.md">Install</a> &nbsp; · &nbsp; <a href="./docs/DESIGN.md">How it works</a></p>

StaticShare is a lightweight, self-hosted app for sharing small static websites. Upload an HTML file or a ZIP, then send someone a link. Once you’ve set up the server, you can publish every new site from your browser.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/images/home-dark.webp">
  <img src="./docs/images/home-light.webp" alt="StaticShare Home with opens over seven days and a breakdown by site.">
</picture>

## Start with a template

Planning a weekend away? Fill in the dates, add the itinerary and send everyone the same link. If the meeting point changes, edit your answers and publish again. The link stays the same.

![Four example designs for a birthday, a trip, a portfolio and a dinner invitation](./docs/images/templates.webp)

Choose from **seven templates with sixteen designs** for events, birthdays, trips, photo albums, portfolios, projects and link pages. You can also copy a template and make your own.

## Share your own files

- **Check before publishing.** Preview your site and check for missing files or broken links.
- **Choose how to share.** Give the link a readable name, copy it or download a QR code.
- **Update in place.** Edit files in the browser, replace the upload or undo the last replacement.
- **See how often a site opens.** Compare daily or weekly counts without tracking individual visitors.

You can add a password or a question to keep casual visitors out. Use StaticShare only for content you’re comfortable sharing. Keep sensitive files elsewhere.

## Lightweight by design

- **One small program.** The web interface is built in, and it runs on Intel, AMD and ARM.
- **Nothing else to run.** It needs no database and no cloud service.
- **Plain files.** Everything is in one data folder that you can back up.

## Try it locally

You need Docker Engine 26 or newer and Docker Compose. In a new, empty folder, download the two files that StaticShare needs.

```sh
curl -fsSLO https://raw.githubusercontent.com/RJTPP/static-share/main/compose.yaml
curl -fsSL -o .env https://raw.githubusercontent.com/RJTPP/static-share/main/.env.example
```

1. Open `.env` and set `ADMIN_URL=http://127.0.0.1:8081`.
2. Run `docker compose up -d`.
3. Open [the owner’s page](http://127.0.0.1:8081), create a password and enter `http://localhost:8080` as the share address.

**[Publish your first site](./docs/USAGE.md#publish-your-first-site).** Choose **New site**, then **Upload a site**. Try a single HTML file first. For a ZIP, put `index.html` at the top level. Check the preview, publish and open the link in a second browser on the same computer.

To share with other people, follow the [server installation guide](./docs/INSTALL.md). It covers the two hostnames, HTTPS and backups.

See the [owner’s guide](./docs/USAGE.md) for templates, access settings, updates and open counts.

## Development

Use Go 1.27 or newer and Git. Run the tests from the repository root.

```sh
go test ./...
```

The owner interface uses plain JavaScript modules and CSS in [internal/admin/app](./internal/admin/app/). The interface text lives in [en.json](./internal/words/en.json), and [en.ai.txt](./internal/words/en.ai.txt) explains the template format to AI assistants. The [design notes](./docs/DESIGN.md) explain how the owner and visitor services work together.

To build the image from your own checkout, copy `.env.example` to `.env`, fill it in and run:

```sh
docker compose -f compose.yaml -f compose.build.yaml up -d --build
```

<details>
<summary>Run without Docker</summary>

Start each service in its own terminal, starting with the admin.

```sh
ADMIN_URL=http://127.0.0.1:8081 DATA_DIR=./data LISTEN=127.0.0.1:8081 go run . admin
```

```sh
DATA_DIR=./data LISTEN=127.0.0.1:8080 go run . client
```

Follow step 3 under [Try it locally](#try-it-locally).

</details>

## License

StaticShare is available under the [MIT License](./LICENSE). The app uses [Plus Jakarta Sans](https://github.com/tokotype/PlusJakartaSans) under the [SIL Open Font License](./internal/web/font/OFL.txt).
