# Trusted reverse-proxy authentication

This mode supports Authelia ForwardAuth, or another authentication proxy capable of supplying a stable username and trusted email. It is independent of OIDC and local password authentication.

## Configure Hammond

```yaml
environment:
  HAMMOND_PUBLIC_URL: "https://hammond.example.com"
  HAMMOND_PROXY_AUTH_ENABLED: "true"
  HAMMOND_PROXY_AUTH_TRUSTED_PROXIES: "172.20.0.2/32"
  HAMMOND_PROXY_AUTH_NAMESPACE: "authelia"
  HAMMOND_PROXY_AUTH_USER_HEADER: "Remote-User"
  HAMMOND_PROXY_AUTH_EMAIL_HEADER: "Remote-Email"
  HAMMOND_PROXY_AUTH_AUTO_LINK: "true"
  HAMMOND_PROXY_AUTH_AUTO_PROVISION: "false"
  HAMMOND_OIDC_ENABLED: "false"
```

Set the trusted proxy list to the immediate TCP peer addresses that Hammond actually sees. The example uses one static Traefik IPv4 address; use your own. IPv4 and IPv6 addresses or explicit CIDRs are supported. Do not trust a shared Docker bridge, Kubernetes pod CIDR or general client subnet. An empty or invalid allowlist, all-address prefix, invalid identity header name, or missing HTTPS origin prevents startup when proxy auth is enabled. The backend connection from Traefik can be HTTP on an isolated network; the browser-facing public URL must be HTTPS. Do not set HAMMOND_INSECURE_HTTP=true in this mode.

Proxy auth and both enrollment options default to disabled. Namespace and header names are configurable; custom names must begin with Remote-, X-Auth-, X-Remote-, or X-Authenticated- and use letters, digits and hyphens. Strip the exact configured headers in your proxy. Keep the namespace and username scheme stable across deployments. Optionally configure HAMMOND_PROXY_AUTH_LOGOUT_URL to a trusted HTTPS provider sign-out URL; Hammond does not guess an Authelia portal URL or claim to terminate its session.

## Configure Traefik and Authelia

The backend must not be directly reachable by clients or untrusted containers. Avoid publishing Hammond's container port; place the proxy and Hammond on a dedicated restricted network, use a static proxy address or otherwise enforce the actual trusted peers, and apply equivalent firewall/NetworkPolicy restrictions. Restrict the provider's authenticated email attributes to the identity administrator and ensure usernames are stable, unique and not reassigned to another person.

A minimal Traefik dynamic file example (adapt the existing service/router configuration):

```yaml
http:
  middlewares:
    hammond-strip-identity:
      headers:
        customRequestHeaders:
          Remote-User: ""
          Remote-Email: ""
          Remote-Name: ""
          Remote-Groups: ""
    hammond-forward-auth:
      forwardAuth:
        address: "http://authelia:9091/api/authz/forward-auth"
        trustForwardHeader: false
        authResponseHeaders:
          - Remote-User
          - Remote-Email
  routers:
    hammond:
      rule: "Host(`hammond.example.com`)"
      entryPoints:
        - websecure
      tls: {}
      middlewares:
        - hammond-strip-identity
        - hammond-forward-auth
      service: hammond
  services:
    hammond:
      loadBalancer:
        servers:
          - url: "http://hammond:3000"
```

The strip middleware **must run before** forward authentication. It removes incoming client assertions even when the provider returns no user identity. ForwardAuth copies only the authenticated response headers to the upstream request. Configure Traefik's entry-point forwarded-header trust appropriately for any actual upstream proxies; newer Traefik versions deprecate the per-middleware trustForwardHeader option in favor of entry-point trust configuration. Do not enable permissive CORS, cache private API responses, or add synthetic Remote-User headers on bypass routes.

In Authelia, place a Hammond-specific policy above broader matching bypass rules, for example:

```yaml
access_control:
  rules:
    - domain: "hammond.example.com"
      policy: two_factor
    # Existing wider rules, including LAN bypass rules, follow.
```

A network-scoped one_factor rule can be used at home if appropriate; a bypass is not an authenticated user and will not produce transparent Hammond login. Keep all other existing Authelia settings. No OIDC client registration is required for trusted-header mode.

Official references: [Authelia trusted-header SSO](https://www.authelia.com/integration/trusted-header-sso/introduction/), [Authelia Traefik integration](https://www.authelia.com/integration/proxies/traefik/), [Traefik headers](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/headers/), and [Traefik ForwardAuth](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/forwardauth/).

## Account linking and authentication precedence

Initialize a local administrator first. With automatic linking enabled, the first authenticated browser session matches one active local user by its unique trusted email (case-insensitive), then saves a permanent binding of namespace + exact, case-sensitive proxy username to local user ID. Subsequent requests use that binding rather than email. A changed email never remaps an account. Disabled/deleted accounts, ambiguous emails and attempts to replace a binding are denied. Proxy bindings and OIDC issuer/subject bindings are distinct: an existing OIDC-linked account may also be linked to the trusted proxy. Roles, preferences, password and vehicle ownership are not modified. Remote-Groups and Remote-Name do not determine authorization.

With automatic linking disabled, an unlinked authenticated user sees a local-password confirmation form. Enter the email and password of the existing Hammond account to explicitly link the asserted proxy identity. This requires proof of both identities, does not issue a separate bearer session, and cannot overwrite a link. Automatic provisioning is separately opt-in and creates only a USER with no local password, no vehicles and site default preferences. No account is provisioned over an existing or reserved email. There is not yet a UI to remove or migrate a proxy identity binding; deliberate operator recovery is required if the provider's username/namespace changes.

A valid assertion is authoritative on that route. Missing assertions allow normal local or OIDC auth; malformed or untrusted assertions fail closed. A valid assertion with an explicit Authorization bearer header is rejected rather than choosing between conflicting identities. On an asserted browser route, the native password form links the local account instead of issuing a local session. Independent local/OIDC login and OIDC callbacks must use an unasserted route. For recovery during an Authelia outage, plan a private route to the canonical HTTPS origin without ForwardAuth, always stripping identity headers, or disable proxy mode and remove ForwardAuth temporarily. Enabling both methods does not require treating the same request as two identities. API bearer clients should use an unasserted route.

## Session behavior and security

The browser validates its session automatically on entry and navigation. Successful proxy authentication returns only local profile metadata and a nonsecret context ID (X-Hammond-Session). Every protected API request requires the current trusted assertion and matching context ID; the context ID alone never authenticates. Mutations also require the existing same-origin CSRF header. The context check rejects stale UI requests when an external account switches or the identity disappears. Changing to proxy auth revokes any presented local browser session and pending OIDC flow. No separate Hammond bearer session or auth cookie is issued by proxy mode. The proxy must authenticate **every** upstream API request, including attachment downloads. Do not cache its authorization results across users or after logout.

When the proxy identity is no longer present, access through that proxy context stops on the next request. The Sign out at proxy action clears Hammond's local browser state and either navigates to the configured logout URL or instructs the user to sign out at the proxy. Hammond cannot invalidate the upstream authentication session itself. As long as the upstream identity remains authenticated, returning to Hammond can sign in transparently again.

## Testing and upgrade

The additive proxy_identities table is created automatically. Existing local and OIDC sessions are unaffected while proxy authentication is disabled. CI tests exercise invalid trust configuration, actual peer vs forwarded addresses, duplicate/malformed assertions, binding collisions, disabled/deleted accounts, manual link and auto-provisioning, cross-user resource access, CSRF and local/OIDC coexistence. The production-image browser regression uses an isolated synthetic HTTPS proxy; real Traefik/Authelia interoperability remains deployment validation.

Before exposing a deployment, verify that an unauthenticated/bypassed request cannot access /api/me even when supplied with a forged Remote-User header, that a valid proxy login shows the expected existing account, that other users cannot access its vehicles or receipts, and that signing out at Authelia removes access. Retain a local administrator recovery path.
