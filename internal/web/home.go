package web

import (
	"net/http"
	"time"

	"github.com/pblumer/sackgeld/internal/allowance"
	"github.com/pblumer/sackgeld/internal/analytics"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/categories"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/notifications"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/savings"
)

// ChildOverview is the data of one child card.
type ChildOverview struct {
	Member   family.Member
	Balances ledger.Balances
	Next     *allowance.NextPayment
	Goals    []savings.Goal
	Recent   []ledger.Transaction
	Pending  int
}

func (s *Server) overview(r *http.Request, p authz.Principal, m family.Member, recent int) (ChildOverview, error) {
	ctx := r.Context()
	o := ChildOverview{Member: m}
	var err error
	if o.Balances, err = ledger.ChildBalances(ctx, s.Pool, p.FamilyID, m.ID); err != nil {
		return o, err
	}
	if o.Next, err = s.Allowance.Next(ctx, p, m.ID); err != nil {
		return o, err
	}
	if o.Goals, err = s.Savings.List(ctx, p, m.ID, false); err != nil {
		return o, err
	}
	if recent > 0 {
		if o.Recent, _, err = s.Ledger.List(ctx, s.Pool, p.FamilyID, m.ID, ledger.Filter{Limit: recent}); err != nil {
			return o, err
		}
	}
	reqs, err := s.Requests.List(ctx, p, m.ID, true, 50)
	if err != nil {
		return o, err
	}
	o.Pending = len(reqs)
	return o, nil
}

func (s *Server) handleParentDashboard(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.IsParent() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	var cards []ChildOverview
	for _, c := range pg.Children {
		o, err := s.overview(r, p, c, 3)
		if s.handleErr(w, r, err) {
			return
		}
		cards = append(cards, o)
	}
	pg.Data["Cards"] = cards
	cmap, _, err := s.categoryMap(r, p)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Cats"] = cmap
	reqs, err := s.Requests.List(r.Context(), p, ids.UUID{}, true, 10)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Requests"] = reqs
	s.render(w, r, "parent", pg)
}

func (s *Server) handleChildren(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.IsParent() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	var cards []ChildOverview
	for _, c := range pg.Children {
		o, err := s.overview(r, p, c, 0)
		if s.handleErr(w, r, err) {
			return
		}
		cards = append(cards, o)
	}
	pg.Data["Cards"] = cards
	s.render(w, r, "children", pg)
}

// Insight is an encouraging, non-judgemental financial education message.
type Insight struct {
	Text string
	Icon string
}

func (s *Server) insights(r *http.Request, p authz.Principal, o ChildOverview, pg *Page) []Insight {
	var out []Insight
	week, err := s.Analytics.Compute(r.Context(), p, o.Member.ID, analytics.ResolvePeriod("week", pg.Today, time.Time{}, time.Time{}))
	if err == nil && week.Summary.Expenses > 0 {
		out = append(out, Insight{pg.T("insight.spent_week", "amount", pg.M(week.Summary.Expenses)), "receipt"})
	}
	month, err := s.Analytics.Compute(r.Context(), p, o.Member.ID, analytics.ResolvePeriod("month", pg.Today, time.Time{}, time.Time{}))
	if err == nil && month.Summary.SavedNet > 0 && month.Summary.SavedNet > month.Summary.Expenses {
		out = append(out, Insight{pg.T("insight.saved_more"), "leaf"})
	}
	for _, g := range o.Goals {
		if g.State == savings.Active && g.Remaining() > 0 && g.Remaining() <= g.Target/4 {
			out = append(out, Insight{pg.T("insight.goal_close", "amount", pg.M(g.Remaining()), "goal", g.Name), "star"})
			break
		}
	}
	return out
}

func (s *Server) handleChildDashboard(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	o, err := s.overview(r, p, *pg.Child, 5)
	if s.handleErr(w, r, err) {
		return
	}
	cmap, _, err := s.categoryMap(r, p)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Cats"] = cmap
	pg.Data["O"] = o
	pg.Data["Insights"] = s.insights(r, p, o, pg)
	if p.IsParent() {
		pg.Title = pg.Child.DisplayName
	}
	s.render(w, r, "dashboard", pg)
}

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	kind := ledger.AccountKind(r.PathValue("kind"))
	if kind != ledger.Pocket && kind != ledger.Cash {
		s.notFound(w, r)
		return
	}
	b, err := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	acc := b.PocketAccount
	if kind == ledger.Cash {
		acc = b.CashAccount
	}
	f := parseFilter(r)
	f.AccountID = acc
	txs, more, err := s.Ledger.List(r.Context(), s.Pool, p.FamilyID, pg.Child.ID, f)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Kind"] = string(kind)
	pg.Data["B"] = b
	pg.Data["Txs"] = txs
	pg.Data["More"] = more
	pg.Data["NextOffset"] = f.Offset + len(txs)
	s.render(w, r, "account", pg)
}

func (s *Server) categoryMap(r *http.Request, p authz.Principal) (map[ids.UUID]categories.Category, []categories.Category, error) {
	cats, err := s.Categories.List(r.Context(), p, true)
	if err != nil {
		return nil, nil, err
	}
	mp := map[ids.UUID]categories.Category{}
	var active []categories.Category
	for _, c := range cats {
		mp[c.ID] = c
		if !c.Archived {
			active = append(active, c)
		}
	}
	return mp, active, nil
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	f := parseFilter(r)
	if f.Limit > 100 {
		f.Limit = 100
	}
	txs, more, err := s.Ledger.List(r.Context(), s.Pool, p.FamilyID, pg.Child.ID, f)
	if s.handleErr(w, r, err) {
		return
	}
	cmap, cats, err := s.categoryMap(r, p)
	if s.handleErr(w, r, err) {
		return
	}
	members, err := s.Family.Members(r.Context(), p)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Form = r.URL.Query()
	pg.Data["Txs"] = txs
	pg.Data["More"] = more
	pg.Data["NextOffset"] = f.Offset + len(txs)
	pg.Data["Cats"] = cmap
	pg.Data["CatList"] = cats
	pg.Data["Members"] = members
	pg.Data["Types"] = ledger.AllTypes
	q := r.URL.Query()
	q.Del("offset")
	pg.Data["Query"] = q.Encode()
	s.render(w, r, "history", pg)
}

func (s *Server) handleInsights(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	q := r.URL.Query()
	from, _ := time.Parse("2006-01-02", q.Get("from"))
	to, _ := time.Parse("2006-01-02", q.Get("to"))
	per := analytics.ResolvePeriod(q.Get("period"), pg.Today, from, to)
	rep, err := s.Analytics.Compute(r.Context(), p, pg.Child.ID, per)
	if s.handleErr(w, r, err) {
		return
	}
	cmap, _, err := s.categoryMap(r, p)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["R"] = rep
	pg.Data["Cats"] = cmap
	pg.Data["Chart"] = lineChart(rep.Series, pg)
	pg.Data["Bars"] = barChart(rep.Spending, pg)
	pg.Data["Donut"] = categoryBars(rep.Categories, rep.Summary.Expenses)
	pg.Form = q
	s.render(w, r, "insights", pg)
}

func (s *Server) handleNotifications(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	list, err := s.Notifications.List(r.Context(), p, 50)
	if s.handleErr(w, r, err) {
		return
	}
	type item struct {
		N    notifications.Notification
		Text string
	}
	var items []item
	for _, n := range list {
		items = append(items, item{n, s.notificationText(pg.Locale, n)})
	}
	pg.Data["Items"] = items
	s.render(w, r, "notifications", pg)
}

func (s *Server) handleNotificationsRead(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id := formUUID(r, "id")
	if s.handleErr(w, r, s.Notifications.MarkRead(r.Context(), p, id)) {
		return
	}
	if to := r.FormValue("next"); len(to) > 1 && to[0] == '/' && (len(to) < 2 || to[1] != '/') {
		redirect(w, r, to)
		return
	}
	redirect(w, r, "/notifications")
}

// notificationText renders an inbox notification in the user's language.
func (s *Server) notificationText(locale string, n notifications.Notification) string {
	args := []any{}
	for k, v := range n.Params {
		if k == "amount" || k == "saved" {
			if f, ok := v.(float64); ok {
				v = "CHF " + money.Format(money.Amount(f), locale)
			}
		}
		args = append(args, k, v)
	}
	return s.I18n.T(locale, "notification."+n.Kind, args...)
}

// requestKinds lists request kinds for forms.
var requestKinds = []requests.Kind{requests.CashPayout, requests.Purchase, requests.GoalPurchase}
