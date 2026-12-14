package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/pblumer/sackgeld/internal/allowance"
	"github.com/pblumer/sackgeld/internal/analytics"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/httpx"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// apiError writes the uniform error representation {"error": {"code": ..., "message": ...}}.
func (s *Server) apiError(w http.ResponseWriter, r *http.Request, status int, code string) {
	locale := "en"
	if p, ok := principal(r); ok {
		locale = p.Locale
	}
	msg := s.I18n.T(locale, "error."+code)
	if msg == "error."+code {
		msg = http.StatusText(status)
	}
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

// codeOf returns the stable API error code of a domain error.
func codeOf(err error, def string) string {
	if k := errKey(err); k != "" {
		return strings.TrimPrefix(k, "error.")
	}
	return def
}

// apiResult maps a service error to an API response. Returns true when handled.
func (s *Server) apiResult(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, authz.ErrForbidden):
		s.apiError(w, r, http.StatusForbidden, "forbidden")
	case errors.Is(err, db.ErrNotFound):
		s.apiError(w, r, http.StatusNotFound, "not_found")
	default:
		if k := errKey(err); k != "" {
			status := http.StatusUnprocessableEntity
			if errors.Is(err, ledger.ErrIdempotencyConflict) || errors.Is(err, requests.ErrInvalidTransition) || errors.Is(err, ledger.ErrAlreadyReversed) {
				status = http.StatusConflict
			}
			s.apiError(w, r, status, strings.TrimPrefix(k, "error."))
		} else {
			s.serverError(w, r, err)
		}
	}
	return true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return false
	}
	return true
}

func apiKey(r *http.Request, body string) string {
	k := r.Header.Get("Idempotency-Key")
	if k == "" {
		k = body
	}
	k = strings.TrimSpace(k)
	if k == "" || len(k) > 100 {
		return ""
	}
	return "api:" + k
}

// API representations.

type apiMoney struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

func m(a money.Amount) apiMoney { return apiMoney{int64(a), "CHF"} }

type apiTx struct {
	ID             string   `json:"id"`
	ChildID        string   `json:"child_id"`
	Type           string   `json:"type"`
	Classification string   `json:"classification"`
	Amount         apiMoney `json:"amount"`
	WealthEffect   apiMoney `json:"wealth_effect"`
	EffectiveDate  string   `json:"effective_date"`
	CreatedAt      string   `json:"created_at"`
	Description    string   `json:"description"`
	Notes          string   `json:"notes,omitempty"`
	CategoryID     string   `json:"category_id,omitempty"`
	From           string   `json:"from_account"`
	To             string   `json:"to_account"`
	FromKind       string   `json:"from_kind"`
	ToKind         string   `json:"to_kind"`
	Actor          string   `json:"actor,omitempty"`
	Origin         string   `json:"origin"`
	EnteredByChild bool     `json:"entered_by_child"`
	SavingsGoalID  string   `json:"savings_goal_id,omitempty"`
	RequestID      string   `json:"request_id,omitempty"`
	OriginalID     string   `json:"original_id,omitempty"`
}

func toAPITx(t ledger.Transaction) apiTx {
	return apiTx{ID: ids.String(t.ID), ChildID: ids.String(t.ChildID), Type: string(t.Type), Classification: string(t.Class),
		Amount: m(t.Amount), WealthEffect: m(t.WealthDelta), EffectiveDate: t.EffectiveDate.Format("2006-01-02"),
		CreatedAt: t.CreatedAt.UTC().Format(time.RFC3339), Description: t.Description, Notes: t.Notes,
		CategoryID: ids.String(t.CategoryID), From: ids.String(t.Source), To: ids.String(t.Dest),
		FromKind: string(t.SourceKind), ToKind: string(t.DestKind), Actor: t.ActorName, Origin: t.Origin,
		EnteredByChild: t.EnteredByChild, SavingsGoalID: ids.String(t.SavingsGoalID), RequestID: ids.String(t.RequestID),
		OriginalID: ids.String(t.OriginalID)}
}

func (s *Server) apiChild(w http.ResponseWriter, r *http.Request, p authz.Principal) (ids.UUID, bool) {
	c, ok := pathUUID(r, "child")
	if !ok || !p.CanAccessChild(c) {
		s.apiError(w, r, http.StatusNotFound, "not_found")
		return ids.UUID{}, false
	}
	return c, true
}

func (s *Server) apiRoutes(mux *http.ServeMux) {
	auth := func(name string, limit int, h http.HandlerFunc) http.HandlerFunc {
		return s.rateLimit(name, limit, time.Minute, h)
	}
	mux.HandleFunc("POST /api/v1/auth/register/begin", auth("register", 20, s.apiRegisterBegin))
	mux.HandleFunc("POST /api/v1/auth/register/finish", auth("register", 20, s.apiRegisterFinish))
	mux.HandleFunc("POST /api/v1/auth/login/begin", auth("login", 30, s.apiLoginBegin))
	mux.HandleFunc("POST /api/v1/auth/login/finish", auth("login", 30, s.apiLoginFinish))

	a := s.requireAuth
	mux.HandleFunc("GET /api/v1/me", a(s.apiMe))
	mux.HandleFunc("GET /api/v1/children", a(s.apiChildren))
	mux.HandleFunc("GET /api/v1/children/{child}/balances", a(s.apiBalances))
	mux.HandleFunc("GET /api/v1/children/{child}/transactions", a(s.apiTransactions))
	mux.HandleFunc("GET /api/v1/transactions/{id}", a(s.apiTransaction))
	mux.HandleFunc("POST /api/v1/children/{child}/cash/expenses", a(s.apiCash("expense")))
	mux.HandleFunc("POST /api/v1/children/{child}/cash/income", a(s.apiCash("income")))
	mux.HandleFunc("POST /api/v1/children/{child}/cash/gifts", a(s.apiCash("gift")))
	mux.HandleFunc("POST /api/v1/children/{child}/cash/payouts", a(s.apiCash("payout")))
	mux.HandleFunc("POST /api/v1/children/{child}/cash/returns", a(s.apiCash("return")))
	mux.HandleFunc("POST /api/v1/children/{child}/cash/reconciliations", a(s.apiReconcile))
	mux.HandleFunc("POST /api/v1/children/{child}/purchases", a(s.apiPurchase))
	mux.HandleFunc("POST /api/v1/children/{child}/credits", a(s.apiCredit))
	mux.HandleFunc("POST /api/v1/transactions/{id}/refunds", a(s.apiRefund))
	mux.HandleFunc("POST /api/v1/transactions/{id}/reversal", a(s.apiReverse))
	mux.HandleFunc("GET /api/v1/children/{child}/allowance-rules", a(s.apiRules))
	mux.HandleFunc("POST /api/v1/children/{child}/allowance-rules", a(s.apiRuleCreate))
	mux.HandleFunc("POST /api/v1/allowance-rules/{id}/{action}", a(s.apiRuleAction))
	mux.HandleFunc("GET /api/v1/children/{child}/goals", a(s.apiGoals))
	mux.HandleFunc("POST /api/v1/children/{child}/goals", a(s.apiGoalCreate))
	mux.HandleFunc("GET /api/v1/goals/{id}", a(s.apiGoal))
	mux.HandleFunc("POST /api/v1/goals/{id}/{action}", a(s.apiGoalAction))
	mux.HandleFunc("GET /api/v1/children/{child}/wishes", a(s.apiWishes))
	mux.HandleFunc("POST /api/v1/children/{child}/wishes", a(s.apiWishCreate))
	mux.HandleFunc("GET /api/v1/requests", a(s.apiRequests))
	mux.HandleFunc("POST /api/v1/children/{child}/requests", a(s.apiRequestCreate))
	mux.HandleFunc("GET /api/v1/requests/{id}", a(s.apiRequest))
	mux.HandleFunc("POST /api/v1/requests/{id}/{action}", a(s.apiRequestAction))
	mux.HandleFunc("GET /api/v1/categories", a(s.apiCategories))
	mux.HandleFunc("GET /api/v1/children/{child}/analytics", a(s.apiAnalytics))
	mux.HandleFunc("GET /api/v1/notifications", a(s.apiNotifications))
	mux.HandleFunc("POST /api/v1/notifications/read", a(s.apiNotificationsRead))
	mux.HandleFunc("GET /api/v1/devices", a(s.apiDevices))
	mux.HandleFunc("POST /api/v1/devices/{id}/revoke", a(s.apiDeviceRevoke))
	mux.HandleFunc("GET /api/v1/push/key", a(s.apiPushKey))
	mux.HandleFunc("POST /api/v1/push/subscriptions", a(s.apiPushSubscribe))
	mux.HandleFunc("DELETE /api/v1/push/subscriptions", a(s.apiPushUnsubscribe))
	mux.HandleFunc("GET /api/v1/exports/transactions.csv", a(s.handleExportCSV))
	mux.HandleFunc("GET /api/v1/exports/family.json", a(s.handleExportJSON))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { s.apiError(w, r, http.StatusNotFound, "not_found") })
}

func (s *Server) apiMe(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	children := []string{}
	for _, c := range p.Children {
		children = append(children, ids.String(c))
	}
	// csrf_token lets API clients send X-CSRF-Token on state-changing requests.
	csrf := ""
	if sess := session(r); sess != nil {
		csrf = httpx.CSRFToken(sess.CSRFSecret)
	}
	writeJSON(w, 200, map[string]any{"id": ids.String(p.UserID), "family_id": ids.String(p.FamilyID), "role": p.Role,
		"display_name": p.DisplayName, "locale": p.Locale, "theme": p.Theme, "children": children, "csrf_token": csrf})
}

func (s *Server) apiChildren(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	ms, err := s.Family.Children(r.Context(), p)
	if s.apiResult(w, r, err) {
		return
	}
	out := []map[string]any{}
	for _, c := range ms {
		out = append(out, map[string]any{"id": ids.String(c.ID), "display_name": c.DisplayName, "avatar": c.Avatar, "status": c.Status})
	}
	writeJSON(w, 200, map[string]any{"children": out})
}

func (s *Server) apiBalances(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	b, err := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, c)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"pocket": m(b.Pocket), "pocket_reserved": m(b.PocketReserved), "cash": m(b.Cash),
		"savings": m(b.Savings), "savings_reserved": m(b.SavingsReserved), "total": m(b.Total()), "free": m(b.Free()),
		"free_pocket": m(b.FreePocket())})
}

func parseFilter(r *http.Request) ledger.Filter {
	q := r.URL.Query()
	f := ledger.Filter{Limit: formIntQ(q.Get("limit"), 50), Offset: formIntQ(q.Get("offset"), 0), Query: q.Get("q")}
	if t, err := time.Parse("2006-01-02", q.Get("from")); err == nil {
		f.From = t
	}
	if t, err := time.Parse("2006-01-02", q.Get("to")); err == nil {
		f.To = t
	}
	if c := q.Get("class"); c == "income" || c == "expense" || c == "transfer" || c == "adjustment" {
		f.Class = ledger.Classification(c)
	}
	for _, t := range q["type"] {
		for _, x := range ledger.AllTypes {
			if string(x) == t {
				f.Types = append(f.Types, x)
			}
		}
	}
	f.CategoryID, _ = ids.Parse(q.Get("category"))
	f.ActorID, _ = ids.Parse(q.Get("actor"))
	f.AccountID, _ = ids.Parse(q.Get("account"))
	f.GoalID, _ = ids.Parse(q.Get("goal"))
	return f
}

func formIntQ(s string, def int) int {
	n := 0
	if s == "" {
		return def
	}
	for _, c := range s {
		if c < '0' || c > '9' || n > 1e6 {
			return def
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func (s *Server) apiTransactions(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	f := parseFilter(r)
	txs, more, err := s.Ledger.List(r.Context(), s.Pool, p.FamilyID, c, f)
	if s.apiResult(w, r, err) {
		return
	}
	out := []apiTx{}
	for _, t := range txs {
		out = append(out, toAPITx(t))
	}
	resp := map[string]any{"transactions": out, "has_more": more}
	if more {
		resp["next_offset"] = f.Offset + len(txs)
	}
	writeJSON(w, 200, resp)
}

func (s *Server) apiTransaction(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	t, rel, left, err := s.Spending.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	related := []apiTx{}
	for _, x := range rel {
		related = append(related, toAPITx(x))
	}
	writeJSON(w, 200, map[string]any{"transaction": toAPITx(t), "related": related, "refundable": m(left)})
}

type apiEntry struct {
	Amount         int64  `json:"amount"`
	Description    string `json:"description"`
	Notes          string `json:"notes"`
	CategoryID     string `json:"category_id"`
	Date           string `json:"date"`
	GoalID         string `json:"goal_id"`
	ToCash         bool   `json:"to_cash"`
	Type           string `json:"type"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (e apiEntry) date() time.Time {
	t, _ := time.Parse("2006-01-02", e.Date)
	return t
}

func (s *Server) apiCash(kind string) func(http.ResponseWriter, *http.Request, authz.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p authz.Principal) {
		c, ok := s.apiChild(w, r, p)
		if !ok {
			return
		}
		var in apiEntry
		if !decode(w, r, &in) {
			s.apiError(w, r, 400, "invalid_json")
			return
		}
		key := apiKey(r, in.IdempotencyKey)
		if key == "" {
			s.apiError(w, r, 400, "idempotency_key_required")
			return
		}
		cat, _ := ids.Parse(in.CategoryID)
		e := cash.Entry{Child: c, Amount: money.Amount(in.Amount), Description: in.Description, Notes: in.Notes, CategoryID: cat, Date: in.date(), IdempotencyKey: key}
		var t ledger.Transaction
		var err error
		switch kind {
		case "expense":
			t, err = s.Cash.Expense(r.Context(), p, e)
		case "income":
			t, err = s.Cash.Income(r.Context(), p, e, false)
		case "gift":
			t, err = s.Cash.Income(r.Context(), p, e, true)
		case "payout":
			t, err = s.Cash.Payout(r.Context(), p, e)
		case "return":
			t, err = s.Cash.Return(r.Context(), p, e)
		}
		if s.apiResult(w, r, err) {
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"transaction": toAPITx(t)})
	}
}

func (s *Server) apiReconcile(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	var in struct {
		Expected       int64  `json:"expected"`
		Counted        int64  `json:"counted"`
		Reason         string `json:"reason"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	key := apiKey(r, in.IdempotencyKey)
	if key == "" {
		s.apiError(w, r, 400, "idempotency_key_required")
		return
	}
	t, err := s.Cash.Reconcile(r.Context(), p, c, money.Amount(in.Expected), money.Amount(in.Counted), in.Reason, key)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"transaction": toAPITx(t)})
}

func (s *Server) apiPurchase(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	var in apiEntry
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	key := apiKey(r, in.IdempotencyKey)
	if key == "" {
		s.apiError(w, r, 400, "idempotency_key_required")
		return
	}
	cat, _ := ids.Parse(in.CategoryID)
	goal, _ := ids.Parse(in.GoalID)
	t, err := s.Spending.Purchase(r.Context(), p, spending.Entry{Child: c, Amount: money.Amount(in.Amount), Description: in.Description,
		Notes: in.Notes, CategoryID: cat, Date: in.date(), FundingGoal: goal, IdempotencyKey: key})
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"transaction": toAPITx(t)})
}

func (s *Server) apiCredit(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	var in apiEntry
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	key := apiKey(r, in.IdempotencyKey)
	if key == "" {
		s.apiError(w, r, 400, "idempotency_key_required")
		return
	}
	e := spending.Entry{Child: c, Amount: money.Amount(in.Amount), Description: in.Description, Notes: in.Notes, Date: in.date(), ToCash: in.ToCash, IdempotencyKey: key}
	var t ledger.Transaction
	var err error
	if in.Type == "opening_balance" {
		t, err = s.Spending.OpeningBalance(r.Context(), p, e)
	} else {
		t, err = s.Spending.Credit(r.Context(), p, ledger.Type(in.Type), e)
	}
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"transaction": toAPITx(t)})
}

func (s *Server) apiRefund(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	var in apiEntry
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	key := apiKey(r, in.IdempotencyKey)
	if key == "" {
		s.apiError(w, r, 400, "idempotency_key_required")
		return
	}
	t, err := s.Spending.Refund(r.Context(), p, id, money.Amount(in.Amount), in.Description, key)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"transaction": toAPITx(t)})
}

func (s *Server) apiReverse(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	var in struct {
		Reason         string `json:"reason"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	key := apiKey(r, in.IdempotencyKey)
	if key == "" {
		s.apiError(w, r, 400, "idempotency_key_required")
		return
	}
	t, err := s.Spending.Reverse(r.Context(), p, id, in.Reason, key)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"transaction": toAPITx(t)})
}

func apiRule(x allowance.Rule) map[string]any {
	out := map[string]any{"id": ids.String(x.ID), "child_id": ids.String(x.ChildID), "owner_id": ids.String(x.OwnerID), "owner": x.OwnerName,
		"name": x.Name, "amount": m(x.Amount), "recurrence": x.Schedule.Recurrence, "start_date": x.Schedule.Start.Format("2006-01-02"),
		"timezone": x.Timezone, "paused": x.Paused, "ended": x.Ended, "version": x.Version}
	if x.Schedule.Recurrence == allowance.Monthly {
		out["day_of_month"] = x.Schedule.DayOfMonth
	} else {
		out["weekday"] = int(x.Schedule.Weekday)
	}
	if x.Schedule.End != nil {
		out["end_date"] = x.Schedule.End.Format("2006-01-02")
	}
	if x.NextDate != nil {
		out["next_date"] = x.NextDate.Format("2006-01-02")
	}
	return out
}

func (s *Server) apiRules(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	rules, err := s.Allowance.List(r.Context(), p, c)
	if s.apiResult(w, r, err) {
		return
	}
	out := []map[string]any{}
	for _, x := range rules {
		out = append(out, apiRule(x))
	}
	writeJSON(w, 200, map[string]any{"rules": out})
}

type apiRuleIn struct {
	Name       string `json:"name"`
	Amount     int64  `json:"amount"`
	Recurrence string `json:"recurrence"`
	Weekday    int    `json:"weekday"`
	DayOfMonth int    `json:"day_of_month"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
	OwnerID    string `json:"owner_id"`
}

func (in apiRuleIn) input() allowance.Input {
	st, _ := time.Parse("2006-01-02", in.StartDate)
	out := allowance.Input{Name: in.Name, Amount: money.Amount(in.Amount), Recurrence: allowance.Recurrence(in.Recurrence),
		Weekday: time.Weekday(in.Weekday), DayOfMonth: in.DayOfMonth, Start: st}
	if e, err := time.Parse("2006-01-02", in.EndDate); err == nil {
		out.End = &e
	}
	out.Owner, _ = ids.Parse(in.OwnerID)
	return out
}

func (s *Server) apiRuleCreate(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	var in apiRuleIn
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	id, err := s.Allowance.Create(r.Context(), p, c, in.input())
	if s.apiResult(w, r, err) {
		return
	}
	rule, err := s.Allowance.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, apiRule(rule))
}

func (s *Server) apiRuleAction(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	var err error
	switch r.PathValue("action") {
	case "pause":
		err = s.Allowance.SetPaused(r.Context(), p, id, true)
	case "resume":
		err = s.Allowance.SetPaused(r.Context(), p, id, false)
	case "end":
		err = s.Allowance.End(r.Context(), p, id)
	case "update":
		var in apiRuleIn
		if !decode(w, r, &in) {
			s.apiError(w, r, 400, "invalid_json")
			return
		}
		err = s.Allowance.Update(r.Context(), p, id, in.input())
	default:
		s.apiError(w, r, 404, "not_found")
		return
	}
	if s.apiResult(w, r, err) {
		return
	}
	rule, err := s.Allowance.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, 200, apiRule(rule))
}

func apiGoal(g savings.Goal) map[string]any {
	out := map[string]any{"id": ids.String(g.ID), "child_id": ids.String(g.ChildID), "name": g.Name, "description": g.Description,
		"target": m(g.Target), "saved": m(g.Saved), "reserved": m(g.Reserved), "remaining": m(g.Remaining()), "icon": g.Icon,
		"priority": g.Priority, "state": g.State, "created_at": g.CreatedAt.UTC().Format(time.RFC3339)}
	if g.TargetDate != nil {
		out["target_date"] = g.TargetDate.Format("2006-01-02")
	}
	return out
}

func (s *Server) apiGoals(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	goals, err := s.Savings.List(r.Context(), p, c, r.URL.Query().Get("closed") == "true")
	if s.apiResult(w, r, err) {
		return
	}
	out := []map[string]any{}
	for _, g := range goals {
		out = append(out, apiGoal(g))
	}
	writeJSON(w, 200, map[string]any{"goals": out})
}

type apiGoalIn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Target      int64  `json:"target"`
	TargetDate  string `json:"target_date"`
	Icon        string `json:"icon"`
	Priority    int    `json:"priority"`
}

func (s *Server) apiGoalCreate(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	var in apiGoalIn
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	gi := savings.GoalInput{Name: in.Name, Description: in.Description, Target: money.Amount(in.Target), Icon: in.Icon, Priority: in.Priority}
	if t, err := time.Parse("2006-01-02", in.TargetDate); err == nil {
		gi.TargetDate = &t
	}
	id, err := s.Savings.Create(r.Context(), p, c, gi)
	if s.apiResult(w, r, err) {
		return
	}
	g, err := s.Savings.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, apiGoal(g))
}

func (s *Server) apiGoal(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	g, err := s.Savings.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	f, err := s.Savings.Forecast(r.Context(), p, g)
	if s.apiResult(w, r, err) {
		return
	}
	out := apiGoal(g)
	out["forecast"] = map[string]any{"percent": f.PercentDone, "weekly_rate": m(f.WeeklyRate), "basis": f.Basis, "weeks": f.Weeks}
	writeJSON(w, 200, out)
}

func (s *Server) apiGoalAction(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	var in struct {
		Amount          int64  `json:"amount"`
		State           string `json:"state"`
		Release         bool   `json:"release_remaining"`
		Percent         bool   `json:"percent"`
		Value           int64  `json:"value"`
		AllowanceRuleID string `json:"allowance_rule_id"`
		IdempotencyKey  string `json:"idempotency_key"`
	}
	if r.ContentLength != 0 && !decode(w, r, &in) { // pause/resume need no body
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	key := apiKey(r, in.IdempotencyKey)
	var err error
	var t ledger.Transaction
	switch r.PathValue("action") {
	case "contributions", "withdrawals", "close":
		if key == "" {
			s.apiError(w, r, 400, "idempotency_key_required")
			return
		}
	}
	switch r.PathValue("action") {
	case "contributions":
		t, err = s.Savings.Contribute(r.Context(), p, id, money.Amount(in.Amount), key)
	case "withdrawals":
		t, err = s.Savings.Withdraw(r.Context(), p, id, money.Amount(in.Amount), key)
	case "close":
		err = s.Savings.Close(r.Context(), p, id, in.State, in.Release, key)
	case "pause":
		err = s.Savings.SetPaused(r.Context(), p, id, true)
	case "resume":
		err = s.Savings.SetPaused(r.Context(), p, id, false)
	case "auto-rule":
		rule, _ := ids.Parse(in.AllowanceRuleID)
		err = s.Savings.SetAutoRule(r.Context(), p, id, in.Percent, in.Value, rule)
	default:
		s.apiError(w, r, 404, "not_found")
		return
	}
	if s.apiResult(w, r, err) {
		return
	}
	if t.ID.Valid {
		writeJSON(w, http.StatusCreated, map[string]any{"transaction": toAPITx(t)})
		return
	}
	g, err := s.Savings.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, 200, apiGoal(g))
}

func (s *Server) apiWishes(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	ws, err := s.Savings.Wishes(r.Context(), p, c)
	if s.apiResult(w, r, err) {
		return
	}
	out := []map[string]any{}
	for _, x := range ws {
		item := map[string]any{"id": ids.String(x.ID), "name": x.Name, "description": x.Description, "link": x.Link, "priority": x.Priority, "icon": x.Icon}
		if x.Price != nil {
			item["price"] = m(*x.Price)
		}
		out = append(out, item)
	}
	writeJSON(w, 200, map[string]any{"wishes": out})
}

func (s *Server) apiWishCreate(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	var in struct {
		Name        string `json:"name"`
		Price       *int64 `json:"price"`
		Description string `json:"description"`
		Link        string `json:"link"`
		Priority    int    `json:"priority"`
		Icon        string `json:"icon"`
	}
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	wi := savings.WishInput{Name: in.Name, Description: in.Description, Link: in.Link, Priority: in.Priority, Icon: in.Icon}
	if in.Price != nil {
		a := money.Amount(*in.Price)
		wi.Price = &a
	}
	id, err := s.Savings.CreateWish(r.Context(), p, c, wi)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": ids.String(id)})
}

func apiReq(x requests.Request) map[string]any {
	out := map[string]any{"id": ids.String(x.ID), "child_id": ids.String(x.ChildID), "kind": x.Kind, "amount": m(x.Amount),
		"description": x.Description, "notes": x.Notes, "status": x.Status, "created_at": x.CreatedAt.UTC().Format(time.RFC3339),
		"expires_at": x.ExpiresAt.UTC().Format(time.RFC3339), "decided_by": x.DecidedByName, "decision_note": x.DecisionNote,
		"savings_goal_id": ids.String(x.SavingsGoalID), "category_id": ids.String(x.CategoryID), "transaction_id": ids.String(x.TransactionID)}
	return out
}

func (s *Server) apiRequests(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	child, _ := ids.Parse(r.URL.Query().Get("child"))
	list, err := s.Requests.List(r.Context(), p, child, r.URL.Query().Get("open") == "true", 100)
	if s.apiResult(w, r, err) {
		return
	}
	out := []map[string]any{}
	for _, x := range list {
		out = append(out, apiReq(x))
	}
	writeJSON(w, 200, map[string]any{"requests": out})
}

func (s *Server) apiRequestCreate(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	var in struct {
		Kind        string `json:"kind"`
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
		Notes       string `json:"notes"`
		CategoryID  string `json:"category_id"`
		GoalID      string `json:"goal_id"`
	}
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	cat, _ := ids.Parse(in.CategoryID)
	goal, _ := ids.Parse(in.GoalID)
	id, err := s.Requests.Create(r.Context(), p, requests.Input{Child: c, Kind: requests.Kind(in.Kind), Amount: money.Amount(in.Amount),
		Description: in.Description, Notes: in.Notes, CategoryID: cat, GoalID: goal})
	if s.apiResult(w, r, err) {
		return
	}
	x, err := s.Requests.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, apiReq(x))
}

func (s *Server) apiRequest(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	x, err := s.Requests.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, 200, apiReq(x))
}

func (s *Server) apiRequestAction(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	var in struct {
		Note   string `json:"note"`
		Amount int64  `json:"amount"`
	}
	if r.ContentLength != 0 && !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	var err error
	switch r.PathValue("action") {
	case "approve":
		err = s.Requests.Approve(r.Context(), p, id, in.Note)
	case "reject":
		err = s.Requests.Reject(r.Context(), p, id, in.Note)
	case "cancel":
		err = s.Requests.Cancel(r.Context(), p, id)
	case "revise":
		err = s.Requests.Revise(r.Context(), p, id, money.Amount(in.Amount))
	case "execute":
		_, err = s.Requests.Execute(r.Context(), p, id, money.Amount(in.Amount))
	default:
		s.apiError(w, r, 404, "not_found")
		return
	}
	if s.apiResult(w, r, err) {
		return
	}
	x, err := s.Requests.Get(r.Context(), p, id)
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, 200, apiReq(x))
}

func (s *Server) apiCategories(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	cats, err := s.Categories.List(r.Context(), p, true)
	if s.apiResult(w, r, err) {
		return
	}
	out := []map[string]any{}
	for _, c := range cats {
		out = append(out, map[string]any{"id": ids.String(c.ID), "key": c.BuiltinKey, "name": c.Label(func(k string) string { return s.I18n.T(p.Locale, k) }),
			"icon": c.Icon, "archived": c.Archived})
	}
	writeJSON(w, 200, map[string]any{"categories": out})
}

func (s *Server) apiAnalytics(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	c, ok := s.apiChild(w, r, p)
	if !ok {
		return
	}
	q := r.URL.Query()
	from, _ := time.Parse("2006-01-02", q.Get("from"))
	to, _ := time.Parse("2006-01-02", q.Get("to"))
	per := analytics.ResolvePeriod(q.Get("period"), todayZurich(s.Clock.Now()), from, to)
	rep, err := s.Analytics.Compute(r.Context(), p, c, per)
	if s.apiResult(w, r, err) {
		return
	}
	cats := []map[string]any{}
	for _, x := range rep.Categories {
		cats = append(cats, map[string]any{"category_id": ids.String(x.ID), "key": x.Key, "name": x.Name, "amount": m(x.Amount)})
	}
	src := []map[string]any{}
	for _, x := range rep.Sources {
		src = append(src, map[string]any{"type": x.Key, "amount": m(x.Amount)})
	}
	series := []map[string]any{}
	for _, x := range rep.Series {
		series = append(series, map[string]any{"date": x.Date.Format("2006-01-02"), "wealth": m(x.Wealth), "saved": m(x.Saved)})
	}
	sm := rep.Summary
	writeJSON(w, 200, map[string]any{"period": map[string]string{"key": per.Key, "from": per.From.Format("2006-01-02"), "to": per.To.Format("2006-01-02")},
		"income": m(sm.Income), "expenses": m(sm.Expenses), "adjustments": m(sm.Adjustments), "net": m(sm.Net), "saved_net": m(sm.SavedNet),
		"savings_ratio_percent": sm.SavingsRatio, "opening_wealth": m(sm.OpeningWealth), "closing_wealth": m(sm.ClosingWealth),
		"expenses_by_category": cats, "income_by_source": src, "series": series})
}

func (s *Server) apiNotifications(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	list, err := s.Notifications.List(r.Context(), p, 50)
	if s.apiResult(w, r, err) {
		return
	}
	out := []map[string]any{}
	for _, n := range list {
		out = append(out, map[string]any{"id": ids.String(n.ID), "kind": n.Kind, "text": s.notificationText(p.Locale, n), "link": n.Link,
			"created_at": n.CreatedAt.UTC().Format(time.RFC3339), "read": n.Read})
	}
	writeJSON(w, 200, map[string]any{"notifications": out})
}

func (s *Server) apiNotificationsRead(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	var in struct {
		ID string `json:"id"`
	}
	if r.ContentLength != 0 && !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	// Without an id all notifications are marked read; an invalid id is an error.
	var id ids.UUID
	if in.ID != "" {
		var ok bool
		if id, ok = ids.Parse(in.ID); !ok {
			s.apiError(w, r, 400, "invalid_id")
			return
		}
	}
	if s.apiResult(w, r, s.Notifications.MarkRead(r.Context(), p, id)) {
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) apiDevices(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	ds, err := s.Identity.Devices(r.Context(), p)
	if s.apiResult(w, r, err) {
		return
	}
	out := []map[string]any{}
	for _, d := range ds {
		out = append(out, map[string]any{"id": ids.String(d.ID), "user_id": ids.String(d.UserID), "user": d.UserName, "name": d.Name,
			"kind": d.Kind, "created_at": d.CreatedAt.UTC().Format(time.RFC3339), "revoked": d.RevokedAt != nil, "current": d.Current})
	}
	writeJSON(w, 200, map[string]any{"devices": out})
}

func (s *Server) apiDeviceRevoke(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, _ := pathUUID(r, "id")
	if s.apiResult(w, r, s.Identity.RevokeDevice(r.Context(), p, id)) {
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) apiPushKey(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	pub, _, err := s.Notifications.VAPIDKeys(r.Context())
	if s.apiResult(w, r, err) {
		return
	}
	writeJSON(w, 200, map[string]any{"public_key": pub})
}

func (s *Server) apiPushSubscribe(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		ExpirationTime any `json:"expirationTime"`
	}
	if !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	if s.apiResult(w, r, s.Notifications.Subscribe(r.Context(), p, in.Endpoint, in.Keys.P256dh, in.Keys.Auth)) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
}

func (s *Server) apiPushUnsubscribe(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if r.ContentLength != 0 && !decode(w, r, &in) {
		s.apiError(w, r, 400, "invalid_json")
		return
	}
	if s.apiResult(w, r, s.Notifications.Unsubscribe(r.Context(), p, in.Endpoint)) {
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
