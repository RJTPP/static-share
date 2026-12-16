// Command static-share runs one part of the app: the client, the admin or a health check.
package main

import (
	"cmp"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"
	_ "time/tzdata" // the image has no time zones of its own

	"static-share/internal/admin"
	"static-share/internal/client"
	"static-share/internal/config"
	"static-share/internal/opens"
	"static-share/internal/store"
	"static-share/internal/web"
)

// version is filled in when a release is built.
var version = "dev"

const usage = `Usage: static-share <command>

  client        serve sites to visitors
  admin         serve the owner's pages
  healthcheck   ask the server in this container if it is running
  forget-password
                remove the owner's password, so a new one can be created`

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
	case "forget-password":
		return forgetPassword()
	}
	return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
}

func runClient() error {
	cfg, err := config.Client()
	if err != nil {
		return err
	}
	sites, err := store.OpenReader(cfg.SharesDir())
	if err != nil {
		return err
	}
	defer sites.Close()
	counts, err := opens.NewRecorder(cfg.OpensDir())
	if err != nil { // visitors should still see the sites
		slog.Warn("opens are not counted, because the folder for them cannot be written; check the volumes in compose.yaml", "error", web.Cause(err))
	}
	defer counts.Close()
	go func() {
		for range time.Tick(5 * time.Second) {
			counts.Save()
		}
	}()
	return web.Serve(&http.Server{
		Addr: cfg.Listen, Handler: client.New(cfg, sites, counts),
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
	cfg.Version = version
	sites, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer sites.Close()
	handler, err := admin.New(cfg, sites)
	if err != nil {
		return err
	}
	go func() {
		for range time.Tick(time.Hour) {
			handler.Tidy()
		}
	}()
	return web.Serve(&http.Server{
		Addr: cfg.Listen, Handler: handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second, // the handler gives the owner more, for uploads
		WriteTimeout:      time.Hour,
		IdleTimeout:       2 * time.Minute,
	})
}

func forgetPassword() error {
	if err := admin.ForgetPassword(cmp.Or(os.Getenv("DATA_DIR"), "/data")); err != nil {
		return err
	}
	fmt.Println("The password is gone. Open the owner's address now and create a new one.")
	return nil
}
