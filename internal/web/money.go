package web

import (
	"io"
	"net/http"
	"strconv"

	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/spending"
)

// cashOp describes a cash form.
type cashOp struct {
	Title      string
	ParentOnly bool
	Category   bool
}

// cashOps defines the cash forms: who may use them and which service call they make.
var cashOps = map[string]cashOp{
	"expense": {"cash.expense", false, true},
	"income":  {"cash.income", false, false},
	"payout":  {"cash.payout", true, false},
	"return":  {"cash.return", true, false},
}

func (s *Server) cashFormData(r *http.Request, p authz.Principal, pg *Page, op string) error {
	_, cats, err := s.categoryMap(r, p)
	if err != nil {
		return err
	}
	recent, err := s.Categories.Recent(r.Context(), p, pg.Child.ID, 4)
	if err != nil {
		return err
	}
	b, err := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, pg.Child.ID)
	if err != nil {
		return err
	}
	pg.Data["Op"] = op
	pg.Data["Cats"] = cats
	pg.Data["Recent"] = recent
	pg.Data["B"] = b
	pg.Data["Def"] = cashOps[op]
	return nil
}

func (s *Server) handleCashForm(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	op := r.PathValue("op")
	def, ok := cashOps[op]
	if !ok || (def.ParentOnly && !p.IsParent()) {
		s.notFound(w, r)
		return
	}
	pg.Title = def.Title
	if s.handleErr(w, r, s.cashFormData(r, p, pg, op)) {
		return
	}
	pg.Form.Set("date", pg.Today.Format("2006-01-02"))
	pg.Form.Set("category", r.URL.Query().Get("category"))
	s.render(w, r, "cash", pg)
}

func (s *Server) handleCashPost(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	op := r.PathValue("op")
	def, ok := cashOps[op]
	if !ok {
		s.notFound(w, r)
		return
	}
	pg.Title = def.Title
	_ = r.ParseMultipartForm(s.Cfg.MaxUploadBytes)
	pg.Form = r.Form
	amount, ek := formAmount(r, "amount")
	if ek != "" {
		pg.Errors["amount"] = ek
	}
	date, dk := formDate(r, "date", pg.Today)
	if dk != "" {
		pg.Errors["date"] = dk
	}
	desc := r.FormValue("description")
	cat := formUUID(r, "category")
	if desc == "" && cat.Valid {
		desc = s.categoryLabel(r, p, pg, cat)
	}
	if desc == "" {
		desc = pg.T(def.Title)
	}
	if len(pg.Errors) == 0 {
		e := cash.Entry{Child: pg.Child.ID, Amount: amount, Description: desc, Notes: r.FormValue("notes"), CategoryID: cat, Date: date, IdempotencyKey: idemKey(r, "cash")}
		var t ledger.Transaction
		var err error
		switch op {
		case "expense":
			t, err = s.Cash.Expense(r.Context(), p, e)
		case "income":
			t, err = s.Cash.Income(r.Context(), p, e, r.FormValue("gift") == "1")
		case "payout":
			t, err = s.Cash.Payout(r.Context(), p, e)
		case "return":
			t, err = s.Cash.Return(r.Context(), p, e)
		}
		if err == nil {
			s.flash(w, "flash.saved")
			if f, _, ferr := r.FormFile("receipt"); ferr == nil {
				_, _ = s.Attachments.Upload(r.Context(), p, "transaction", t.ID, f)
				f.Close()
			}
			redirect(w, r, pg.ChildBase())
			return
		}
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		pg.Errors["form"] = k
	}
	if s.handleErr(w, r, s.cashFormData(r, p, pg, op)) {
		return
	}
	s.renderStatus(w, r, http.StatusUnprocessableEntity, "cash", pg)
}

func (s *Server) categoryLabel(r *http.Request, p authz.Principal, pg *Page, id ids.UUID) string {
	cmap, _, err := s.categoryMap(r, p)
	if err != nil {
		return ""
	}
	if c, ok := cmap[id]; ok {
		return c.Label(func(k string) string { return pg.T(k) })
	}
	return ""
}

func (s *Server) handleCountForm(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if err := p.Require(authz.RecordCashOwn, pg.Child.ID); err != nil {
		s.forbidden(w, r)
		return
	}
	b, err := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["B"] = b
	if r.URL.Query().Has("counted") {
		counted, err := money.Parse(r.URL.Query().Get("counted"))
		if err != nil || counted > money.MaxTransaction {
			pg.Errors["counted"] = "error.amount_invalid"
		} else {
			rec, err := s.Cash.Compare(r.Context(), p, pg.Child.ID, counted)
			if s.handleErr(w, r, err) {
				return
			}
			pg.Data["Rec"] = rec
			cashTx, _, err := s.Ledger.List(r.Context(), s.Pool, p.FamilyID, pg.Child.ID, ledger.Filter{AccountID: b.CashAccount, Limit: 10})
			if s.handleErr(w, r, err) {
				return
			}
			pg.Data["CashTx"] = cashTx
		}
		pg.Form = r.URL.Query()
	}
	s.render(w, r, "count", pg)
}

func (s *Server) handleCountPost(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	expected, err1 := money.Parse(r.FormValue("expected"))
	counted, err2 := money.Parse(r.FormValue("counted"))
	if err1 != nil || err2 != nil {
		redirect(w, r, pg.ChildBase()+"/count")
		return
	}
	_, err := s.Cash.Reconcile(r.Context(), p, pg.Child.ID, expected, counted, r.FormValue("reason"), idemKey(r, "count"))
	if err != nil {
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		b, berr := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, pg.Child.ID)
		if s.handleErr(w, r, berr) {
			return
		}
		rec, _ := s.Cash.Compare(r.Context(), p, pg.Child.ID, counted)
		pg.Data["B"] = b
		pg.Data["Rec"] = rec
		_ = r.ParseForm()
		pg.Form = r.PostForm
		pg.Errors["form"] = k
		s.renderStatus(w, r, http.StatusUnprocessableEntity, "count", pg)
		return
	}
	s.flash(w, "flash.reconciled")
	redirect(w, r, pg.ChildBase())
}

func (s *Server) purchaseFormData(r *http.Request, p authz.Principal, pg *Page) error {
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
	pg.Data["B"] = b
	return nil
}

func (s *Server) handlePurchaseForm(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.Can(authz.RecordPurchase, pg.Child.ID) {
		s.forbidden(w, r)
		return
	}
	if s.handleErr(w, r, s.purchaseFormData(r, p, pg)) {
		return
	}
	pg.Form.Set("date", pg.Today.Format("2006-01-02"))
	pg.Form.Set("goal", r.URL.Query().Get("goal"))
	s.render(w, r, "purchase", pg)
}

func (s *Server) handlePurchasePost(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	_ = r.ParseMultipartForm(s.Cfg.MaxUploadBytes)
	pg.Form = r.Form
	amount, ek := formAmount(r, "amount")
	if ek != "" {
		pg.Errors["amount"] = ek
	}
	date, dk := formDate(r, "date", pg.Today)
	if dk != "" {
		pg.Errors["date"] = dk
	}
	if r.FormValue("description") == "" {
		pg.Errors["description"] = "error.description_required"
	}
	if len(pg.Errors) == 0 {
		t, err := s.Spending.Purchase(r.Context(), p, spending.Entry{Child: pg.Child.ID, Amount: amount, Description: r.FormValue("description"),
			Notes: r.FormValue("notes"), CategoryID: formUUID(r, "category"), Date: date, FundingGoal: formUUID(r, "goal"), IdempotencyKey: idemKey(r, "purchase")})
		if err == nil {
			if f, _, ferr := r.FormFile("receipt"); ferr == nil {
				if _, uerr := s.Attachments.Upload(r.Context(), p, "transaction", t.ID, f); uerr != nil {
					s.flash(w, "flash.saved_receipt_failed")
				} else {
					s.flash(w, "flash.saved")
				}
				f.Close()
			} else {
				s.flash(w, "flash.saved")
			}
			redirect(w, r, pg.ChildBase())
			return
		}
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		pg.Errors["form"] = k
	}
	if s.handleErr(w, r, s.purchaseFormData(r, p, pg)) {
		return
	}
	s.renderStatus(w, r, http.StatusUnprocessableEntity, "purchase", pg)
}

var creditTypes = []string{"deposit", "gift", "reward", "manual_allowance", "opening_balance"}

func (s *Server) handleCreditForm(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.Can(authz.CreditPocket, pg.Child.ID) {
		s.forbidden(w, r)
		return
	}
	pg.Data["Types"] = creditTypes
	pg.Form.Set("type", "deposit")
	if t := r.URL.Query().Get("type"); t != "" {
		pg.Form.Set("type", t)
	}
	pg.Form.Set("date", pg.Today.Format("2006-01-02"))
	s.render(w, r, "credit", pg)
}

func (s *Server) handleCreditPost(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	_ = r.ParseForm()
	pg.Form = r.PostForm
	pg.Data["Types"] = creditTypes
	amount, ek := formAmount(r, "amount")
	if ek != "" {
		pg.Errors["amount"] = ek
	}
	date, dk := formDate(r, "date", pg.Today)
	if dk != "" {
		pg.Errors["date"] = dk
	}
	typ := r.FormValue("type")
	desc := r.FormValue("description")
	if desc == "" {
		desc = pg.T("txtype." + typ)
	}
	if len(pg.Errors) == 0 {
		e := spending.Entry{Child: pg.Child.ID, Amount: amount, Description: desc, Notes: r.FormValue("notes"), Date: date,
			ToCash: r.FormValue("to") == "cash", IdempotencyKey: idemKey(r, "credit")}
		var err error
		if typ == "opening_balance" {
			_, err = s.Spending.OpeningBalance(r.Context(), p, e)
		} else {
			_, err = s.Spending.Credit(r.Context(), p, ledger.Type(typ), e)
		}
		if err == nil {
			s.flash(w, "flash.saved")
			redirect(w, r, pg.ChildBase())
			return
		}
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		pg.Errors["form"] = k
	}
	s.renderStatus(w, r, http.StatusUnprocessableEntity, "credit", pg)
}

// ---------------------------------------------------------------------------
// Transaction details and corrections
// ---------------------------------------------------------------------------

func (s *Server) txPage(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page, status int) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	t, rel, left, err := s.Spending.Get(r.Context(), p, id)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Child = selectedChild(pg, t.ChildID)
	cmap, cats, err := s.categoryMap(r, p)
	if s.handleErr(w, r, err) {
		return
	}
	att, err := s.Attachments.For(r.Context(), p, "transaction", t.ID)
	if s.handleErr(w, r, err) {
		return
	}
	var orig *ledger.Transaction
	if t.OriginalID.Valid {
		if o, err := s.Ledger.Get(r.Context(), s.Pool, p.FamilyID, t.OriginalID); err == nil {
			orig = &o
		}
	}
	reversed := false
	for _, x := range rel {
		if x.Type == ledger.Reversal {
			reversed = true
		}
	}
	pg.Data["T"] = t
	pg.Data["Related"] = rel
	pg.Data["Original"] = orig
	pg.Data["Refundable"] = left
	pg.Data["CanRefund"] = left > 0 && spending.CanRefund(p, t)
	pg.Data["CanCorrect"] = p.Can(authz.CorrectTransactions, t.ChildID) && t.Type != ledger.Reversal && !reversed
	pg.Data["Cats"] = cmap
	pg.Data["CatList"] = cats
	pg.Data["Att"] = att
	pg.Data["CanAttach"] = p.IsParent() || (t.EnteredByChild && p.UserID == t.ChildID)
	s.renderStatus(w, r, status, "tx", pg)
}

func (s *Server) handleTx(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	s.txPage(w, r, p, pg, http.StatusOK)
}

func (s *Server) handleTxAction(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	var err error
	var newID ids.UUID
	switch r.PathValue("action") {
	case "refund":
		amount, ek := formAmount(r, "amount")
		if ek != "" {
			pg.Errors["refund"] = ek
			break
		}
		var t ledger.Transaction
		t, err = s.Spending.Refund(r.Context(), p, id, amount, r.FormValue("description"), idemKey(r, "refund"))
		newID = t.ID
	case "reverse":
		var t ledger.Transaction
		t, err = s.Spending.Reverse(r.Context(), p, id, r.FormValue("reason"), idemKey(r, "reverse"))
		newID = t.ID
	case "correct":
		amount, ek := formAmount(r, "amount")
		if ek != "" {
			pg.Errors["correct"] = ek
			break
		}
		date, _ := formDate(r, "date", pg.Today)
		var t ledger.Transaction
		t, err = s.Spending.Correct(r.Context(), p, id, spending.Correction{Amount: amount, Description: r.FormValue("description"),
			CategoryID: formUUID(r, "category"), Date: date, Reason: r.FormValue("reason")}, idemKey(r, "correct"))
		newID = t.ID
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
		pg.Errors[r.PathValue("action")] = k
	}
	if len(pg.Errors) > 0 {
		_ = r.ParseForm()
		pg.Form = r.PostForm
		s.txPage(w, r, p, pg, http.StatusUnprocessableEntity)
		return
	}
	s.flash(w, "flash.corrected")
	redirect(w, r, "/tx/"+ids.String(newID))
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request, p authz.Principal) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	f, a, err := s.Attachments.Open(r.Context(), p, id)
	if s.handleErr(w, r, err) {
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(a.Size, 10))
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = io.Copy(w, f)
}

func (s *Server) handleAttachmentUpload(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	kind := r.PathValue("kind")
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	f, _, err := r.FormFile("file")
	back := r.FormValue("back")
	if len(back) < 1 || back[0] != '/' || (len(back) > 1 && back[1] == '/') {
		back = "/"
	}
	if err != nil {
		s.flash(w, "flash.no_file")
		redirect(w, r, back)
		return
	}
	defer f.Close()
	if _, err := s.Attachments.Upload(r.Context(), p, kind, id, f); err != nil {
		if k, ok := formErr(err); ok {
			s.flash(w, k)
			redirect(w, r, back)
			return
		}
		s.handleErr(w, r, err)
		return
	}
	s.flash(w, "flash.uploaded")
	redirect(w, r, back)
}

func (s *Server) handleAttachmentDelete(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	if s.handleErr(w, r, s.Attachments.Delete(r.Context(), p, id)) {
		return
	}
	back := r.FormValue("back")
	if len(back) < 1 || back[0] != '/' || (len(back) > 1 && back[1] == '/') {
		back = "/"
	}
	s.flash(w, "flash.deleted")
	redirect(w, r, back)
}
