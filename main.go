// Command static-share runs one part of the app: the client, the admin or a health check.
package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"static-share/internal/admin"
	"static-share/internal/client"
	"static-share/internal/config"
	"static-share/internal/store"
	"static-share/internal/web"
)

const usage = `Usage: static-share <command>

  client        serve cards to visitors
  admin         serve the owner's pages
  healthcheck   ask the server in this container if it is running`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "static-share:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("choose one command\n\n%s", usage)
	}
	switch args[0] {
	case "client":
		return runClient()
	case "admin":
		return runAdmin()
	case "healthcheck":
		return healthcheck()
	}
	return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
}

func runClient() error {
	cfg, err := config.Client()
	if err != nil {
		return err
	}
	cards, err := store.OpenReader(cfg.SharesDir())
	if err != nil {
		return err
	}
	defer cards.Close()
	return web.Serve(&http.Server{
		Addr: cfg.Listen, Handler: client.New(cfg, cards),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: time.Hour, // a long video on a slow connection
		IdleTimeout:  2 * time.Minute,
	})
}

func runAdmin() error {
	cfg, err := config.Admin()
	if err != nil {
		return err
	}
	cards, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer cards.Close()
	handler, err := admin.New(cfg, cards)
	if err != nil {
		return err
	}
	go func() {
		for range time.Tick(time.Hour) {
			handler.ClearUploads()
		}
	}()
	return web.Serve(&http.Server{
		Addr: cfg.Listen, Handler: handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Hour, // a large upload on a slow connection
		WriteTimeout:      time.Hour,
		IdleTimeout:       2 * time.Minute,
	})
}
