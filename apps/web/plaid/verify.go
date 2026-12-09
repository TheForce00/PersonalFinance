package plaid

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.laravel.com/date"
)

// ErrInvalidWebhook means a webhook's Plaid-Verification header doesn't prove
// that Plaid sent its body. VerifyWebhook wraps it with the reason, for logs.
var ErrInvalidWebhook = errors.New("plaid: invalid webhook signature")

// webhookMaxAge is how far a webhook's issue time may be from now, either way.
const webhookMaxAge = 5 * time.Minute

type webhookClaims struct {
	jwt.RegisteredClaims
	RequestBodySHA256 string `json:"request_body_sha256"`
}

type webhookKey struct {
	key       *ecdsa.PublicKey
	expiredAt int64
}

// webhookKeys caches Plaid's webhook verification keys by key ID. It only
// holds keys Plaid returned, so it grows with Plaid's key rotations, not
// with the key IDs callers send.
type webhookKeys struct {
	mu   sync.RWMutex
	keys map[string]webhookKey
}

// VerifyWebhook checks that header, a webhook's Plaid-Verification JWT,
// was signed by Plaid (ES256) for exactly body within the last 5 minutes.
// It fetches the signing key from Plaid the first time it sees its key ID.
// Every failure wraps ErrInvalidWebhook; none of them carries the body.
func (c *Client) VerifyWebhook(ctx context.Context, header string, body []byte) error {
	if header == "" {
		return fmt.Errorf("%w: no Plaid-Verification header", ErrInvalidWebhook)
	}

	now := date.Now(ctx)
	var claims webhookClaims
	_, err := jwt.ParseWithClaims(header, &claims, func(token *jwt.Token) (any, error) {
		kid, _ := token.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("the token has no kid")
		}

		return c.webhookKey(ctx, kid, now)
	}, jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg()}), jwt.WithTimeFunc(func() time.Time { return now }))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidWebhook, err)
	}

	if claims.IssuedAt == nil {
		return fmt.Errorf("%w: the token has no iat", ErrInvalidWebhook)
	}
	if age := now.Sub(claims.IssuedAt.Time); age > webhookMaxAge || age < -webhookMaxAge {
		return fmt.Errorf("%w: the token was issued at %s, more than 5 minutes from now", ErrInvalidWebhook, claims.IssuedAt.UTC().Format(time.RFC3339))
	}

	sum := sha256.Sum256(body)
	if subtle.ConstantTimeCompare([]byte(claims.RequestBodySHA256), []byte(hex.EncodeToString(sum[:]))) != 1 {
		return fmt.Errorf("%w: the body doesn't match request_body_sha256", ErrInvalidWebhook)
	}

	return nil
}

// webhookKey returns the cached key for kid, fetching it from Plaid when it
// isn't cached yet. Two requests may fetch the same new key at once; both
// store the same answer.
func (c *Client) webhookKey(ctx context.Context, kid string, now time.Time) (*ecdsa.PublicKey, error) {
	c.webhookKeys.mu.RLock()
	cached, ok := c.webhookKeys.keys[kid]
	c.webhookKeys.mu.RUnlock()

	if !ok {
		key, expiredAt, err := c.WebhookVerificationKey(ctx, kid)
		if err != nil {
			return nil, err
		}
		cached = webhookKey{key: &key, expiredAt: expiredAt}

		c.webhookKeys.mu.Lock()
		if c.webhookKeys.keys == nil {
			c.webhookKeys.keys = make(map[string]webhookKey)
		}
		c.webhookKeys.keys[kid] = cached
		c.webhookKeys.mu.Unlock()
	}

	if cached.expiredAt != 0 && !now.Before(time.Unix(cached.expiredAt, 0)) {
		return nil, fmt.Errorf("key %q expired at %d", kid, cached.expiredAt)
	}

	return cached.key, nil
}
