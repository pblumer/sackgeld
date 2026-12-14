package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/i18n"
	"github.com/pblumer/sackgeld/internal/identity"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"rsc.io/qr"
)

func uaFamily(r *http.Request) string {
	ua := r.UserAgent()
	switch {
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		return "ios"
	case strings.Contains(ua, "Android"):
		return "android"
	case strings.Contains(ua, "Mac OS"):
		return "macos"
	case strings.Contains(ua, "Windows"):
		return "windows"
	case strings.Contains(ua, "Linux"):
		return "linux"
	}
	return "other"
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		s.notFound(w, r)
		return
	}
	p, ok := principal(r)
	if !ok {
		http.Redirect(w, r, "/welcome", http.StatusSeeOther)
		return
	}
	if p.IsChild() {
		http.Redirect(w, r, "/c/"+ids.String(p.UserID), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/parent", http.StatusSeeOther)
}

func (s *Server) handleWelcome(w http.ResponseWriter, r *http.Request) {
	if _, ok := principal(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	p := s.page(r, "welcome.title", "")
	has, err := s.Identity.HasFamilies(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	p.Data["HasFamilies"] = has
	s.render(w, r, "welcome", p)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if _, ok := principal(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, "login", s.page(r, "login.title", ""))
}

func (s *Server) handleSetLocale(w http.ResponseWriter, r *http.Request) {
	l := i18n.Normalize(r.FormValue("locale"))
	s.setCookie(w, cookieLocale, l, 365*24*time.Hour, http.SameSiteLaxMode)
	to := r.FormValue("next")
	if !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") {
		to = "/"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	_ = s.Identity.Logout(r.Context(), p)
	s.setCookie(w, cookieSession, "", -1, http.SameSiteLaxMode)
	// Explicit sign-out also forgets the device key on this device.
	s.setCookie(w, cookieDevice, "", -1, http.SameSiteLaxMode)
	w.Header().Set("Clear-Site-Data", `"cache", "storage"`)
	http.Redirect(w, r, "/welcome", http.StatusSeeOther)
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	p := s.page(r, "setup.title", "")
	inv, err := s.Identity.LookupInvitation(r.Context(), token)
	if err != nil || inv.Kind != "family_setup" {
		p.Data["Invalid"] = true
		s.renderStatus(w, r, http.StatusNotFound, "setup", p)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	p.Data["Token"] = token
	s.render(w, r, "setup", p)
}

func (s *Server) handleJoin(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	p := s.page(r, "join.title", "")
	w.Header().Set("Cache-Control", "no-store")
	inv, err := s.Identity.LookupInvitation(r.Context(), token)
	if err != nil || inv.Kind == "family_setup" {
		p.Data["Invalid"] = true
		s.renderStatus(w, r, http.StatusNotFound, "join", p)
		return
	}
	p.Data["Token"] = token
	p.Data["Inv"] = inv
	s.render(w, r, "join", p)
}

// handleJoinDeviceKey connects a child's device without passkey support.
func (s *Server) handleJoinDeviceKey(w http.ResponseWriter, r *http.Request) {
	login, err := s.Identity.RegisterDeviceKey(r.Context(), r.FormValue("token"), r.FormValue("device_name"), identity.ClientMeta{UserAgentFamily: uaFamily(r)})
	if err != nil {
		p := s.page(r, "join.title", "")
		p.Data["Invalid"] = true
		s.renderStatus(w, r, http.StatusBadRequest, "join", p)
		return
	}
	s.startSession(w, login)
	http.Redirect(w, r, "/install?welcome=1", http.StatusSeeOther)
}

func (s *Server) handleRecoverPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "recover", s.page(r, "recover.title", ""))
}

func (s *Server) handleRecover(w http.ResponseWriter, r *http.Request) {
	login, err := s.Identity.Recover(r.Context(), r.FormValue("code"), identity.ClientMeta{UserAgentFamily: uaFamily(r)})
	if err != nil {
		p := s.page(r, "recover.title", "")
		p.Errors["code"] = "error.recovery_invalid"
		s.renderStatus(w, r, http.StatusUnprocessableEntity, "recover", p)
		return
	}
	s.startSession(w, login)
	s.flash(w, "flash.recovered")
	http.Redirect(w, r, "/security", http.StatusSeeOther)
}

func (s *Server) handleInstall(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "install.title", "profile")
	p.Data["Welcome"] = r.URL.Query().Get("welcome") == "1"
	p.Data["Platform"] = uaFamily(r)
	s.render(w, r, "install", p)
}

func (s *Server) handleOffline(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "offline.title", "")
	p.P = nil
	s.render(w, r, "offline", p)
}

// ---------------------------------------------------------------------------
// WebAuthn JSON endpoints (also part of the public API)
// ---------------------------------------------------------------------------

type registerBegin struct {
	Purpose     string `json:"purpose"`
	Invitation  string `json:"invitation"`
	FamilyName  string `json:"family_name"`
	DisplayName string `json:"display_name"`
	Locale      string `json:"locale"`
	DeviceName  string `json:"device_name"`
}

func (s *Server) apiRegisterBegin(w http.ResponseWriter, r *http.Request) {
	var in registerBegin
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		s.apiError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	start := identity.RegistrationStart{Purpose: in.Purpose, InvitationToken: in.Invitation, FamilyName: in.FamilyName,
		DisplayName: in.DisplayName, Locale: i18n.Normalize(in.Locale), DeviceName: in.DeviceName}
	if in.Purpose == "add" {
		p, ok := principal(r)
		if !ok {
			s.apiError(w, r, http.StatusUnauthorized, "unauthenticated")
			return
		}
		start.Principal = &p
	}
	creation, token, err := s.Identity.BeginRegistration(r.Context(), start)
	if err != nil {
		s.apiError(w, r, http.StatusBadRequest, codeOf(err, "registration_failed"))
		return
	}
	s.setCookie(w, cookieCeremony, token, identity.CeremonyTTL, http.SameSiteStrictMode)
	writeJSON(w, http.StatusOK, creation)
}

func (s *Server) apiRegisterFinish(w http.ResponseWriter, r *http.Request) {
	purpose := r.URL.Query().Get("purpose")
	parsed, err := protocol.ParseCredentialCreationResponseBody(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		s.apiError(w, r, http.StatusBadRequest, "invalid_credential")
		return
	}
	token := s.cookie(r, cookieCeremony)
	s.setCookie(w, cookieCeremony, "", -1, http.SameSiteStrictMode)
	if purpose == "add" {
		if _, ok := principal(r); !ok {
			s.apiError(w, r, http.StatusUnauthorized, "unauthenticated")
			return
		}
	}
	login, err := s.Identity.FinishRegistration(r.Context(), purpose, token, parsed, identity.ClientMeta{UserAgentFamily: uaFamily(r)})
	if err != nil {
		s.apiError(w, r, http.StatusBadRequest, codeOf(err, "registration_failed"))
		return
	}
	if login.SessionToken != "" {
		s.startSession(w, login)
	}
	next := "/"
	if purpose == "add" {
		next = "/security"
	} else if purpose == "device" {
		next = "/install?welcome=1"
	}
	writeJSON(w, http.StatusOK, map[string]any{"redirect": next, "recovery_codes": login.RecoveryCodes})
}

func (s *Server) apiLoginBegin(w http.ResponseWriter, r *http.Request) {
	assertion, token, err := s.Identity.BeginLogin(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.setCookie(w, cookieCeremony, token, identity.CeremonyTTL, http.SameSiteStrictMode)
	writeJSON(w, http.StatusOK, assertion)
}

func (s *Server) apiLoginFinish(w http.ResponseWriter, r *http.Request) {
	parsed, err := protocol.ParseCredentialRequestResponseBody(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		s.apiError(w, r, http.StatusBadRequest, "invalid_credential")
		return
	}
	token := s.cookie(r, cookieCeremony)
	s.setCookie(w, cookieCeremony, "", -1, http.SameSiteStrictMode)
	login, err := s.Identity.FinishLogin(r.Context(), token, parsed, identity.ClientMeta{UserAgentFamily: uaFamily(r)})
	if err != nil {
		s.apiError(w, r, http.StatusUnauthorized, "auth_failed")
		return
	}
	s.startSession(w, login)
	writeJSON(w, http.StatusOK, map[string]any{"redirect": "/"})
}

// ---------------------------------------------------------------------------
// QR codes
// ---------------------------------------------------------------------------

// qrSVG renders text as an inline SVG QR code (no external services).
func qrSVG(text string) (template.HTML, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", err
	}
	n := code.Size
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-4 -4 %d %d" class="qr" role="img" shape-rendering="crispEdges"><rect x="-4" y="-4" width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n+8, n+8, n+8, n+8)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if code.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return template.HTML(b.String()), nil //nolint:gosec // generated from bitmap only
}

func (s *Server) inviteURL(token string) string {
	return s.Cfg.Origin() + "/join?token=" + token
}
