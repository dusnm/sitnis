package expenses

import (
	"context"
	"math/big"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/rates"
	ratesvc "sitnis/pkg/services/rates"
)

// Users gives the user's currencies; *repositories/users.Repository
// implements it.
type Users interface {
	GetByID(ctx context.Context, id pgtype.UUID) (models.User, error)
}

// DayRates gives the exchange rate list in effect on a day;
// *services/rates.Service implements it.
type DayRates interface {
	On(ctx context.Context, day time.Time) (models.RateList, error)
}

// targets are the currencies a user's amounts may be shown in: theirs,
// their second one, and dinars.
func targets(u models.User) []string {
	out := []string{models.DefaultCurrency}
	for _, c := range []string{u.Currency, u.SecondaryCurrency} {
		if c != "" && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}

	return out
}

// convertSums sets each sum's In: converted to the currencies the user
// may show amounts in, as ConvertSum. Without DayRates or Users it sets
// none.
func (s *Service) convertSums(ctx context.Context, sc models.Scope, t *models.Totals) error {
	if s.DayRates == nil || s.Users == nil || len(t.Sums) == 0 {
		return nil
	}

	u, err := s.Users.GetByID(ctx, sc.UserID)
	if err != nil {
		return err
	}

	book := ratesvc.NewBook(ctx, s.DayRates.On)
	for i := range t.Sums {
		t.Sums[i].In = ConvertSum(book, ratesvc.Day(time.Now()), t.Sums[i], targets(u))
	}

	return book.Err()
}

// ConvertSum converts sum to each of the currencies to: each day's part
// to dinars at that day's list from book, and their dinar value to
// another currency at today's list, rounded once. A currency a rate is
// missing for is left out.
func ConvertSum(book *ratesvc.Book, today time.Time, sum models.CurrencySum, to []string) []models.ConvertedSum {
	// The dinar values of the total, the matched part and the portion
	// (nil where the sum has none); nil when a day had no rate.
	dinars := func() []*big.Rat {
		out := []*big.Rat{new(big.Rat), nil, nil}
		if sum.Matched != nil {
			out[1] = new(big.Rat)
		}
		if sum.Portion != nil {
			out[2] = new(big.Rat)
		}

		for _, d := range sum.Days {
			var list *models.RateList
			if sum.Currency != models.DefaultCurrency {
				if list = book.On(d.Day); list == nil {
					return nil
				}
			}

			for i, a := range []*models.Amount{&d.Total, d.Matched, d.Portion} {
				if a == nil || out[i] == nil {
					continue
				}
				v, err := rates.Dinars(list, int64(*a), sum.Currency)
				if err != nil {
					return nil
				}
				out[i].Add(out[i], v)
			}
		}

		return out
	}()

	var out []models.ConvertedSum
	for _, cur := range to {
		if cur == sum.Currency {
			out = append(out, models.ConvertedSum{Currency: cur, Total: sum.Total, Matched: sum.Matched, Portion: sum.Portion})
			continue
		}

		if dinars == nil {
			continue
		}

		var list *models.RateList
		if cur != models.DefaultCurrency {
			if list = book.On(today); list == nil {
				continue
			}
		}

		var vals [3]*models.Amount
		ok := true
		for i, d := range dinars {
			if d == nil {
				continue
			}
			v, err := rates.FromDinars(list, d, cur)
			if err != nil {
				ok = false
				break
			}
			a := models.Amount(rates.Round(v))
			vals[i] = &a
		}

		if ok {
			out = append(out, models.ConvertedSum{Currency: cur, Total: *vals[0], Matched: vals[1], Portion: vals[2]})
		}
	}

	return out
}
