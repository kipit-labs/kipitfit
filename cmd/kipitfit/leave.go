package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/kipitid"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitfit/internal/usecase/users"
)

const leaveUsage = `usage: kipitfit leave-kipitid <email>

Takes kipitfit off kipitid and keeps everyone, with their workouts and friends.
<email> is the person who will be admin: they must have signed in here before.
Back up the database and stop kipitfit first, and keep the KIPITFIT_OIDC_*
settings until it's done. Nothing is asked of kipitid, which may be gone. Run
again, it gives a new link.`

const leftSteps = `kipitfit left kipitid. Next:

1. Remove KIPITFIT_OIDC_ISSUER, KIPITFIT_OIDC_CLIENT_ID, KIPITFIT_OIDC_CLIENT_SECRET
   and KIPITFIT_LOCAL_LOGIN from its settings, and restart it. Restarted with
   them, it connects to kipitid again.
2. As %s, open this link within 24 hours and choose a password:

   %s

3. On the People page, give everyone marked Pending their password link.
`

// leaveCmd runs `kipitfit leave-kipitid <email>`.
func leaveCmd(args []string) error {
	if len(args) != 1 || args[0] == "" || args[0][0] == '-' {
		fmt.Fprintln(os.Stderr, leaveUsage)
		return errors.New("expected an email")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	if _, err := os.Stat(cfg.DBPath()); err != nil { // opening it would make an empty one
		return fmt.Errorf("no kipitfit database: %w", err)
	}
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	return leaveKipitid(ctx, cfg, st, args[0], os.Stdout, slog.New(slog.NewTextHandler(os.Stderr, nil)))
}

// leaveKipitid takes the app on st off kipitid, email's account its admin, and writes the next steps to out. It never
// calls InitAuth, which connects an app that left again.
func leaveKipitid(ctx context.Context, cfg config.Config, st *sqlite.Store, email string, out io.Writer, log *slog.Logger) error {
	// Once left, for a new link, it goes by the kipitid left: the settings may name none anymore.
	left, err := st.LeftKipitid(ctx)
	if err != nil {
		return err
	}
	issuer := cmp.Or(left, cfg.OIDCIssuer)
	if issuer == "" {
		return errors.New("set the KIPITFIT_OIDC_* settings kipitfit runs with: they say which kipitid to leave")
	}
	if left == "" {
		if err := syncedWith(ctx, st, issuer); err != nil {
			return err
		}
	}
	opts := accountOptions(cfg, log)
	opts.Home, opts.Kipitid = homeProvider(issuer), kipitid.Kipitid{Links: st}
	link, err := accounts.New[domain.User](users.Repo{AccountRepository: st, Connected: true}, opts).LeaveKipitid(ctx, email)
	switch {
	case errors.Is(err, accounts.ErrNotFound):
		return fmt.Errorf("%s has no account here: the admin to be must have signed in to kipitfit before", email)
	case errors.Is(err, accounts.ErrBannedUser):
		return fmt.Errorf("%s is banned: name someone else", email)
	case err != nil:
		return err
	}
	_, err = fmt.Fprintf(out, leftSteps, email, link)
	return err
}

// syncedWith is an error unless st holds the people of the kipitid at issuer: leaving under another address would keep
// no one's identity, and hand the app over all the same.
func syncedWith(ctx context.Context, st *sqlite.Store, issuer string) error {
	people := st.People(issuer)
	cur, err := people.Cursor(ctx)
	if err != nil {
		return err
	}
	subjects, err := people.Subjects(ctx)
	if err != nil {
		return err
	}
	if cur.Epoch == "" || len(subjects) == 0 {
		return fmt.Errorf("this database holds no one of a kipitid at %s: nothing to leave", issuer)
	}
	return nil
}
