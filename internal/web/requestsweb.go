package web

import (
	"net/http"
	"strings"
	"time"

	"github.com/pblumer/sackgeld/internal/allowance"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/requests"
)

// ---------------------------------------------------------------------------
// Requests
// ---------------------------------------------------------------------------

func (s *Server) requestFormData(r *http.Request, p authz.Principal, pg *Page) error {
	_, cats, err := s.categoryMap(r, p)
	if err != nil {
		return err
	}
	goals, err := s.Savings.List(r.Context(), p, pg.Child.ID, false)
	if err != nil {
		return err
	}
	b, err := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, pg.Child.ID)
	if err != nil {
		return err
	}
	pg.Data["Cats"] = cats
	pg.Data["Goals"] = goals
	pg.Data["Kinds"] = requestKinds
	pg.Data["B"] = b
	return nil
}

func (s *Server) handleRequestForm(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.Can(authz.CreateRequest, pg.Child.ID) {
		s.forbidden(w, r)
		return
	}
	if s.handleErr(w, r, s.requestFormData(r, p, pg)) {
		return
	}
	k := r.URL.Query().Get("kind")
	if k == "" {
		k = string(requests.CashPayout)
	}
	pg.Form.Set("kind", k)
	pg.Form.Set("goal", r.URL.Query().Get("goal"))
	s.render(w, r, "requestform", pg)
}

func (s *Server) handleRequestCreate(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	_ = r.ParseForm()
	pg.Form = r.PostForm
	amount, ek := formAmount(r, "amount")
	if ek != "" {
		pg.Errors["amount"] = ek
	}
	kind := requests.Kind(r.FormValue("kind"))
	desc := strings.TrimSpace(r.FormValue("description"))
	if desc == "" {
		desc = pg.T("requestkind." + string(kind))
	}
	if len(pg.Errors) == 0 {
		id, err := s.Requests.Create(r.Context(), p, requests.Input{Child: pg.Child.ID, Kind: kind, Amount: amount, Description: desc,
			Notes: r.FormValue("notes"), CategoryID: formUUID(r, "category"), GoalID: formUUID(r, "goal")})
		if err == nil {
			s.flash(w, "flash.request_sent")
			redirect(w, r, "/requests/"+ids.String(id))
			return
		}
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		pg.Errors["form"] = k
	}
	if s.handleErr(w, r, s.requestFormData(r, p, pg)) {
		return
	}
	s.renderStatus(w, r, http.StatusUnprocessableEntity, "requestform", pg)
}

func (s *Server) handleRequests(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	child, _ := ids.Parse(r.URL.Query().Get("child"))
	if child.Valid && !p.CanAccessChild(child) {
		s.notFound(w, r)
		return
	}
	open, err := s.Requests.List(r.Context(), p, child, true, 100)
	if s.handleErr(w, r, err) {
		return
	}
	all, err := s.Requests.List(r.Context(), p, child, false, 50)
	if s.handleErr(w, r, err) {
		return
	}
	var closed []requests.Request
	for _, x := range all {
		if !x.Status.Open() {
			closed = append(closed, x)
		}
	}
	if p.IsChild() {
		pg.Child = selectedChild(pg, p.UserID)
	}
	pg.Data["Open"] = open
	pg.Data["Closed"] = closed
	s.render(w, r, "requests", pg)
}

func (s *Server) requestPage(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page, status int) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	x, err := s.Requests.Get(r.Context(), p, id)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Child = selectedChild(pg, x.ChildID)
	b, err := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, x.ChildID)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["R"] = x
	pg.Data["B"] = b
	pg.Data["CanDecide"] = p.Can(authz.DecideRequest, x.ChildID)
	pg.Data["CanCancel"] = p.IsChild() && p.UserID == x.ChildID && x.Status.Open()
	if pg.Form.Get("amount") == "" {
		pg.Form.Set("amount", money.FormatInput(x.Amount))
	}
	s.renderStatus(w, r, status, "request", pg)
}

func (s *Server) handleRequest(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	s.requestPage(w, r, p, pg, http.StatusOK)
}

func (s *Server) handleRequestAction(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	ctx := r.Context()
	var err error
	flash := "flash.saved"
	switch r.PathValue("action") {
	case "approve":
		err = s.Requests.Approve(ctx, p, id, r.FormValue("note"))
		flash = "flash.request_approved"
	case "reject":
		err = s.Requests.Reject(ctx, p, id, r.FormValue("note"))
		flash = "flash.request_rejected"
	case "cancel":
		err = s.Requests.Cancel(ctx, p, id)
		flash = "flash.request_cancelled"
	case "revise":
		a, ek := formAmount(r, "amount")
		if ek != "" {
			pg.Errors["amount"] = ek
			break
		}
		err = s.Requests.Revise(ctx, p, id, a)
	case "execute":
		a, ek := formAmount(r, "amount")
		if ek != "" {
			pg.Errors["amount"] = ek
			break
		}
		_, err = s.Requests.Execute(ctx, p, id, a)
		flash = "flash.request_executed"
	default:
		s.notFound(w, r)
		return
	}
	if err != nil {
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		pg.Errors["form"] = k
	}
	if len(pg.Errors) > 0 {
		_ = r.ParseForm()
		pg.Form = r.PostForm
		s.requestPage(w, r, p, pg, http.StatusUnprocessableEntity)
		return
	}
	s.flash(w, flash)
	redirect(w, r, "/requests/"+ids.String(id))
}

// ---------------------------------------------------------------------------
// Allowance rules
// ---------------------------------------------------------------------------

func (s *Server) handleAllowance(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	rules, err := s.Allowance.List(r.Context(), p, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	next, err := s.Allowance.Next(r.Context(), p, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	weekly, err := s.Savings.WeeklyAllowance(r.Context(), p, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Rules"] = rules
	pg.Data["Next"] = next
	pg.Data["Weekly"] = weekly
	pg.Data["CanManage"] = p.Can(authz.ManageAllowance, pg.Child.ID)
	if id, ok := ids.Parse(r.URL.Query().Get("history")); ok {
		h, err := s.Allowance.History(r.Context(), p, id)
		if err == nil {
			pg.Data["History"] = h
			pg.Data["HistoryID"] = id
		}
	}
	s.render(w, r, "allowance", pg)
}

func (s *Server) allowanceFormData(r *http.Request, p authz.Principal, pg *Page) error {
	members, err := s.Family.Members(r.Context(), p)
	if err != nil {
		return err
	}
	var parents []any
	for _, m := range members {
		if m.Role == authz.Parent && m.Active() {
			parents = append(parents, m)
		}
	}
	pg.Data["Parents"] = parents
	pg.Data["Weekdays"] = []int{1, 2, 3, 4, 5, 6, 0}
	return nil
}

func (s *Server) handleAllowanceForm(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.Can(authz.ManageAllowance, pg.Child.ID) {
		s.forbidden(w, r)
		return
	}
	if s.handleErr(w, r, s.allowanceFormData(r, p, pg)) {
		return
	}
	if id, ok := pathUUID(r, "id"); ok {
		rule, err := s.Allowance.Get(r.Context(), p, id)
		if err != nil || rule.ChildID != pg.Child.ID {
			s.notFound(w, r)
			return
		}
		pg.Data["Rule"] = rule
		f := pg.Form
		f.Set("name", rule.Name)
		f.Set("amount", money.FormatInput(rule.Amount))
		f.Set("recurrence", string(rule.Schedule.Recurrence))
		f.Set("weekday", itoa(int(rule.Schedule.Weekday)))
		f.Set("day_of_month", itoa(rule.Schedule.DayOfMonth))
		f.Set("start", rule.Schedule.Start.Format("2006-01-02"))
		if rule.Schedule.End != nil {
			f.Set("end", rule.Schedule.End.Format("2006-01-02"))
		}
		f.Set("owner", ids.String(rule.OwnerID))
	} else {
		pg.Form.Set("recurrence", "weekly")
		pg.Form.Set("weekday", "6")
		pg.Form.Set("day_of_month", "1")
		pg.Form.Set("start", pg.Today.Format("2006-01-02"))
		pg.Form.Set("owner", ids.String(p.UserID))
		pg.Form.Set("name", pg.T("allowance.default_name"))
	}
	s.render(w, r, "allowanceform", pg)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func (s *Server) handleAllowanceSave(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	_ = r.ParseForm()
	pg.Form = r.PostForm
	amount, ek := formAmount(r, "amount")
	if ek != "" {
		pg.Errors["amount"] = ek
	}
	start, dk := formDate(r, "start", pg.Today)
	if dk != "" {
		pg.Errors["start"] = dk
	}
	end, ek2 := formOptDate(r, "end")
	if ek2 != "" {
		pg.Errors["end"] = ek2
	}
	in := allowance.Input{Name: r.FormValue("name"), Amount: amount, Recurrence: allowance.Recurrence(r.FormValue("recurrence")),
		Weekday: time.Weekday(formInt(r, "weekday", 6)), DayOfMonth: formInt(r, "day_of_month", 1), Start: start, End: end,
		Owner: formUUID(r, "owner")}
	if len(pg.Errors) == 0 {
		var err error
		if id, ok := pathUUID(r, "id"); ok {
			err = s.Allowance.Update(r.Context(), p, id, in)
		} else {
			_, err = s.Allowance.Create(r.Context(), p, pg.Child.ID, in)
		}
		if err == nil {
			s.flash(w, "flash.saved")
			redirect(w, r, pg.ChildBase()+"/allowance")
			return
		}
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		pg.Errors["form"] = k
	}
	if id, ok := pathUUID(r, "id"); ok {
		if rule, err := s.Allowance.Get(r.Context(), p, id); err == nil {
			pg.Data["Rule"] = rule
		}
	}
	if s.handleErr(w, r, s.allowanceFormData(r, p, pg)) {
		return
	}
	s.renderStatus(w, r, http.StatusUnprocessableEntity, "allowanceform", pg)
}

func (s *Server) handleAllowanceAction(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	rule, err := s.Allowance.Get(r.Context(), p, id)
	if err != nil || rule.ChildID != pg.Child.ID {
		s.notFound(w, r)
		return
	}
	switch r.PathValue("action") {
	case "pause":
		err = s.Allowance.SetPaused(r.Context(), p, id, true)
	case "resume":
		err = s.Allowance.SetPaused(r.Context(), p, id, false)
	case "end":
		err = s.Allowance.End(r.Context(), p, id)
	default:
		s.notFound(w, r)
		return
	}
	if err != nil {
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		s.flash(w, k)
	} else {
		s.flash(w, "flash.saved")
	}
	redirect(w, r, pg.ChildBase()+"/allowance")
}
