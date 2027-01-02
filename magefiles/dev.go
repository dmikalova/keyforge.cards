//go:build mage

package main

import (
	"context"
	"os"

	"github.com/dmikalova/project-standards/dev"

	"github.com/dmikalova/keyforge.cards/internal/tilecards"
)

// Dev runs the site at http://localhost:8080 and builds and reloads it after
// each change in internal/ or cmd/. It needs no database and no secrets: the
// Cards tile reads the fixture pool, the feedback form is off, and
// http://localhost:8080/dev/sign-in?as=user|other|admin|roles&next=/account
// signs a test person in. The build has the tag devsignin, which the
// production build never has.
func Dev(ctx context.Context) error {
	fixture, err := servePool("internal/tilecards/testdata/tile-cards.json")
	if err != nil {
		return err
	}

	defer func() { _ = fixture.Close() }()

	if err := os.Setenv("GOFLAGS", "-tags=devsignin"); err != nil {
		return err
	}

	return dev.Run(ctx, dev.Options{
		Main: "./cmd/keyforge-cards",
		Args: []string{"-dev-sign-in"},
		Env:  []string{tilecards.URLEnv + "=" + fixture.URL},
	})
}
