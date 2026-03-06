# Credential Proxy Architecture (Draft)

This document captures the proposed model for running untrusted jobs on decentralized compute nodes without placing long-lived third-party credentials on worker hosts.

## Goal

- Job code should run with minimal changes.
- Workers should not store real provider credentials (`OPENAI_API_KEY`, GitHub PATs, cloud secrets).
- Coordinator controls credential issuance, policy, auditing, and revocation.

## Core Pattern

1. Job runs in guest VM with controlled egress.
2. Guest traffic for known providers is routed to a coordinator-managed proxy.
3. Proxy authenticates the job/session and injects provider credentials per request.
4. Proxy forwards request to the real upstream provider.
5. Worker host only sees proxied traffic and ciphertext at rest.

## Guest Routing Approaches

### Option A: DNS/hosts override (simple)

Bake mappings in the guest image (or DHCP/DNS policy) so provider domains resolve to proxy.

Example:

```text
<proxy-ip> api.openai.com
<proxy-ip> api.anthropic.com
<proxy-ip> api.github.com
<proxy-ip> ghcr.io
```

### Option B: Transparent proxy with iptables (broad)

Redirect outbound HTTPS to proxy endpoint:

```bash
iptables -t nat -A OUTPUT -p tcp --dport 443 -j DNAT --to-destination <proxy-ip>:8443
```

Proxy decides pass-through vs credential injection by SNI/Host and policy.

## TLS Trust Model

- Guest VM image includes platform CA for the proxy.
- Proxy presents certificates trusted by guest.
- Guest SDKs/tools continue using normal HTTPS APIs with no user code changes.

## Secret Ownership and Keying

- Secrets are registered with platform (not stored on worker).
- Worker receives only short-lived scoped credentials/tokens/capabilities.
- Workspace/job artifacts remain encrypted at rest; key management is centralized and auditable.

Recommended progression:

1. Centralized per-workspace keys (no host-side key file).
2. Envelope encryption (DEK per workspace, KEK per tenant/service).
3. Key rotation and revocation policies by tenant and service.

## GitHub Runner Adaptation

GitHub needs multiple auth surfaces:

- `github.com` (git clone/fetch)
- `api.github.com` (status, checks, comments)
- `ghcr.io` (container pulls)
- GitHub Packages/artifacts

Recommended model:

1. Use GitHub App installation tokens (short-lived, scoped), not PATs.
2. Configure guest `git` credential helper to fetch credentials from proxy/coordinator.
3. Route GitHub API and registry traffic through proxy for token injection.
4. Enforce repo-level authorization per job in coordinator.

## Service Plugin Model

Keep proxy core generic; make service behavior config-driven.

Core flow:

1. Parse destination (Host/SNI).
2. Resolve service policy.
3. Fetch short-lived credential for `job_id + tenant + service`.
4. Inject auth according to plugin.
5. Forward request.
6. Emit audit/usage events.

Plugin types:

- `bearer_header` (OpenAI, Anthropic, Sendgrid, many SaaS APIs)
- `basic_auth` (some APIs)
- `github_app` (installation token generation)
- `aws_sigv4` (request signing)
- `oauth2_refresh` (token refresh flows)
- `docker_token` (registry token exchange)

## Security Notes

- This architecture removes most credential exposure from worker disks and env files.
- It does **not** by itself prove confidentiality against a fully malicious host runtime.
- For hard "host cannot snoop" guarantees, combine with confidential-compute attestation and key release policy.

## MVP Scope

1. Proxy core with `bearer_header` plugin.
2. GitHub App plugin for CI use case.
3. Strict egress policy from guest to proxy/upstream only.
4. Audit logs: `job_id`, service, token scope, request hash, usage.

