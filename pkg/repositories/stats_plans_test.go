package repositories_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/plan"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/stats"
	"sitnis/pkg/split"
)

// planHousehold makes a household of a and b, who joined it.
func planHousehold(t *testing.T, ctx context.Context, tx pgx.Tx, prefix string) (a, b models.User) {
	t.Helper()

	a, b = newUser(t, ctx, tx, prefix+"-a"), newUser(t, ctx, tx, prefix+"-b")
	if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $2 WHERE user_id = $1`, b.ID, a.ID); err != nil {
		t.Fatal(err)
	}

	return a, b
}

// rsd is the RSD total of st.Totals for f, and its count.
func rsd(t *testing.T, ctx context.Context, st *stats.Repository, f stats.Filter) (int64, int) {
	t.Helper()

	ts, err := st.Totals(ctx, f)
	if err != nil {
		t.Fatal(err)
	}

	// Totals come per day; the count with the first.
	var total int64
	var n int
	for _, x := range ts {
		if x.Currency == "RSD" {
			total, n = total+x.Total, n+x.Count
		}
	}

	return total, n
}

// Spending on a payment plan counts when each installment is paid, its
// fee with it; counted when bought, all of it on the day of purchase.
func TestStatsPlans(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		loc, err := time.LoadLocation("Europe/Belgrade")
		if err != nil {
			t.Fatal(err)
		}

		a, b := planHousehold(t, ctx, tx, "stats-plan")
		repo, st := expenses.New(tx), stats.New(tx)
		home := sc(a)

		tech := models.NewID()
		if _, err := tx.Exec(ctx, `
			INSERT INTO categories (id, household_id, name, group_id)
			VALUES ($1, $2, 'Tehnika', (SELECT id FROM category_groups WHERE household_id = $2 AND code = 13))`, tech, a.ID); err != nil {
			t.Fatal(err)
		}

		month := func(y int, m time.Month) stats.Filter {
			from := time.Date(y, m, 1, 0, 0, 0, 0, loc)
			return stats.Filter{HouseholdID: a.ID, From: from, To: from.AddDate(0, 1, 0)}
		}
		march := month(2026, 3)

		// 60.000 RSD bought on 10 March, a TV and an uncategorized cable,
		// split equally between a and b; and 200 RSD of bread, paid at once.
		tv := models.Expense{ID: models.NewID(), IssuedAt: time.Date(2026, 3, 10, 12, 0, 0, 0, loc), Total: 6000000, Currency: "RSD",
			Merchant: "Gigatron", Items: []models.Item{
				{ID: models.NewID(), Name: "TV", Quantity: 1000, Total: 5000000, CategoryID: tech},
				{ID: models.NewID(), Name: "Kabl", Quantity: 1000, Total: 1000000},
			}}
		bread := models.Expense{ID: models.NewID(), IssuedAt: time.Date(2026, 3, 11, 8, 0, 0, 0, loc), Total: 20000, Currency: "RSD", Merchant: "Pekara"}
		for _, e := range []models.Expense{tv, bread} {
			if err := repo.Insert(ctx, home, e); err != nil {
				t.Fatal(err)
			}
		}

		if _, err := repo.SetSplit(ctx, a.ID, tv.ID, split.ModeEqual, parts(a.ID, b.ID), nil); err != nil {
			t.Fatal(err)
		}

		// Without a plan, it's all paid in March.
		if total, n := rsd(t, ctx, st, march); total != 6000000+20000 || n != 2 {
			t.Fatalf("March before the plan: %d, %d", total, n)
		}

		// A plan added later: 12 card installments from 15 April with a
		// 600 RSD fee moves the money out of March.
		dates := plan.Monthly(time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC), 12)
		card := models.Plan{Method: plan.MethodCard, Fee: 60000, Installments: installments(dates...)}
		if err := repo.SetPlan(ctx, a.ID, tv.ID, card); err != nil {
			t.Fatal(err)
		}

		if total, n := rsd(t, ctx, st, march); total != 20000 || n != 1 {
			t.Fatalf("March after the plan: %d, %d", total, n)
		}

		// Paid: 5.050 RSD a month, April to next March.
		april := month(2026, 4)
		if total, n := rsd(t, ctx, st, april); total != 505000 || n != 1 {
			t.Fatalf("April: %d, %d", total, n)
		}

		year := stats.Filter{HouseholdID: a.ID, From: time.Date(2026, 3, 1, 0, 0, 0, 0, loc), To: time.Date(2027, 4, 1, 0, 0, 0, 0, loc)}
		buckets, err := st.Buckets(ctx, year, "month", "Europe/Belgrade")
		if err != nil {
			t.Fatal(err)
		}

		byMonth := map[string]int64{}
		for _, x := range buckets {
			byMonth[x.Start.Format("2006-01")] += x.Total
		}
		for _, d := range dates {
			if got := byMonth[d.Format("2006-01")]; got != 505000 {
				t.Errorf("month %s: %d, want 505000", d.Format("2006-01"), got)
			}
		}
		if byMonth["2026-03"] != 20000 || len(byMonth) != 13 {
			t.Fatalf("months %v", byMonth)
		}

		// The installment counts on its day, midnight in Belgrade.
		day := stats.Filter{HouseholdID: a.ID, From: time.Date(2026, 4, 15, 0, 0, 0, 0, loc), To: time.Date(2026, 4, 16, 0, 0, 0, 0, loc)}
		if total, _ := rsd(t, ctx, st, day); total != 505000 {
			t.Fatalf("15 April: %d", total)
		}
		day.From, day.To = day.From.Add(-time.Second), day.From
		if total, _ := rsd(t, ctx, st, day); total != 0 {
			t.Fatalf("before 15 April: %d", total)
		}

		bought := march
		bought.Basis = stats.Bought
		if total, n := rsd(t, ctx, st, bought); total != 6060000+20000 || n != 2 {
			t.Fatalf("bought in March: %d, %d", total, n)
		}

		bought.From, bought.To = april.From, april.To
		if total, n := rsd(t, ctx, st, bought); total != 0 || n != 0 {
			t.Fatalf("bought in April: %d, %d", total, n)
		}

		// Categories add up to the totals in both bases, the fees a line of
		// their own.
		for _, f := range []stats.Filter{march, april, year, {HouseholdID: a.ID, From: march.From, To: march.To, Basis: stats.Bought},
			{HouseholdID: a.ID, From: year.From, To: year.To, Basis: stats.Bought},
			{HouseholdID: a.ID, From: year.From, To: year.To, Owner: b.ID},
			{HouseholdID: a.ID, From: april.From, To: april.To, Owner: a.ID}} {
			cats, err := st.Categories(ctx, f)
			if err != nil {
				t.Fatal(err)
			}

			total, _ := rsd(t, ctx, st, f)
			var sum, fees int64
			for _, c := range cats {
				sum += c.Total
				if c.Fees {
					fees += c.Total
					if c.Category.Valid || c.Group.Valid || c.WholeBill {
						t.Fatalf("fees line %+v", c)
					}
				}
			}

			if sum != total {
				t.Errorf("%s %v–%v owner %v: categories %d, totals %d (%+v)", f.Basis, f.From, f.To, f.Owner.Valid, sum, total, cats)
			}

			wantFees := map[bool]int64{false: 5000, true: 60000}[f.Basis == stats.Bought]
			if f.Owner.Valid {
				wantFees /= 2
			}
			if f.From.Equal(year.From) && f.Basis != stats.Bought {
				wantFees *= 12
			}
			if f.From.Equal(march.From) && f.To.Equal(march.To) && f.Basis != stats.Bought {
				wantFees = 0
			}
			if fees != wantFees {
				t.Errorf("%s %v owner %v: fees %d, want %d", f.Basis, f.From, f.Owner.Valid, fees, wantFees)
			}
		}

		// Members: each pays half of each installment, the same as
		// plan.Scale, and their parts add up.
		amounts, fees := plan.Schedule(6000000, 60000, []int64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1})
		for _, u := range []models.User{a, b} {
			f := year
			f.Owner = u.ID
			list, err := st.Installments(ctx, f)
			if err != nil {
				t.Fatal(err)
			}

			wantA, wantF := plan.Scale(amounts, 3000000, 6000000), plan.Scale(fees, 3000000, 6000000)
			if len(list) != 12 {
				t.Fatalf("installments %+v", list)
			}
			for i, x := range list {
				if x.N != i+1 || x.Count != 12 || x.Amount != wantA[i] || x.Fee != wantF[i] || x.Merchant != "Gigatron" ||
					!x.DueOn.Equal(dates[i]) || x.ExpenseID != tv.ID {
					t.Fatalf("installment %d of %s: %+v, want %d + %d", i+1, u.DisplayName, x, wantA[i], wantF[i])
				}
			}

			if total, _ := rsd(t, ctx, st, stats.Filter{HouseholdID: a.ID, From: april.From, To: april.To, Owner: u.ID}); total != 252500 {
				t.Fatalf("%s in April: %d", u.DisplayName, total)
			}
		}

		members, err := st.Members(ctx, april)
		if err != nil {
			t.Fatal(err)
		}
		if len(members) != 2 || members[0].Total != 252500 || members[1].Total != 252500 {
			t.Fatalf("members in April %+v", members)
		}

		bought = year
		bought.Basis = stats.Bought
		members, err = st.Members(ctx, bought)
		if err != nil {
			t.Fatal(err)
		}
		byMember := map[pgtype.UUID]int64{}
		for _, m := range members {
			byMember[m.Owner] += m.Total
		}
		if byMember[a.ID] != 3030000+20000 || byMember[b.ID] != 3030000 {
			t.Fatalf("members bought %v", byMember)
		}

		// Merchants and items: April's installment, and the TV's part of it.
		merchants, err := st.Merchants(ctx, april)
		if err != nil || len(merchants) != 1 || merchants[0].Total != 505000 || merchants[0].Count != 1 {
			t.Fatalf("merchants %+v, %v", merchants, err)
		}

		top, err := st.TopItems(ctx, april, 5)
		if err != nil || len(top) != 2 || top[0].Name != "TV" || top[0].Total != 416667 || top[1].Total != 83333 ||
			!top[0].IssuedAt.Equal(tv.IssuedAt) {
			t.Fatalf("top items %+v, %v", top, err)
		}

		// Over the year, the TV's parts of all twelve.
		if top, _ = st.TopItems(ctx, year, 1); len(top) != 1 || top[0].Total < 4999990 || top[0].Total > 5000010 {
			t.Fatalf("top items over the year %+v", top)
		}

		// Bought: the whole receipt and the fee in March.
		bought = march
		bought.Basis = stats.Bought
		if top, _ = st.TopItems(ctx, bought, 1); len(top) != 1 || top[0].Total != 5000000 {
			t.Fatalf("top items bought %+v", top)
		}

		// One bucket, March, its days apart (to convert each at its rate).
		bs, _ := st.Buckets(ctx, bought, "month", "Europe/Belgrade")
		var inMarch int64
		for _, b := range bs {
			if b.Start.Format("2006-01") != "2026-03" {
				t.Fatalf("buckets bought %+v", bs)
			}
			inMarch += b.Total
		}
		if inMarch != 6080000 {
			t.Fatalf("buckets bought %+v", bs)
		}
	})
}

// A member's part of uneven installments is plan.Scale's, para for para.
func TestStatsPlanScale(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		a, b := planHousehold(t, ctx, tx, "stats-scale")
		repo, st := expenses.New(tx), stats.New(tx)

		cases := []struct {
			total, fee int64
			weights    []int64 // cheques' typed amounts, or 0s
			percent    int64   // a's part, in basis points
		}{
			{100001, 100, []int64{50000, 30001, 20000}, 3333},
			{100001, 7, []int64{0, 0, 0, 0, 0, 0, 0}, 5000},
			{999999, 1001, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 999933}, 123},
			{12345, 0, []int64{0, 0, 0, 0, 0}, 9999},
		}

		first := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
		for k, c := range cases {
			e := models.Expense{ID: models.NewID(), IssuedAt: first.AddDate(0, 0, -3), Total: models.Amount(c.total), Currency: "RSD", Merchant: "Prodavnica"}
			if err := repo.Insert(ctx, sc(a), e); err != nil {
				t.Fatal(err)
			}

			if _, err := repo.SetSplit(ctx, a.ID, e.ID, split.ModePercent, []models.SplitPart{
				{UserID: a.ID, Weight: c.percent}, {UserID: b.ID, Weight: 10000 - c.percent},
			}, nil); err != nil {
				t.Fatal(err)
			}

			dates := plan.Monthly(first, len(c.weights))
			list := installments(dates...)
			for i := range list {
				list[i].Weight = c.weights[i]
			}
			if err := repo.SetPlan(ctx, a.ID, e.ID, models.Plan{Method: plan.MethodCheques, Fee: models.Amount(c.fee), Installments: list}); err != nil {
				t.Fatal(err)
			}

			got, err := repo.Get(ctx, a.ID, e.ID)
			if err != nil {
				t.Fatal(err)
			}

			amounts, fees := make([]int64, len(got.Plan.Installments)), make([]int64, len(got.Plan.Installments))
			for i, in := range got.Plan.Installments {
				amounts[i], fees[i] = int64(in.Amount), int64(in.Fee)
			}

			whole := stats.Filter{HouseholdID: a.ID, From: first.AddDate(0, -1, 0), To: first.AddDate(3, 0, 0)}
			var paid, fee int64
			for _, p := range got.Split.Parts {
				f := whole
				f.Owner = p.UserID
				xs, err := st.Installments(ctx, f)
				if err != nil {
					t.Fatal(err)
				}

				var mine []stats.Installment
				for _, x := range xs {
					if x.ExpenseID == e.ID {
						mine = append(mine, x)
					}
				}

				wantA, wantF := plan.Scale(amounts, int64(p.Amount), c.total), plan.Scale(fees, int64(p.Amount), c.total)
				gotA, gotF := make([]int64, len(mine)), make([]int64, len(mine))
				for i, x := range mine {
					gotA[i], gotF[i] = x.Amount, x.Fee
					paid += x.Amount
					fee += x.Fee
				}

				if !slices.Equal(gotA, wantA) || !slices.Equal(gotF, wantF) {
					t.Errorf("case %d, part %d: amounts %v fees %v, want %v %v", k, p.Amount, gotA, gotF, wantA, wantF)
				}
			}

			// The members' parts add up to the total exactly, and to the
			// fee within a para (each share is rounded).
			if paid != c.total || fee < c.fee-1 || fee > c.fee+1 {
				t.Errorf("case %d: members pay %d + %d of %d + %d", k, paid, fee, c.total, c.fee)
			}

			// Members agrees with the members' own totals.
			ms, err := st.Members(ctx, whole)
			if err != nil {
				t.Fatal(err)
			}
			byMember := map[pgtype.UUID]int64{}
			for _, m := range ms {
				byMember[m.Owner] += m.Total
			}
			for owner, sum := range byMember {
				f := whole
				f.Owner = owner
				if total, _ := rsd(t, ctx, st, f); total != sum {
					t.Errorf("case %d: member %v %d, totals %d", k, owner, sum, total)
				}
			}

			if _, err := tx.Exec(ctx, `DELETE FROM expenses WHERE id = $1`, e.ID); err != nil {
				t.Fatal(err)
			}
		}
	})
}
