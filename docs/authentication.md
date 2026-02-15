# Authentication Guide

Radar supports optional authentication for in-cluster deployments using an **OAuth2 Proxy sidecar**. Local mode (kubectl plugin) is never affected — it always uses your kubeconfig credentials directly.

## Overview

| Deployment Mode | Auth Behavior |
|----------------|---------------|
| **Local** (kubectl plugin) | No auth — uses your kubeconfig RBAC |
| **In-Cluster** (`auth.enabled=false`) | No auth — ServiceAccount RBAC applies to all users |
| **In-Cluster** (`auth.enabled=true`) | OAuth2 Proxy enforces login; user identity flows to Radar |
| **In-Cluster** (`auth.impersonation.enabled=true`) | Per-user K8s RBAC via API impersonation |

```
┌───────────┐     ┌──────────────────┐     ┌──────────────┐     ┌──────────────┐
│  Browser   │────▶│  OAuth2 Proxy    │────▶│  Radar       │────▶│  K8s API     │
│           │     │  (port 4180)     │     │  (port 8080) │     │  Server      │
└───────────┘     └──────────────────┘     └──────────────┘     └──────────────┘
                   X-Forwarded-User ─────▶  Impersonate: ─────▶
                   X-Forwarded-Email       user headers
                   X-Forwarded-Groups
```

## Quick Start — Azure Entra ID

### 1. Register an App in Azure Entra ID

1. Go to **Azure Portal → Microsoft Entra ID → App registrations → New registration**
2. Name: `Radar`
3. Redirect URI: `https://<your-radar-domain>/oauth2/callback`
4. Note the **Application (client) ID** and **Tenant ID**
5. Under **Certificates & secrets**, create a new client secret

### 2. Configure Helm Values

```yaml
auth:
  enabled: true
  required: true
  provider: azure

  clientId: "<application-client-id>"
  clientSecret: "<client-secret-value>"
  cookieSecret: "<generate-with-command-below>"

  emailDomains:
    - "yourcompany.com"

  azure:
    tenantId: "<tenant-id>"

  # Optional: restrict to specific groups
  # allowedGroups:
  #   - "k8s-admins"

  impersonation:
    enabled: false  # Enable for per-user RBAC
```

Generate a cookie secret:
```bash
python3 -c 'import os,base64; print(base64.urlsafe_b64encode(os.urandom(32)).decode())'
```

### 3. Deploy

```bash
helm upgrade --install radar ./deploy/helm/radar \
  -f my-values.yaml \
  --namespace radar --create-namespace
```

## Using an Existing Secret

For production, store credentials in a pre-existing Kubernetes Secret instead of passing them in `values.yaml`:

```bash
kubectl create secret generic radar-oauth2-credentials \
  --from-literal=client-id=<CLIENT_ID> \
  --from-literal=client-secret=<CLIENT_SECRET> \
  --from-literal=cookie-secret=<COOKIE_SECRET> \
  -n radar
```

Then configure:
```yaml
auth:
  enabled: true
  existingSecret: "radar-oauth2-credentials"
```

## Identity Providers

| Provider | `auth.provider` | Notes |
|----------|-----------------|-------|
| Azure Entra ID | `azure` | Set `auth.azure.tenantId` |
| Google | `google` | Uses Google Workspace |
| GitHub | `github` | Set `auth.allowedOrgs` if needed |
| GitLab | `gitlab` | Self-hosted or gitlab.com |
| Generic OIDC | `oidc` | Set `auth.oidc.issuerUrl` |

## User Impersonation (Phase 2)

When `auth.impersonation.enabled=true`, Radar forwards the authenticated user's identity to the Kubernetes API server using [impersonation headers](https://kubernetes.io/docs/reference/access-authn-authz/authentication/#user-impersonation). This means:

- **Each user's own RBAC permissions apply** instead of the ServiceAccount's permissions
- A read-only user can browse resources but cannot delete or edit them
- An admin user gets full access through the same Radar deployment
- All API calls are attributed to the actual user in K8s audit logs

### Prerequisites

The Radar ServiceAccount needs permission to impersonate users. This is automatically added to the ClusterRole when `auth.impersonation.enabled=true`:

```yaml
# Automatically added by Helm chart
- apiGroups: [""]
  resources: ["users", "groups", "serviceaccounts"]
  verbs: ["impersonate"]
```

### Important Notes

> [!WARNING]
> Impersonation gives the ServiceAccount the ability to act as any user. This is a **privileged permission**. Ensure your cluster RBAC policies are properly configured before enabling this.

> [!NOTE]
> When impersonation is enabled but a request has no authenticated user (e.g., local mode), Radar falls back to the ServiceAccount's own permissions.

## Audit Logging

When a user identity is present, Radar automatically logs all **mutating operations** (POST, PUT, DELETE) with structured audit entries:

```
[audit] user=john@company.com groups=[k8s-admins] method=DELETE path=/api/resources/pods/default/nginx resource=pods/default/nginx status=200 duration=45ms
```

GET requests are not logged to avoid excessive noise.

## Advanced: Extra OAuth2 Proxy Args

Pass additional arguments to the OAuth2 Proxy container:

```yaml
auth:
  oauth2Proxy:
    extraArgs:
      - "--session-store-type=redis"
      - "--redis-connection-url=redis://redis:6379"
```

## Troubleshooting

| Symptom | Cause | Fix |
|---------|-------|-----|
| 401 on all requests | `auth.required=true` but proxy not configured | Set credentials or disable auth |
| Login loops | Incorrect redirect URI | Ensure callback URL matches app registration |
| 403 after login | User not in `emailDomains` or `allowedGroups` | Update domain/group filters |
| Impersonation 403 | ServiceAccount lacks impersonate permission | Enable `auth.impersonation.enabled` in values |
