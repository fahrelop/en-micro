package fleet

import (
	"bytes"
	"text/template"
)

// UserDataParams fill the droplet bootstrap script.
type UserDataParams struct {
	ControllerURL string // https://controller.example.com
	AgentToken    string
	AgentSHA256   string
	Hostname      string
}

// The droplet bootstrap: local unbound resolver (DNS is the bottleneck),
// kernel tuning for tens of thousands of short connections, checksum-verified
// agent binary served by the controller, and a hardened systemd unit.
var userData = template.Must(template.New("ud").Parse(`#!/bin/bash
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
hostnamectl set-hostname '{{.Hostname}}' || true

apt-get update -y
apt-get install -y --no-install-recommends unbound ca-certificates curl

cat >/etc/sysctl.d/90-em-agent.conf <<'EOF'
fs.file-max = 2097152
net.core.somaxconn = 65535
net.core.netdev_max_backlog = 65535
net.ipv4.ip_local_port_range = 1024 65535
net.ipv4.tcp_tw_reuse = 1
net.ipv4.tcp_fin_timeout = 10
net.ipv4.tcp_syn_retries = 2
net.ipv4.tcp_max_syn_backlog = 65535
net.netfilter.nf_conntrack_max = 1048576
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
EOF
modprobe nf_conntrack || true
sysctl --system >/dev/null || true

THREADS=$(nproc)
# Cache ~10% of RAM (msg 1/3, rrset 2/3) so small droplets don't OOM.
MEM_MB=$(awk '/MemTotal/ {print int($2/1024)}' /proc/meminfo)
MSG_MB=$(( MEM_MB / 30 )); [ "$MSG_MB" -lt 16 ] && MSG_MB=16
RRSET_MB=$(( MSG_MB * 2 ))
cat >/etc/unbound/unbound.conf.d/em-agent.conf <<EOF
server:
  interface: 127.0.0.1
  access-control: 127.0.0.0/8 allow
  do-ip6: no
  num-threads: ${THREADS}
  so-reuseport: yes
  outgoing-range: 8192
  num-queries-per-thread: 4096
  msg-cache-size: ${MSG_MB}m
  rrset-cache-size: ${RRSET_MB}m
  cache-min-ttl: 300
  infra-host-ttl: 300
  serve-expired: yes
  prefetch: no
  minimal-responses: yes
  qname-minimisation: no
  harden-referral-path: no
EOF
systemctl disable --now systemd-resolved 2>/dev/null || true
rm -f /etc/resolv.conf && echo "nameserver 127.0.0.1" >/etc/resolv.conf
systemctl restart unbound

id em-agent >/dev/null 2>&1 || useradd --system --home /var/lib/em-agent --create-home --shell /usr/sbin/nologin em-agent
install -d -m 0750 -o root -g em-agent /etc/em-agent
cat >/etc/em-agent/agent.env <<'EOF'
EM_CONTROLLER_URL={{.ControllerURL}}
EM_AGENT_TOKEN={{.AgentToken}}
EM_DNS_SERVERS=127.0.0.1
EOF
chmod 0640 /etc/em-agent/agent.env

for i in 1 2 3 4 5; do
  curl -fsSL -H "Authorization: Bearer {{.AgentToken}}" '{{.ControllerURL}}/agent/v1/binary' -o /tmp/em-agent && break
  sleep 5
done
echo '{{.AgentSHA256}}  /tmp/em-agent' | sha256sum -c -
install -m 0755 /tmp/em-agent /usr/local/bin/em-agent

# Rolling upgrades: before every (re)start, fetch the controller's current agent
# binary if its checksum changed. The agent exits when told a new build exists.
cat >/usr/local/bin/em-agent-update <<'EOF'
#!/bin/bash
set -u
. /etc/em-agent/agent.env
SHA=$(curl -fsS -m 20 -H "Authorization: Bearer $EM_AGENT_TOKEN" "$EM_CONTROLLER_URL/agent/v1/binary.sha256") || exit 0
CUR=$(sha256sum /usr/local/bin/em-agent | cut -d' ' -f1)
[ "$SHA" = "$CUR" ] && exit 0
curl -fsS -m 300 -H "Authorization: Bearer $EM_AGENT_TOKEN" "$EM_CONTROLLER_URL/agent/v1/binary" -o /var/tmp/em-agent.new || exit 0
echo "$SHA  /var/tmp/em-agent.new" | sha256sum -c - >/dev/null || exit 0
install -m 0755 /var/tmp/em-agent.new /usr/local/bin/em-agent
rm -f /var/tmp/em-agent.new
EOF
chmod 0755 /usr/local/bin/em-agent-update

cat >/etc/systemd/system/em-agent.service <<'EOF'
[Unit]
Description=en-micro scan agent
After=network-online.target unbound.service
Wants=network-online.target

[Service]
User=em-agent
EnvironmentFile=/etc/em-agent/agent.env
ExecStartPre=+/usr/local/bin/em-agent-update
ExecStart=/usr/local/bin/em-agent
Restart=always
RestartSec=3
LimitNOFILE=1048576
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
ReadWritePaths=/var/lib/em-agent
PrivateTmp=yes

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable --now em-agent
`))

// UserData renders the bootstrap script.
func UserData(p UserDataParams) (string, error) {
	var b bytes.Buffer
	err := userData.Execute(&b, p)
	return b.String(), err
}
