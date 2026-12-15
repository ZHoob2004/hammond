# OpenID Connect / Authelia

OIDC is optional. Local password login remains available, including when the provider is offline or misconfigured. Initialize Hammond with a local administrator before enabling SSO. Existing users can link their own provider identity, or the operator can explicitly enable automatic first-login linking, without creating a second account.

## Configuration

Set the Hammond environment variables listed in the README. The issuer must exactly match the discovery document issuer. Both the issuer and the public Hammond origin must use HTTPS; the public URL must be an origin, with no path or query. Do not set HAMMOND_INSECURE_HTTP for a production or OIDC-enabled deployment. TLS can terminate at the reverse proxy. Hammond uses the configured public origin, never an untrusted forwarded host, to construct the callback.

For example, register this confidential client under Authelia's existing identity_providers.oidc.clients configuration:

```yaml
identity_providers:
  oidc:
    clients:
      - client_id: hammond
        client_name: Hammond
        client_secret: '<Authelia-compatible hash of the client secret>'
        public: false
        authorization_policy: two_factor
        consent_mode: pre-configured
        pre_configured_consent_duration: 365d
        require_pkce: true
        pkce_challenge_method: S256
        redirect_uris:
          - https://hammond.example.com/api/auth/oidc/callback
        scopes:
          - openid
          - profile
          - email
        grant_types:
          - authorization_code
        response_types:
          - code
        response_modes:
          - query
        token_endpoint_auth_method: client_secret_basic
```

Supply the original plaintext secret (not the Authelia-side hash) to Hammond using HAMMOND_OIDC_CLIENT_SECRET. Replace the example domains with your actual origins. Restrict the client's authorization policy to the users/groups permitted to use Hammond. For information about secret hashes and client properties see the [Authelia client configuration](https://www.authelia.com/configuration/identity-providers/openid-connect/clients/) and [integration reference](https://www.authelia.com/integration/openid-connect/introduction/). Standard asymmetric signing algorithms are supported; RS256 is the expected default.

## Existing users and provisioning

### Automatic linking (optional)

Set HAMMOND_OIDC_AUTO_LINK=true to allow an otherwise unlinked identity to match exactly one existing local account by its verified email address, case-insensitively. The matching account must be active and have no existing OIDC identity, including one from another issuer. Ambiguous, disabled, deleted, and already-linked accounts are rejected; there is no fallback to provisioning when a match is rejected. No role, password, name, preference or ownership is changed. The new issuer/subject binding is permanent and later authentication never follows a changed email address.

Only enable this for an issuer whose authentication backend controls unique email attributes. Authelia currently assumes email_verified is true; it does not independently verify mailbox ownership. Ensure users cannot change their email to impersonate another local account, especially an administrator. Auto-linking and auto-provisioning are independent and both default to false.

### Manual linking (default)

1. Sign in using your existing local email and password.
2. Open Settings, locate the identity provider account panel, enter your current local password, and choose Link account.
3. Authenticate to Authelia. On return, the link is saved against your existing Hammond user ID.
4. Log out of Hammond, then sign in with Authelia.

Identity is the exact verified issuer/subject pair. Changing the provider's email does not change the local account or its ownership. Without automatic linking, a verified email match alone never links an existing account. An identity cannot be linked to a second user or replace another identity for the same issuer/user pair. Manual linking requires local password confirmation and the same live browser session throughout the flow. Administrators keep their local passwords for recovery.

If HAMMOND_OIDC_AUTO_PROVISION=true, an otherwise unknown identity with a verified, unused email can create a new ordinary USER account after an active local administrator exists. No password is installed for these users. Provider roles/groups do not elevate application permissions. Disabled and deleted linked users cannot sign in, and a matching deleted email is not reused. With provisioning disabled, existing linked accounts and eligible automatically linked accounts can sign in, but unknown email addresses cannot create accounts. Use the normal admin user list to disable unwanted accounts. Changing an issuer or provider subject requires deliberate account recovery; this version does not include an unlink/relink administration interface.

## Forward authentication and SSO

Authelia's reverse-proxy access-control rules and OIDC client authorization policies are independent. By default, Hammond does not trust reverse-proxy identity headers. OIDC does not require Authelia forward-auth middleware; its own authenticated sessions protect API resources. Prefer an unasserted route for OIDC and local-login fallback. A home-network forward-auth bypass does not bypass OIDC authentication.

[Trusted proxy authentication](proxy-auth.md) is an independent opt-in alternative. On requests that contain a valid trusted identity assertion, that identity is authoritative; do not start OIDC or route the OIDC callback through an asserting proxy route. Both methods can coexist with separate access routes that follow the canonical public origin and strip untrusted identity headers. For an OIDC-only installation leave proxy authentication disabled.

The login page offers a Sign in with Authelia button. With an existing Authelia session satisfying the client policy and remembered consent, the redirect normally requires no credentials. Hammond does not automatically initiate an OIDC redirect on first visit. Authelia's pre-configured consent can remember approval; implicit consent is available for trusted confidential clients but discouraged by Authelia. Its documentation distinguishes OIDC authorization policies from forward-auth access control. For different home/remote authentication levels, define a client-specific OIDC authorization policy using network rules; do not try to use an OIDC bypass policy.

## Session handling

The browser stores no bearer credentials in JavaScript storage. Local and OIDC login set host-only HttpOnly Secure SameSite=Lax access and refresh cookies. Cookie-authenticated mutations require the custom same-origin CSRF header. API clients can still use POST /api/login and the existing raw/Bearer Authorization header contract; no OIDC provider token is accepted as a Hammond credential. Browser session expiry and revocation use the #9 database session implementation.

The OIDC flow uses discovery, authorization code, S256 PKCE, single-use state, a separate browser binding cookie, nonce, issuer/audience/authorized-party/time and signature validation using go-oidc, and at_hash validation when present. Provider credentials are discarded after the exchange. State transactions expire after 10 minutes. Access and refresh cookies retain the application's existing maximum 72-hour/20-day server-side lifetimes. The refresh session cannot be extended by navigation.

Hammond logout revokes its local session and cancels any pending browser OIDC flow before clearing cookies. It can revoke a live access grant even if its refresh cookie is missing. If the database cannot confirm revocation, logout returns an error without discarding the credentials needed to retry. It intentionally does not log out the provider's global SSO session, which may be shared with other applications; a subsequent OIDC sign-in can reuse that provider session. Provider-wide/back-channel logout is not implemented. Local account disabling revokes local sessions independently of Authelia.

## Testing and upgrade

Startup adds OIDC identity/flow tables without replacing existing accounts or vehicles. Existing browser users sign in again after the cookie transition. For non-OIDC testing on HTTP, explicitly set HAMMOND_INSECURE_HTTP=true. The production image CI uses that opt-in on loopback; Go tests use a local TLS provider with a real RSA signing key and discovery/JWKS/token endpoints to validate the code flow and failure cases. A real Authelia deployment is the remaining interoperability test.

For an internet-facing deployment without forward-auth middleware, apply reverse-proxy rate limits to local password login (/api/login and /api/auth/browser/login), account-link initiation (/api/auth/oidc/link/start), and OIDC initiation (/api/auth/oidc/start). Keep the backend port private and do not cache authentication responses. The application's request/recovery logs omit request credentials, query strings and dynamic path parameters, and its SQL diagnostics omit interpolated parameters. Configure reverse-proxy logs to omit Cookie, Authorization, Set-Cookie and the OIDC callback query string as well.

Database backups include persistent sessions and identity links. If restoring an older database, invalidate restored auth_sessions, auth_access_tokens and oidc_flows before making the application reachable; an older snapshot may otherwise restore a revoked session or previous account state.

When validating a live deployment, test local login with Authelia stopped, linking an existing account, unchanged owner/admin privileges, OIDC logout, disabled-user rejection, and optional verified-email provisioning. Do not expose first-run initialization publicly before creating the local administrator.
