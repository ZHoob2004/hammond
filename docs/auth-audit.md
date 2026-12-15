# Authentication and authorization audit (#9)

This change is the prerequisite for optional OpenID Connect (#6).

## Findings and controls

| Area | Previous behavior | New behavior |
| --- | --- | --- |
| Tokens | Legacy JWT parsing, shared signing secret, ambiguous access/refresh token use and unsafe claim assertions | Independent 256-bit random access/refresh credentials; exact token-type validation; digest-only persistent storage; live account and session lookup |
| Expiration and revocation | Refresh depended on an access token; logout was client-only; disabled users could retain credentials | Refresh without access; 20-day absolute session lifetime, access grants at most 72 hours; session revocation on logout and all-session revocation on password change or disabling |
| Setup | Separate initialization writes; nil optional fields; count errors not handled; legacy import could install a shared known password | Atomic bootstrap; fail-closed count including deleted users; serialized initialization; opt-in, exact configured Clarkson DSN and compatible password hashes only |
| Vehicle authorization | Many handlers trusted arbitrary vehicle IDs or body IDs | Active membership for reads and transaction writes, ownership for vehicle update/delete/share/transfer/bulk correction; nested transaction belongs to route; explicit driver attribution |
| Roles | Site-wide settings writable by ordinary users; role could be missing | Admin-only global mutations and account management; validated role; directory-only IDs/names for non-admins |
| Files and receipts | Global receipt endpoints, direct unauthenticated assets, arbitrary attachment IDs and query credentials | Receipt-owner checks, membership or uploader access for files, no static data directory or query credentials, safe inline image types only, no-store and no-referrer |
| Client | Cross-account cache and late refresh risks | Clear private caches on session changes, discard stale responses, use header-authenticated file requests |

## Intended permissions

An active shared driver can read a vehicle, record or edit its transactions for associated drivers, and upload/read its attachments. Historical original attribution is retained even if that driver is later removed. Only an active owner can change vehicle metadata, delete it, manage sharing or transfer ownership. A transfer requires an already-associated active target. Administrators can manage local accounts and site defaults but are not automatically vehicle members. Ordinary users can list active directory names/IDs so that non-admin vehicle owners can share their vehicles.

## Session design

Access and refresh values remain opaque to the existing client. Refresh is absolute, not sliding, and can renew an expired access grant. A valid access grant for the same live session is reused when possible; otherwise a new grant is created, with older grants expiring naturally. The refresh credential is reusable until its absolute expiration or revocation, rather than rotated on every page navigation (which would race simultaneous browser requests). All grants require a live parent session and active account. No JWT signing secret or third-party JWT parser is needed for local sessions.

## Follow-up and limits

- #6 replaces JavaScript-stored browser credentials with HttpOnly cookies and adds optional OIDC discovery, code + PKCE, state/nonce and explicit issuer/subject links. Local API bearer login remains available. See [OIDC configuration](oidc.md).
- Browser logout requires server confirmation because JavaScript cannot remove HttpOnly cookies. Reusable refresh tokens are bearer credentials until revoked/expired. Provider SSO is independent of the Hammond session.
- Keep first-run setup reachable only by trusted operators until initialized; configure HTTPS and request rate limiting at the reverse proxy. This audit is not a complete dependency or penetration audit.
- Clarkson compatibility with real installations is not verified by the synthetic CI fixture. Non-bcrypt legacy migration must be redesigned rather than silently assigning default passwords.
- Existing API clients using JWT-specific decoding or attachment query tokens need to update; local account data and vehicle records are retained.


## Final OIDC review

The OIDC branch uses a fixed configured HTTPS origin, strict provider verification, browser-bound single-use authorization state, S256 PKCE, explicit/opt-in verified-email account linking, and current database roles and membership on every authenticated request. Browser logout and replacement revoke all presented live local sessions before clearing/replacing cookies and cancel pending OIDC flow state. A revocation error is reported without discarding the credentials necessary for a retry.

The legacy Gin panic-recovery request dump and GORM interpolated SQL logging have been replaced with redacted diagnostics. Automatic router redirects and forwarded client-IP interpretation are disabled. This is application-level hardening, not a complete audit of the pinned legacy dependencies; keep the backend behind a TLS reverse proxy with rate limits. Provider-wide logout and live revalidation of the external provider session remain intentionally outside the current implementation.


## Trusted proxy SSO (#39)

The optional trusted-header mode is disabled by default. The peer trust check uses the actual TCP remote address, never forwarded IP headers. Duplicate, malformed or untrusted assertions fail closed. A missing assertion is not authentication. Only a CSRF-protected browser session exchange may automatically enroll an asserted user; subsequent requests resolve the immutable namespace/username binding and active local user without issuing Hammond bearer sessions. Local role and object permissions remain authoritative. A nonsecret context marker prevents an already rendered page from silently acting as another asserted user. Manual linking requires the trusted assertion and a freshly verified existing local password. Proxy and OIDC identities are stored independently.

The operator must strip client-supplied identity headers on every route and isolate the backend to dedicated trusted proxy peers. Proxy authentication is not cryptographic proof of identity independent of that trust boundary. See [proxy deployment instructions](proxy-auth.md) for configuration, precedence and provider-managed logout.
