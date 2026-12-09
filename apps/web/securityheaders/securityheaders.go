// Package securityheaders sets the browser security headers from the spec's
// security baseline: a nonce-based Content-Security-Policy that allows Plaid
// Link, Referrer-Policy, Permissions-Policy, X-Frame-Options and, when the
// app is served over HTTPS, Strict-Transport-Security.
package securityheaders

import (
	"crypto/rand"
	"net/url"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/vite"
	"go.laravel.com/web"
)

// Middleware adds the security headers to every response. It runs as global
// middleware so error pages (including CSRF failures) carry them too.
type Middleware struct{}

func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	cfg := config.From(r)

	// The nonce lets the script tags that vite and viteReactRefresh write,
	// and Inertia's injected styles, run under the policy.
	nonce := rand.Text()

	var devServer string
	if cfg.App.Env == config.Local {
		if hot, ok := vite.From(r).HotURL(); ok {
			devServer = hot
		}
	}

	res := next(r.WithContext(vite.WithCSPNonce(r.Context(), nonce)))

	res.Header.Set("Content-Security-Policy", ContentSecurityPolicy(nonce, devServer))
	res.Header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	res.Header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	res.Header.Set("X-Frame-Options", "DENY")
	res.Header.Set("X-Content-Type-Options", "nosniff")
	if strings.HasPrefix(cfg.App.URL, "https://") {
		res.Header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}

	return res
}

// ContentSecurityPolicy returns the policy for a response whose script and
// style tags carry nonce. Plaid Link needs its script and iframe from
// cdn.plaid.com and talks to *.plaid.com.
//
// devServer is the Vite development server's URL (from public/hot), or ""
// outside local development. When set, the policy also allows that origin
// and its HMR websocket, inline styles (Vite injects the CSS it serves as
// <style> tags) and blob: workers.
func ContentSecurityPolicy(nonce, devServer string) string {
	script := []string{"'self'", "'nonce-" + nonce + "'", "https://cdn.plaid.com"}
	style := []string{"'self'", "'nonce-" + nonce + "'"}
	connect := []string{"'self'", "https://*.plaid.com"}
	img := []string{"'self'", "data:"}
	font := []string{"'self'"}
	var worker []string

	if origin, socket, ok := devOrigins(devServer); ok {
		script = append(script, origin)
		// A nonce in style-src makes browsers ignore 'unsafe-inline', so the
		// dev policy drops the nonce for styles.
		style = []string{"'self'", "'unsafe-inline'", origin}
		connect = append(connect, origin, socket)
		img = append(img, origin)
		font = append(font, origin)
		// Vite's client starts a blob: worker to wait for a restarted server.
		worker = []string{"'self'", "blob:"}
	}

	directives := []string{
		"default-src 'self'",
		"script-src " + strings.Join(script, " "),
		"style-src " + strings.Join(style, " "),
		"img-src " + strings.Join(img, " "),
		"font-src " + strings.Join(font, " "),
		"connect-src " + strings.Join(connect, " "),
		"frame-src https://cdn.plaid.com",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}
	if worker != nil {
		directives = append(directives, "worker-src "+strings.Join(worker, " "))
	}

	return strings.Join(directives, "; ")
}

// devOrigins returns the dev server's origin and its websocket origin.
func devOrigins(devServer string) (origin, socket string, ok bool) {
	u, err := url.Parse(devServer)
	if devServer == "" || err != nil || u.Host == "" {
		return "", "", false
	}

	scheme := "ws"
	if u.Scheme == "https" {
		scheme = "wss"
	}

	return u.Scheme + "://" + u.Host, scheme + "://" + u.Host, true
}
