package api_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fahrelop/en-micro/internal/api"
	"github.com/fahrelop/en-micro/internal/store"
)

// fakeIdP plays Google (OIDC token + JWKS) and GitHub (token + REST API).
type fakeIdP struct {
	t   *testing.T
	srv *httptest.Server
	key *rsa.PrivateKey
	mu  sync.Mutex
	// per sign-in, set by the test
	codes      map[string]string // code -> PKCE challenge it was issued for
	claims     map[string]any    // Google ID token claims
	signWith   *rsa.PrivateKey   // nil = the published key
	alg        string
	ghID       int64
	ghEmails   []map[string]any
	redirectOK string // expected redirect_uri prefix
}

func newIdP(t *testing.T) *fakeIdP {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	f := &fakeIdP{t: t, key: key, codes: map[string]string{}, alg: "RS256"}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /google/certs", func(w http.ResponseWriter, r *http.Request) {
		e := big64(int64(key.E))
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kid": "k1", "kty": "RSA", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": e}}})
	})
	token := func(w http.ResponseWriter, r *http.Request) (ok bool) {
		r.ParseForm()
		f.mu.Lock()
		challenge, known := f.codes[r.Form.Get("code")]
		delete(f.codes, r.Form.Get("code"))
		f.mu.Unlock()
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if !known || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge || r.Form.Get("client_secret") != "secret" ||
			!strings.HasPrefix(r.Form.Get("redirect_uri"), "https://lens.test/api/lens/v1/auth/") {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return false
		}
		return true
	}
	mux.HandleFunc("POST /google/token", func(w http.ResponseWriter, r *http.Request) {
		if token(w, r) {
			json.NewEncoder(w).Encode(map[string]string{"access_token": "ya29", "id_token": f.idToken()})
		}
	})
	mux.HandleFunc("POST /github/token", func(w http.ResponseWriter, r *http.Request) {
		if token(w, r) {
			json.NewEncoder(w).Encode(map[string]string{"access_token": "gho_test"})
		}
	})
	mux.HandleFunc("GET /github/api/user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gho_test" {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"id": f.ghID, "login": "hunter"})
	})
	mux.HandleFunc("GET /github/api/user/emails", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(f.ghEmails)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func big64(n int64) string {
	b := []byte{}
	for ; n > 0; n >>= 8 {
		b = append([]byte{byte(n)}, b...)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func (f *fakeIdP) idToken() string {
	h, _ := json.Marshal(map[string]string{"alg": f.alg, "kid": "k1", "typ": "JWT"})
	c, _ := json.Marshal(f.claims)
	in := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
	k := f.key
	if f.signWith != nil {
		k = f.signWith
	}
	sum := sha256.Sum256([]byte(in))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, sum[:])
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (f *fakeIdP) providers() map[string]*api.OAuthProvider {
	g := api.GoogleProvider("google-client", "secret")
	g.AuthURL, g.TokenURL, g.JWKSURL = f.srv.URL+"/google/auth", f.srv.URL+"/google/token", f.srv.URL+"/google/certs"
	gh := api.GitHubProvider("github-client", "secret")
	gh.AuthURL, gh.TokenURL, gh.APIURL = f.srv.URL+"/github/auth", f.srv.URL+"/github/token", f.srv.URL+"/github/api"
	return map[string]*api.OAuthProvider{"google": g, "github": gh}
}

type browser struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func (l *lensT) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: l.t, base: l.base, hc: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (b *browser) get(path string) *http.Response {
	b.t.Helper()
	resp, err := b.hc.Get(b.base + path)
	if err != nil {
		b.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

// signIn runs start → (the provider says yes) → callback and returns the
// final redirect. claims is applied to the Google ID token after the nonce.
func (b *browser) signIn(f *fakeIdP, provider, next string, claims map[string]any) *url.URL {
	b.t.Helper()
	resp := b.get("/api/lens/v1/auth/" + provider + "/start?next=" + url.QueryEscape(next))
	if resp.StatusCode != 302 {
		b.t.Fatalf("start: %d", resp.StatusCode)
	}
	auth, _ := url.Parse(resp.Header.Get("Location"))
	q := auth.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("redirect_uri") != "https://lens.test/api/lens/v1/auth/"+provider+"/callback" {
		b.t.Fatalf("authorize URL %s", auth)
	}
	code := fmt.Sprintf("code-%d", time.Now().UnixNano())
	f.mu.Lock()
	f.codes[code] = q.Get("code_challenge")
	if provider == "google" {
		f.claims = map[string]any{"iss": "https://accounts.google.com", "aud": "google-client", "sub": "g-1", "email": "victim@example.org",
			"email_verified": true, "nonce": q.Get("nonce"), "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}
		for k, v := range claims {
			f.claims[k] = v
		}
	}
	f.mu.Unlock()
	cb := b.get("/api/lens/v1/auth/" + provider + "/callback?code=" + code + "&state=" + url.QueryEscape(q.Get("state")))
	if cb.StatusCode != 303 {
		b.t.Fatalf("callback: %d", cb.StatusCode)
	}
	loc, _ := url.Parse(cb.Header.Get("Location"))
	return loc
}

func (b *browser) me() (map[string]any, int) {
	b.t.Helper()
	resp, err := b.hc.Get(b.base + "/api/lens/v1/auth/me")
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return out, resp.StatusCode
}

func userOf(me map[string]any) string {
	u, _ := me["user"].(map[string]any)
	if u == nil {
		return ""
	}
	return u["id"].(string)
}

func newOAuthLens(t *testing.T) (*lensT, *fakeIdP) {
	f := newIdP(t)
	l := newLens(t, func(s *api.Server) { s.LensURL = "https://lens.test"; s.OAuth = f.providers() })
	return l, f
}

func TestOAuthGoogleSignIn(t *testing.T) {
	l, f := newOAuthLens(t)
	var p struct{ Providers []string }
	l.client("").do("GET", "/api/lens/v1/auth/providers", nil, &p)
	if strings.Join(p.Providers, ",") != "google,github" {
		t.Fatalf("providers %v", p.Providers)
	}
	b := l.browser()
	if loc := b.signIn(f, "google", "/search?q=x", nil); loc.String() != "/search?q=x" {
		t.Fatalf("redirect %s", loc)
	}
	me, _ := b.me()
	if me["user"].(map[string]any)["email"] != "victim@example.org" || fmt.Sprint(me["login_methods"]) != "[google]" {
		t.Fatalf("me %v", me)
	}
	first := userOf(me)
	b2 := l.browser() // another device, same Google account
	b2.signIn(f, "google", "", nil)
	if me2, _ := b2.me(); userOf(me2) != first {
		t.Fatalf("second sign-in made another account: %s vs %s", userOf(me2), first)
	}
	// Open redirects are refused.
	for _, next := range []string{"//evil.example/x", "https://evil.example", "/\\evil.example"} {
		if loc := l.browser().signIn(f, "google", next, nil); loc.String() != "/account" {
			t.Errorf("next=%s redirected to %s", next, loc)
		}
	}
}

func TestOAuthRejects(t *testing.T) {
	l, f := newOAuthLens(t)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	for name, c := range map[string]struct {
		claims map[string]any
		setup  func()
		want   string
	}{
		"wrong audience":    {claims: map[string]any{"aud": "someone-else"}, want: "provider"},
		"expired":           {claims: map[string]any{"exp": time.Now().Add(-time.Hour).Unix()}, want: "provider"},
		"wrong nonce":       {claims: map[string]any{"nonce": "replayed"}, want: "provider"},
		"wrong issuer":      {claims: map[string]any{"iss": "https://evil.example"}, want: "provider"},
		"unverified email":  {claims: map[string]any{"email_verified": false}, want: "email"},
		"forged signature":  {setup: func() { f.signWith = other }, want: "provider"},
		"alg none":          {setup: func() { f.alg = "none" }, want: "provider"},
		"string true is ok": {claims: map[string]any{"email_verified": "true", "sub": "g-2", "email": "two@example.org"}, want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			f.signWith, f.alg = nil, "RS256"
			if c.setup != nil {
				c.setup()
			}
			b := l.browser()
			loc := b.signIn(f, "google", "/account", c.claims)
			got := loc.Query().Get("error")
			if loc.Path == "/account" {
				got = ""
			}
			if got != c.want {
				t.Fatalf("got %s (error=%q), want error=%q", loc, got, c.want)
			}
			if me, _ := b.me(); (userOf(me) != "") != (c.want == "") {
				t.Fatalf("signed in=%v after %s", userOf(me) != "", name)
			}
		})
	}
	f.signWith, f.alg = nil, "RS256"

	// State: another browser's state, a reused state, a cancelled consent.
	b := l.browser()
	resp := b.get("/api/lens/v1/auth/google/start")
	state := mustQuery(t, resp.Header.Get("Location"), "state")
	if loc := l.browser().get("/api/lens/v1/auth/google/callback?code=x&state=" + state).Header.Get("Location"); loc != "/login?error=state" {
		t.Fatalf("foreign browser: %s", loc)
	}
	// Login CSRF: a browser with its own sign-in in progress is sent to the
	// callback with an attacker's state. Its cookie does not match: refused.
	victim := l.browser()
	victim.get("/api/lens/v1/auth/google/start")
	attacker := l.browser()
	attackerState := mustQuery(t, attacker.get("/api/lens/v1/auth/google/start").Header.Get("Location"), "state")
	if loc := victim.get("/api/lens/v1/auth/google/callback?code=x&state=" + attackerState).Header.Get("Location"); loc != "/login?error=state" {
		t.Fatalf("attacker's state accepted in the victim's browser: %s", loc)
	}
	if loc := b.get("/api/lens/v1/auth/google/callback?code=x&state=" + state).Header.Get("Location"); loc != "/login?error=provider" {
		t.Fatalf("first use with an unknown code: %s", loc) // state consumed, code rejected by the provider
	}
	b.get("/api/lens/v1/auth/google/start") // a fresh cookie, but the old state is gone
	if loc := b.get("/api/lens/v1/auth/google/callback?code=x&state=" + state).Header.Get("Location"); loc != "/login?error=state" {
		t.Fatalf("reused state: %s", loc)
	}
	if loc := b.get("/api/lens/v1/auth/github/callback?error=access_denied&state=x").Header.Get("Location"); loc != "/login?error=cancelled" {
		t.Fatalf("cancelled: %s", loc)
	}
	if code := l.browser().get("/api/lens/v1/auth/facebook/start").StatusCode; code != 404 {
		t.Fatalf("unknown provider: %d", code)
	}
}

func mustQuery(t *testing.T, raw, key string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Query().Get(key) == "" {
		t.Fatalf("no %s in %q", key, raw)
	}
	return u.Query().Get(key)
}

// Someone registers the victim's address with a password before the victim
// arrives. When the victim signs in with Google, the account becomes theirs
// and the squatter's password, sessions and API key stop working.
func TestOAuthLinkingEndsSquatterAccess(t *testing.T) {
	l, f := newOAuthLens(t)
	squatter := l.client("")
	var me struct{ User store.LensUser }
	if code := squatter.do("POST", "/api/lens/v1/auth/signup", map[string]string{"email": "Victim@Example.org", "password": "squatter-password"}, &me); code != 201 {
		t.Fatalf("signup %d", code)
	}
	var k struct {
		APIKey string `json:"api_key"`
	}
	squatter.do("POST", "/api/lens/v1/auth/apikey", map[string]string{}, &k)

	victim := l.browser()
	victim.signIn(f, "google", "", nil)
	vm, _ := victim.me()
	if userOf(vm) != me.User.ID || fmt.Sprint(vm["login_methods"]) != "[google]" {
		t.Fatalf("victim account %v (squatter %s)", vm, me.User.ID)
	}
	if code := l.client("").do("POST", "/api/lens/v1/auth/login", map[string]string{"email": "victim@example.org", "password": "squatter-password"}, nil); code != 401 {
		t.Fatalf("squatter password still works: %d", code)
	}
	var sm map[string]any
	squatter.do("GET", "/api/lens/v1/auth/me", nil, &sm)
	if sm["user"] != nil {
		t.Fatalf("squatter session survived: %v", sm)
	}
	if code := l.client(k.APIKey).do("GET", search(`"x"`), nil, nil); code != 401 {
		t.Fatalf("squatter API key still works: %d", code)
	}

	// A second provider with the same, already verified email links without
	// wiping anything the owner made.
	resp, _ := victim.hc.Post(victim.base+"/api/lens/v1/auth/apikey", "application/json", strings.NewReader("{}"))
	var vk struct {
		APIKey string `json:"api_key"`
	}
	json.NewDecoder(resp.Body).Decode(&vk)
	resp.Body.Close()
	f.ghID = 4242
	f.ghEmails = []map[string]any{{"email": "1+hunter@users.noreply.github.com", "primary": false, "verified": true},
		{"email": "victim@example.org", "primary": true, "verified": true}}
	gh := l.browser()
	gh.signIn(f, "github", "", nil)
	gm, _ := gh.me()
	if userOf(gm) != me.User.ID || fmt.Sprint(gm["login_methods"]) != "[github google]" {
		t.Fatalf("github link %v", gm)
	}
	if code := l.client(vk.APIKey).do("GET", search(`"x"`), nil, nil); code != 200 {
		t.Fatalf("owner's key broken by linking GitHub: %d", code)
	}
	if again, _ := victim.me(); userOf(again) != me.User.ID {
		t.Fatalf("owner's Google session ended by linking GitHub")
	}
}

func TestOAuthGitHubNeedsVerifiedEmail(t *testing.T) {
	l, f := newOAuthLens(t)
	f.ghID = 7
	f.ghEmails = []map[string]any{{"email": "x@example.org", "primary": true, "verified": false},
		{"email": "7+x@users.noreply.github.com", "primary": false, "verified": true}}
	if loc := l.browser().signIn(f, "github", "", nil); loc.String() != "/login?error=email" {
		t.Fatalf("got %s", loc)
	}
	f.ghEmails = []map[string]any{{"email": "x@example.org", "primary": true, "verified": true}}
	if loc := l.browser().signIn(f, "github", "/docs", nil); loc.String() != "/docs" {
		t.Fatalf("got %s", loc)
	}
}

func TestOAuthDisabledAndSignupLimit(t *testing.T) {
	l, f := newOAuthLens(t)
	l.browser().signIn(f, "google", "", nil)
	if err := l.st.SetLensDisabled(t.Context(), "victim@example.org", true); err != nil {
		t.Fatal(err)
	}
	if loc := l.browser().signIn(f, "google", "", nil); loc.String() != "/login?error=disabled" {
		t.Fatalf("disabled: %s", loc)
	}
	l.st.SetLensDisabled(t.Context(), "victim@example.org", false)
	// 5 new accounts per IP per hour, counting the first one above.
	var last *url.URL
	for i := 2; i <= 6; i++ {
		last = l.browser().signIn(f, "google", "", map[string]any{"sub": fmt.Sprintf("g-%d", i), "email": fmt.Sprintf("u%d@example.org", i)})
	}
	if last.String() != "/login?error=limit" {
		t.Fatalf("6th new account: %s", last)
	}
	if loc := l.browser().signIn(f, "google", "", nil); loc.String() != "/account" {
		t.Fatalf("existing account blocked by the sign-up limit: %s", loc)
	}
}
