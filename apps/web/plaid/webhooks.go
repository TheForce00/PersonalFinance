package plaid

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"fmt"
)

// WebhookVerificationKey returns the ES256 public key Plaid signs webhooks
// with for keyID, and when the key expired (unix seconds, or 0 while it's
// current).
func (c *Client) WebhookVerificationKey(ctx context.Context, keyID string) (ecdsa.PublicKey, int64, error) {
	body := struct {
		KeyID string `json:"key_id"`
	}{keyID}

	var res struct {
		Key struct {
			Alg       string `json:"alg"`
			Crv       string `json:"crv"`
			Kty       string `json:"kty"`
			X         string `json:"x"`
			Y         string `json:"y"`
			ExpiredAt *int64 `json:"expired_at"`
		} `json:"key"`
	}
	if err := c.post(ctx, "/webhook_verification_key/get", body, &res); err != nil {
		return ecdsa.PublicKey{}, 0, err
	}

	jwk := res.Key
	if jwk.Kty != "EC" || jwk.Crv != "P-256" || jwk.Alg != "ES256" {
		return ecdsa.PublicKey{}, 0, fmt.Errorf("plaid: webhook key %q is %s %s %s, want EC P-256 ES256", keyID, jwk.Kty, jwk.Crv, jwk.Alg)
	}
	x, errX := base64.RawURLEncoding.DecodeString(jwk.X)
	y, errY := base64.RawURLEncoding.DecodeString(jwk.Y)
	if errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
		return ecdsa.PublicKey{}, 0, fmt.Errorf("plaid: webhook key %q has invalid coordinates", keyID)
	}

	// ParseUncompressedPublicKey rejects points that aren't on the curve.
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
	if err != nil {
		return ecdsa.PublicKey{}, 0, fmt.Errorf("plaid: webhook key %q: %w", keyID, err)
	}

	var expiredAt int64
	if jwk.ExpiredAt != nil {
		expiredAt = *jwk.ExpiredAt
	}

	return *key, expiredAt, nil
}
