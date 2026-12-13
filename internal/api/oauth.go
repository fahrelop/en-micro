package api

// Sign-in with Google (OpenID Connect) and GitHub (OAuth) for en-micro lens.
//
//	GET /api/lens/v1/auth/{provider}/start?next=/account   → 302 to the provider
//	GET /api/lens/v1/auth/{provider}/callback?code&state    → session cookie, 303 to next
//
// The browser is bound to its own attempt by a random state that is both in
// the redirect and in a short-lived cookie, kept server-side with the PKCE
// verifier and the OIDC nonce, and usable once. Google's ID token is checked
// against Google's published keys (signature, issuer, audience, expiry, nonce,
// email_verified); for GitHub only an email GitHub marks verified is used.

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fahrelop/en-micro/internal/store"
)

// OAuthProvider is one sign-in provider. Endpoints are fields so tests can
// point them at fakes.
type OAuthProvider struct {
	Name         string // google | github
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	Scope        string
	JWKSURL      string   // google: ID token signing keys
	Issuers      []string // google: accepted "iss"
	APIURL       string   // github: REST API base
	HTTP         *http.Client

	keysMu    sync.Mutex
	keys      map[string]*rsa.PublicKey
	keysAt    time.Time
	keysTried time.Time
}

// GoogleProvider configures Google sign-in (OpenID Connect).
func GoogleProvider(clientID, secret string) *OAuthProvider {
	return &OAuthProvider{Name: "google", ClientID: clientID, ClientSecret: secret,
		AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token",
		JWKSURL: "https://www.googleapis.com/oauth2/v3/certs", Issuers: []string{"https://accounts.google.com", "accounts.google.com"},
		Scope: "openid email"}
}

// GitHubProvider configures GitHub sign-in (OAuth app).
func GitHubProvider(clientID, secret string) *OAuthProvider {
	return &OAuthProvider{Name: "github", ClientID: clientID, ClientSecret: secret,
		AuthURL: "https://github.com/login/oauth/authorize", TokenURL: "https://github.com/login/oauth/access_token",
		APIURL: "https://api.github.com", Scope: "read:user user:email"}
}

func (p *OAuthProvider) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// ---------- pending sign-ins ----------

type pendingLogin struct {
	provider, verifier, nonce, next string
	expires                         time.Time
}

type pendingLogins struct {
	mu sync.Mutex
	m  map[string]pendingLogin
}

const (
	oauthCookie     = "lens_oauth"
	oauthPendingTTL = 10 * time.Minute
	oauthMaxPending = 50000
)

func (p *pendingLogins) put(state string, v pendingLogin) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m == nil {
		p.m = map[string]pendingLogin{}
	}
	now := time.Now()
	if len(p.m) >= oauthMaxPending/2 {
		for k, x := range p.m {
			if now.After(x.expires) {
				delete(p.m, k)
			}
		}
	}
	if len(p.m) >= oauthMaxPending {
		return false
	}
	p.m[state] = v
	return true
}

// take returns and forgets a pending sign-in: a state works once.
func (p *pendingLogins) take(state string) (pendingLogin, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.m[state]
	delete(p.m, state)
	if !ok || time.Now().After(v.expires) {
		return pendingLogin{}, false
	}
	return v, true
}

func randomURLToken(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// safeNext keeps redirects on this site: a path, never "//host" or a URL.
func safeNext(next string) string {
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") || strings.ContainsAny(next, "\r\n") {
		return "/account"
	}
	return next
}

func (s *Server) oauthProvider(name string) *OAuthProvider {
	if s.LensURL == "" {
		return nil
	}
	return s.OAuth[name]
}

func (s *Server) oauthCallbackURL(p *OAuthProvider) string {
	return strings.TrimSuffix(s.LensURL, "/") + "/api/lens/v1/auth/" + p.Name + "/callback"
}

// lensProviders lists the providers that are configured, for the login page.
func (s *Server) lensProviders(w http.ResponseWriter, r *http.Request) {
	out := []string{}
	for _, name := range []string{"google", "github"} {
		if s.oauthProvider(name) != nil {
			out = append(out, name)
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, 200, map[string]any{"providers": out})
}

func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	p := s.oauthProvider(r.PathValue("provider"))
	if p == nil {
		writeErr(w, 404, "not_found", "this sign-in method is not available")
		return
	}
	state, verifier, nonce := randomURLToken(32), randomURLToken(48), randomURLToken(24)
	if !s.lensSt.pending.put(state, pendingLogin{provider: p.Name, verifier: verifier, nonce: nonce,
		next: safeNext(r.URL.Query().Get("next")), expires: time.Now().Add(oauthPendingTTL)}) {
		writeErr(w, 503, "unavailable", "too many sign-ins in progress; try again in a minute")
		return
	}
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {p.ClientID},
		"redirect_uri":          {s.oauthCallbackURL(p)},
		"response_type":         {"code"},
		"scope":                 {p.Scope},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	if p.Name == "google" {
		q.Set("nonce", nonce)
		q.Set("prompt", "select_account")
	}
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: state, Path: "/api/lens/v1/auth/", HttpOnly: true,
		Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode, MaxAge: int(oauthPendingTTL.Seconds())})
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, p.AuthURL+"?"+q.Encode(), http.StatusFound)
}

// oauthFail sends the browser back to the login page with a short reason code.
func (s *Server) oauthFail(w http.ResponseWriter, r *http.Request, code string, err error) {
	if err != nil {
		s.Log.Warn("lens sign-in failed", "provider", r.PathValue("provider"), "reason", code, "err", err)
	}
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/api/lens/v1/auth/", MaxAge: -1})
	http.Redirect(w, r, "/login?error="+url.QueryEscape(code), http.StatusSeeOther)
}

func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	p := s.oauthProvider(r.PathValue("provider"))
	if p == nil {
		writeErr(w, 404, "not_found", "this sign-in method is not available")
		return
	}
	q := r.URL.Query()
	if q.Get("error") != "" {
		s.oauthFail(w, r, "cancelled", nil) // the user declined at the provider
		return
	}
	state := q.Get("state")
	c, err := r.Cookie(oauthCookie)
	if state == "" || err != nil || !subtleEq(c.Value, state) {
		s.oauthFail(w, r, "state", errors.New("state missing or not this browser's"))
		return
	}
	pend, ok := s.lensSt.pending.take(state)
	if !ok || pend.provider != p.Name {
		s.oauthFail(w, r, "state", errors.New("unknown, used or expired state"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	subject, email, err := s.oauthIdentity(ctx, p, q.Get("code"), pend)
	if err != nil {
		code := "provider"
		if errors.Is(err, errNoVerifiedEmail) {
			code = "email"
		}
		s.oauthFail(w, r, code, err)
		return
	}
	st := s.lens()
	ip := "ip:" + s.clientIP(r)
	blocked, _ := st.signups.blocked(ip) // existing accounts may still sign in
	login, err := s.Store.LensOAuthLogin(ctx, p.Name, subject, email, lensSessionTTL, !blocked)
	switch {
	case errors.Is(err, store.ErrAccountDisabled):
		s.oauthFail(w, r, "disabled", nil)
		return
	case errors.Is(err, store.ErrSignupLimited):
		s.oauthFail(w, r, "limit", nil)
		return
	case err != nil:
		s.oauthFail(w, r, "server", err)
		return
	}
	if login.Created {
		st.signups.fail(ip)
	}
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/api/lens/v1/auth/", MaxAge: -1})
	s.lensCookieSet(w, login.Token, lensSessionTTL)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, pend.next, http.StatusSeeOther)
}

var errNoVerifiedEmail = errors.New("the account has no verified email address")

// oauthIdentity exchanges the code and returns the provider's stable user id
// and a verified email address.
func (s *Server) oauthIdentity(ctx context.Context, p *OAuthProvider, code string, pend pendingLogin) (string, string, error) {
	if code == "" {
		return "", "", errors.New("no code")
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {s.oauthCallbackURL(p)},
		"client_id":     {p.ClientID},
		"client_secret": {p.ClientSecret},
		"code_verifier": {pend.verifier},
	}
	req, _ := http.NewRequestWithContext(ctx, "POST", p.TokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var tok struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
		Error       string `json:"error"`
	}
	if err := p.do(req, &tok); err != nil {
		return "", "", fmt.Errorf("token exchange: %w", err)
	}
	if tok.Error != "" {
		return "", "", fmt.Errorf("token exchange: %s", tok.Error)
	}
	switch p.Name {
	case "google":
		return p.verifyIDToken(ctx, tok.IDToken, pend.nonce)
	case "github":
		return p.githubIdentity(ctx, tok.AccessToken)
	}
	return "", "", errors.New("unknown provider")
}

func (p *OAuthProvider) do(req *http.Request, out any) error {
	resp, err := p.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s %s: %d", req.Method, req.URL.Path, resp.StatusCode)
	}
	return json.Unmarshal(body, out)
}

// ---------- GitHub ----------

func (p *OAuthProvider) githubIdentity(ctx context.Context, token string) (string, string, error) {
	if token == "" {
		return "", "", errors.New("no access token")
	}
	get := func(path string, out any) error {
		req, _ := http.NewRequestWithContext(ctx, "GET", strings.TrimSuffix(p.APIURL, "/")+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		return p.do(req, out)
	}
	var user struct {
		ID int64 `json:"id"`
	}
	if err := get("/user", &user); err != nil {
		return "", "", err
	}
	if user.ID == 0 {
		return "", "", errors.New("github user without id")
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := get("/user/emails", &emails); err != nil {
		return "", "", err
	}
	email := ""
	for _, e := range emails { // the primary address if verified, else any verified one
		if e.Verified && (e.Primary || email == "") && !strings.HasSuffix(strings.ToLower(e.Email), "@users.noreply.github.com") {
			email = e.Email
			if e.Primary {
				break
			}
		}
	}
	if email == "" {
		return "", "", errNoVerifiedEmail
	}
	return strconv.FormatInt(user.ID, 10), email, nil
}

// ---------- Google ID token ----------

func (p *OAuthProvider) verifyIDToken(ctx context.Context, raw, nonce string) (string, string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return "", "", errors.New("malformed id_token")
	}
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodeSegment(parts[0], &head); err != nil {
		return "", "", err
	}
	if head.Alg != "RS256" {
		return "", "", fmt.Errorf("id_token alg %q", head.Alg)
	}
	key, err := p.signingKey(ctx, head.Kid)
	if err != nil {
		return "", "", err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", "", errors.New("malformed id_token signature")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return "", "", errors.New("id_token signature invalid")
	}
	var c struct {
		Iss           string          `json:"iss"`
		Aud           json.RawMessage `json:"aud"`
		Exp           int64           `json:"exp"`
		Iat           int64           `json:"iat"`
		Nonce         string          `json:"nonce"`
		Sub           string          `json:"sub"`
		Email         string          `json:"email"`
		EmailVerified any             `json:"email_verified"`
	}
	if err := decodeSegment(parts[1], &c); err != nil {
		return "", "", err
	}
	now := time.Now().Unix()
	issOK := false
	for _, i := range p.Issuers {
		issOK = issOK || c.Iss == i
	}
	var aud []string
	if json.Unmarshal(c.Aud, &aud) != nil {
		var one string
		json.Unmarshal(c.Aud, &one)
		aud = []string{one}
	}
	audOK := false
	for _, a := range aud {
		audOK = audOK || a == p.ClientID
	}
	switch {
	case !issOK:
		return "", "", fmt.Errorf("id_token issuer %q", c.Iss)
	case !audOK:
		return "", "", errors.New("id_token audience is not this client")
	case c.Exp < now-60:
		return "", "", errors.New("id_token expired")
	case c.Iat > now+300:
		return "", "", errors.New("id_token issued in the future")
	case !subtleEq(c.Nonce, nonce):
		return "", "", errors.New("id_token nonce mismatch")
	case c.Sub == "":
		return "", "", errors.New("id_token without subject")
	}
	if v, _ := c.EmailVerified.(bool); (!v && c.EmailVerified != "true") || c.Email == "" {
		return "", "", errNoVerifiedEmail
	}
	return c.Sub, c.Email, nil
}

func decodeSegment(seg string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return errors.New("malformed id_token segment")
	}
	return json.Unmarshal(b, v)
}

// signingKey returns Google's key for kid, refreshing the key set every 6 h,
// or at most once a minute when an unknown kid appears (key rotation).
func (p *OAuthProvider) signingKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	p.keysMu.Lock()
	defer p.keysMu.Unlock()
	if k, ok := p.keys[kid]; ok && time.Since(p.keysAt) < 6*time.Hour {
		return k, nil
	}
	if time.Since(p.keysTried) > time.Minute || p.keys == nil {
		p.keysTried = time.Now()
		req, _ := http.NewRequestWithContext(ctx, "GET", p.JWKSURL, nil)
		var set struct {
			Keys []struct {
				Kid, Kty, Alg, N, E string
			} `json:"keys"`
		}
		if err := p.do(req, &set); err != nil {
			return nil, fmt.Errorf("signing keys: %w", err)
		}
		keys := map[string]*rsa.PublicKey{}
		for _, k := range set.Keys {
			if k.Kty != "RSA" {
				continue
			}
			n, err1 := base64.RawURLEncoding.DecodeString(k.N)
			e, err2 := base64.RawURLEncoding.DecodeString(k.E)
			if err1 != nil || err2 != nil || len(e) > 4 {
				continue
			}
			keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		}
		p.keys, p.keysAt = keys, time.Now()
	}
	if k, ok := p.keys[kid]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("id_token signed with unknown key %q", kid)
}
