package web

import (
	"net/http"
	"strings"
	"time"

	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/savings"
)

// GoalView combines a goal with its forecast.
type GoalView struct {
	G        savings.Goal
	F        savings.Forecast
	Estimate *time.Time
	Image    ids.UUID
}

func (s *Server) goalView(r *http.Request, p authz.Principal, pg *Page, g savings.Goal) (GoalView, error) {
	f, err := s.Savings.Forecast(r.Context(), p, g)
	if err != nil {
		return GoalView{}, err
	}
	v := GoalView{G: g, F: f}
	if f.Weeks > 0 {
		t := pg.Today.AddDate(0, 0, 7*f.Weeks)
		v.Estimate = &t
	}
	if a, err := s.Attachments.For(r.Context(), p, "goal", g.ID); err == nil && a != nil {
		v.Image = a.ID
	}
	return v, nil
}

func (s *Server) handleGoals(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	goals, err := s.Savings.List(r.Context(), p, pg.Child.ID, r.URL.Query().Get("closed") == "1")
	if s.handleErr(w, r, err) {
		return
	}
	var views []GoalView
	for _, g := range goals {
		v, err := s.goalView(r, p, pg, g)
		if s.handleErr(w, r, err) {
			return
		}
		views = append(views, v)
	}
	b, err := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	wishes, err := s.Savings.Wishes(r.Context(), p, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Goals"] = views
	pg.Data["B"] = b
	pg.Data["WishCount"] = len(wishes)
	pg.Data["ShowClosed"] = r.URL.Query().Get("closed") == "1"
	s.render(w, r, "goals", pg)
}

func (s *Server) handleGoal(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	s.goalPage(w, r, p, pg, http.StatusOK)
}

func (s *Server) goalPage(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page, status int) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	g, err := s.Savings.Get(r.Context(), p, id)
	if err != nil || g.ChildID != pg.Child.ID {
		s.notFound(w, r)
		return
	}
	v, err := s.goalView(r, p, pg, g)
	if s.handleErr(w, r, err) {
		return
	}
	b, err := ledger.ChildBalances(r.Context(), s.Pool, p.FamilyID, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	rules, err := s.Allowance.List(r.Context(), p, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	txs, _, err := s.Ledger.List(r.Context(), s.Pool, p.FamilyID, pg.Child.ID, ledger.Filter{GoalID: g.ID, Limit: 20})
	if s.handleErr(w, r, err) {
		return
	}
	pg.Title = g.Name
	pg.Data["V"] = v
	pg.Data["B"] = b
	pg.Data["Rules"] = rules
	pg.Data["Txs"] = txs
	if len(g.AutoRules) > 0 {
		ar := g.AutoRules[0]
		pg.Data["Auto"] = ar
		if pg.Form.Get("auto_value") == "" {
			if ar.Percent {
				pg.Form.Set("auto_kind", "percent")
				pg.Form.Set("auto_value", money.FormatInput(money.Amount(ar.Value)))
			} else {
				pg.Form.Set("auto_kind", "fixed")
				pg.Form.Set("auto_value", money.FormatInput(money.Amount(ar.Value)))
			}
		}
	}
	s.renderStatus(w, r, status, "goal", pg)
}

func (s *Server) handleGoalForm(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	if !p.Can(authz.ManageSavingsOwn, pg.Child.ID) {
		s.forbidden(w, r)
		return
	}
	pg.Data["Icons"] = savings.Icons
	if id, ok := pathUUID(r, "id"); ok {
		g, err := s.Savings.Get(r.Context(), p, id)
		if err != nil || g.ChildID != pg.Child.ID {
			s.notFound(w, r)
			return
		}
		pg.Data["Goal"] = g
		pg.Form.Set("name", g.Name)
		pg.Form.Set("description", g.Description)
		pg.Form.Set("target", money.FormatInput(g.Target))
		pg.Form.Set("icon", g.Icon)
		pg.Form.Set("priority", "100")
		if g.TargetDate != nil {
			pg.Form.Set("target_date", g.TargetDate.Format("2006-01-02"))
		}
	} else {
		pg.Form.Set("icon", "star")
		pg.Form.Set("name", r.URL.Query().Get("name"))
		pg.Form.Set("target", r.URL.Query().Get("target"))
	}
	s.render(w, r, "goalform", pg)
}

func (s *Server) handleGoalSave(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	_ = r.ParseForm()
	pg.Form = r.PostForm
	pg.Data["Icons"] = savings.Icons
	target, ek := formAmount(r, "target")
	if ek != "" {
		pg.Errors["target"] = ek
	}
	td, dk := formOptDate(r, "target_date")
	if dk != "" {
		pg.Errors["target_date"] = dk
	}
	if strings.TrimSpace(r.FormValue("name")) == "" {
		pg.Errors["name"] = "error.name_invalid"
	}
	in := savings.GoalInput{Name: r.FormValue("name"), Description: r.FormValue("description"), Target: target, TargetDate: td,
		Icon: r.FormValue("icon"), Priority: formInt(r, "priority", 100)}
	if len(pg.Errors) == 0 {
		var id ids.UUID
		var err error
		if gid, ok := pathUUID(r, "id"); ok {
			id = gid
			err = s.Savings.Update(r.Context(), p, gid, in)
		} else {
			id, err = s.Savings.Create(r.Context(), p, pg.Child.ID, in)
		}
		if err == nil {
			s.flash(w, "flash.saved")
			redirect(w, r, pg.ChildBase()+"/goals/"+ids.String(id))
			return
		}
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		pg.Errors["form"] = k
	}
	s.renderStatus(w, r, http.StatusUnprocessableEntity, "goalform", pg)
}

func (s *Server) handleGoalAction(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	g, err := s.Savings.Get(r.Context(), p, id)
	if err != nil || g.ChildID != pg.Child.ID {
		s.notFound(w, r)
		return
	}
	ctx := r.Context()
	action := r.PathValue("action")
	switch action {
	case "contribute", "withdraw":
		amount, ek := formAmount(r, "amount")
		if ek != "" {
			pg.Errors[action] = ek
			break
		}
		if action == "contribute" {
			_, err = s.Savings.Contribute(ctx, p, id, amount, idemKey(r, "save"))
		} else {
			_, err = s.Savings.Withdraw(ctx, p, id, amount, idemKey(r, "unsave"))
		}
	case "pause":
		err = s.Savings.SetPaused(ctx, p, id, true)
	case "resume":
		err = s.Savings.SetPaused(ctx, p, id, false)
	case "archive", "purchased":
		state := savings.Archived
		if action == "purchased" {
			state = savings.Purchased
		}
		err = s.Savings.Close(ctx, p, id, state, r.FormValue("release") == "1", idemKey(r, "close"))
	case "auto":
		v, perr := money.Parse(r.FormValue("auto_value"))
		if perr != nil {
			pg.Errors["auto"] = "error.amount_invalid"
			break
		}
		isPct := r.FormValue("auto_kind") == "percent"
		// Percent input "25" or "12.5" -> basis points: Parse yields hundredths, i.e. basis points.
		err = s.Savings.SetAutoRule(ctx, p, id, isPct, int64(v), formUUID(r, "allowance_rule"))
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
		pg.Errors[action] = k
	}
	if len(pg.Errors) > 0 {
		_ = r.ParseForm()
		pg.Form = r.PostForm
		s.goalPage(w, r, p, pg, http.StatusUnprocessableEntity)
		return
	}
	s.flash(w, "flash.saved")
	redirect(w, r, pg.ChildBase()+"/goals/"+ids.String(id))
}

// handleCalculator renders the savings calculator. Calculations never change data.
func (s *Server) handleCalculator(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	q := r.URL.Query()
	weekly, err := s.Savings.WeeklyAllowance(r.Context(), p, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	goals, err := s.Savings.List(r.Context(), p, pg.Child.ID, false)
	if s.handleErr(w, r, err) {
		return
	}
	target, _ := money.Parse(q.Get("target"))
	saved := money.Amount(0)
	if gid, ok := ids.Parse(q.Get("goal")); ok {
		for _, g := range goals {
			if g.ID == gid {
				saved = g.Saved
				if target == 0 {
					target = g.Target
				}
			}
		}
	}
	if q.Get("income") != "" {
		if v, err := money.Parse(q.Get("income")); err == nil {
			weekly = v
		}
	}
	saving, _ := money.Parse(q.Get("saving"))
	pct := int64(formIntQ(q.Get("percent"), 0))
	if q.Get("mode") == "percent" {
		saving = 0
	} else {
		pct = 0
	}
	sim := savings.Simulate(target, saved, weekly, saving, pct*100)
	pg.Data["Sim"] = sim
	pg.Data["Goals"] = goals
	pg.Data["Weekly"] = weekly
	if sim.Weeks > 0 {
		t := pg.Today.AddDate(0, 0, 7*sim.Weeks)
		pg.Data["Estimate"] = t
	}
	pg.Form = q
	if pg.Form.Get("income") == "" {
		pg.Form.Set("income", money.FormatInput(weekly))
	}
	if pg.Form.Get("mode") == "" {
		pg.Form.Set("mode", "amount")
	}
	s.render(w, r, "calculator", pg)
}

// handleCalculatorSave explicitly saves a simulated configuration as automatic saving.
func (s *Server) handleCalculatorSave(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	goal := formUUID(r, "goal")
	var err error
	if r.FormValue("mode") == "percent" {
		err = s.Savings.SetAutoRule(r.Context(), p, goal, true, int64(formInt(r, "percent", 0))*100, ids.UUID{})
	} else {
		v, perr := money.Parse(r.FormValue("saving"))
		if perr != nil {
			err = perr
		} else {
			err = s.Savings.SetAutoRule(r.Context(), p, goal, false, int64(v), ids.UUID{})
		}
	}
	if err != nil {
		if _, ok := formErr(err); !ok {
			s.handleErr(w, r, err)
			return
		}
		s.flash(w, "flash.not_saved")
		redirect(w, r, pg.ChildBase()+"/calculator")
		return
	}
	s.flash(w, "flash.auto_saved")
	redirect(w, r, pg.ChildBase()+"/goals/"+ids.String(goal))
}

func (s *Server) handleWishes(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	s.wishesPage(w, r, p, pg, http.StatusOK)
}

func (s *Server) wishesPage(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page, status int) {
	ws, err := s.Savings.Wishes(r.Context(), p, pg.Child.ID)
	if s.handleErr(w, r, err) {
		return
	}
	pg.Data["Wishes"] = ws
	pg.Data["Icons"] = savings.Icons
	if pg.Form.Get("priority") == "" {
		pg.Form.Set("priority", "2")
	}
	s.renderStatus(w, r, status, "wishes", pg)
}

func (s *Server) handleWishCreate(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	_ = r.ParseForm()
	pg.Form = r.PostForm
	in := savings.WishInput{Name: r.FormValue("name"), Description: r.FormValue("description"), Link: r.FormValue("link"),
		Priority: formInt(r, "priority", 2), Icon: r.FormValue("icon")}
	if v := strings.TrimSpace(r.FormValue("price")); v != "" {
		a, ek := formAmount(r, "price")
		if ek != "" {
			pg.Errors["price"] = ek
		}
		in.Price = &a
	}
	if len(pg.Errors) == 0 {
		_, err := s.Savings.CreateWish(r.Context(), p, pg.Child.ID, in)
		if err == nil {
			s.flash(w, "flash.saved")
			redirect(w, r, pg.ChildBase()+"/wishes")
			return
		}
		k, ok := formErr(err)
		if !ok {
			s.handleErr(w, r, err)
			return
		}
		pg.Errors["form"] = k
	}
	s.wishesPage(w, r, p, pg, http.StatusUnprocessableEntity)
}

func (s *Server) handleWishAction(w http.ResponseWriter, r *http.Request, p authz.Principal, pg *Page) {
	id, ok := pathUUID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	switch r.PathValue("action") {
	case "archive":
		if s.handleErr(w, r, s.Savings.ArchiveWish(r.Context(), p, id)) {
			return
		}
		s.flash(w, "flash.deleted")
		redirect(w, r, pg.ChildBase()+"/wishes")
	case "convert":
		target, ek := formAmount(r, "target")
		if ek != "" {
			pg.Errors["convert"] = ek
			s.wishesPage(w, r, p, pg, http.StatusUnprocessableEntity)
			return
		}
		goal, err := s.Savings.ConvertWish(r.Context(), p, id, target)
		if err != nil {
			if k, ok := formErr(err); ok {
				pg.Errors["convert"] = k
				s.wishesPage(w, r, p, pg, http.StatusUnprocessableEntity)
				return
			}
			s.handleErr(w, r, err)
			return
		}
		s.flash(w, "flash.goal_created")
		redirect(w, r, pg.ChildBase()+"/goals/"+ids.String(goal))
	default:
		s.notFound(w, r)
	}
}
