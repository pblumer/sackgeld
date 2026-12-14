package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/pblumer/sackgeld/internal/allowance"
	"github.com/pblumer/sackgeld/internal/authz"
	"github.com/pblumer/sackgeld/internal/cash"
	"github.com/pblumer/sackgeld/internal/family"
	"github.com/pblumer/sackgeld/internal/identity"
	"github.com/pblumer/sackgeld/internal/ledger"
	"github.com/pblumer/sackgeld/internal/money"
	"github.com/pblumer/sackgeld/internal/platform/db"
	"github.com/pblumer/sackgeld/internal/platform/ids"
	"github.com/pblumer/sackgeld/internal/requests"
	"github.com/pblumer/sackgeld/internal/savings"
	"github.com/pblumer/sackgeld/internal/spending"
	"github.com/pblumer/sackgeld/internal/web"
)

// seedDemo creates a fictional demo family through the regular application
// services, so every entry passes the same validation and ledger rules.
func seedDemo(ctx context.Context, s web.Services) error {
	var exists bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM families WHERE is_demo)`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		fmt.Println("a demo family already exists; nothing to do")
		return nil
	}
	var familyID, annaID ids.UUID
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		familyID, annaID, err = family.CreateFamily(ctx, tx, "Familie Demo", "Anna", "de-CH", true)
		return err
	})
	if err != nil {
		return err
	}
	anna, err := identity.LoadPrincipal(ctx, s.Pool, annaID)
	if err != nil {
		return err
	}
	lina, err := s.Family.AddChild(ctx, anna, "Lina", "star", true)
	if err != nil {
		return err
	}
	noah, err := s.Family.AddChild(ctx, anna, "Noah", "rocket", true)
	if err != nil {
		return err
	}
	if anna, err = identity.LoadPrincipal(ctx, s.Pool, annaID); err != nil { // now with child access
		return err
	}
	marcoID := ids.New()
	if err := family.InsertUserWithHandle(ctx, s.Pool, familyID, marcoID, authz.Parent, "Marco", "de-CH", "mountain", nil); err != nil {
		return err
	}
	if err := s.Family.SetAccess(ctx, anna, lina, marcoID, true); err != nil {
		return err
	}
	if err := s.Family.SetAccess(ctx, anna, noah, marcoID, true); err != nil {
		return err
	}
	anna, _ = identity.LoadPrincipal(ctx, s.Pool, annaID)
	marco, _ := identity.LoadPrincipal(ctx, s.Pool, marcoID)
	linaP, _ := identity.LoadPrincipal(ctx, s.Pool, lina)

	now := time.Now().In(zurich())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	day := func(n int) time.Time { return today.AddDate(0, 0, -n) }
	n := 0
	key := func() string { n++; return fmt.Sprintf("demo:%d", n) }
	chf := func(v float64) money.Amount { return money.Amount(v*100 + 0.5) }
	cats, err := s.Categories.List(ctx, anna, false)
	if err != nil {
		return err
	}
	cat := map[string]ids.UUID{}
	for _, c := range cats {
		cat[c.BuiltinKey] = c.ID
	}

	steps := []func() error{
		func() error {
			_, err := s.Spending.OpeningBalance(ctx, anna, spending.Entry{Child: lina, Amount: chf(45), Description: "Startguthaben", Date: day(40), IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Spending.OpeningBalance(ctx, anna, spending.Entry{Child: lina, Amount: chf(12.40), Description: "Bargeld im Kässeli", Date: day(40), ToCash: true, IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Spending.OpeningBalance(ctx, marco, spending.Entry{Child: noah, Amount: chf(20), Description: "Startguthaben", Date: day(40), IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Spending.Credit(ctx, marco, ledger.Gift, spending.Entry{Child: lina, Amount: chf(50), Description: "Geburtstag Grosi", Date: day(21), IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Cash.Payout(ctx, anna, cash.Entry{Child: lina, Amount: chf(20), Description: "Bargeld für die Chilbi", Date: day(14), IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Cash.Expense(ctx, linaP, cash.Entry{Child: lina, Amount: chf(6.50), Description: "Glace", CategoryID: cat["sweets"], Date: day(13), IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Cash.Expense(ctx, linaP, cash.Entry{Child: lina, Amount: chf(8), Description: "Chilbi-Bahn", CategoryID: cat["entertainment"], Date: day(13), IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Spending.Purchase(ctx, anna, spending.Entry{Child: lina, Amount: chf(14.90), Description: "Comic", CategoryID: cat["books"], Date: day(9), IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Spending.Purchase(ctx, marco, spending.Entry{Child: noah, Amount: chf(9.90), Description: "Sammelkarten", CategoryID: cat["toys"], Date: day(5), IdempotencyKey: key()})
			return err
		},
		func() error {
			// Allowance history before the recurring rules existed.
			for w := 4; w >= 1; w-- {
				if _, err := s.Spending.Credit(ctx, anna, ledger.ManualAllowance, spending.Entry{Child: lina, Amount: chf(7), Description: "Taschengeld", Date: day(7 * w), IdempotencyKey: key()}); err != nil {
					return err
				}
			}
			_, err := s.Spending.Credit(ctx, marco, ledger.ManualAllowance, spending.Entry{Child: noah, Amount: chf(20), Description: "Sackgeld", Date: day(14), IdempotencyKey: key()})
			return err
		},
		func() error {
			_, err := s.Spending.Credit(ctx, marco, ledger.Reward, spending.Entry{Child: noah, Amount: chf(5), Description: "Velo geputzt", Date: day(3), IdempotencyKey: key()})
			return err
		},
		func() error {
			saturday := today
			for saturday.Weekday() != time.Saturday {
				saturday = saturday.AddDate(0, 0, -1)
			}
			if _, err := s.Allowance.Create(ctx, anna, lina, allowance.Input{Name: "Taschengeld", Amount: chf(7), Recurrence: allowance.Weekly,
				Weekday: time.Saturday, Start: saturday.AddDate(0, 0, -21)}); err != nil {
				return err
			}
			_, err := s.Allowance.Create(ctx, marco, noah, allowance.Input{Name: "Sackgeld", Amount: chf(20), Recurrence: allowance.Monthly,
				DayOfMonth: 1, Start: time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)})
			return err
		},
		func() error {
			target := today.AddDate(0, 4, 0)
			goal, err := s.Savings.Create(ctx, linaP, lina, savings.GoalInput{Name: "Neues Velo", Target: chf(180), Icon: "bike", TargetDate: &target, Priority: 1})
			if err != nil {
				return err
			}
			if _, err := s.Savings.Contribute(ctx, linaP, goal, chf(40), key()); err != nil {
				return err
			}
			if err := s.Savings.SetAutoRule(ctx, anna, goal, false, int64(chf(2)), ids.UUID{}); err != nil {
				return err
			}
			g2, err := s.Savings.Create(ctx, marco, noah, savings.GoalInput{Name: "Lego-Set", Target: chf(49.90), Icon: "puzzle", Priority: 1})
			if err != nil {
				return err
			}
			_, err = s.Savings.Contribute(ctx, marco, g2, chf(15), key())
			return err
		},
		func() error {
			price := chf(39)
			_, err := s.Savings.CreateWish(ctx, linaP, lina, savings.WishInput{Name: "Kopfhörer", Price: &price, Priority: 2, Icon: "headphones"})
			return err
		},
		func() error {
			_, err := s.Requests.Create(ctx, linaP, requests.Input{Child: lina, Kind: requests.CashPayout, Amount: chf(10), Description: "Kino mit Freundinnen"})
			return err
		},
	}
	for i, step := range steps {
		if err := step(); err != nil {
			return fmt.Errorf("demo step %d: %w", i+1, err)
		}
	}
	// Execute due allowances right away (back-dated rule start → catch-up).
	if _, err := s.Allowance.ProcessDue(ctx, 100); err != nil {
		return err
	}
	if _, err := s.Notifications.ProcessOutbox(ctx, 500); err != nil {
		return err
	}
	fmt.Println("demo family created: Anna and Marco (parents), Lina and Noah (children)")
	fmt.Println("enable SACKGELD_DEMO_MODE=true and open /demo to sign in")
	return nil
}

func zurich() *time.Location {
	l, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		return time.UTC
	}
	return l
}
