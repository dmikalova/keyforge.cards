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
	"time"

	"github.com/dmikalova/project-standards/ci"
	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// UI holds the browser checks of the pages.
type UI mg.Namespace

// Check builds the site, starts it on a free port, and runs the uicheck
// module in headless Chrome at a desk width and a phone width. Chrome maps
// keyforge.cards and amasser.keyforge.cards to the local server, so the
// host routing is checked too. The screenshots go to tmp/ui. It needs
// Chrome, so it is not part of ci:check.
func (UI) Check() error {
	bin := "tmp/ui/keyforge-cards"
	if err := sh.RunV("go", "build", "-o", bin, "./cmd/keyforge-cards"); err != nil {
		return err
	}

	port, err := freePort()
	if err != nil {
		return err
	}

	srv := exec.Command(bin)
	srv.Env = append(os.Environ(), "PORT="+strconv.Itoa(port))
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

	return sh.RunV(
		"go", "-C", "uicheck", "run", ".",
		"-keyforge", "http://keyforge.cards:"+p,
		"-amasser", "http://amasser.keyforge.cards:"+p,
		"-local",
		"-out", out+"/tmp/ui",
	)
}

// Live runs the same browser checks against the deployed sites.
func (UI) Live() error {
	out, err := os.Getwd()
	if err != nil {
		return err
	}

	return sh.RunV("go", "-C", "uicheck", "run", ".", "-out", out+"/tmp/ui")
}

// Theme holds the theme tasks. The themes are in theme/themes.json.
type Theme mg.Namespace

// mklvTheme is the mklv-ui theme command, at a fixed version.
const mklvTheme = "github.com/dmikalova/mklv-ui/cmd/mklv-theme@v0.5.0"

// themePreview is the page that theme:preview writes.
const themePreview = "tmp/theme-preview.html"

// Build writes the theme CSS and script from theme/themes.json.
func (Theme) Build() error {
	return sh.RunV("go", "run", mklvTheme, "build", "theme/themes.json")
}

// Sample reads the house colors from the card images in theme/samples.json:
// the title banner gives the seed, and the card type banner gives the
// accent. It writes the colors into theme/themes.json, then runs
// theme:build and ci:fix.
func (Theme) Sample() error {
	if err := sh.RunV("go", "run", mklvTheme, "sample", "theme/samples.json"); err != nil {
		return err
	}

	mg.Deps(Theme.Build)

	return ci.Fix()
}

// Preview writes tmp/theme-preview.html, a page with every theme side by
// side and the card that each house theme comes from, and opens it.
func (Theme) Preview() error {
	if err := sh.RunV(
		"go", "run", mklvTheme, "preview", "theme/themes.json", themePreview,
	); err != nil {
		return err
	}

	return sh.Run("open", themePreview)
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
