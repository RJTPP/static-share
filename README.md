# static-share

Upload a small static website, get a link, send it to someone.

It is a self-hosted app for small static websites, with one page or many: a birthday greeting, an event page, a photo page, a project preview. A site can have a readable alias and a simple password or question. Sharing a new one needs no new subdomain, repository or deployment.

**Status:** it works, but the pages still have a plain look and it has not been released.

- [Install it, or try it on your own computer](./docs/INSTALL.md)
- [How it is designed](./docs/DESIGN.md)

## Working on it

You need Go 1.27 or newer and Git.

Run the tests with `go test ./...`. To run the app without Docker, start each part in its own terminal, the admin first:

```bash
SHARE_URL=http://localhost:8080 ADMIN_URL=http://127.0.0.1:8081 DATA_DIR=./data LISTEN=127.0.0.1:8081 go run . admin
```

```bash
SHARE_URL=http://localhost:8080 DATA_DIR=./data LISTEN=127.0.0.1:8080 go run . client
```
