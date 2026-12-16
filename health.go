package main

import (
	"cmp"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

func healthcheck() error {
	_, port, err := net.SplitHostPort(cmp.Or(os.Getenv("LISTEN"), ":8080"))
	if err != nil {
		return err
	}
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health check answered %s", res.Status)
	}
	return nil
}
