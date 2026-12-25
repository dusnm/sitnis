package container

import (
	"sitnis/pkg/repositories/accounts"
	authrepo "sitnis/pkg/repositories/auth"
	budgetsrepo "sitnis/pkg/repositories/budgets"
	"sitnis/pkg/repositories/categories"
	"sitnis/pkg/repositories/choices"
	"sitnis/pkg/repositories/companies"
	"sitnis/pkg/repositories/dataexports"
	"sitnis/pkg/repositories/expenses"
	"sitnis/pkg/repositories/households"
	"sitnis/pkg/repositories/invites"
	"sitnis/pkg/repositories/monthlyreports"
	"sitnis/pkg/repositories/notifications"
	"sitnis/pkg/repositories/pricedownloads"
	"sitnis/pkg/repositories/products"
	"sitnis/pkg/repositories/rates"
	"sitnis/pkg/repositories/sessions"
	"sitnis/pkg/repositories/settings"
	shoplogosrepo "sitnis/pkg/repositories/shoplogos"
	"sitnis/pkg/repositories/stats"
	"sitnis/pkg/repositories/subscriptions"
	"sitnis/pkg/repositories/users"
)

type repositoryGetters struct {
	users       lazy[*users.Repository]
	auth        lazy[*authrepo.Repository]
	sessions    lazy[*sessions.Repository]
	accounts    lazy[*accounts.Repository]
	expenses    lazy[*expenses.Repository]
	categories  lazy[*categories.Repository]
	choices     lazy[*choices.Repository]
	products    lazy[*products.Repository]
	downloads   lazy[*pricedownloads.Repository]
	companies   lazy[*companies.Repository]
	shopLogos   lazy[*shoplogosrepo.Repository]
	households  lazy[*households.Repository]
	settings    lazy[*settings.Repository]
	budgets     lazy[*budgetsrepo.Repository]
	invites     lazy[*invites.Repository]
	rates       lazy[*rates.Repository]
	stats       lazy[*stats.Repository]
	reports     lazy[*monthlyreports.Repository]
	dataExports lazy[*dataexports.Repository]
	notices     lazy[*notifications.Repository]
	subs        lazy[*subscriptions.Repository]
}

// SubscriptionsRepository stores subscriptions and charges them.
func (c *Container) SubscriptionsRepository() *subscriptions.Repository {
	return c.repos.subs.get(func() *subscriptions.Repository { return subscriptions.New(c.dbtx()) })
}

// MonthlyReportsRepository stores the monthly reports made for users.
func (c *Container) MonthlyReportsRepository() *monthlyreports.Repository {
	return c.repos.reports.get(func() *monthlyreports.Repository { return monthlyreports.New(c.dbtx()) })
}

// DataExportsRepository stores requested copies of users' data.
func (c *Container) DataExportsRepository() *dataexports.Repository {
	return c.repos.dataExports.get(func() *dataexports.Repository { return dataexports.New(c.dbtx()) })
}

// NotificationsRepository stores inboxes and push subscriptions.
func (c *Container) NotificationsRepository() *notifications.Repository {
	return c.repos.notices.get(func() *notifications.Repository { return notifications.New(c.dbtx()) })
}

// UsersRepository stores accounts.
func (c *Container) UsersRepository() *users.Repository {
	return c.repos.users.get(func() *users.Repository { return users.New(c.dbtx()) })
}

// StatsRepository sums spending for reports.
func (c *Container) StatsRepository() *stats.Repository {
	return c.repos.stats.get(func() *stats.Repository { return stats.New(c.dbtx()) })
}

// RatesRepository stores exchange rate lists.
func (c *Container) RatesRepository() *rates.Repository {
	return c.repos.rates.get(func() *rates.Repository { return rates.New(c.dbtx()) })
}

// InvitesRepository stores registration invites.
func (c *Container) InvitesRepository() *invites.Repository {
	return c.repos.invites.get(func() *invites.Repository { return invites.New(c.dbtx()) })
}

// BudgetsRepository stores households' budgets.
func (c *Container) BudgetsRepository() *budgetsrepo.Repository {
	return c.repos.budgets.get(func() *budgetsrepo.Repository { return budgetsrepo.New(c.dbtx()) })
}

// SettingsRepository stores interface settings.
func (c *Container) SettingsRepository() *settings.Repository {
	return c.repos.settings.get(func() *settings.Repository { return settings.New(c.dbtx()) })
}

// AuthRepository stores credentials.
func (c *Container) AuthRepository() *authrepo.Repository {
	return c.repos.auth.get(func() *authrepo.Repository { return authrepo.New(c.dbtx()) })
}

// SessionsRepository stores login sessions.
func (c *Container) SessionsRepository() *sessions.Repository {
	return c.repos.sessions.get(func() *sessions.Repository { return sessions.New(c.dbtx()) })
}

// AccountsRepository creates accounts atomically.
func (c *Container) AccountsRepository() *accounts.Repository {
	return c.repos.accounts.get(func() *accounts.Repository { return accounts.New(c.dbtx()) })
}

// ExpensesRepository stores expenses and their items.
func (c *Container) ExpensesRepository() *expenses.Repository {
	return c.repos.expenses.get(func() *expenses.Repository { return expenses.New(c.dbtx()) })
}

// ChoicesRepository stores members' category choices, which automatic
// categorization learns from.
func (c *Container) ChoicesRepository() *choices.Repository {
	return c.repos.choices.get(func() *choices.Repository { return choices.New(c.dbtx()) })
}

// CategoriesRepository stores categories.
func (c *Container) CategoriesRepository() *categories.Repository {
	return c.repos.categories.get(func() *categories.Repository { return categories.New(c.dbtx()) })
}

// ProductsRepository stores the retail price lists' products.
func (c *Container) ProductsRepository() *products.Repository {
	return c.repos.products.get(func() *products.Repository { return products.New(c.dbtx()) })
}

// PriceDownloadsRepository records what the price list refresh fetched.
func (c *Container) PriceDownloadsRepository() *pricedownloads.Repository {
	return c.repos.downloads.get(func() *pricedownloads.Repository { return pricedownloads.New(c.dbtx()) })
}

// CompaniesRepository stores the business register's companies.
func (c *Container) CompaniesRepository() *companies.Repository {
	return c.repos.companies.get(func() *companies.Repository { return companies.New(c.dbtx()) })
}

// ShopLogosRepository stores the price list shops' logos.
func (c *Container) ShopLogosRepository() *shoplogosrepo.Repository {
	return c.repos.shopLogos.get(func() *shoplogosrepo.Repository { return shoplogosrepo.New(c.dbtx()) })
}

// HouseholdsRepository stores households, members and invites.
func (c *Container) HouseholdsRepository() *households.Repository {
	return c.repos.households.get(func() *households.Repository { return households.New(c.dbtx()) })
}
