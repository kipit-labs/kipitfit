package domain

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"time"
)

// PushKind is what a push notification is about; each can be turned off on the account.
type PushKind string

const (
	PushRest    PushKind = "rest"
	PushKudos   PushKind = "kudos"
	PushComment PushKind = "comment"
	PushFriend  PushKind = "friend"
)

var PushKinds = []PushKind{PushRest, PushKudos, PushComment, PushFriend}

var (
	ErrPushEndpoint = Coded(ErrInvalid, "push_endpoint_invalid", "not a browser push subscription: an unknown push service or broken keys")
	ErrPushKind     = Coded(ErrInvalid, "push_kind_invalid", "a notification kind the app doesn't know")
	// ErrPushGone is a sender's answer for a subscription the browser dropped: it is deleted.
	ErrPushGone = errors.New("push subscription gone")
)

// PushSubscription is one browser that receives a user's pushes.
type PushSubscription struct {
	ID        string    `json:"-"`
	UserID    string    `json:"-"`
	Name      string    `json:"name"`
	Endpoint  string    `json:"endpoint"`
	P256dh    string    `json:"-"`
	Auth      string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
}

// PushMessage is what a notification shows. Tag folds notifications of one thing into one.
type PushMessage struct {
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
}

// VAPID is the server's key pair push services know it by, base64url; the public key is the browser's
// applicationServerKey.
type VAPID struct {
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey"`
}

// Push services browsers subscribe with; anything else is refused, so a subscription can't make the server call
// arbitrary URLs.
var pushHosts = []string{
	"fcm.googleapis.com",                // Chrome, Brave, Opera, Samsung
	"jmt17.google.com",                  // Chromium builds
	"updates.push.services.mozilla.com", // Firefox
	".push.apple.com",                   // Safari
	".notify.windows.com",               // Edge
}

// ValidPushEndpoint tells whether a browser's endpoint is a known push service.
func ValidPushEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range pushHosts {
		if host == h || strings.HasPrefix(h, ".") && strings.HasSuffix(host, h) {
			return true
		}
	}
	return false
}

// PushRepository keeps the browsers users get pushes on. SavePushSubscription replaces the one with the same
// endpoint: a phone signed into another account moves with it.
type PushRepository interface {
	ListPushSubscriptions(ctx context.Context, userID string) ([]PushSubscription, error)
	SavePushSubscription(ctx context.Context, s PushSubscription) (PushSubscription, error)
	DeletePushSubscription(ctx context.Context, userID, endpoint string) error
	// DeletePushEndpoint removes a subscription whoever it belongs to: the push service said it's gone.
	DeletePushEndpoint(ctx context.Context, endpoint string) error
}

// SettingRepository keeps the server's own values, such as its VAPID keys.
type SettingRepository interface {
	// Setting is "" for a key never set.
	Setting(ctx context.Context, key string) (string, error)
	SetSetting(ctx context.Context, key, value string) error
}

// PushSender delivers Web Push messages; subject is who push services may contact (a mailto: or https: URL).
type PushSender interface {
	NewVAPID() (VAPID, error)
	// Send returns ErrPushGone when the browser dropped the subscription.
	Send(ctx context.Context, v VAPID, subject string, s PushSubscription, m PushMessage) error
}

// ValidPushKeys tells whether a browser's keys can be encrypted to (RFC 8291): an uncompressed point on P-256 and a
// 16-byte secret, base64url. A broken pair would fail every push.
func ValidPushKeys(p256dh, auth string) bool {
	k, err1 := base64.RawURLEncoding.DecodeString(strings.TrimRight(p256dh, "="))
	a, err2 := base64.RawURLEncoding.DecodeString(strings.TrimRight(auth, "="))
	if err1 != nil || err2 != nil || len(k) != 65 || len(a) != 16 {
		return false
	}
	_, err := ecdh.P256().NewPublicKey(k)
	return err == nil
}
