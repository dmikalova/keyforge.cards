//go:build devsignin

package main

import (
	"testing"

	"github.com/dmikalova/mklv-ui/feedback"
)

// Run with: go test -tags devsignin ./cmd/...
func TestRefuseLive(t *testing.T) {
	none := func(string) bool { return false }
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	if err := refuseLive(env(nil), none); err != nil {
		t.Errorf("a local run: %v", err)
	}

	for name, c := range map[string]struct {
		env    map[string]string
		exists func(string) bool
	}{
		"Cloud Run":   {map[string]string{"K_SERVICE": "keyforge-cards"}, none},
		"live inbox":  {map[string]string{feedback.InboxURLEnv: "https://inbox.example"}, none},
		"live secret": {nil, func(p string) bool { return p == feedback.DefaultSecretsPath }},
	} {
		if err := refuseLive(env(c.env), c.exists); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
}
