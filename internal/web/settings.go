package web

import (
	"fmt"
	"net/http"
	"time"

	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/categories"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/identity"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page, status int) {
	if !p.IsParent() {
		s.forbidden(w, r)
		return
	}
	fam, err := s.Family.Get(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	members, err := s.Family.Members(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	invs, err := s.Identity.OpenInvitations(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Family"] = fam
	pg.Data["Members"] = members
	pg.Data["Invitations"] = invs
	pg.Data["Avatars"] = family.Avatars
	if pg.Form.Get("family_name") == "" {
		pg.Form.Set("family_name", fam.Name)
	}
	s.renderStatus(w, r, status, "settings", pg)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	s.settingsPage(w, r, p, pg, http.StatusOK)
}

func (s *Server) formFail(w http.ResponseWriter, r *http.Request, pg *Page, field string, err error) bool {
	if err == nil {
		return false
	}
	k, ok := formErr(err)
	if !ok {
		s.handleErr(w, r, err)
		return true
	}
	pg.Errors[field] = k
	return false
}

func (s *Server) handleFamilyRename(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	err := s.Family.Rename(r.Context(), p, r.FormValue("family_name"))
	if s.formFail(w, r, pg, "family_name", err) {
		return
	}
	if len(pg.Errors) > 0 {
		_ = r.ParseForm()
		pg.Form = r.PostForm
		s.settingsPage(w, r, p, pg, http.StatusUnprocessableEntity)
		return
	}
	s.flash(w, "flash.saved")
	redirect(w, r, "/settings")
}

func (s *Server) handleAddChild(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, err := s.Family.AddChild(r.Context(), p, r.FormValue("name"), r.FormValue("avatar"), r.FormValue("grant_all") == "1")
	if s.formFail(w, r, pg, "child_name", err) {
		return
	}
	if len(pg.Errors) > 0 {
		_ = r.ParseForm()
		pg.Form = r.PostForm
		s.settingsPage(w, r, p, pg, http.StatusUnprocessableEntity)
		return
	}
	s.flash(w, "flash.child_added")
	redirect(w, r, "/c/"+ids.String(id)+"/devices/connect")
}

func (s *Server) handleInviteParent(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	_ = r.ParseForm()
	var children []ids.UUID
	for _, v := range r.PostForm["children"] {
		if c, ok := ids.Parse(v); ok {
			children = append(children, c)
		}
	}
	token, inv, err := s.Identity.CreateParentInvitation(r.Context(), p, children)
	if s.handleErr(w, r, err) {
		return
	}
	s.showInvite(w, r, pg, token, inv, "invite.parent_title", "invite.parent_hint")
}

func (s *Server) showInvite(w http.ResponseWriter, r *http.Request, pg *Page, token string, inv identity.Invitation, title, hint string) {
	link := s.inviteURL(token)
	svg, err := qrSVG(link)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Title = title
	pg.Data["Link"] = link
	pg.Data["QR"] = svg
	pg.Data["Inv"] = inv
	pg.Data["Hint"] = hint
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, "invite", pg)
}

func (s *Server) handleRevokeInvitation(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, _ := pathUUID(r, "id")
	if s.handleErr(w, r, s.Identity.RevokeInvitation(r.Context(), p, id)) {
		return
	}
	s.flash(w, "flash.revoked")
	redirect(w, r, "/settings")
}

func (s *Server) handleMemberAction(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	var err error
	switch r.PathValue("action") {
	case "deactivate":
		err = s.Family.SetStatus(r.Context(), p, id, false)
	case "activate":
		err = s.Family.SetStatus(r.Context(), p, id, true)
	default:
		s.notFound(w, r)
		return
	}
	if err != nil {
		if k, ok := formErr(err); ok {
			s.flash(w, k)
			redirect(w, r, "/settings")
			return
		}
		s.handleErr(w, r, err)
		return
	}
	s.flash(w, "flash.saved")
	redirect(w, r, "/settings")
}

func (s *Server) handleAccess(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	err := s.Family.SetAccess(r.Context(), p, formUUID(r, "child"), formUUID(r, "parent"), r.FormValue("grant") == "1")
	if err != nil {
		if k, ok := formErr(err); ok {
			s.flash(w, k)
			redirect(w, r, "/settings")
			return
		}
		s.handleErr(w, r, err)
		return
	}
	s.flash(w, "flash.saved")
	redirect(w, r, "/settings")
}

// handleConnectDevice shows a short-lived QR code to connect a child's device.
func (s *Server) handleConnectDevice(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if r.Method == http.MethodGet {
		if !p.Can(authz.ManageDevices, pg.Child.ID) {
			s.forbidden(w, r)
			return
		}
		s.render(w, r, "connect", pg)
		return
	}
	token, inv, err := s.Identity.CreateDeviceInvitation(r.Context(), p, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["ForChild"] = pg.Child.DisplayName
	s.showInvite(w, r, pg, token, inv, "connect.title", "connect.hint")
}

// handleOwnDeviceLink lets a user add another device of their own via QR code.
func (s *Server) handleOwnDeviceLink(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.IsParent() {
		s.forbidden(w, r)
		return
	}
	token, inv, err := s.Identity.CreateDeviceInvitation(r.Context(), p, p.UserID)
	if s.handleErr(w, r, err) {
		return
	}
	s.showInvite(w, r, pg, token, inv, "connect.own_title", "connect.own_hint")
}

func (s *Server) handleChildProfile(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.IsParent() {
		s.forbidden(w, r)
		return
	}
	pg.Data["Avatars"] = family.Avatars
	pg.Form.Set("name", pg.Child.DisplayName)
	pg.Form.Set("avatar", pg.Child.Avatar)
	devs, err := s.Identity.Devices(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	var mine []identity.Device
	for _, d := range devs {
		if d.UserID == pg.Child.ID {
			mine = append(mine, d)
		}
	}
	pg.Data["Devices"] = mine
	s.render(w, r, "childprofile", pg)
}

func (s *Server) handleChildProfileSave(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	err := s.Family.UpdateProfile(r.Context(), p, pg.Child.ID, r.FormValue("name"), r.FormValue("avatar"))
	if err != nil {
		if k, ok := formErr(err); ok {
			_ = r.ParseForm()
			pg.Form = r.PostForm
			pg.Errors["name"] = k
			pg.Data["Avatars"] = family.Avatars
			s.renderStatus(w, r, http.StatusUnprocessableEntity, "childprofile", pg)
			return
		}
		s.handleErr(w, r, err)
		return
	}
	s.flash(w, "flash.saved")
	redirect(w, r, pg.ChildBase()+"/profile")
}

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

func (s *Server) categoriesPage(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page, status int) {
	if !p.IsParent() {
		s.forbidden(w, r)
		return
	}
	cats, err := s.Categories.List(r.Context(), p, true)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Cats"] = cats
	pg.Data["Icons"] = categories.Icons
	if pg.Form.Get("icon") == "" {
		pg.Form.Set("icon", "tag")
	}
	s.renderStatus(w, r, status, "categories", pg)
}

func (s *Server) handleCategories(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	s.categoriesPage(w, r, p, pg, http.StatusOK)
}

func (s *Server) handleCategorySave(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	_, err := s.Categories.Create(r.Context(), p, r.FormValue("name"), r.FormValue("icon"))
	if s.formFail(w, r, pg, "name", err) {
		return
	}
	if len(pg.Errors) > 0 {
		_ = r.ParseForm()
		pg.Form = r.PostForm
		s.categoriesPage(w, r, p, pg, http.StatusUnprocessableEntity)
		return
	}
	s.flash(w, "flash.saved")
	redirect(w, r, "/settings/categories")
}

func (s *Server) handleCategoryAction(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	var err error
	switch r.PathValue("action") {
	case "archive":
		err = s.Categories.SetArchived(r.Context(), p, id, true)
	case "restore":
		err = s.Categories.SetArchived(r.Context(), p, id, false)
	case "rename":
		err = s.Categories.Update(r.Context(), p, id, r.FormValue("name"), r.FormValue("icon"))
	default:
		s.notFound(w, r)
		return
	}
	if err != nil {
		if k, ok := formErr(err); ok {
			s.flash(w, k)
			redirect(w, r, "/settings/categories")
			return
		}
		s.handleErr(w, r, err)
		return
	}
	s.flash(w, "flash.saved")
	redirect(w, r, "/settings/categories")
}

// ---------------------------------------------------------------------------
// Family deletion
// ---------------------------------------------------------------------------

func (s *Server) handleDeleteFamilyForm(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.IsParent() {
		s.forbidden(w, r)
		return
	}
	fam, err := s.Family.Get(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Family"] = fam
	s.render(w, r, "delete", pg)
}

func (s *Server) handleDeleteFamily(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	keys, err := s.Family.Delete(r.Context(), p, r.FormValue("confirmation"))
	if err != nil {
		if k, ok := formErr(err); ok {
			fam, _ := s.Family.Get(r.Context(), p)
			pg.Data["Family"] = fam
			pg.Errors["confirmation"] = k
			s.renderStatus(w, r, http.StatusUnprocessableEntity, "delete", pg)
			return
		}
		s.handleErr(w, r, err)
		return
	}
	s.Attachments.RemoveFiles(keys)
	s.setCookie(w, cookieSession, "", -1, http.SameSiteLaxMode)
	s.setCookie(w, cookieDevice, "", -1, http.SameSiteLaxMode)
	w.Header().Set("Clear-Site-Data", `"cache", "storage"`)
	s.flash(w, "flash.family_deleted")
	redirect(w, r, "/welcome")
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.IsParent() {
		s.forbidden(w, r)
		return
	}
	rows, err := s.Pool.Query(r.Context(), `SELECT a.created_at, COALESCE(u.display_name, ''), a.action, a.outcome
		FROM audit_events a LEFT JOIN users u ON u.id = a.actor_id WHERE a.family_id = $1 ORDER BY a.created_at DESC LIMIT 200`, p.FamilyID)
	if s.handleErr(w, r, err) {
		return
	}
	type entry struct {
		At      time.Time
		Actor   string
		Action  string
		Outcome string
	}
	var list []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.At, &e.Actor, &e.Action, &e.Outcome); err != nil {
			rows.Close()
			s.serverError(w, r, err)
			return
		}
		list = append(list, e)
	}
	rows.Close()
	pg.Data["Entries"] = list
	s.render(w, r, "audit", pg)
}

// ---------------------------------------------------------------------------
// Profile, security, export
// ---------------------------------------------------------------------------

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	m, err := s.Family.Member(r.Context(), p, p.UserID)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Me"] = m
	pg.Data["Avatars"] = family.Avatars
	pg.Form.Set("name", m.DisplayName)
	pg.Form.Set("avatar", m.Avatar)
	pg.Form.Set("locale", p.Locale)
	pg.Form.Set("theme", p.Theme)
	has, _ := s.Notifications.HasSubscription(r.Context(), p)
	pg.Data["Push"] = has
	s.render(w, r, "profile", pg)
}

func (s *Server) handleProfileSave(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	ctx := r.Context()
	if r.FormValue("name") != "" && p.IsParent() {
		if err := s.Family.UpdateProfile(ctx, p, p.UserID, r.FormValue("name"), r.FormValue("avatar")); err != nil {
			if k, ok := formErr(err); ok {
				s.flash(w, k)
				redirect(w, r, "/profile")
				return
			}
			s.handleErr(w, r, err)
			return
		}
	}
	if err := s.Family.UpdatePreferences(ctx, p, r.FormValue("locale"), r.FormValue("theme")); err != nil {
		s.handleErr(w, r, err)
		return
	}
	s.setCookie(w, cookieLocale, r.FormValue("locale"), 365*24*time.Hour, http.SameSiteLaxMode)
	s.flash(w, "flash.saved")
	redirect(w, r, "/profile")
}

func (s *Server) handleSecurity(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	devs, err := s.Identity.Devices(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	left, err := s.Identity.RecoveryCodesLeft(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Devices"] = devs
	pg.Data["CodesLeft"] = left
	s.render(w, r, "security", pg)
}

func (s *Server) handleDeviceRevoke(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, _ := pathUUID(r, "id")
	err := s.Identity.RevokeDevice(r.Context(), p, id)
	if err != nil {
		if k, ok := formErr(err); ok {
			s.flash(w, k)
			redirect(w, r, "/security")
			return
		}
		s.handleErr(w, r, err)
		return
	}
	s.flash(w, "flash.device_revoked")
	redirect(w, r, "/security")
}

func (s *Server) handleRecoveryCodes(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	codes, err := s.Identity.RegenerateRecoveryCodes(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Title = "recovery.title"
	pg.Data["Codes"] = codes
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, "recoverycodes", pg)
}

func (s *Server) handleRevokeSessions(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if s.handleErr(w, r, s.Identity.RevokeOtherSessions(r.Context(), p)) {
		return
	}
	s.flash(w, "flash.sessions_revoked")
	redirect(w, r, "/security")
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	s.render(w, r, "export", pg)
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	child, _ := ids.Parse(r.URL.Query().Get("child"))
	if child.Valid && !p.CanAccessChild(child) {
		s.notFound(w, r)
		return
	}
	if !p.Can(authz.ExportData, child) && p.IsChild() {
		s.forbidden(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="sackgeld-%s.csv"`, s.Clock.Now().Format("2006-01-02")))
	w.Header().Set("Cache-Control", "no-store")
	if err := s.Exports.CSV(r.Context(), p, child, w); err != nil {
		s.Log.Error("csv export", "error", err)
	}
}

func (s *Server) handleExportJSON(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	if !p.IsParent() {
		s.forbidden(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="sackgeld-%s.json"`, s.Clock.Now().Format("2006-01-02")))
	w.Header().Set("Cache-Control", "no-store")
	if err := s.Exports.JSON(r.Context(), p, w); err != nil {
		s.Log.Error("json export", "error", err)
	}
}

// ---------------------------------------------------------------------------
// Demo mode (development/testing only; refused in production by config)
// ---------------------------------------------------------------------------

func (s *Server) handleDemo(w http.ResponseWriter, r *http.Request) {
	if !s.Cfg.DemoMode {
		s.notFound(w, r)
		return
	}
	users, err := s.Identity.DemoUsers(r.Context())
	if s.handleErr(w, r, err) {
		return
	}
	pg := s.page(r, "demo.title", "")
	pg.Data["Users"] = users
	s.render(w, r, "demo", pg)
}

func (s *Server) handleDemoLogin(w http.ResponseWriter, r *http.Request) {
	if !s.Cfg.DemoMode {
		s.notFound(w, r)
		return
	}
	id, ok := pathUUID(r, "user")
	if !ok {
		s.notFound(w, r)
		return
	}
	login, err := s.Identity.DemoLogin(r.Context(), id)
	if err != nil {
		s.notFound(w, r)
		return
	}
	s.startSession(w, login)
	redirect(w, r, "/")
}
