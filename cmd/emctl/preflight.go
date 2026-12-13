package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"debug/elf"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/fahrelop/en-micro/internal/blob"
	"github.com/fahrelop/en-micro/internal/fleet"
	"github.com/fahrelop/en-micro/internal/fleet/do"
	"github.com/fahrelop/en-micro/internal/store"
)

// preflight checks a controller host before going live. Run it on the
// controller VM with the controller's environment loaded, e.g.
//
//	set -a; . /etc/en-micro/controller.env; set +a; emctl preflight
//
// Every line is PASS, WARN or FAIL; any FAIL exits 1. A live test must not
// start until it is all PASS/WARN (see docs/launch-test.md).
func preflight(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("preflight", flag.ExitOnError)
	skipDO := fs.Bool("skip-do", false, "skip DigitalOcean checks")
	skipURL := fs.Bool("skip-url", false, "skip the public URL check (before DNS/HTTPS is set up)")
	fs.Parse(args)

	p := &checker{}
	env := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}

	// --- configuration ---
	p.check("config: EM_DATABASE_URL set", os.Getenv("EM_DATABASE_URL") != "", "required")
	key := os.Getenv("EM_SECRET_KEY")
	p.check("config: EM_SECRET_KEY set (≥32 chars)", len(key) >= 32, "encrypts the stored DO token; generate with: openssl rand -hex 32")
	pw := os.Getenv("EM_ADMIN_PASSWORD")
	if pw != "" {
		p.check("config: EM_ADMIN_PASSWORD ≥ 12 chars", len(pw) >= 12, "the controller refuses to start otherwise")
	}
	if k := os.Getenv("EM_ADMIN_API_KEY"); k != "" {
		p.check("config: EM_ADMIN_API_KEY ≥ 32 chars", len(k) >= 32, "long random key; it bypasses login")
	}
	pub := os.Getenv("EM_PUBLIC_URL")
	p.check("config: EM_PUBLIC_URL is https", strings.HasPrefix(pub, "https://"), "agents download the binary and their token travels over this URL")
	p.warn("config: EM_SECURE_COOKIE not disabled", os.Getenv("EM_SECURE_COOKIE") != "0", "only disable for local http dev")
	p.warn("config: EM_TRUST_PROXY=1 behind Caddy/ALB", os.Getenv("EM_TRUST_PROXY") == "1", "without it agent IPs and login rate limits see the proxy address")
	if days := os.Getenv("EM_RESULTS_RETENTION_DAYS"); days == "0" {
		p.warn("config: results retention enabled", false, "EM_RESULTS_RETENTION_DAYS=0 keeps every result row; disk will fill")
	}

	// --- database ---
	var st *store.Store
	if url := os.Getenv("EM_DATABASE_URL"); url != "" {
		dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		s, err := store.Open(dctx, url)
		cancel()
		if p.check("db: connect + migrations", err == nil, errStr(err)) {
			st = s
			defer st.Close()
			var dbNow time.Time
			var ver int
			err := st.Pool.QueryRow(ctx, `SELECT now(), current_setting('server_version_num')::int`).Scan(&dbNow, &ver)
			if p.check("db: query", err == nil, errStr(err)) {
				skew := time.Since(dbNow).Abs()
				p.check("clock: skew vs database < 2s", skew < 2*time.Second, fmt.Sprintf("skew %s (lease expiry uses DB time; fix NTP)", skew.Round(time.Millisecond)))
				p.warn("db: PostgreSQL ≥ 14", ver >= 140000, fmt.Sprint("server_version_num ", ver))
			}
			var maxConn int
			if st.Pool.QueryRow(ctx, `SELECT current_setting('max_connections')::int`).Scan(&maxConn) == nil {
				p.warn("db: max_connections ≥ 100", maxConn >= 100, fmt.Sprint(maxConn))
			}
		}
	}

	// --- object storage ---
	bctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	bs, err := blob.FromEnv(bctx)
	if p.check("s3: client", err == nil, errStr(err)) {
		k := fmt.Sprintf("internet-map/staging/preflight/%d.txt", time.Now().UnixNano())
		data := []byte("en-micro preflight " + time.Now().UTC().Format(time.RFC3339))
		err := bs.PutBytes(bctx, k, data, "text/plain")
		if p.check("s3: write "+bs.Bucket()+"/"+k, err == nil, errStr(err)) {
			rc, err := bs.Get(bctx, k)
			var got []byte
			if err == nil {
				got, err = io.ReadAll(rc)
				rc.Close()
			}
			p.check("s3: read back identical", err == nil && bytes.Equal(got, data), errStr(err))
			_, _, err = bs.List(bctx, blob.DatasetPrefix, "", 1)
			p.check("s3: list datasets prefix", err == nil, errStr(err))
			err = blob.Delete(bctx, bs, k)
			p.warn("s3: delete probe object", err == nil, errStr(err)+" (harmless; remove internet-map/staging/preflight/ manually)")
		}
	}

	// --- disk ---
	dataDir := env("EM_DATA_DIR", "./data")
	os.MkdirAll(dataDir, 0o755)
	var sfs syscall.Statfs_t
	if err := syscall.Statfs(dataDir, &sfs); p.check("disk: statfs "+dataDir, err == nil, errStr(err)) {
		free := float64(sfs.Bavail) * float64(sfs.Bsize) / 1e9
		p.check("disk: ≥ 20 GB free in EM_DATA_DIR", free >= 20, fmt.Sprintf("%.1f GB free (imports stage whole files here)", free))
	}
	f, err := os.CreateTemp(dataDir, "preflight-*")
	if p.check("disk: EM_DATA_DIR writable", err == nil, errStr(err)) {
		f.Close()
		os.Remove(f.Name())
	}

	// --- agent binary ---
	bin := env("EM_AGENT_BINARY", "./bin/em-agent")
	if ef, err := elf.Open(bin); p.check("agent: binary "+bin+" is an ELF file", err == nil, errStr(err)) {
		p.check("agent: binary is linux/amd64", ef.Machine == elf.EM_X86_64, ef.Machine.String()+" (build with GOOS=linux GOARCH=amd64)")
		ef.Close()
		sha := fleet.AgentBinarySHA(bin)()
		p.check("agent: binary checksum", len(sha) == 64, sha)
	}

	// --- public URL ---
	if !*skipURL && strings.HasPrefix(pub, "https://") {
		hc := &http.Client{Timeout: 15 * time.Second}
		resp, err := hc.Get(strings.TrimSuffix(pub, "/") + "/api/v1/health")
		if p.check("url: GET "+pub+"/api/v1/health over verified HTTPS", err == nil, errStr(err)) {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			p.check("url: health status ok", resp.StatusCode == 200 && bytes.Contains(body, []byte(`"status":"ok"`)), fmt.Sprintf("%d %s", resp.StatusCode, bytes.TrimSpace(body)))
			if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
				left := time.Until(resp.TLS.PeerCertificates[0].NotAfter)
				p.check("url: certificate valid ≥ 14 days", left > 14*24*time.Hour, fmt.Sprintf("expires in %s", left.Round(time.Hour)))
				p.warn("url: TLS ≥ 1.2", resp.TLS.Version >= tls.VersionTLS12, tls.VersionName(resp.TLS.Version))
			}
			if d, err := http.ParseTime(resp.Header.Get("Date")); err == nil {
				p.warn("clock: skew vs public URL < 5s", time.Since(d).Abs() < 5*time.Second, time.Since(d).Round(time.Second).String())
			}
		}
		// The agent endpoint must be reachable from the internet with a token.
		resp, err = hc.Post(strings.TrimSuffix(pub, "/")+"/agent/v1/heartbeat", "application/json", strings.NewReader("{}"))
		if err == nil {
			resp.Body.Close()
		}
		p.check("url: agent API reachable (expects 401 without token)", err == nil && resp.StatusCode == 401, statusOrErr(resp, err))
	}

	// --- public site (en-micro lens) ---
	if lens := strings.TrimSuffix(os.Getenv("EM_LENS_URL"), "/"); !*skipURL && lens != "" {
		hc := &http.Client{Timeout: 15 * time.Second}
		get := func(path string) (*http.Response, error) {
			resp, err := hc.Get(lens + path)
			if err == nil {
				io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
				resp.Body.Close()
			}
			return resp, err
		}
		p.check("lens: EM_LENS_URL is https", strings.HasPrefix(lens, "https://"), "the public site carries logins and API keys")
		resp, err := get("/")
		p.check("lens: GET "+lens+"/", err == nil && resp.StatusCode == 200, statusOrErr(resp, err))
		resp, err = get("/api/lens/v1/overview")
		p.check("lens: public API answers", err == nil && resp.StatusCode == 200, statusOrErr(resp, err))
		resp, err = get("/api/v1/health")
		p.check("lens: admin API not served on the public domain (expects 404)", err == nil && resp.StatusCode == 404, statusOrErr(resp, err))
		if st != nil {
			if settings, err := st.GetSettings(ctx); err == nil {
				p.warn("lens: Settings → Info URL points to the public scanner page", strings.HasPrefix(settings.InfoURL, lens),
					fmt.Sprintf("info_url=%q; set it to %s/scanner so site owners can find the opt-out", settings.InfoURL, lens))
				p.warn("lens: Settings → Abuse email set", settings.AbuseEmail != "", "site owners need a contact")
			}
		}
		for _, prov := range []string{"GOOGLE", "GITHUB"} {
			id, sec := os.Getenv("EM_"+prov+"_CLIENT_ID"), os.Getenv("EM_"+prov+"_CLIENT_SECRET")
			if (id == "") != (sec == "") {
				p.check("lens: EM_"+prov+"_CLIENT_ID and _SECRET both set", false, "set both or neither")
			}
			p.warn("lens: sign-in with "+strings.ToLower(prov)+" enabled", id != "" && sec != "",
				"callback to register: "+lens+"/api/lens/v1/auth/"+strings.ToLower(prov)+"/callback")
		}
	}

	// --- DigitalOcean ---
	if !*skipDO && st != nil {
		fl := fleet.New(fleet.Config{Store: st, SecretKey: key, EnvToken: os.Getenv("EM_DO_TOKEN")})
		c, err := fl.Client(ctx)
		if errors.Is(err, fleet.ErrNotConfigured) {
			p.warn("do: token configured", false, "set it on the Fleet page or EM_DO_TOKEN")
		} else if p.check("do: token decrypts", err == nil, errStr(err)) {
			acct, err := c.GetAccount(ctx)
			if p.check("do: read account (scope account:read)", err == nil, errStr(err)) {
				p.check("do: account active", acct.Status == "active", acct.Status)
				settings, _ := fl.GetSettings(ctx)
				p.check(fmt.Sprintf("do: droplet limit %d ≥ fleet max %d", acct.DropletLimit, settings.Max), acct.DropletLimit >= settings.Max, "ask DO support to raise the limit")
				ds, err := c.ListDroplets(ctx, fleet.Tag)
				if p.check("do: list droplets (scope droplet:read)", err == nil, errStr(err)) {
					p.warn("do: no fleet droplets running before the test", len(ds) == 0, fmt.Sprintf("%d droplets tagged %s", len(ds), fleet.Tag))
					if len(ds) > 0 {
						_, err := c.OutboundBytes(ctx, ds[0].ID, time.Now().Add(-time.Hour), time.Now())
						p.warn("do: bandwidth metrics (scope monitoring:read)", err == nil, errStr(err))
					}
				}
				_, err = c.GetBalance(ctx)
				p.warn("do: balance (scope billing:read)", err == nil, errStr(err)+" (cost panel shows estimates only)")
				sizes, err := c.ListSizes(ctx)
				if p.check("do: list sizes", err == nil, errStr(err)) {
					ok := slices.ContainsFunc(sizes, func(z do.Size) bool {
						return z.Slug == settings.DefaultSize && slices.Contains(z.Regions, settings.DefaultRegion)
					})
					p.check(fmt.Sprintf("do: size %s offered in %s", settings.DefaultSize, settings.DefaultRegion), ok, "change default size/region on the Fleet page")
				}
			}
		}
	}

	fmt.Printf("\n%d PASS, %d WARN, %d FAIL\n", p.pass, p.warns, p.fails)
	if p.fails > 0 {
		return fmt.Errorf("preflight failed")
	}
	return nil
}

type checker struct{ pass, warns, fails int }

func (c *checker) check(name string, ok bool, detail string) bool {
	if ok {
		c.pass++
		fmt.Printf("PASS  %s%s\n", name, suffix(detail))
	} else {
		c.fails++
		fmt.Printf("FAIL  %s%s\n", name, suffix(detail))
	}
	return ok
}

func (c *checker) warn(name string, ok bool, detail string) {
	if ok {
		c.pass++
		fmt.Printf("PASS  %s\n", name)
		return
	}
	c.warns++
	fmt.Printf("WARN  %s%s\n", name, suffix(detail))
}

func suffix(d string) string {
	if d = strings.TrimSpace(d); d == "" {
		return ""
	}
	return "  — " + d
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func statusOrErr(resp *http.Response, err error) string {
	if err != nil {
		return err.Error()
	}
	return resp.Status
}
