package web

import (
	"context"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/platform/ids"
)

type childHandler func(http.ResponseWriter, *http.Request, authz.Principal, *Page)

// child resolves the {child} path segment, verifies access and prepares the page.
func (s *Server) child(title, nav string, h childHandler) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request, p authz.Principal) {
		id, ok := pathUUID(r, "child")
		if !ok || !p.CanAccessChild(id) {
			s.notFound(w, r)
			return
		}
		pg := s.page(r, title, nav)
		for i := range pg.Children {
			if pg.Children[i].ID == id {
				pg.Child = &pg.Children[i]
			}
		}
		if pg.Child == nil {
			s.notFound(w, r)
			return
		}
		if p.IsParent() {
			s.setCookie(w, "sg_child", ids.String(id), 365*24*time.Hour, http.SameSiteLaxMode)
		}
		h(w, r, p, pg)
	})
}

// pageHandler is an authenticated handler with a prepared page.
func (s *Server) pageH(title, nav string, h childHandler) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request, p authz.Principal) {
		h(w, r, p, s.page(r, title, nav))
	})
}

func (s *Server) routes(mux *http.ServeMux) {
	static := http.FileServerFS(s.static)
	mux.Handle("GET /static/", http.StripPrefix("/static/", s.staticHandler(static)))
	mux.HandleFunc("GET /sw.js", s.handleServiceWorker)
	mux.HandleFunc("GET /manifest.webmanifest", s.handleManifest)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/icons/icon-192.png", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)

	mux.HandleFunc("GET /{$}", s.handleRoot)
	mux.HandleFunc("/", s.notFound)
	mux.HandleFunc("GET /welcome", s.handleWelcome)
	mux.HandleFunc("GET /login", s.handleLogin)
	mux.HandleFunc("POST /locale", s.handleSetLocale)
	mux.HandleFunc("GET /setup", s.rateLimit("setup", 30, time.Minute, s.handleSetup))
	mux.HandleFunc("GET /join", s.rateLimit("join", 30, time.Minute, s.handleJoin))
	mux.HandleFunc("POST /join/device", s.rateLimit("join", 30, time.Minute, s.handleJoinDeviceKey))
	mux.HandleFunc("GET /recover", s.handleRecoverPage)
	mux.HandleFunc("POST /recover", s.rateLimit("recover", 5, 15*time.Minute, s.handleRecover))
	mux.HandleFunc("GET /install", s.handleInstall)
	mux.HandleFunc("GET /offline", s.handleOffline)
	mux.HandleFunc("POST /logout", s.requireAuth(s.handleLogout))

	// Parent overview and child selection.
	mux.HandleFunc("GET /parent", s.pageH("parent.title", "overview", s.handleParentDashboard))
	mux.HandleFunc("GET /children", s.pageH("children.title", "children", s.handleChildren))
	mux.HandleFunc("GET /history", s.requireAuth(s.handleHistoryRedirect))

	// Child context.
	mux.HandleFunc("GET /c/{child}", s.child("dashboard.title", "overview", s.handleChildDashboard))
	mux.HandleFunc("GET /c/{child}/accounts/{kind}", s.child("account.title", "overview", s.handleAccount))
	mux.HandleFunc("GET /c/{child}/tx", s.child("history.title", "history", s.handleHistory))
	mux.HandleFunc("GET /c/{child}/cash/{op}", s.child("cash.title", "overview", s.handleCashForm))
	mux.HandleFunc("POST /c/{child}/cash/{op}", s.child("cash.title", "overview", s.handleCashPost))
	mux.HandleFunc("GET /c/{child}/count", s.child("count.title", "overview", s.handleCountForm))
	mux.HandleFunc("POST /c/{child}/count", s.child("count.title", "overview", s.handleCountPost))
	mux.HandleFunc("GET /c/{child}/purchase", s.child("purchase.title", "overview", s.handlePurchaseForm))
	mux.HandleFunc("POST /c/{child}/purchase", s.child("purchase.title", "overview", s.handlePurchasePost))
	mux.HandleFunc("GET /c/{child}/credit", s.child("credit.title", "overview", s.handleCreditForm))
	mux.HandleFunc("POST /c/{child}/credit", s.child("credit.title", "overview", s.handleCreditPost))
	mux.HandleFunc("GET /c/{child}/allowance", s.child("allowance.title", "overview", s.handleAllowance))
	mux.HandleFunc("GET /c/{child}/allowance/new", s.child("allowance.new", "overview", s.handleAllowanceForm))
	mux.HandleFunc("POST /c/{child}/allowance/new", s.child("allowance.new", "overview", s.handleAllowanceSave))
	mux.HandleFunc("GET /c/{child}/allowance/{id}", s.child("allowance.edit", "overview", s.handleAllowanceForm))
	mux.HandleFunc("POST /c/{child}/allowance/{id}", s.child("allowance.edit", "overview", s.handleAllowanceSave))
	mux.HandleFunc("POST /c/{child}/allowance/{id}/{action}", s.child("allowance.title", "overview", s.handleAllowanceAction))
	mux.HandleFunc("GET /c/{child}/goals", s.child("goals.title", "savings", s.handleGoals))
	mux.HandleFunc("GET /c/{child}/goals/new", s.child("goals.new", "savings", s.handleGoalForm))
	mux.HandleFunc("POST /c/{child}/goals/new", s.child("goals.new", "savings", s.handleGoalSave))
	mux.HandleFunc("GET /c/{child}/goals/{id}", s.child("goals.detail", "savings", s.handleGoal))
	mux.HandleFunc("GET /c/{child}/goals/{id}/edit", s.child("goals.edit", "savings", s.handleGoalForm))
	mux.HandleFunc("POST /c/{child}/goals/{id}/edit", s.child("goals.edit", "savings", s.handleGoalSave))
	mux.HandleFunc("POST /c/{child}/goals/{id}/{action}", s.child("goals.detail", "savings", s.handleGoalAction))
	mux.HandleFunc("GET /c/{child}/calculator", s.child("calculator.title", "savings", s.handleCalculator))
	mux.HandleFunc("POST /c/{child}/calculator", s.child("calculator.title", "savings", s.handleCalculatorSave))
	mux.HandleFunc("GET /c/{child}/wishes", s.child("wishes.title", "savings", s.handleWishes))
	mux.HandleFunc("POST /c/{child}/wishes", s.child("wishes.title", "savings", s.handleWishCreate))
	mux.HandleFunc("POST /c/{child}/wishes/{id}/{action}", s.child("wishes.title", "savings", s.handleWishAction))
	mux.HandleFunc("GET /c/{child}/requests/new", s.child("requests.new", "requests", s.handleRequestForm))
	mux.HandleFunc("POST /c/{child}/requests/new", s.child("requests.new", "requests", s.handleRequestCreate))
	mux.HandleFunc("GET /c/{child}/insights", s.child("insights.title", "insights", s.handleInsights))
	mux.HandleFunc("GET /c/{child}/devices/connect", s.child("connect.title", "children", s.handleConnectDevice))
	mux.HandleFunc("POST /c/{child}/devices/connect", s.child("connect.title", "children", s.handleConnectDevice))
	mux.HandleFunc("GET /c/{child}/profile", s.child("childprofile.title", "children", s.handleChildProfile))
	mux.HandleFunc("POST /c/{child}/profile", s.child("childprofile.title", "children", s.handleChildProfileSave))

	// Transactions.
	mux.HandleFunc("GET /tx/{id}", s.pageH("tx.title", "history", s.handleTx))
	mux.HandleFunc("POST /tx/{id}/{action}", s.pageH("tx.title", "history", s.handleTxAction))
	mux.HandleFunc("GET /files/{id}", s.requireAuth(s.handleFile))
	mux.HandleFunc("POST /attachments/{kind}/{id}", s.pageH("tx.title", "", s.handleAttachmentUpload))
	mux.HandleFunc("POST /attachments/{kind}/{id}/delete", s.pageH("tx.title", "", s.handleAttachmentDelete))

	// Requests.
	mux.HandleFunc("GET /requests", s.pageH("requests.title", "requests", s.handleRequests))
	mux.HandleFunc("GET /requests/{id}", s.pageH("requests.detail", "requests", s.handleRequest))
	mux.HandleFunc("POST /requests/{id}/{action}", s.pageH("requests.detail", "requests", s.handleRequestAction))

	// Notifications, settings, profile, security, export.
	mux.HandleFunc("GET /notifications", s.pageH("notifications.title", "", s.handleNotifications))
	mux.HandleFunc("POST /notifications/read", s.pageH("notifications.title", "", s.handleNotificationsRead))
	mux.HandleFunc("GET /settings", s.pageH("settings.title", "settings", s.handleSettings))
	mux.HandleFunc("POST /settings/family", s.pageH("settings.title", "settings", s.handleFamilyRename))
	mux.HandleFunc("POST /settings/children", s.pageH("settings.title", "settings", s.handleAddChild))
	mux.HandleFunc("POST /settings/invite", s.pageH("invite.title", "settings", s.handleInviteParent))
	mux.HandleFunc("POST /settings/invitations/{id}/revoke", s.pageH("settings.title", "settings", s.handleRevokeInvitation))
	mux.HandleFunc("POST /settings/members/{id}/{action}", s.pageH("settings.title", "settings", s.handleMemberAction))
	mux.HandleFunc("POST /settings/access", s.pageH("settings.title", "settings", s.handleAccess))
	mux.HandleFunc("GET /settings/categories", s.pageH("categories.title", "settings", s.handleCategories))
	mux.HandleFunc("POST /settings/categories", s.pageH("categories.title", "settings", s.handleCategorySave))
	mux.HandleFunc("POST /settings/categories/{id}/{action}", s.pageH("categories.title", "settings", s.handleCategoryAction))
	mux.HandleFunc("GET /settings/delete", s.pageH("delete.title", "settings", s.handleDeleteFamilyForm))
	mux.HandleFunc("POST /settings/delete", s.pageH("delete.title", "settings", s.handleDeleteFamily))
	mux.HandleFunc("GET /settings/audit", s.pageH("audit.title", "settings", s.handleAudit))
	mux.HandleFunc("GET /profile", s.pageH("profile.title", "profile", s.handleProfile))
	mux.HandleFunc("POST /profile", s.pageH("profile.title", "profile", s.handleProfileSave))
	mux.HandleFunc("GET /security", s.pageH("security.title", "profile", s.handleSecurity))
	mux.HandleFunc("POST /security/devices/{id}/revoke", s.pageH("security.title", "profile", s.handleDeviceRevoke))
	mux.HandleFunc("POST /security/recovery-codes", s.pageH("security.title", "profile", s.handleRecoveryCodes))
	mux.HandleFunc("POST /security/sessions/revoke", s.pageH("security.title", "profile", s.handleRevokeSessions))
	mux.HandleFunc("POST /security/device-link", s.pageH("connect.title", "profile", s.handleOwnDeviceLink))
	mux.HandleFunc("GET /export", s.pageH("export.title", "profile", s.handleExport))
	mux.HandleFunc("GET /export/transactions.csv", s.requireAuth(s.handleExportCSV))
	mux.HandleFunc("GET /export/family.json", s.requireAuth(s.handleExportJSON))
	mux.HandleFunc("GET /demo", s.handleDemo)
	mux.HandleFunc("POST /demo/{user}", s.handleDemoLogin)
}

func (s *Server) staticHandler(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		h.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleReadyz reports readiness: database reachable and schema migrated.
// Scheduler state is reported in logs and the admin CLI, not here.
func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.Pool.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	if s.Ready != nil {
		if err := s.Ready(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "version": Version})
}

// handleServiceWorker serves the service worker with the current asset version so
// that an upgrade replaces cached static assets.
func (s *Server) handleServiceWorker(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.static, "js/sw.js")
	if err != nil {
		s.notFound(w, r)
		return
	}
	body := strings.ReplaceAll(string(b), "__VERSION__", s.assetHash)
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Service-Worker-Allowed", "/")
	_, _ = w.Write([]byte(body))
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.static, "manifest.webmanifest")
	if err != nil {
		s.notFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(b)
}

func (s *Server) handleHistoryRedirect(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	if p.IsChild() {
		http.Redirect(w, r, "/c/"+ids.String(p.UserID)+"/tx", http.StatusSeeOther)
		return
	}
	if c, ok := ids.Parse(s.cookie(r, "sg_child")); ok && p.CanAccessChild(c) {
		http.Redirect(w, r, "/c/"+ids.String(c)+"/tx", http.StatusSeeOther)
		return
	}
	if len(p.Children) > 0 {
		http.Redirect(w, r, "/c/"+ids.String(p.Children[0])+"/tx", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/children", http.StatusSeeOther)
}

// selectedChild returns the member for a child id from the page's children.
func selectedChild(pg *Page, id ids.UUID) *family.Member {
	for i := range pg.Children {
		if pg.Children[i].ID == id {
			return &pg.Children[i]
		}
	}
	return nil
}
