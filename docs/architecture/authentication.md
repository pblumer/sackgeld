# Authentication

Decision: ADR-0010. Implementation: `internal/identity`, HTTP flows in `internal/web`.

## Credentials
| Credential | Who | Storage |
|---|---|---|
| Passkey (WebAuthn, discoverable) | parents, children | public key credential JSON in `webauthn_credentials`, bound to a `devices` row |
| Device key (fallback) | child devices without passkey support | random 256-bit secret in HttpOnly cookie; SHA-256 in `devices.secret_hash` |
| Recovery codes | parents | 10 one-time codes, SHA-256 hashed in `recovery_codes` |
| Session token | everyone | random 256-bit cookie; SHA-256 in `sessions.token_hash` |

All tokens are generated with `crypto/rand` (`ids.Token`) and compared via hashes; no secret is stored in
plain text. RP ID and allowed origin derive from `SACKGELD_BASE_URL`.

## Flows

### Family setup (bootstrap)
```mermaid
sequenceDiagram
  participant O as Operator
  participant A as sackgeld-admin
  participant P as Parent browser
  participant S as Server
  O->>A: setup-link
  A->>S: insert invitation(kind=family_setup, hash, expiry)
  A-->>O: https://host/setup?token=…
  O->>P: open link
  P->>S: family name, parent name
  S->>P: WebAuthn creation options (challenge in auth_ceremonies)
  P->>S: attestation
  S->>S: verify, create family+parent+device+credential, mark invitation used (one tx)
  S-->>P: session cookie + recovery codes (shown once)
```

### Device onboarding (QR)
1. A parent creates a `device` invitation for a child (or for themselves): 15 minutes, single use.
2. The QR code encodes `BASE_URL/join?token=<token>`; the token is never stored in clear.
3. The device opens the link and registers a passkey. For child devices only, the page also offers
   "Ohne Passkey verbinden" (connect without a passkey), which issues a revocable device key instead.
4. Redemption, device creation and `used_at` happen atomically; expired, revoked or used tokens fail.

### Sign-in
Discoverable passkey login (no username). Device-key cookies authenticate directly if the device is not
revoked. Successful login creates a new session (rotation) and is audited; failures are rate-limited.

### Recovery
A parent enters a recovery code → a short-lived recovery session allows registering a new passkey; the code is
consumed, the event is audited, and the parent is prompted to revoke old devices and regenerate codes.
Children are recovered by a parent issuing a new QR invitation and revoking the lost device.

## Sessions and CSRF
- Cookie: `__Host-sg_session` on HTTPS (`Secure`, `Path=/`), `HttpOnly`, `SameSite=Lax`; plain name in
  local development over http://localhost.
- Absolute and idle expiry with sliding refresh (`last_seen_at`); revocation per session, per device and on
  member deactivation. Principal reloaded from the database on every request.
- CSRF: per-session secret; token required (form field or `X-CSRF-Token`) on POST/PUT/PATCH/DELETE;
  additionally `Origin`/`Sec-Fetch-Site` must match.
- Logout revokes the session and sends `Clear-Site-Data`.

## Rate limiting
`rate_limits` table, fixed windows keyed by action and client address / account; applied to login, setup,
invitation redemption and recovery.
