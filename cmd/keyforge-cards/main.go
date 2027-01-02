// Command keyforge-cards serves the keyforge.cards landing page and the
// amasser.keyforge.cards page from one Cloud Run service.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/feedback"

	"github.com/dmikalova/keyforge.cards/internal/server"
	"github.com/dmikalova/keyforge.cards/internal/tilecards"
)

const (
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 20 * time.Second
	defaultPort       = "8080"
)

func main() {
	if err := run(); err != nil {
		slog.Error("keyforge-cards stopped", "error", err)
		os.Exit(1)
	}
}

// devSignIn is set by devsignin.go, which only a build with the tag
// devsignin has. It returns the login client that the site trusts and the
// handler of /dev/sign-in, or nils when the flag is off.
var devSignIn func(*slog.Logger) (*client.Client, http.Handler, error)

func run() error {
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)

	var (
		auth    *client.Client
		devSign http.Handler
	)

	if devSignIn != nil {
		var err error
		if auth, devSign, err = devSignIn(log); err != nil {
			return err
		}
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// On Cloud Run the feedback form sends to the admin inbox. The Discord
	// webhook of the mounted secrets is the fallback. Without the secrets
	// file, as in local work, the form is off.
	webhook, err := feedback.ReadWebhook(feedback.DefaultSecretsPath)
	if err != nil {
		return err
	}

	// The Cards tile fans out cards of the pool of the gallery. The pool
	// loads in the background. Until it loads, the tile is the random tile
	// picture of the gallery. A local check reads a fixture pool instead.
	cards := tilecards.New(tilecards.URL(os.Getenv), nil, log)
	go cards.Run(ctx, tilecards.Interval)

	// Amasser error reports go to the feedback channel, without the inbox.
	reports := server.NewReports(feedback.NewDiscord(webhook), log)
	go reports.Run(ctx)

	srv := &http.Server{
		Addr: ":" + port,
		Handler: server.New(log).
			WithFeedback(server.Feedback(webhook, log, auth)).
			WithReports(reports).
			WithTileCards(cards).
			WithDevSignIn(devSign).
			Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	errs := make(chan error, 1)

	go func() {
		log.Info("listening", "port", port)

		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}

	return nil
}
