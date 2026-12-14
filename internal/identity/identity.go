// Package identity implements authentication: passkeys (WebAuthn), device keys
// for devices without passkey support, sessions, invitations (family setup,
// parent invitations, QR-code device onboarding), recovery codes and device
// management.
package identity

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pblumer/sackgeld/internal/family"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pblumer/sackgeld/internal/audit"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/platform/clock"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

// Durations.
const (
	SessionIdle       = 30 * 24 * time.Hour
	SessionAbsolute   = 90 * 24 * time.Hour
	CeremonyTTL       = 5 * time.Minute
	DeviceInviteTTL   = 15 * time.Minute
	ParentInviteTTL   = 72 * time.Hour
	SetupInviteTTL    = 24 * time.Hour
	RecoveryCodeCount = 10
)

// Errors.
var (
	ErrInvalidInvitation = errors.New("invitation is invalid, expired or already used")
	ErrInvalidSession    = errors.New("invalid session")
	ErrInvalidCeremony   = errors.New("authentication ceremony expired or invalid")
	ErrAuthFailed        = errors.New("authentication failed")
	ErrInvalidRecovery   = errors.New("invalid recovery code")
	ErrCurrentDevice     = errors.New("the current device cannot be revoked here; sign out instead")
)

// Service implements identity operations.
type Service struct {
	Pool     *pgxpool.Pool
	WebAuthn *webauthn.WebAuthn
	Clock    clock.Clock
}

// NewWebAuthn configures WebAuthn for the public base URL (origin and RP ID).
func NewWebAuthn(rpID, origin string) (*webauthn.WebAuthn, error) {
	return webauthn.New(&webauthn.Config{
		RPID:          rpID,
		RPDisplayName: "Sackgeld",
		RPOrigins:     []string{origin},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationPreferred,
		},
		AttestationPreference: protocol.PreferNoAttestation,
	})
}

// waUser adapts a user to webauthn.User.
type waUser struct {
	handle []byte
	name   string
	creds  []webauthn.Credential
}

func (u *waUser) WebAuthnID() []byte                         { return u.handle }
func (u *waUser) WebAuthnName() string                       { return u.name }
func (u *waUser) WebAuthnDisplayName() string                { return u.name }
func (u *waUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

// ---------------------------------------------------------------------------
// Invitations
// ---------------------------------------------------------------------------

// Invitation is a pending invitation.
type Invitation struct {
	ID        ids.UUID
	Kind      string
	FamilyID  ids.UUID
	UserID    ids.UUID
	UserName  string
	UserRole  string
	ChildIDs  []ids.UUID
	CreatedBy ids.UUID
	ExpiresAt time.Time
	CreatedAt time.Time
}

// CreateSetupInvitation creates a one-time family setup link (admin CLI).
func (s *Service) CreateSetupInvitation(ctx context.Context) (string, error) {
	token := ids.Token(32)
	_, err := s.Pool.Exec(ctx, `INSERT INTO invitations (id, kind, token_hash, expires_at) VALUES ($1, 'family_setup', $2, $3)`,
		ids.New(), ids.Hash(token), s.Clock.Now().Add(SetupInviteTTL))
	return token, err
}

// CreateParentInvitation invites another parent with access to the given children.
func (s *Service) CreateParentInvitation(ctx context.Context, p authz.Principal, children []ids.UUID) (string, Invitation, error) {
	if err := p.RequireParent(); err != nil {
		return "", Invitation{}, err
	}
	for _, c := range children {
		if err := p.RequireParentOf(c); err != nil {
			return "", Invitation{}, err
		}
	}
	return s.createInvitation(ctx, p, "parent", ids.UUID{}, children, ParentInviteTTL)
}

// CreateDeviceInvitation creates a short-lived QR-code invitation to connect a new
// device for a child (parents only) or for the parent themself.
func (s *Service) CreateDeviceInvitation(ctx context.Context, p authz.Principal, user ids.UUID) (string, Invitation, error) {
	if user != p.UserID {
		if err := p.Require(authz.ManageDevices, user); err != nil {
			return "", Invitation{}, err
		}
	} else if err := p.RequireParent(); err != nil {
		return "", Invitation{}, err
	}
	return s.createInvitation(ctx, p, "device", user, nil, DeviceInviteTTL)
}

func (s *Service) createInvitation(ctx context.Context, p authz.Principal, kind string, user ids.UUID, children []ids.UUID, ttl time.Duration) (string, Invitation, error) {
	token := ids.Token(32)
	inv := Invitation{ID: ids.New(), Kind: kind, FamilyID: p.FamilyID, UserID: user, ChildIDs: children, CreatedBy: p.UserID, ExpiresAt: s.Clock.Now().Add(ttl)}
	if inv.ChildIDs == nil {
		inv.ChildIDs = []ids.UUID{}
	}
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		// Only one open device invitation per user: older ones are revoked.
		if kind == "device" {
			if _, err := tx.Exec(ctx, `UPDATE invitations SET revoked_at = now() WHERE kind = 'device' AND user_id = $1 AND used_at IS NULL AND revoked_at IS NULL`, user); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO invitations (id, kind, family_id, user_id, child_ids, token_hash, created_by, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, inv.ID, kind, p.FamilyID, user, inv.ChildIDs, ids.Hash(token), p.UserID, inv.ExpiresAt); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "invitation.create", TargetType: kind, TargetID: ids.String(user)})
	})
	return token, inv, err
}

// LookupInvitation returns a valid invitation for a token without consuming it.
func (s *Service) LookupInvitation(ctx context.Context, token string) (Invitation, error) {
	return lookupInvitation(ctx, s.Pool, ids.Hash(token), s.Clock.Now(), false)
}

func lookupInvitation(ctx context.Context, q db.Querier, hash []byte, now time.Time, lock bool) (Invitation, error) {
	var inv Invitation
	sql := `SELECT i.id, i.kind, i.family_id, i.user_id, coalesce(u.display_name, ''), coalesce(u.role, ''), i.child_ids, i.created_by, i.expires_at, i.created_at
		FROM invitations i LEFT JOIN users u ON u.id = i.user_id
		WHERE i.token_hash = $1 AND i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > $2
		AND (i.user_id IS NULL OR u.status = 'active')`
	if lock {
		sql += ` FOR UPDATE OF i`
	}
	err := q.QueryRow(ctx, sql, hash, now).Scan(&inv.ID, &inv.Kind, &inv.FamilyID, &inv.UserID, &inv.UserName, &inv.UserRole, &inv.ChildIDs, &inv.CreatedBy, &inv.ExpiresAt, &inv.CreatedAt)
	if err != nil {
		return Invitation{}, ErrInvalidInvitation
	}
	return inv, nil
}

// consumeInvitation atomically marks an invitation used (single use).
func consumeInvitation(ctx context.Context, tx pgx.Tx, id, user ids.UUID, now time.Time) error {
	tag, err := tx.Exec(ctx, `UPDATE invitations SET used_at = $3, used_by = $2 WHERE id = $1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at > $3`, id, user, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidInvitation
	}
	return nil
}

// OpenInvitations lists unused, unexpired invitations created in the family.
func (s *Service) OpenInvitations(ctx context.Context, p authz.Principal) ([]Invitation, error) {
	if err := p.RequireParent(); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT i.id, i.kind, i.family_id, i.user_id, coalesce(u.display_name, ''), coalesce(u.role, ''), i.child_ids, i.created_by, i.expires_at, i.created_at
		FROM invitations i LEFT JOIN users u ON u.id = i.user_id
		WHERE i.family_id = $1 AND i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > $2
		AND (i.user_id IS NULL OR i.user_id = $3 OR i.user_id = ANY($4)) ORDER BY i.created_at DESC`, p.FamilyID, s.Clock.Now(), p.UserID, p.Children)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invitation
	for rows.Next() {
		var inv Invitation
		if err := rows.Scan(&inv.ID, &inv.Kind, &inv.FamilyID, &inv.UserID, &inv.UserName, &inv.UserRole, &inv.ChildIDs, &inv.CreatedBy, &inv.ExpiresAt, &inv.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// RevokeInvitation revokes an open invitation of the family.
func (s *Service) RevokeInvitation(ctx context.Context, p authz.Principal, id ids.UUID) error {
	if err := p.RequireParent(); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE invitations SET revoked_at = now() WHERE family_id = $1 AND id = $2 AND used_at IS NULL
		AND (user_id IS NULL OR user_id = $3 OR user_id = ANY($4))`, p.FamilyID, id, p.UserID, p.Children)
	return err
}

// ---------------------------------------------------------------------------
// Ceremonies (WebAuthn challenge state)
// ---------------------------------------------------------------------------

// ceremony is stored server-side and referenced by a random cookie token.
type ceremony struct {
	Session webauthn.SessionData `json:"session"`
	// Registration context
	InvitationToken string `json:"inv,omitempty"`
	Purpose         string `json:"purpose"`
	UserID          string `json:"user_id,omitempty"`
	Handle          []byte `json:"handle,omitempty"`
	FamilyName      string `json:"family_name,omitempty"`
	DisplayName     string `json:"display_name,omitempty"`
	Locale          string `json:"locale,omitempty"`
	DeviceName      string `json:"device_name,omitempty"`
}

func (s *Service) storeCeremony(ctx context.Context, c ceremony) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	token := ids.Token(32)
	now := s.Clock.Now()
	if _, err := s.Pool.Exec(ctx, `DELETE FROM auth_ceremonies WHERE expires_at < $1`, now); err != nil {
		return "", err
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO auth_ceremonies (id, token_hash, purpose, data, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		ids.New(), ids.Hash(token), c.Purpose, b, now.Add(CeremonyTTL))
	return token, err
}

// takeCeremony loads and deletes a ceremony (single use).
func (s *Service) takeCeremony(ctx context.Context, token, purpose string) (ceremony, error) {
	var c ceremony
	var data []byte
	err := s.Pool.QueryRow(ctx, `DELETE FROM auth_ceremonies WHERE token_hash = $1 AND purpose = $2 AND expires_at > $3 RETURNING data`,
		ids.Hash(token), purpose, s.Clock.Now()).Scan(&data)
	if err != nil {
		return c, ErrInvalidCeremony
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, ErrInvalidCeremony
	}
	return c, nil
}

// ---------------------------------------------------------------------------
// Registration
// ---------------------------------------------------------------------------

// RegistrationStart describes what is being registered.
type RegistrationStart struct {
	// Purpose: setup (new family), parent (invited parent), device (invited device), add (signed-in user adds a passkey).
	Purpose         string
	InvitationToken string
	FamilyName      string
	DisplayName     string
	Locale          string
	DeviceName      string
	Principal       *authz.Principal
}

// BeginRegistration validates the context and returns WebAuthn creation options
// plus a ceremony token to be stored in an HttpOnly cookie.
func (s *Service) BeginRegistration(ctx context.Context, in RegistrationStart) (*protocol.CredentialCreation, string, error) {
	c := ceremony{Purpose: "register:" + in.Purpose, InvitationToken: in.InvitationToken, Locale: in.Locale, DeviceName: cleanDeviceName(in.DeviceName)}
	user := &waUser{}
	switch in.Purpose {
	case "setup", "parent":
		inv, err := s.LookupInvitation(ctx, in.InvitationToken)
		if err != nil || (in.Purpose == "setup") != (inv.Kind == "family_setup") || (in.Purpose == "parent" && inv.Kind != "parent") {
			return nil, "", ErrInvalidInvitation
		}
		name := strings.TrimSpace(in.DisplayName)
		if name == "" || len([]rune(name)) > 60 {
			return nil, "", fmt.Errorf("name required")
		}
		if in.Purpose == "setup" {
			fn := strings.TrimSpace(in.FamilyName)
			if fn == "" || len([]rune(fn)) > 80 {
				return nil, "", fmt.Errorf("family name required")
			}
			c.FamilyName = fn
		}
		c.DisplayName = name
		c.UserID = ids.String(ids.New())
		c.Handle = randomHandle()
		user.handle, user.name = c.Handle, name
	case "device":
		inv, err := s.LookupInvitation(ctx, in.InvitationToken)
		if err != nil || inv.Kind != "device" {
			return nil, "", ErrInvalidInvitation
		}
		u, err := s.loadWAUser(ctx, inv.UserID)
		if err != nil {
			return nil, "", ErrInvalidInvitation
		}
		c.UserID = ids.String(inv.UserID)
		user = u
	case "add":
		if in.Principal == nil {
			return nil, "", ErrInvalidSession
		}
		u, err := s.loadWAUser(ctx, in.Principal.UserID)
		if err != nil {
			return nil, "", err
		}
		c.UserID = ids.String(in.Principal.UserID)
		user = u
	default:
		return nil, "", ErrInvalidCeremony
	}
	exclude := make([]protocol.CredentialDescriptor, 0, len(user.creds))
	for _, cr := range user.creds {
		exclude = append(exclude, cr.Descriptor())
	}
	creation, sess, err := s.WebAuthn.BeginRegistration(user, webauthn.WithExclusions(exclude))
	if err != nil {
		return nil, "", err
	}
	c.Session = *sess
	token, err := s.storeCeremony(ctx, c)
	return creation, token, err
}

func randomHandle() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

func cleanDeviceName(n string) string {
	n = strings.TrimSpace(n)
	if n == "" {
		n = "Gerät"
	}
	if r := []rune(n); len(r) > 60 {
		n = string(r[:60])
	}
	return n
}

func (s *Service) loadWAUser(ctx context.Context, user ids.UUID) (*waUser, error) {
	u := &waUser{}
	if err := s.Pool.QueryRow(ctx, `SELECT webauthn_handle, display_name FROM users WHERE id = $1 AND status = 'active'`, user).Scan(&u.handle, &u.name); err != nil {
		return nil, db.NotFound(err)
	}
	rows, err := s.Pool.Query(ctx, `SELECT c.credential FROM webauthn_credentials c JOIN devices d ON d.id = c.device_id
		WHERE c.user_id = $1 AND d.revoked_at IS NULL`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var cr webauthn.Credential
		if err := json.Unmarshal(raw, &cr); err != nil {
			return nil, err
		}
		u.creds = append(u.creds, cr)
	}
	return u, rows.Err()
}

// Login is the result of a successful authentication or registration.
type Login struct {
	UserID       ids.UUID
	FamilyID     ids.UUID
	DeviceID     ids.UUID
	SessionToken string
	// RecoveryCodes are returned once for newly registered parents.
	RecoveryCodes []string
	// DeviceSecret is set for device-key registrations (stored in a long-lived cookie).
	DeviceSecret string
}

// FinishRegistration verifies the authenticator response, creates the account or
// device inside one transaction, consumes the invitation and opens a session.
func (s *Service) FinishRegistration(ctx context.Context, purpose, ceremonyToken string, parsed *protocol.ParsedCredentialCreationData, meta ClientMeta) (Login, error) {
	c, err := s.takeCeremony(ctx, ceremonyToken, "register:"+purpose)
	if err != nil {
		return Login{}, err
	}
	var user *waUser
	userID, _ := ids.Parse(c.UserID)
	switch purpose {
	case "setup", "parent":
		user = &waUser{handle: c.Handle, name: c.DisplayName}
	default:
		if user, err = s.loadWAUser(ctx, userID); err != nil {
			return Login{}, ErrAuthFailed
		}
	}
	cred, err := s.WebAuthn.CreateCredential(user, c.Session, parsed)
	if err != nil {
		return Login{}, ErrAuthFailed
	}
	credJSON, err := json.Marshal(cred)
	if err != nil {
		return Login{}, err
	}
	var out Login
	now := s.Clock.Now()
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		out = Login{UserID: userID}
		switch purpose {
		case "setup":
			inv, err := lookupInvitation(ctx, tx, ids.Hash(c.InvitationToken), now, true)
			if err != nil || inv.Kind != "family_setup" {
				return ErrInvalidInvitation
			}
			fam, _, err := family.CreateFamilyWithParent(ctx, tx, c.FamilyName, c.DisplayName, c.Locale, false, userID, c.Handle)
			if err != nil {
				return err
			}
			out.FamilyID = fam
			if err := consumeInvitation(ctx, tx, inv.ID, userID, now); err != nil {
				return err
			}
		case "parent":
			inv, err := lookupInvitation(ctx, tx, ids.Hash(c.InvitationToken), now, true)
			if err != nil || inv.Kind != "parent" {
				return ErrInvalidInvitation
			}
			out.FamilyID = inv.FamilyID
			if err := family.InsertUserWithHandle(ctx, tx, inv.FamilyID, userID, authz.Parent, c.DisplayName, c.Locale, "", c.Handle); err != nil {
				return err
			}
			// Grant access only to invited children that still belong to the family.
			if _, err := tx.Exec(ctx, `INSERT INTO child_access (family_id, child_id, parent_id, granted_by)
				SELECT $1, u.id, $2, $3 FROM users u WHERE u.family_id = $1 AND u.role = 'child' AND u.id = ANY($4)
				ON CONFLICT DO NOTHING`, inv.FamilyID, userID, inv.CreatedBy, inv.ChildIDs); err != nil {
				return err
			}
			if err := consumeInvitation(ctx, tx, inv.ID, userID, now); err != nil {
				return err
			}
		case "device":
			inv, err := lookupInvitation(ctx, tx, ids.Hash(c.InvitationToken), now, true)
			if err != nil || inv.Kind != "device" || inv.UserID != userID {
				return ErrInvalidInvitation
			}
			out.FamilyID = inv.FamilyID
			if err := consumeInvitation(ctx, tx, inv.ID, userID, now); err != nil {
				return err
			}
		case "add":
			if err := tx.QueryRow(ctx, `SELECT family_id FROM users WHERE id = $1 AND status = 'active'`, userID).Scan(&out.FamilyID); err != nil {
				return ErrAuthFailed
			}
		default:
			return ErrInvalidCeremony
		}
		out.DeviceID = ids.New()
		if _, err := tx.Exec(ctx, `INSERT INTO devices (id, family_id, user_id, name, kind, last_seen_at) VALUES ($1, $2, $3, $4, 'passkey', now())`,
			out.DeviceID, out.FamilyID, userID, c.DeviceName); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO webauthn_credentials (id, family_id, user_id, device_id, credential_id, credential) VALUES ($1,$2,$3,$4,$5,$6)`,
			ids.New(), out.FamilyID, userID, out.DeviceID, cred.ID, credJSON); err != nil {
			if db.IsUniqueViolation(err, "") {
				return ErrAuthFailed
			}
			return err
		}
		if purpose == "setup" || purpose == "parent" {
			codes, err := replaceRecoveryCodes(ctx, tx, out.FamilyID, userID)
			if err != nil {
				return err
			}
			out.RecoveryCodes = codes
		}
		if purpose != "add" {
			token, err := createSession(ctx, tx, out.FamilyID, userID, out.DeviceID, now)
			if err != nil {
				return err
			}
			out.SessionToken = token
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: out.FamilyID, ActorID: userID, Action: "auth.passkey_registered",
			TargetType: "device", TargetID: ids.String(out.DeviceID), Details: map[string]any{"purpose": purpose, "ua": meta.UserAgentFamily}})
	})
	return out, err
}

// RegisterDeviceKey connects a device without passkey support using a device
// invitation (child devices). A random device secret is returned for an HttpOnly
// cookie; only its hash is stored. The device can be revoked by parents.
func (s *Service) RegisterDeviceKey(ctx context.Context, invitationToken, deviceName string, meta ClientMeta) (Login, error) {
	var out Login
	now := s.Clock.Now()
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		inv, err := lookupInvitation(ctx, tx, ids.Hash(invitationToken), now, true)
		if err != nil || inv.Kind != "device" || inv.UserRole != "child" {
			return ErrInvalidInvitation
		}
		out = Login{UserID: inv.UserID, FamilyID: inv.FamilyID, DeviceID: ids.New(), DeviceSecret: ids.Token(32)}
		if err := consumeInvitation(ctx, tx, inv.ID, inv.UserID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO devices (id, family_id, user_id, name, kind, secret_hash, last_seen_at) VALUES ($1,$2,$3,$4,'device_key',$5, now())`,
			out.DeviceID, out.FamilyID, out.UserID, cleanDeviceName(deviceName), ids.Hash(out.DeviceSecret)); err != nil {
			return err
		}
		token, err := createSession(ctx, tx, out.FamilyID, out.UserID, out.DeviceID, now)
		if err != nil {
			return err
		}
		out.SessionToken = token
		return audit.Record(ctx, tx, audit.Event{FamilyID: out.FamilyID, ActorID: out.UserID, Action: "auth.device_key_registered",
			TargetType: "device", TargetID: ids.String(out.DeviceID), Details: map[string]any{"ua": meta.UserAgentFamily}})
	})
	return out, err
}

// LoginWithDeviceKey opens a new session for a valid, non-revoked device key.
func (s *Service) LoginWithDeviceKey(ctx context.Context, secret string) (Login, error) {
	var out Login
	now := s.Clock.Now()
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT d.id, d.user_id, d.family_id FROM devices d JOIN users u ON u.id = d.user_id
			WHERE d.secret_hash = $1 AND d.kind = 'device_key' AND d.revoked_at IS NULL AND u.status = 'active'`, ids.Hash(secret)).
			Scan(&out.DeviceID, &out.UserID, &out.FamilyID)
		if err != nil {
			return ErrAuthFailed
		}
		if _, err := tx.Exec(ctx, `UPDATE devices SET last_seen_at = now() WHERE id = $1`, out.DeviceID); err != nil {
			return err
		}
		token, err := createSession(ctx, tx, out.FamilyID, out.UserID, out.DeviceID, now)
		if err != nil {
			return err
		}
		out.SessionToken = token
		return audit.Record(ctx, tx, audit.Event{FamilyID: out.FamilyID, ActorID: out.UserID, Action: "auth.login_device_key",
			TargetType: "device", TargetID: ids.String(out.DeviceID)})
	})
	return out, err
}

// ---------------------------------------------------------------------------
// Login
// ---------------------------------------------------------------------------

// BeginLogin starts a discoverable (usernameless) passkey login.
func (s *Service) BeginLogin(ctx context.Context) (*protocol.CredentialAssertion, string, error) {
	assertion, sess, err := s.WebAuthn.BeginDiscoverableLogin()
	if err != nil {
		return nil, "", err
	}
	token, err := s.storeCeremony(ctx, ceremony{Purpose: "login", Session: *sess})
	return assertion, token, err
}

// ClientMeta is non-identifying client information for audit records.
type ClientMeta struct {
	UserAgentFamily string
}

// FinishLogin verifies a passkey assertion and opens a session.
func (s *Service) FinishLogin(ctx context.Context, ceremonyToken string, parsed *protocol.ParsedCredentialAssertionData, meta ClientMeta) (Login, error) {
	c, err := s.takeCeremony(ctx, ceremonyToken, "login")
	if err != nil {
		return Login{}, err
	}
	var userID, familyID, deviceID ids.UUID
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		err := s.Pool.QueryRow(ctx, `SELECT c.user_id, c.family_id, c.device_id FROM webauthn_credentials c
			JOIN users u ON u.id = c.user_id JOIN devices d ON d.id = c.device_id
			WHERE c.credential_id = $1 AND u.webauthn_handle = $2 AND u.status = 'active' AND d.revoked_at IS NULL`, rawID, userHandle).
			Scan(&userID, &familyID, &deviceID)
		if err != nil {
			return nil, ErrAuthFailed
		}
		return s.loadWAUser(ctx, userID)
	}
	cred, err := s.WebAuthn.ValidateDiscoverableLogin(handler, c.Session, parsed)
	if err != nil {
		if familyID.Valid {
			_ = audit.Record(ctx, s.Pool, audit.Event{FamilyID: familyID, ActorID: userID, Action: "auth.login_passkey", Outcome: audit.Failure})
		}
		return Login{}, ErrAuthFailed
	}
	if cred.Authenticator.CloneWarning {
		_ = audit.Record(ctx, s.Pool, audit.Event{FamilyID: familyID, ActorID: userID, Action: "auth.clone_warning", Outcome: audit.Denied})
		return Login{}, ErrAuthFailed
	}
	credJSON, _ := json.Marshal(cred)
	out := Login{UserID: userID, FamilyID: familyID, DeviceID: deviceID}
	err = db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE webauthn_credentials SET credential = $2, last_used_at = now() WHERE credential_id = $1`, cred.ID, credJSON); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE devices SET last_seen_at = now() WHERE id = $1`, deviceID); err != nil {
			return err
		}
		token, err := createSession(ctx, tx, familyID, userID, deviceID, s.Clock.Now())
		if err != nil {
			return err
		}
		out.SessionToken = token
		return audit.Record(ctx, tx, audit.Event{FamilyID: familyID, ActorID: userID, Action: "auth.login_passkey",
			TargetType: "device", TargetID: ids.String(deviceID), Details: map[string]any{"ua": meta.UserAgentFamily}})
	})
	return out, err
}

// ---------------------------------------------------------------------------
// Sessions
// ---------------------------------------------------------------------------

func createSession(ctx context.Context, tx pgx.Tx, family, user, device ids.UUID, now time.Time) (string, error) {
	token := ids.Token(32)
	csrf := randomHandle()
	_, err := tx.Exec(ctx, `INSERT INTO sessions (id, token_hash, family_id, user_id, device_id, csrf_secret, created_at, last_seen_at, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$7,$8)`, ids.New(), ids.Hash(token), family, user, device, csrf, now, now.Add(SessionAbsolute))
	return token, err
}

// Session is an authenticated session with its principal.
type Session struct {
	ID         ids.UUID
	CSRFSecret []byte
	Principal  authz.Principal
}

// Authenticate resolves a session token. Expired, idle, revoked sessions, sessions
// of deactivated users and sessions bound to revoked devices are rejected.
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrInvalidSession
	}
	now := s.Clock.Now()
	var sess Session
	var user, device ids.UUID
	var lastSeen time.Time
	err := s.Pool.QueryRow(ctx, `SELECT s.id, s.user_id, s.device_id, s.csrf_secret, s.last_seen_at FROM sessions s
		LEFT JOIN devices d ON d.id = s.device_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > $2 AND s.last_seen_at > $3
		AND (s.device_id IS NULL OR d.revoked_at IS NULL)`, ids.Hash(token), now, now.Add(-SessionIdle)).
		Scan(&sess.ID, &user, &device, &sess.CSRFSecret, &lastSeen)
	if err != nil {
		return Session{}, ErrInvalidSession
	}
	p, err := LoadPrincipal(ctx, s.Pool, user)
	if err != nil {
		return Session{}, ErrInvalidSession
	}
	p.SessionID, p.DeviceID = sess.ID, device
	sess.Principal = p
	if now.Sub(lastSeen) > 5*time.Minute {
		_, _ = s.Pool.Exec(ctx, `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`, sess.ID, now)
		if device.Valid {
			_, _ = s.Pool.Exec(ctx, `UPDATE devices SET last_seen_at = $2 WHERE id = $1`, device, now)
		}
	}
	return sess, nil
}

// Logout revokes a session.
func (s *Service) Logout(ctx context.Context, p authz.Principal) error {
	_, err := s.Pool.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE id = $1`, p.SessionID)
	if err == nil {
		_ = audit.Record(ctx, s.Pool, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role), Action: "auth.logout"})
	}
	return err
}

// RevokeOtherSessions revokes all of the principal's sessions except the current one.
func (s *Service) RevokeOtherSessions(ctx context.Context, p authz.Principal) error {
	_, err := s.Pool.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL`, p.UserID, p.SessionID)
	if err == nil {
		_ = audit.Record(ctx, s.Pool, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role), Action: "auth.revoke_other_sessions"})
	}
	return err
}

// ---------------------------------------------------------------------------
// Devices
// ---------------------------------------------------------------------------

// Device is a registered device.
type Device struct {
	ID         ids.UUID
	UserID     ids.UUID
	UserName   string
	Name       string
	Kind       string
	CreatedAt  time.Time
	LastSeenAt *time.Time
	RevokedAt  *time.Time
	Current    bool
}

// Devices lists the principal's devices and, for parents, the devices of assigned children.
func (s *Service) Devices(ctx context.Context, p authz.Principal) ([]Device, error) {
	users := []ids.UUID{p.UserID}
	if p.IsParent() {
		users = append(users, p.Children...)
	}
	rows, err := s.Pool.Query(ctx, `SELECT d.id, d.user_id, u.display_name, d.name, d.kind, d.created_at, d.last_seen_at, d.revoked_at
		FROM devices d JOIN users u ON u.id = d.user_id WHERE d.family_id = $1 AND d.user_id = ANY($2)
		ORDER BY d.revoked_at IS NOT NULL, u.role DESC, u.display_name, d.created_at DESC`, p.FamilyID, users)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.UserID, &d.UserName, &d.Name, &d.Kind, &d.CreatedAt, &d.LastSeenAt, &d.RevokedAt); err != nil {
			return nil, err
		}
		d.Current = d.ID == p.DeviceID
		out = append(out, d)
	}
	return out, rows.Err()
}

// RevokeDevice revokes a device: its sessions end immediately, its passkey and push
// subscriptions are removed. Parents may revoke their children's devices.
func (s *Service) RevokeDevice(ctx context.Context, p authz.Principal, device ids.UUID) error {
	if device == p.DeviceID {
		return ErrCurrentDevice
	}
	return db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var owner ids.UUID
		if err := tx.QueryRow(ctx, `SELECT user_id FROM devices WHERE family_id = $1 AND id = $2 AND revoked_at IS NULL FOR UPDATE`, p.FamilyID, device).Scan(&owner); err != nil {
			return db.NotFound(err)
		}
		if owner != p.UserID {
			if err := p.Require(authz.ManageDevices, owner); err != nil {
				return db.ErrNotFound
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE devices SET revoked_at = now(), revoked_by = $2, secret_hash = NULL, kind = 'passkey' WHERE id = $1`, device, p.UserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE device_id = $1 AND revoked_at IS NULL`, device); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM webauthn_credentials WHERE device_id = $1`, device); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM push_subscriptions WHERE device_id = $1`, device); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: string(p.Role),
			Action: "device.revoke", TargetType: "device", TargetID: ids.String(device), Details: map[string]any{"owner": ids.String(owner)}})
	})
}

// ---------------------------------------------------------------------------
// Recovery codes
// ---------------------------------------------------------------------------

var codeEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// newRecoveryCode returns an 80-bit code formatted XXXX-XXXX-XXXX-XXXX.
func newRecoveryCode() string {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	s := codeEncoding.EncodeToString(b)
	return s[0:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:16]
}

// NormalizeRecoveryCode canonicalises user input.
func NormalizeRecoveryCode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.NewReplacer("-", "", " ", "", "0", "O", "1", "I", "8", "B").Replace(s)
	if len(s) != 16 {
		return ""
	}
	return s[0:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:16]
}

func replaceRecoveryCodes(ctx context.Context, tx pgx.Tx, family, user ids.UUID) ([]string, error) {
	if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, user); err != nil {
		return nil, err
	}
	codes := make([]string, RecoveryCodeCount)
	for i := range codes {
		codes[i] = newRecoveryCode()
		if _, err := tx.Exec(ctx, `INSERT INTO recovery_codes (id, family_id, user_id, code_hash) VALUES ($1, $2, $3, $4)`,
			ids.New(), family, user, ids.Hash(codes[i])); err != nil {
			return nil, err
		}
	}
	return codes, nil
}

// RegenerateRecoveryCodes replaces a parent's recovery codes.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, p authz.Principal) ([]string, error) {
	if err := p.RequireParent(); err != nil {
		return nil, err
	}
	var codes []string
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		codes, err = replaceRecoveryCodes(ctx, tx, p.FamilyID, p.UserID)
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{FamilyID: p.FamilyID, ActorID: p.UserID, ActorRole: "parent", Action: "auth.recovery_codes_regenerated"})
	})
	return codes, err
}

// RecoveryCodesLeft returns the number of unused recovery codes.
func (s *Service) RecoveryCodesLeft(ctx context.Context, p authz.Principal) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM recovery_codes WHERE user_id = $1 AND used_at IS NULL`, p.UserID).Scan(&n)
	return n, err
}

// Recover signs a parent in with a one-time recovery code. The code is consumed.
func (s *Service) Recover(ctx context.Context, code string, meta ClientMeta) (Login, error) {
	code = NormalizeRecoveryCode(code)
	if code == "" {
		return Login{}, ErrInvalidRecovery
	}
	var out Login
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var id ids.UUID
		err := tx.QueryRow(ctx, `UPDATE recovery_codes r SET used_at = now() FROM users u
			WHERE r.code_hash = $1 AND r.used_at IS NULL AND u.id = r.user_id AND u.status = 'active' AND u.role = 'parent'
			RETURNING r.id, r.user_id, r.family_id`, ids.Hash(code)).Scan(&id, &out.UserID, &out.FamilyID)
		if err != nil {
			return ErrInvalidRecovery
		}
		token, err := createSession(ctx, tx, out.FamilyID, out.UserID, ids.UUID{}, s.Clock.Now())
		if err != nil {
			return err
		}
		out.SessionToken = token
		return audit.Record(ctx, tx, audit.Event{FamilyID: out.FamilyID, ActorID: out.UserID, ActorRole: "parent",
			Action: "auth.recovery_used", Details: map[string]any{"ua": meta.UserAgentFamily}})
	})
	if err != nil {
		return Login{}, err
	}
	return out, nil
}

// HasFamilies reports whether any family exists (setup state).
func (s *Service) HasFamilies(ctx context.Context) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM families WHERE NOT is_demo)`).Scan(&ok)
	return ok, err
}

// CleanupExpired removes expired ceremonies, sessions and invitations.
func (s *Service) CleanupExpired(ctx context.Context) error {
	now := s.Clock.Now()
	if _, err := s.Pool.Exec(ctx, `DELETE FROM auth_ceremonies WHERE expires_at < $1`, now); err != nil {
		return err
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE (expires_at < $1 OR revoked_at < $1::timestamptz - interval '30 days' OR last_seen_at < $2)`, now, now.Add(-SessionIdle-24*time.Hour)); err != nil {
		return err
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM invitations WHERE (expires_at < $1::timestamptz - interval '30 days') OR (used_at < $1::timestamptz - interval '90 days')`, now)
	return err
}

// DemoUser is a member of a demo family offered on the demo sign-in page.
type DemoUser struct {
	ID          ids.UUID
	DisplayName string
	Role        string
	Avatar      string
}

// DemoUsers lists the active members of demo families. Callers must only use it
// when demo mode is enabled (never in production).
func (s *Service) DemoUsers(ctx context.Context) ([]DemoUser, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.id, u.display_name, u.role, u.avatar FROM users u JOIN families f ON f.id = u.family_id
		WHERE f.is_demo AND u.status = 'active' ORDER BY u.role DESC, u.created_at LIMIT 20`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DemoUser, error) {
		var d DemoUser
		return d, r.Scan(&d.ID, &d.DisplayName, &d.Role, &d.Avatar)
	})
}

// DemoLogin creates a session for a member of a demo family without credentials.
// It refuses any user whose family is not flagged as demo.
func (s *Service) DemoLogin(ctx context.Context, user ids.UUID) (Login, error) {
	var out Login
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var family ids.UUID
		if err := tx.QueryRow(ctx, `SELECT u.family_id FROM users u JOIN families f ON f.id = u.family_id
			WHERE u.id = $1 AND f.is_demo AND u.status = 'active'`, user).Scan(&family); err != nil {
			return ErrAuthFailed
		}
		token, err := createSession(ctx, tx, family, user, ids.UUID{}, s.Clock.Now())
		if err != nil {
			return err
		}
		out = Login{UserID: user, FamilyID: family, SessionToken: token}
		return audit.Record(ctx, tx, audit.Event{FamilyID: family, ActorID: user, Action: "auth.login_demo"})
	})
	return out, err
}
