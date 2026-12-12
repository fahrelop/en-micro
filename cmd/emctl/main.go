// Command emctl is the operator CLI.
//
//	emctl scan  -in domains.txt [-out results.jsonl]   real scan of a domain list (one per line)
//	emctl bench -hosts 20000                           local synthetic benchmark (no internet traffic)
//	emctl preflight                                    go-live checks on the controller host (env as the controller)
//	emctl verify-campaign [-url U] [-key K] <id>       reconciliation checks of a finished campaign
//	emctl loadtest [-url U] [-key K] -agents 16 ...    simulated agents against a real controller
//	emctl backup-upload <file>                         upload + verify a backup to internet-map/backups/
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/analyze/cms"
	"github.com/fahrelop/en-micro/internal/analyze/wordpress"
	"github.com/fahrelop/en-micro/internal/dataset"
	"github.com/fahrelop/en-micro/internal/dnsx"
	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/fahrelop/en-micro/internal/pipeline"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: emctl scan|bench|preflight|verify-campaign|loadtest|backup-upload|lens-user [flags]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var err error
	switch os.Args[1] {
	case "scan":
		err = scan(ctx, os.Args[2:])
	case "bench":
		err = bench(ctx, os.Args[2:])
	case "preflight":
		err = preflight(ctx, os.Args[2:])
	case "verify-campaign":
		err = verifyCampaign(ctx, os.Args[2:])
	case "loadtest":
		err = loadtest(ctx, os.Args[2:])
	case "backup-upload":
		err = backupUpload(ctx, os.Args[2:])
	case "lens-user":
		err = lensUser(ctx, os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

type runOpts struct {
	dnsWorkers, httpWorkers, perIP int
	timeout                        time.Duration
	components                     bool
	userAgent                      string
}

func (o *runOpts) flags(fs *flag.FlagSet) {
	fs.IntVar(&o.dnsWorkers, "dns", 1024, "DNS stage workers")
	fs.IntVar(&o.httpWorkers, "http", 512, "HTTP stage workers")
	fs.IntVar(&o.perIP, "per-ip", 4, "max concurrent requests per destination IP")
	fs.DurationVar(&o.timeout, "timeout", 8*time.Second, "per-host fetch timeout")
	fs.BoolVar(&o.components, "components", false, "record WordPress plugin/theme slugs (reads whole page)")
	fs.StringVar(&o.userAgent, "ua", "", "User-Agent (default identifies en-micro)")
}

func scan(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	in := fs.String("in", "-", "domain list (txt, one per line; - for stdin)")
	outPath := fs.String("out", "-", "JSONL output (- for stdout)")
	var o runOpts
	o.flags(fs)
	fs.Parse(args)

	var r io.Reader = os.Stdin
	if *in != "-" {
		f, err := os.Open(*in)
		if err != nil {
			return err
		}
		defer f.Close()
		r = f
	}
	var w io.Writer = os.Stdout
	if *outPath != "-" {
		f, err := os.Create(*outPath)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	resolver := dnsx.New(dnsx.Config{Concurrency: o.dnsWorkers * 2})
	f := fetch.New(fetch.Config{Resolver: resolver, Timeout: o.timeout, UserAgent: o.userAgent,
		Analyzers: []analyze.Factory{wordpress.New(wordpress.Options{Components: o.components}), cms.New()}})
	p := pipeline.New(pipeline.Config{DNSWorkers: o.dnsWorkers, HTTPWorkers: o.httpWorkers, PerIPLimit: o.perIP, Resolver: resolver, Fetcher: f})

	hosts := make(chan pipeline.Item, 4096)
	go func() {
		defer close(hosts)
		seen := map[string]bool{}
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			h, ok := dataset.Normalize(sc.Text())
			if !ok || seen[h] {
				continue
			}
			seen[h] = true
			select {
			case hosts <- pipeline.Item{Host: h}:
			case <-ctx.Done():
				return
			}
		}
	}()
	results := make(chan pipeline.Output, 4096)
	go p.Run(ctx, hosts, results)
	bw := bufio.NewWriterSize(w, 256<<10)
	defer bw.Flush()
	enc := json.NewEncoder(bw)
	start := time.Now()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case res, ok := <-results:
			if !ok {
				report(os.Stderr, p, time.Since(start))
				return nil
			}
			enc.Encode(res.Result)
		case <-tick.C:
			report(os.Stderr, p, time.Since(start))
		}
	}
}

func report(w io.Writer, p *pipeline.Pipeline, elapsed time.Duration) {
	done := p.Stats.Done.Load()
	oc := p.Stats.OutcomeCounts()
	keys := make([]string, 0, len(oc))
	for k := range oc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, oc[k]))
	}
	fmt.Fprintf(w, "[%6.1fs] done=%d rate=%.0f/s http=%d deferred=%d bytes=%.1fMB %s\n",
		elapsed.Seconds(), done, float64(done)/elapsed.Seconds(), p.Stats.HTTP.Load(), p.Stats.Deferred.Load(),
		float64(p.Stats.Bytes.Load())/1e6, strings.Join(parts, " "))
}

// bench runs the full pipeline against a local TLS server that impersonates
// many hosts (WordPress, plain, slow, redirecting, dead) — no internet traffic.
func bench(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	n := fs.Int("hosts", 20000, "synthetic hosts")
	ips := fs.Int("ips", 500, "distinct fake destination IPs")
	dead := fs.Float64("dead", 0.6, "fraction of hosts that do not resolve")
	latency := fs.Duration("latency", 30*time.Millisecond, "server response latency")
	var o runOpts
	o.flags(fs)
	fs.Parse(args)

	wpBody := `<html><head><meta name="generator" content="WordPress 6.6.1"><link rel="stylesheet" href="/wp-content/themes/astra/style.css"></head><body>` + strings.Repeat("<p>lorem ipsum dolor sit amet</p>", 2000) + `</body></html>`
	plainBody := `<html><head><title>x</title></head><body>` + strings.Repeat(`<div><a href="/x">x</a><img src="/i.png"></div>`, 1500) + `</body></html>`
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(*latency)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		h := r.Host
		switch {
		case strings.HasPrefix(h, "wp"):
			io.WriteString(w, wpBody)
		case strings.HasPrefix(h, "slow"):
			time.Sleep(2 * time.Second)
			io.WriteString(w, plainBody)
		default:
			io.WriteString(w, plainBody)
		}
	}))
	srv.Config.ErrorLog = nil
	srv.StartTLS()
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())

	static := dnsx.Static{}
	hostsList := make([]string, 0, *n)
	for i := 0; i < *n; i++ {
		kind := "plain"
		switch {
		case float64(i%1000) < *dead*1000:
			kind = "dead"
		case i%10 == 1:
			kind = "wp"
		case i%97 == 3:
			kind = "slow"
		}
		h := fmt.Sprintf("%s%d.bench", kind, i)
		if kind != "dead" {
			ip := net.IPv4(10, byte(i%*ips/65536), byte(i%*ips/256), byte(i%*ips%256))
			static[h] = []net.IPAddr{{IP: ip}}
		}
		hostsList = append(hostsList, h)
	}
	f := fetch.New(fetch.Config{Resolver: static, AllowPrivate: true, Timeout: o.timeout,
		DialOverride: func(_, _ string) string { return "127.0.0.1:" + port },
		Analyzers:    []analyze.Factory{wordpress.New(wordpress.Options{Components: o.components}), cms.New()}})
	p := pipeline.New(pipeline.Config{DNSWorkers: o.dnsWorkers, HTTPWorkers: o.httpWorkers, PerIPLimit: o.perIP, Resolver: static, Fetcher: f})
	hosts := make(chan pipeline.Item, 4096)
	go func() {
		defer close(hosts)
		for _, h := range hostsList {
			select {
			case hosts <- pipeline.Item{Host: h}:
			case <-ctx.Done():
				return
			}
		}
	}()
	results := make(chan pipeline.Output, 4096)
	start := time.Now()
	go p.Run(ctx, hosts, results)
	var verified, otherCMS, early int
	for r := range results {
		if len(r.Findings) > 0 && r.Findings[0].Verdict == analyze.Verified {
			verified++
		}
		for _, f := range r.Findings[min(1, len(r.Findings)):] {
			if f.Category == cms.Category && f.Verdict == analyze.Verified {
				otherCMS++
			}
		}
		if r.EarlyExit {
			early++
		}
	}
	elapsed := time.Since(start)
	report(os.Stdout, p, elapsed)
	fmt.Printf("wordpress verified=%d other_cms verified=%d early_exit=%d cpus=%d goroutine_peak_hint=%d\n", verified, otherCMS, early, runtime.NumCPU(), o.dnsWorkers+o.httpWorkers)
	return nil
}
