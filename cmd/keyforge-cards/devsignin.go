//go:build devsignin

package main

import (
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"

	"github.com/dmikalova/login/client"
	"github.com/dmikalova/login/client/clienttest"
	"github.com/dmikalova/mklv-ui/feedback"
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

		if err := refuseLive(os.Getenv, fileExists); err != nil {
			return nil, nil, err
		}

		s, err := clienttest.New(clienttest.Config{})
		if err != nil {
			return nil, nil, err
		}

		log.Warn("/dev/sign-in is on: a test person can sign in")

		return s.Client(), s.Handler(), nil
	}
}

// refuseLive returns an error when the process looks like the live service:
// on Cloud Run, with the live feedback inbox, or with the mounted secrets.
// The test sign-in must never run where it could reach live secrets or the
// live inbox.
func refuseLive(getenv func(string) string, exists func(string) bool) error {
	switch {
	case getenv("K_SERVICE") != "":
		return errors.New("-dev-sign-in: refused on Cloud Run (K_SERVICE is set)")
	case getenv(feedback.InboxURLEnv) != "":
		return errors.New("-dev-sign-in: refused with " + feedback.InboxURLEnv + " set")
	case exists(feedback.DefaultSecretsPath):
		return errors.New(
			"-dev-sign-in: refused with the secrets at " + feedback.DefaultSecretsPath,
		)
	}

	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}
