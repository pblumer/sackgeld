# ADR-0010: Authentication and passkeys

- Status: Accepted
- Date: 2026-12-14

## Context
Passwords are a poor fit for children; e-mail must not be required.

## Decision
- **Passkeys (WebAuthn)** are the primary credential, implemented with `go-webauthn/webauthn`. RP ID and
  origin derive from `SACKGELD_BASE_URL`; discoverable credentials (usernameless sign-in). Ceremony state
  (challenge) is stored server-side in `auth_ceremonies`, bound to a random cookie and short-lived.
- **Bootstrap:** no public registration by default. `sackgeld-admin setup-link` creates a single-use
  `family_setup` invitation; the first parent creates the family and registers a passkey.
- **Invitations:** parent invitations and device invitations (QR code) are random 256-bit tokens stored as
  SHA-256 hashes, scoped (kind, family, user, children), single-use and short-lived (device: 15 minutes).
  Redemption is atomic (`used_at` set in the same transaction); replays and expired tokens fail.
- **Child device fallback:** where passkeys are unavailable, onboarding issues a random device key stored in
  an HttpOnly cookie and hashed in `devices.secret_hash`. It is bound to one device record and revocable.
- **Recovery:** parents receive 10 one-time recovery codes (high entropy, SHA-256 hashed, shown once).
  A code lets the parent register a new passkey; use is audited and other sessions may be revoked.
  Children recover via a new QR invitation created by a parent (parent-assisted).
- **Sessions:** 256-bit random token in a cookie (`__Host-` prefix and `Secure` on HTTPS, HttpOnly,
  SameSite=Lax), stored hashed with expiry, sliding refresh, revocation, rotation on login. CSRF: synchronizer
  token derived per session (HMAC) required on all unsafe methods, plus Origin/Sec-Fetch-Site checks.
- DB-backed fixed-window rate limits on sign-in, invitation redemption and recovery.

## Considered alternatives
- Passwords (+TOTP): weak for children, reset requires e-mail.
- Magic links: require e-mail.
- External IdP (Keycloak, OAuth): additional infrastructure and third parties.

## Rationale
Passkeys are phishing-resistant and child-friendly; fallbacks remain within the application.

## Consequences
HTTPS is mandatory in production (WebAuthn requires a secure context; localhost is allowed in development).
Changing the domain invalidates passkeys (RP ID) — documented for operators.

## Risks
Device-key cookies can be copied from an unlocked device; mitigated by revocation, per-device listing and
limited child permissions.

## Related decisions
ADR-0009, ADR-0013, ADR-0015.
