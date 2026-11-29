package domain

import "context"

// Mail is one plain-text email to one address.
type Mail struct {
	To, Subject, Text string
}

// Mailer sends email through the hoster's SMTP server; the app runs without one (no Mailer) and then sends none.
type Mailer interface {
	Send(ctx context.Context, m Mail) error
}
