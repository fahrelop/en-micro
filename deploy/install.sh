#!/bin/bash
# Install or upgrade en-micro (controller + admin UI + public site + backups) on an
# Ubuntu 24.04 VM. Run as root from a checkout of the repository:
#
#   sudo deploy/install.sh admin.en-micro.online en-micro.online
#
# The first domain serves the admin UI, the admin API, the agent API and /metrics.
# The optional second domain serves the public site en-micro lens and /api/lens/*.
#
# Idempotent: re-run it after `git pull` to upgrade. It never touches the database
# contents (migrations run when the controller starts) and never overwrites an
# existing /etc/en-micro/controller.env.
#
# Needs: Go (version from go.mod), Node.js 22+, PostgreSQL 16, Caddy. On a fresh VM:
#   apt-get install -y postgresql caddy        # + Go from go.dev, Node from nodejs.org
set -euo pipefail

DOMAIN=${1:?usage: deploy/install.sh <admin domain> [public domain], e.g. admin.en-micro.online en-micro.online}
LENS_DOMAIN=${2:-}
REPO=$(cd "$(dirname "$0")/.." && pwd)
PREFIX=/opt/en-micro
cd "$REPO"

for cmd in go node npm psql caddy systemctl; do
	command -v "$cmd" >/dev/null || { echo "missing: $cmd" >&2; exit 1; }
done

echo "== user and directories"
id em >/dev/null 2>&1 || useradd --system --home /var/lib/en-micro --shell /usr/sbin/nologin em
install -d -o em -g em -m 0750 /var/lib/en-micro /var/lib/en-micro/backups
install -d -m 0755 "$PREFIX/bin" /etc/en-micro

echo "== build backend"
make build
install -m 0755 bin/controller bin/emctl deploy/em-backup.sh "$PREFIX/bin/"
# The agent binary served to droplets: replacing it triggers a rolling agent upgrade.
install -m 0644 bin/em-agent "$PREFIX/bin/em-agent"

# build_next <source dir> <install dir> [ENV=value ...]: build a Next.js app and swap it in.
build_next() {
	local src=$1 dst=$2
	shift 2
	rm -rf "$dst.new"
	mkdir -p "$dst.new"
	(cd "$src" && npm ci --no-audit --no-fund && env EM_API_URL=http://127.0.0.1:8080 "$@" npm run build)
	cp -a "$src/.next" "$src/package.json" "$src/package-lock.json" "$src/next.config.ts" "$dst.new/"
	[ -d "$src/public" ] && cp -a "$src/public" "$dst.new/"
	(cd "$dst.new" && npm ci --omit=dev --no-audit --no-fund)
	chown -R em:em "$dst.new"
	rm -rf "$dst.old"
	[ -d "$dst" ] && mv "$dst" "$dst.old"
	mv "$dst.new" "$dst"
}

echo "== build admin UI"
build_next web "$PREFIX/web"

if [ -n "$LENS_DOMAIN" ]; then
	echo "== build public site (en-micro lens)"
	build_next site "$PREFIX/site" LENS_ABUSE_EMAIL="${LENS_ABUSE_EMAIL:-abuse@$LENS_DOMAIN}"
fi

echo "== configuration"
if [ ! -f /etc/en-micro/controller.env ]; then
	umask 077
	cat >/etc/en-micro/controller.env <<EOF
# en-micro controller environment (docs/deploy.md). Mode 0600.
EM_DATABASE_URL=postgres://em:CHANGE_ME@127.0.0.1:5432/em
EM_LISTEN=127.0.0.1:8080
EM_PUBLIC_URL=https://$DOMAIN
EM_TRUST_PROXY=1
EM_ADMIN_USER=admin
EM_ADMIN_PASSWORD=$(openssl rand -base64 18)
EM_ADMIN_API_KEY=$(openssl rand -hex 32)
EM_SECRET_KEY=$(openssl rand -hex 32)
EM_DATA_DIR=/var/lib/en-micro
EM_AGENT_BINARY=$PREFIX/bin/em-agent
EM_RESULTS_RETENTION_DAYS=30
# Public site, checked by emctl preflight (empty: no public site)
EM_LENS_URL=${LENS_DOMAIN:+https://$LENS_DOMAIN}
# Sign-in with Google / GitHub on the public site (docs/deploy.md); empty = off
EM_GOOGLE_CLIENT_ID=
EM_GOOGLE_CLIENT_SECRET=
EM_GITHUB_CLIENT_ID=
EM_GITHUB_CLIENT_SECRET=
# S3 (defaults: bucket remotionlambda-datasets-web, region us-east-2)
EM_S3_ACCESS_KEY=
EM_S3_SECRET_KEY=
# Optional: EM_ADMIN_ALLOW_CIDRS=203.0.113.0/24
EOF
	chmod 0600 /etc/en-micro/controller.env
	echo "   wrote /etc/en-micro/controller.env: set EM_DATABASE_URL and S3 keys, then re-run."
	echo "   The generated admin password and API key are in that file (keep it secret)."
fi
if [ -n "$LENS_DOMAIN" ] && ! grep -q '^EM_LENS_URL=.' /etc/en-micro/controller.env; then
	sed -i '/^EM_LENS_URL=/d' /etc/en-micro/controller.env
	echo "EM_LENS_URL=https://$LENS_DOMAIN" >>/etc/en-micro/controller.env
fi
chown root:em /etc/en-micro/controller.env
chmod 0640 /etc/en-micro/controller.env
if grep -q CHANGE_ME /etc/en-micro/controller.env; then
	echo "!! /etc/en-micro/controller.env still has CHANGE_ME: edit it and re-run" >&2
	exit 1
fi

echo "== systemd units"
install -m 0644 deploy/em-controller.service deploy/em-web.service deploy/em-backup.service deploy/em-backup.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable em-controller em-web em-backup.timer
systemctl restart em-controller
for i in $(seq 1 30); do
	curl -fsS http://127.0.0.1:8080/api/v1/health >/dev/null 2>&1 && break
	sleep 1
done
curl -fsS http://127.0.0.1:8080/api/v1/health || { journalctl -u em-controller -n 50 --no-pager; exit 1; }
echo
systemctl restart em-web
if [ -n "$LENS_DOMAIN" ]; then
	install -m 0644 deploy/em-site.service /etc/systemd/system/
	systemctl daemon-reload
	systemctl enable em-site
	systemctl restart em-site
fi
systemctl start em-backup.timer

echo "== HTTPS (Caddy)"
sed "s/ctl.example.com/$DOMAIN/" deploy/Caddyfile >/etc/caddy/Caddyfile
if [ -n "$LENS_DOMAIN" ]; then
	echo >>/etc/caddy/Caddyfile
	sed "s/lens.example.com/$LENS_DOMAIN/g" deploy/Caddyfile.lens >>/etc/caddy/Caddyfile
fi
mkdir -p /var/log/caddy
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
systemctl reload caddy || systemctl restart caddy

echo "== preflight"
set -a; . /etc/en-micro/controller.env; set +a
sudo -u em -E "$PREFIX/bin/emctl" preflight || {
	echo "!! preflight reported FAIL lines above: fix them before any live scan" >&2
	exit 1
}
echo
echo "Done: admin https://$DOMAIN (user ${EM_ADMIN_USER:-admin}; password in /etc/en-micro/controller.env)."
if [ -n "$LENS_DOMAIN" ]; then
	echo "      public https://$LENS_DOMAIN (set Settings → Info URL to https://$LENS_DOMAIN/scanner)."
fi
echo "Next: docs/launch-test.md"
