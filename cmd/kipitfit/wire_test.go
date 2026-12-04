package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/passkeys"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/security"
)

// Admins need a second factor for the admin pages: a server where none can be set up says so at start, as an error,
// and what to set. With local login off, the provider's second factor counts.
func TestNoSecondFactor(t *testing.T) {
	pk, err := passkeys.New("https://fit.example.com")
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := security.NewSecrets("key")
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		opts accounts.Options[domain.User]
		logs bool
	}{
		"neither":              {logs: true},
		"passkeys":             {opts: accounts.Options[domain.User]{Passkeys: pk}},
		"authenticator apps":   {opts: accounts.Options[domain.User]{Secrets: sealer}},
		"the provider's, only": {opts: accounts.Options[domain.User]{LocalOff: true}},
	} {
		var buf bytes.Buffer
		noSecondFactor(tt.opts, slog.New(slog.NewTextHandler(&buf, nil)))
		if logged := strings.Contains(buf.String(), "level=ERROR") && strings.Contains(buf.String(), "KIPITFIT_SECRET_KEY"); logged != tt.logs {
			t.Errorf("%s: logged %q", name, buf.String())
		}
	}
}
