<img src="./internal/admin/app/icons/icon.svg" width="96" alt="">

# StaticShare

Upload a small static website, get a link, send it to someone.

It is a self-hosted app for small static websites, with one page or many: a birthday greeting, an event page, a photo page, a project preview. A site can have a readable link, a QR code, and a simple password or question. Sharing a new one needs no new subdomain, repository or deployment.

**Status:** it works, but it has not been released yet.

- [Install it, or try it on your own computer](./docs/INSTALL.md)
- [How it is designed](./docs/DESIGN.md)

## Working on it

You need Go 1.27 or newer and Git.

Run the tests with `go test ./...`.

The owner's pages are plain JavaScript modules and one stylesheet in `internal/admin/app/`, built into the program as they are. Every word that the app shows is in `internal/words/en.json`, and the text that explains templates to an AI assistant is in `en.ai.txt` next to it.

To run the app without Docker, start each part in its own terminal, the admin first:

```bash
ADMIN_URL=http://127.0.0.1:8081 DATA_DIR=./data LISTEN=127.0.0.1:8081 go run . admin
```

```bash
DATA_DIR=./data LISTEN=127.0.0.1:8080 go run . client
```

Then open <http://127.0.0.1:8081> and give `http://localhost:8080` as the share address.

The font is [Plus Jakarta Sans](https://github.com/tokotype/PlusJakartaSans), under the [SIL Open Font License](./internal/web/font/OFL.txt).
