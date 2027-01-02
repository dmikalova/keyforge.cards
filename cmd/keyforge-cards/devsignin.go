//go:build devsignin

package main

import (
	"flag"
	"log/slog"
	"net/http"

	"github.com/dmikalova/login/client"
	"github.com/dmikalova/login/client/clienttest"
)

// This file is in the build of `mage dev` and `mage ui:check` only (the tag
// devsignin). The production binary has no flag and no code of the test
// sign-in.
func init() {
	on := flag.Bool(
		"dev-sign-in", false,
		"serve /dev/sign-in, which signs a test person in, for local work and the browser checks",
	)

	devSignIn = func(log *slog.Logger) (*client.Client, http.Handler, error) {
		if !*on {
			return nil, nil, nil
		}

		s, err := clienttest.New(clienttest.Config{})
		if err != nil {
			return nil, nil, err
		}

		log.Warn("/dev/sign-in is on: a test person can sign in")

		return s.Client(), s.Handler(), nil
	}
}
