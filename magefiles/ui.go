//go:build mage

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"

	"github.com/dmikalova/keyforge.cards/internal/tilecards"
)

// UI holds the browser checks of the pages.
type UI mg.Namespace

// Check builds the site, starts it on a free port, and runs the uicheck
// module in headless Chrome at a desk width and a phone width. Chrome maps
// keyforge.cards and amasser.keyforge.cards to the local server, so the
// host routing is checked too. The Cards tile reads a fixture card pool, not
// the pool of the live gallery. The screenshots go to tmp/ui. It needs
// Chrome, so it is not part of ci:check.
func (UI) Check() error {
	bin := "tmp/ui/keyforge-cards"
	// The tag devsignin adds the test sign-in. The production build has none.
	if err := sh.RunV(
		"go",
		"build",
		"-tags",
		"devsignin",
		"-o",
		bin,
		"./cmd/keyforge-cards",
	); err != nil {
		return err
	}

	port, err := freePort()
	if err != nil {
		return err
	}

	// The Cards tile reads the fixture pool, so the local site never reads
	// the pool of the live gallery.
	fixture, err := servePool("internal/tilecards/testdata/tile-cards.json")
	if err != nil {
		return err
	}

	defer func() { _ = fixture.Close() }()

	srv := exec.Command(bin, "-dev-sign-in")
	srv.Env = append(os.Environ(), "PORT="+strconv.Itoa(port), tilecards.URLEnv+"="+fixture.URL)
	srv.Stderr = os.Stderr

	if err := srv.Start(); err != nil {
		return err
	}

	defer func() { _ = srv.Process.Kill() }()

	p := strconv.Itoa(port)
	if err := waitUp("http://localhost:" + p + "/health"); err != nil {
		return err
	}

	out, err := os.Getwd()
	if err != nil {
		return err
	}

	check := sh.RunV(
		"go", "-C", "uicheck", "run", ".",
		"-keyforge", "http://keyforge.cards:"+p,
		"-amasser", "http://amasser.keyforge.cards:"+p,
		"-local",
		"-out", out+"/tmp/ui",
	)
	if fixture.reads.Load() == 0 {
		return errors.Join(check, errors.New("the site did not read the fixture card pool"))
	}

	return check
}

// Live runs the same browser checks against the deployed sites.
func (UI) Live() error {
	out, err := os.Getwd()
	if err != nil {
		return err
	}

	return sh.RunV("go", "-C", "uicheck", "run", ".", "-out", out+"/tmp/ui")
}

// freePort returns a TCP port that no program listens on.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		return 0, err
	}

	defer func() { _ = l.Close() }()

	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("no TCP address")
	}

	return addr.Port, nil
}

// waitUp waits until the URL answers 200, for up to 30 seconds.
func waitUp(u string) error {
	for range 60 {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
		if err != nil {
			return err
		}

		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}

		time.Sleep(500 * time.Millisecond)
	}

	return fmt.Errorf("the site did not start: %s", u)
}

// pool is the local server of a fixture card pool.
type pool struct {
	URL   string
	srv   *http.Server
	reads atomic.Int32
}

func (p *pool) Close() error { return p.srv.Close() }

// servePool serves the card pool file on a free local port.
func servePool(file string) (*pool, error) {
	body, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}

	l, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		return nil, err
	}

	p := &pool{URL: "http://" + l.Addr().String() + "/tile-cards.json"}
	p.srv = &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			p.reads.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() { _ = p.srv.Serve(l) }()

	return p, nil
}
