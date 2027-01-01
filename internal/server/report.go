package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dmikalova/mklv-ui/feedback"
)

// The limits of an Amasser error report. The extension sends at most 20
// errors (keyforge-amasser src/report.ts).
const (
	reportMaxBytes  = 8 << 10
	reportMaxErrors = 20
	// reportWindow is the time in which one kind of error posts once. The
	// later reports of it add to its count, and the flush posts the count.
	reportWindow = time.Hour
	// reportMaxKinds caps the kinds that wait for a flush, so a flood of
	// made-up reports cannot grow the memory.
	reportMaxKinds    = 200
	reportDeckSamples = 5
	reportMaxMs       = 600_000
	reportMaxTries    = 99
)

var (
	reportVersion = regexp.MustCompile(`^\d{1,3}\.\d{1,3}\.\d{1,4}$`)
	reportAccount = regexp.MustCompile(`^account \d{1,2}$`)
	reportStep    = regexp.MustCompile(`^[a-z-]{1,20}$`)
	reportRoute   = regexp.MustCompile(`^[a-z0-9.-]{1,64}(/[A-Za-z0-9_.:-]{0,40}){0,12}$`)
	reportDeck    = regexp.MustCompile(
		`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`,
	)

	reportSites = map[string]string{"mv": "MV", "dok": "DoK", "tco": "TCO", "kfc": "KF Cards"}
	reportKinds = map[string]bool{
		"auth":       true,
		"rate-limit": true,
		"http":       true,
		"network":    true,
		"import":     true,
		"other":      true,
	}
	reportBrowsers = map[string]bool{"chrome": true, "firefox": true}

	errReport = errors.New("invalid report")
)

// amasserReport is the error report of one sync of the Amasser extension.
type amasserReport struct {
	Version string        `json:"version"`
	Browser string        `json:"browser"`
	Errors  []reportError `json:"errors"`
}

type reportError struct {
	Site    string `json:"site,omitempty"`
	Account string `json:"account,omitempty"`
	Step    string `json:"step,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Status  *int   `json:"status,omitempty"`
	Route   string `json:"route,omitempty"`
	Deck    string `json:"deck,omitempty"`
	// Ms is the time of the request with all its tries, and Tries the calls of it.
	Ms    *int `json:"ms,omitempty"`
	Tries *int `json:"tries,omitempty"`
}

// valid checks each field against its fixed form, so a report can carry
// nothing but what the extension builds.
func (r amasserReport) valid() bool {
	if !reportVersion.MatchString(r.Version) || !reportBrowsers[r.Browser] {
		return false
	}

	if len(r.Errors) == 0 || len(r.Errors) > reportMaxErrors {
		return false
	}

	for _, e := range r.Errors {
		if !e.valid() {
			return false
		}
	}

	return true
}

func (e reportError) valid() bool {
	checks := []bool{
		e.Site == "" || reportSites[e.Site] != "",
		e.Account == "" || reportAccount.MatchString(e.Account),
		e.Step == "" || reportStep.MatchString(e.Step),
		e.Kind == "" || reportKinds[e.Kind],
		e.Status == nil || (*e.Status >= 0 && *e.Status < 600),
		e.Route == "" || reportRoute.MatchString(e.Route),
		e.Deck == "" || reportDeck.MatchString(e.Deck),
		e.Ms == nil || (*e.Ms >= 0 && *e.Ms <= reportMaxMs),
		e.Tries == nil || (*e.Tries >= 1 && *e.Tries <= reportMaxTries),
	}
	for _, ok := range checks {
		if !ok {
			return false
		}
	}

	return true
}

// key groups the same error of the same version, without the account and
// the deck.
func (e reportError) key(version, browser string) string {
	status := ""
	if e.Status != nil {
		status = strconv.Itoa(*e.Status)
	}

	return strings.Join([]string{version, browser, e.Site, e.Step, e.Kind, status, e.Route}, "|")
}

func (e reportError) line() string {
	parts := []string{}
	if name := reportSites[e.Site]; name != "" {
		parts = append(parts, name)
	}

	for _, p := range []string{e.Account, e.Step, e.Kind} {
		if p != "" {
			parts = append(parts, p)
		}
	}

	if e.Status != nil {
		parts = append(parts, "HTTP "+strconv.Itoa(*e.Status))
	}

	if e.Route != "" {
		parts = append(parts, "`"+e.Route+"`")
	}

	if e.Tries != nil && *e.Tries > 1 {
		parts = append(parts, strconv.Itoa(*e.Tries)+" tries")
	}

	if e.Ms != nil {
		parts = append(parts, fmt.Sprintf("%.1f s", float64(*e.Ms)/1000))
	}

	return strings.Join(parts, " · ")
}

// reportKind is one kind of error in the current window.
type reportKind struct {
	line    string
	count   int
	posted  time.Time
	pending int
	decks   []string
}

// Reports takes the error reports of Amasser and posts them to Discord.
// One kind of error posts at once the first time in a window, and the later
// reports of it post as a count at the next flush.
type Reports struct {
	sender feedback.Sender
	log    *slog.Logger
	now    func() time.Time

	mu    sync.Mutex
	kinds map[string]*reportKind
}

// NewReports returns the handler of POST /api/report.
func NewReports(sender feedback.Sender, log *slog.Logger) *Reports {
	return &Reports{sender: sender, log: log, now: time.Now, kinds: map[string]*reportKind{}}
}

// Run posts the waiting counts once a window, until ctx ends.
func (s *Reports) Run(ctx context.Context) {
	t := time.NewTicker(reportWindow)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.flush(ctx)
		}
	}
}

func (s *Reports) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rep, err := decodeReport(w, r)
	if err != nil {
		http.Error(w, "invalid report", http.StatusBadRequest)

		return
	}

	if !s.sender.Enabled() {
		w.WriteHeader(http.StatusNoContent)

		return
	}

	if fresh := s.take(rep); len(fresh) > 0 {
		s.post(r.Context(), "Amasser error report", rep.Version+" · "+rep.Browser, fresh)
	}

	w.WriteHeader(http.StatusNoContent)
}

func decodeReport(w http.ResponseWriter, r *http.Request) (amasserReport, error) {
	var rep amasserReport

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, reportMaxBytes))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&rep); err != nil {
		return rep, fmt.Errorf("%w: %w", errReport, err)
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return rep, fmt.Errorf("%w: trailing data", errReport)
	}

	if !rep.valid() {
		return rep, errReport
	}

	return rep, nil
}

// take counts the errors of a report and returns the lines to post now:
// the kinds that did not post in this window.
func (s *Reports) take(rep amasserReport) []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()

	var fresh []string

	for _, e := range rep.Errors {
		key := e.key(rep.Version, rep.Browser)

		k, ok := s.kinds[key]
		if !ok {
			if len(s.kinds) >= reportMaxKinds {
				continue
			}

			k = &reportKind{line: rep.Version + " · " + rep.Browser + " · " + e.line()}
			s.kinds[key] = k
		}

		k.count++
		if e.Deck != "" && len(k.decks) < reportDeckSamples && !contains(k.decks, e.Deck) {
			k.decks = append(k.decks, e.Deck)
		}

		if now.Sub(k.posted) >= reportWindow {
			k.posted = now
			fresh = append(fresh, withDecks(e.line(), deckOf(e)))

			continue
		}

		k.pending++
	}

	return fresh
}

// flush posts the counts that waited, and forgets the kinds of old windows.
func (s *Reports) flush(ctx context.Context) {
	s.mu.Lock()

	now := s.now()

	var lines []string

	for key, k := range s.kinds {
		if k.pending > 0 {
			lines = append(lines, fmt.Sprintf("%s ×%d", withDecks(k.line, k.decks), k.pending))
			k.pending = 0
			k.posted = now
			k.decks = nil

			continue
		}

		if now.Sub(k.posted) >= reportWindow {
			delete(s.kinds, key)
		}
	}

	s.mu.Unlock()

	if len(lines) > 0 {
		sort.Strings(lines)
		s.post(ctx, "Amasser error reports of the last hour", "", lines)
	}
}

func (s *Reports) post(ctx context.Context, title, head string, lines []string) {
	body := strings.Join(lines, "\n")
	if head != "" {
		body = head + "\n" + body
	}

	err := s.sender.Send(
		ctx,
		feedback.Message{Title: title, Body: body, Site: "amasser.keyforge.cards"},
	)
	if err != nil {
		s.log.Warn("amasser report: post", "err", err)
	}
}

func withDecks(line string, decks []string) string {
	if len(decks) == 0 {
		return line
	}

	return line + " · decks " + strings.Join(decks, ", ")
}

func deckOf(e reportError) []string {
	if e.Deck == "" {
		return nil
	}

	return []string{e.Deck}
}

func contains(list []string, v string) bool {
	return slices.Contains(list, v)
}
