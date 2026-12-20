# TailGate

**A lightweight, self-hosted HTTP ingress router for Docker-based services.**

TailGate routes incoming HTTP requests to the correct backend service based on the requested hostname. It is designed for self-hosted environments where multiple websites or applications need to run behind a single reverse proxy.

## Overview

TailGate acts as an application-level routing layer between a reverse proxy and your hosted services.

Instead of exposing every application directly to the internet, you can route requests through one central entry point.

### Architecture

```text
                 Internet
                    |
                    v
          Public Reverse Proxy
             (Caddy / Nginx)
                    |
                    v
                 TailGate
             (Hostname Router)
                    |
          +---------+---------+
          |         |         |
          v         v         v
       Website    API       Other
       Service  Service    Services
```

The reverse proxy handles HTTPS and forwards requests to TailGate. TailGate examines the incoming `Host` header and forwards the request to the appropriate backend.

## Features

- Hostname-based HTTP routing.
- Support for multiple backend services.
- Designed for self-hosted and Docker-based environments.
- Centralised ingress routing.
- Separate routing and management interfaces.
- Can operate behind an existing reverse proxy.
- Allows services to remain private instead of exposing every container directly.

## Requirements

- Linux server or compatible host.
- Docker and Docker Compose, if using the container deployment.
- Go, if building from source.
- A reverse proxy such as Caddy or Nginx.
- A network connection between TailGate and its backend services.

## Configuration

TailGate should be configured for your own environment.

Use placeholders in documentation and example configuration files. Never publish your real server addresses, private network details, credentials or access tokens.

Example configuration values:

| Setting | Example |
|---|---|
| Public domain | `example.com` |
| Website hostname | `portfolio.example.com` |
| Backend address | `127.0.0.1` |
| Proxy port | `18084` |
| Management port | `18085` |

These are example values, not production credentials or server details.

## Deployment

Follow the deployment instructions and configuration files included in this repository.

A typical deployment consists of:

1. Installing the required dependencies.
2. Configuring the TailGate routing rules.
3. Starting TailGate.
4. Configuring the reverse proxy to forward requests to TailGate.
5. Registering the hostnames and backend services.
6. Testing each hostname.

For Docker deployments, use the Compose configuration supplied with the project.

## Reverse Proxy Integration

TailGate is intended to work behind a reverse proxy.

For example, a Caddy configuration can forward requests to a local TailGate listener:

```caddyfile
example.com {
    reverse_proxy 127.0.0.1:18084
}
```

Replace `example.com` with your own domain.

The reverse proxy should handle HTTPS certificates and forward the original hostname to TailGate so that the correct backend can be selected.

## Security Recommendations

Security is important when exposing self-hosted services to the internet.

Recommended practices:

- Keep the TailGate management interface private.
- Do not expose the management/API port publicly.
- Bind management services to localhost or a trusted private interface.
- Restrict access to backend services using firewall rules.
- Only enable hostnames that you explicitly trust.
- Do not expose Docker management sockets.
- Use HTTPS for public-facing websites.
- Keep the operating system and dependencies updated.
- Avoid committing `.env` files, passwords, API keys or access tokens.
- Review Git history before publishing configuration changes.

### Sensitive Information

Do not include the following in public documentation:

- Public or private IP addresses belonging to your server.
- Personal domain names or private subdomains.
- Tailscale IP addresses or device names.
- Server hostnames and usernames.
- Personal filesystem paths.
- Passwords, private keys, API tokens or authentication credentials.
- Private network topology or internal infrastructure details.

Use placeholders such as:

```text
YOUR_DOMAIN
YOUR_SERVER_IP
YOUR_SERVER_HOSTNAME
YOUR_USERNAME
YOUR_TAILSCALE_IP
YOUR_API_TOKEN
```

## Troubleshooting

### Requests reach TailGate but the wrong service loads

Check that:

- The requested hostname matches an enabled routing rule.
- The backend address and port are correct.
- The backend service is running.
- The original `Host` header is being forwarded.

### Website cannot be reached

Check that:

- The reverse proxy is running.
- TailGate is running.
- The backend is reachable from TailGate.
- Firewall rules allow the required internal connections.
- DNS points to the intended public entry point.

### HTTPS certificate problems

Check your DNS records, reverse proxy configuration and public connectivity. Ensure that the reverse proxy can complete the certificate authority's validation process.

## Contributing

Contributions, bug reports and suggestions are welcome.

If you find an issue, please open a GitHub issue with:

- A description of the problem.
- Steps to reproduce it.
- Relevant error messages.
- Sanitised configuration examples.

Please remove private server information, credentials and personal network details before submitting logs or configuration files.

## Disclaimer

TailGate is intended for self-hosted infrastructure. You are responsible for securing your server, network, reverse proxy and backend services before exposing them to the internet.

## License

See the repository's `LICENSE` file for licensing information.
