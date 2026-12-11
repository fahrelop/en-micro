// Command agent (installed as em-agent) is the scan process on each droplet.
//
//	EM_CONTROLLER_URL  controller base URL (https in production)
//	EM_AGENT_TOKEN     token from the fleet manager or POST /api/v1/agents
//	EM_DNS_SERVERS     resolver IPs (127.0.0.1 = local unbound)
//	EM_DNS_WORKERS / EM_HTTP_WORKERS   override auto-sized concurrency
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/fahrelop/en-micro/internal/agent"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	url, tok := os.Getenv("EM_CONTROLLER_URL"), os.Getenv("EM_AGENT_TOKEN")
	if url == "" || tok == "" {
		log.Error("EM_CONTROLLER_URL and EM_AGENT_TOKEN are required")
		os.Exit(2)
	}
	dns, _ := strconv.Atoi(os.Getenv("EM_DNS_WORKERS"))
	httpW, _ := strconv.Atoi(os.Getenv("EM_HTTP_WORKERS"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := agent.New(agent.Config{ControllerURL: url, Token: tok, DNSWorkers: dns, HTTPWorkers: httpW, Log: log}).Run(ctx)
	switch {
	case err == nil:
	case errors.Is(err, agent.ErrUpgrade):
		log.Info("exiting for upgrade; systemd will install the new binary")
	default:
		log.Error("agent stopped", "err", err)
		os.Exit(1)
	}
}
