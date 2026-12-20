# TailGate

TailGate is a small Go-based ingress control plane for a homelab. It maps hostnames under one configured DNS suffix to HTTP(S) services on the Ubuntu host or on the host's Tailscale interface.

It is designed to sit behind your **existing host-level Caddy**:

1. Caddy receives public HTTP/HTTPS traffic and terminates TLS.
2. For a first-time certificate, Caddy calls TailGate's local allowlist endpoint.
3. Caddy proxies the request to TailGate on `127.0.0.1:18084`.
4. TailGate selects an enabled route by the original HTTP Host header and proxies to its upstream.
5. The upstream can be a localhost-published Docker port or a service reachable over the host's Tailscale interface.

TailGate does not replace your current `website-caddy` container, your host Caddy service, or Tailscale. It adds a local control plane and an internal routing hop.

## Important networking limitation

TailGate is routing software; it cannot by itself make a home connection publicly reachable. Your host already has a global IPv6 address, so the intended free path is to test direct IPv6 access. If inbound IPv6 is blocked by the router/ISP, you will still need an accessible tunnel/relay or public ingress. Your current public IPv4 has already timed out during Let's Encrypt validation, and no router configuration is available.

For direct IPv6:

- Create an AAAA record for each public hostname (or for the root hostname if the subdomains CNAME to it) pointing to the host's current global IPv6 address.
- Ensure inbound TCP 443 reaches the host's Caddy listener. TCP 80 is also useful for HTTP-01 and HTTP redirects.
- Ensure the IPv6 address/prefix is stable or configure a deSEC dynamic DNS updater for AAAA records.
- Do not add an AAAA record until you have verified the IPv6 address is globally routed and stable enough for DNS.

A record `185.238.220.244` can remain, but it does not currently accept inbound connections according to the earlier ACME timeout. IPv4-only visitors will not be able to reach the home server unless public IPv4 ingress is restored. IPv6-only-capable clients can use a working AAAA record.

## Security model

- The public Caddy listener is the only public-facing component.
- TailGate's reverse-proxy listener is bound to `127.0.0.1:18084` only.
- TailGate's dashboard/API and Caddy `ask` endpoint are bound to `127.0.0.1:18085` only.
- Never expose port 18085 publicly or through Funnel.
- Only explicitly configured, enabled hostnames are approved for on-demand TLS.
- Only add services you intend to publish. Do not expose Portainer, password managers, databases, admin panels, or private photo libraries without a separate authentication/access-control layer.
- The default configuration only allows hostnames under `choudhuryhomeserver.dedyn.io`.

The dashboard is intentionally local-only. To manage it from another machine, use an SSH tunnel:

```bash
ssh -L 18085:127.0.0.1:18085 ismail@YOUR_SERVER
```

Then open <http://127.0.0.1:18085> on your client machine.

## Requirements

- Linux host with Docker Engine and Docker Compose plugin.
- Existing host Caddy service with its admin API enabled locally (the default Caddy systemd service normally uses `127.0.0.1:2019`).
- Tailscale running on the Ubuntu host for upstream services that listen on its Tailscale IP.

## Install

Extract the ZIP into your existing server project directory:

```bash
unzip tailgate-v0.1.0.zip -d /mnt/ai/https-server
cd /mnt/ai/https-server/tailgate
```

Prepare the data directory and user IDs:

```bash
mkdir -p data
printf 'TAILGATE_UID=%s\nTAILGATE_GID=%s\n' "$(id -u)" "$(id -g)" > .env
sudo chown -R "$(id -u):$(id -g)" data
chmod 700 data
```

Start TailGate:

```bash
docker compose up -d --build
docker compose logs -f tailgate
```

Check that both local listeners are up:

```bash
curl -sS http://127.0.0.1:18085/api/v1/healthz
curl -I http://127.0.0.1:18084/
```

The second command should return a TailGate 404 until a Host route is configured. That is expected.

Open the dashboard locally at <http://127.0.0.1:18085>, or via SSH port forwarding as described above.

## Initial route

Add this route in the dashboard:

- Public hostname: `portfolio.choudhuryhomeserver.dedyn.io`
- Upstream URL: `http://127.0.0.1:18081`
- Description: `Developer portfolio`
- Enabled: checked

The portfolio container remains as it is today, published on `127.0.0.1:18081`.

For Grafana, only after checking its local listener and authentication, a possible upstream is:

- Public hostname: `grafana.choudhuryhomeserver.dedyn.io`
- Upstream URL: `http://100.83.26.116:3000`
- Enabled: unchecked initially

The Tailscale IP example is only suitable if the service actually listens on that address/port. Check first with `sudo ss -tulpn` and `curl` from the host. You can also use `http://127.0.0.1:PORT` if the Docker-published service is bound to localhost.

## Integrate with existing host Caddy

**Do not change Docker Compose for your existing `website-caddy` container.** It should remain published on `127.0.0.1:18081`.

Back up the current host Caddyfile:

```bash
sudo cp /etc/caddy/Caddyfile /etc/caddy/Caddyfile.backup.$(date +%F-%H%M%S)
```

Review `deploy/Caddyfile.tailgate.example`. It uses the addresses you previously showed:

- LAN IPv4: `192.168.1.85`
- Global IPv6: `2a02:6b6f:e5e1:8b00:d095:535:b853:5f34`

These can change. Confirm them with `ip -4 -br addr` and `ip -6 addr show dev enp39s0 scope global` before applying. Replace the bind addresses if needed.

The example replaces your current single `portfolio...` Caddy site block with two catch-all site blocks:

- HTTP redirects to HTTPS.
- HTTPS uses Caddy On-Demand TLS.
- Caddy calls `http://127.0.0.1:18085/api/v1/caddy/ask` before issuing a certificate.
- The ask endpoint returns 200 only for an enabled TailGate route under the configured base domain.
- HTTPS requests are proxied to `127.0.0.1:18084`.

Because the Caddyfile uses a global `on_demand_tls` option, merge it carefully if your actual Caddyfile has other global options. Your last displayed Caddyfile contained only the portfolio site block, but back it up anyway.

After editing, validate **before** reloading:

```bash
sudo caddy fmt --overwrite /etc/caddy/Caddyfile
sudo caddy validate --config /etc/caddy/Caddyfile
```

Only if validation says `Valid configuration`:

```bash
sudo systemctl reload caddy
```

TailGate's ask endpoint is local and read-only. It does not change the Caddy config for each new route. New enabled routes can be certificate-approved dynamically.

## deSEC DNS

The Caddy On-Demand TLS model still needs the browser and certificate authority to reach your public Caddy listener. Each enabled hostname needs DNS that resolves to this server.

For the current `portfolio` CNAME pointing to `choudhuryhomeserver.dedyn.io`, adding an AAAA record to the root hostname makes the portfolio hostname resolve over IPv6 too. Do not point an AAAA record at an address unless external IPv6 reachability has been tested.

The existing A record pointing to `185.238.220.244` can remain. It is currently not reachable on inbound HTTP/HTTPS according to the previous Let's Encrypt timeout. This TailGate project does not bypass that network limitation.

## API

- `GET /api/v1/healthz` — liveness.
- `GET /api/v1/routes` — list configured routes.
- `POST /api/v1/routes` — create/upsert route.
- `PUT /api/v1/routes/{domain}` — update route.
- `DELETE /api/v1/routes/{domain}` — delete route.
- `GET /api/v1/routes/{domain}/health` — make a 3-second GET check to the upstream root.
- `GET /api/v1/caddy/ask?domain=...` — Caddy on-demand TLS permission check; 200 for an enabled route, 403 otherwise.

Example API request:

```bash
curl -sS -X POST http://127.0.0.1:18085/api/v1/routes \
  -H 'Content-Type: application/json' \
  -d '{"domain":"portfolio.choudhuryhomeserver.dedyn.io","upstream":"http://127.0.0.1:18081","description":"Portfolio","enabled":true}'
```

## Development and tests

```bash
go test ./...
go run ./cmd/tailgate
```

The Go service uses only the standard library. It supports HTTP, streaming responses and WebSocket upgrades via `net/http/httputil.ReverseProxy`.

## Current limitations (v0.1.0)

- The gateway is single-hostname-per-route; no path rewriting or weighted balancing yet.
- Health checks perform a GET on the upstream root and treat any HTTP response as reachable.
- No user authentication is built into the admin UI because it is bound to loopback only. Use SSH forwarding for remote management.
- No Docker API integration: routes are managed explicitly, not discovered from containers.
- No public ingress/tunnel is included. Direct IPv6 or another public transport is still required.
- Disabling or deleting a route stops future certificate approvals, but does not revoke already-issued certificates from clients' caches.
