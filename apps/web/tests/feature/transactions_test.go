package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// day returns 2026-11-01 plus n days.
func day(n int) date.Date {
	return date.Date{Year: 2026, Month: 11, Day: 1}.AddDays(n)
}

func plaidAccount(client *laraveltest.Client, item models.PlaidItem, with ...func(*models.Account)) models.Account {
	return client.Create(factories.Account.For("plaid_item", item), with...)
}

func transactionOn(client *laraveltest.Client, account models.Account, on date.Date, with ...func(*models.Transaction)) models.Transaction {
	return client.Create(factories.Transaction.For("account", account), append([]func(*models.Transaction){
		func(tx *models.Transaction) { tx.Date = on },
	}, with...)...)
}

func TestTransactionsListPaginatedNewestFirst(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	account := plaidAccount(client, createItem(client, owner, group), func(a *models.Account) {
		a.Name = "Plaid Checking"
		a.Mask = "0000"
	})
	coffee := models.Category{UserGroupID: group.ID, Name: "Coffee", Kind: models.KindExpense}
	if err := model.Create(client.Context(), &coffee); err != nil {
		t.Fatal(err)
	}
	for n := range 28 {
		transactionOn(client, account, day(n))
	}
	transactionOn(client, account, day(28), func(tx *models.Transaction) {
		tx.Name = "PAYROLL ACME"
		tx.Amount = numeric.MustParse("-1200")
	})
	newest := transactionOn(client, account, day(29), func(tx *models.Transaction) {
		tx.Name = "BLUE BOTTLE 0042"
		tx.MerchantName = new("Blue Bottle Coffee")
		tx.Amount = numeric.MustParse("12.5")
		tx.Pending = true
		tx.CategoryID = &coffee.ID
	})

	client.ActingAs(&owner).Get("/transactions").
		AssertOK().
		AssertInertia("Transactions/Index").
		AssertProp("transactions.total", 30).
		AssertProp("transactions.per_page", 25).
		AssertProp("transactions.last_page", 2).
		AssertProp("transactions.data.0.id", newest.ID.String()).
		AssertProp("transactions.data.0.date", "2026-11-30").
		AssertProp("transactions.data.0.description", "Blue Bottle Coffee").
		AssertProp("transactions.data.0.account_name", "Plaid Checking").
		AssertProp("transactions.data.0.account_mask", "0000").
		AssertProp("transactions.data.0.category_name", "Coffee").
		AssertProp("transactions.data.0.amount", "12.50").
		AssertProp("transactions.data.0.pending", true).
		AssertProp("transactions.data.0.iso_currency_code", "USD").
		AssertProp("transactions.data.1.description", "PAYROLL ACME").
		AssertProp("transactions.data.1.amount", "-1200.00").
		AssertProp("transactions.data.1.category_name", nil).
		AssertProp("transactions.data.1.pending", false).
		AssertPropMissing("transactions.data.25").
		AssertPropMissing("transactions.data.0.raw").
		AssertPropMissing("transactions.data.0.plaid_transaction_id").
		AssertPropMissing("transactions.data.0.account_id").
		AssertDontSee("access-sandbox")

	client.ActingAs(&owner).Get("/transactions?page=2").
		AssertProp("transactions.current_page", 2).
		AssertProp("transactions.data.0.date", "2026-11-05").
		AssertProp("transactions.data.4.date", "2026-11-01").
		AssertPropMissing("transactions.data.5")
}

func TestTransactionsSameDayNewestCreatedFirst(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	account := plaidAccount(client, createItem(client, owner, group))
	transactionOn(client, account, day(3), func(tx *models.Transaction) { tx.Name = "Older row" })
	client.Travel(time.Minute)
	transactionOn(client, account, day(3), func(tx *models.Transaction) { tx.Name = "Newer row" })

	client.ActingAs(&owner).Get("/transactions").
		AssertProp("transactions.data.0.description", "Newer row").
		AssertProp("transactions.data.1.description", "Older row")
}

func TestTransactionsHiddenAccountsExcluded(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group)
	shown := plaidAccount(client, item)
	hidden := plaidAccount(client, item, func(a *models.Account) { a.Hidden = true })
	transactionOn(client, shown, day(1), func(tx *models.Transaction) { tx.Name = "Shown purchase" })
	transactionOn(client, hidden, day(2), func(tx *models.Transaction) { tx.Name = "Hidden purchase" })

	client.ActingAs(&owner).Get("/transactions").
		AssertProp("transactions.total", 1).
		AssertProp("transactions.data.0.description", "Shown purchase").
		AssertDontSee("Hidden purchase")
}

func TestTransactionsExcludeOtherEnvironmentItems(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "production"}))
	owner, group := createOwner(t, client)
	sandbox := plaidAccount(client, createItem(client, owner, group))
	production := plaidAccount(client, createItem(client, owner, group, func(i *models.PlaidItem) { i.Environment = "production" }))
	manual := models.Account{
		UserGroupID: group.ID, UserID: owner.ID, Source: models.SourceManual,
		Name: "Cash", Type: "depository", Subtype: "cash", ISOCurrencyCode: "USD",
	}
	if err := model.Create(client.Context(), &manual); err != nil {
		t.Fatal(err)
	}
	transactionOn(client, sandbox, day(3), func(tx *models.Transaction) { tx.Name = "Sandbox purchase" })
	transactionOn(client, production, day(2), func(tx *models.Transaction) { tx.Name = "Production purchase" })
	transactionOn(client, manual, day(1), func(tx *models.Transaction) {
		tx.Source = models.SourceManual
		tx.PlaidTransactionID = nil
		tx.Name = "Cash purchase"
	})

	client.ActingAs(&owner).Get("/transactions").
		AssertProp("transactions.total", 2).
		AssertProp("transactions.data.0.description", "Production purchase").
		AssertProp("transactions.data.1.description", "Cash purchase").
		AssertDontSee("Sandbox purchase")
}

func TestTransactionsRequireAuth(t *testing.T) {
	client := tests.New(t)

	client.Get("/transactions").AssertRedirect("/login")
}

func TestTransactionsScopedToGroup(t *testing.T) {
	client := tests.New(t)
	ownerA, groupA := createOwner(t, client)
	transactionOn(client, plaidAccount(client, createItem(client, ownerA, groupA)), day(1), func(tx *models.Transaction) {
		tx.Name = "Group A purchase"
	})
	ownerB, _ := createOwner(t, client)

	client.ActingAs(&ownerB).Get("/transactions").
		AssertOK().
		AssertProp("transactions.total", 0).
		AssertProp("transactions.data", []any{}).
		AssertDontSee("Group A purchase")
}
