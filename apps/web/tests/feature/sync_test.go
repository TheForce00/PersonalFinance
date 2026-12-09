package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queuetest"

	"app/banksync"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

const (
	syncURL         = "sandbox.plaid.com/transactions/sync"
	syncAccountID   = "acc-sync-checking"
	historyComplete = "HISTORICAL_UPDATE_COMPLETE"
)

// plaidTx is an invented Plaid transaction for a /transactions/sync page.
type plaidTx struct {
	ID        string
	Account   string // syncAccountID when empty
	PendingID string
	Pending   bool
	Amount    string // "12.34" when empty
	Name      string
	Primary   string // no personal_finance_category when empty
	Detailed  string
}

func (tx plaidTx) value() map[string]any {
	value := map[string]any{
		"transaction_id":         tx.ID,
		"account_id":             cmpOr(tx.Account, syncAccountID),
		"pending_transaction_id": nil,
		"pending":                tx.Pending,
		"amount":                 jsontext.Value(cmpOr(tx.Amount, "12.34")),
		"iso_currency_code":      "USD",
		"date":                   "2026-11-30",
		"authorized_date":        "2026-11-29",
		"name":                   cmpOr(tx.Name, "Blue Bottle Coffee"),
		"merchant_name":          nil,
	}
	if tx.PendingID != "" {
		value["pending_transaction_id"] = tx.PendingID
	}
	if tx.Primary != "" {
		value["personal_finance_category"] = map[string]any{
			"primary": tx.Primary, "detailed": tx.Detailed, "confidence_level": "VERY_HIGH",
		}
	}

	return value
}

func coffee(id string) plaidTx {
	return plaidTx{ID: id, Primary: "FOOD_AND_DRINK", Detailed: "FOOD_AND_DRINK_COFFEE"}
}

// syncPage is an invented /transactions/sync response. Every page lists the
// checking account with Balance (110.25 when empty), and OtherAccount too
// when set.
type syncPage struct {
	Added, Modified []plaidTx
	Removed         []string
	Balance         string
	OtherAccount    string
	Next            string
	HasMore         bool
	Status          string // HISTORICAL_UPDATE_COMPLETE when empty
}

func (p syncPage) answer() httpclienttest.Answer {
	txs := func(list []plaidTx) []any {
		values := []any{}
		for _, tx := range list {
			values = append(values, tx.value())
		}

		return values
	}
	removed := []any{}
	for _, id := range p.Removed {
		removed = append(removed, map[string]any{"transaction_id": id, "account_id": syncAccountID})
	}

	account := func(id, name, balance string) map[string]any {
		return map[string]any{
			"account_id": id,
			"balances": map[string]any{
				"current": jsontext.Value(balance), "available": nil, "limit": nil, "iso_currency_code": "USD",
			},
			"mask": "0000", "name": name, "official_name": nil, "type": "depository", "subtype": "checking",
		}
	}
	accounts := []any{account(syncAccountID, "Plaid Checking", cmpOr(p.Balance, "110.25"))}
	if p.OtherAccount != "" {
		accounts = append(accounts, account(p.OtherAccount, "Renamed by another item", "0.01"))
	}

	body, err := json.Marshal(map[string]any{
		"added":                      txs(p.Added),
		"modified":                   txs(p.Modified),
		"removed":                    removed,
		"accounts":                   accounts,
		"next_cursor":                p.Next,
		"has_more":                   p.HasMore,
		"transactions_update_status": cmpOr(p.Status, historyComplete),
		"request_id":                 "req-sync",
	})
	if err != nil {
		panic(err)
	}

	return httpclienttest.Text(string(body))
}

func plaidError(errorType, code string) httpclienttest.Answer {
	return httpclienttest.JSON(map[string]any{
		"error_type": errorType, "error_code": code, "error_message": "invented", "request_id": "req-err",
	}).WithStatus(400)
}

func cmpOr(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}

// fakeSync answers successive /transactions/sync requests in order and
// blocks every other request.
func fakeSync(client *laraveltest.Client, answers ...httpclienttest.Answer) *httpclienttest.Fake {
	return httpclienttest.New(client).
		Respond(syncURL, httpclienttest.NewSequence(answers...)).
		PreventStrayRequests()
}

// sentCursors lists the cursor of every /transactions/sync request sent.
func sentCursors(fake *httpclienttest.Fake) []string {
	var cursors []string
	for _, req := range fake.Sent() {
		cursor, _ := req.Data()["cursor"].(string)
		cursors = append(cursors, cursor)
	}

	return cursors
}

func newSyncItem(t *testing.T, client *laraveltest.Client, with ...func(*models.PlaidItem)) models.PlaidItem {
	t.Helper()
	owner, group := createOwner(t, client)

	return createItem(client, owner, group, with...)
}

func syncNow(t *testing.T, client *laraveltest.Client, item models.PlaidItem) banksync.Result {
	t.Helper()

	result, err := banksync.SyncItem(client.Context(), item.ID)
	if err != nil {
		t.Fatalf("SyncItem: %v", err)
	}

	return result
}

func findTx(t *testing.T, client *laraveltest.Client, plaidID string) models.Transaction {
	t.Helper()

	tx, err := model.Query[models.Transaction]().WhereEq("plaid_transaction_id", plaidID).First(client.Context())
	if err != nil {
		t.Fatalf("transaction %s: %v", plaidID, err)
	}

	return tx
}

func findCategory(t *testing.T, client *laraveltest.Client, groupID uuid.UUID, plaidDetailed string) models.Category {
	t.Helper()

	category, err := model.Query[models.Category]().
		WhereEq("user_group_id", groupID).
		WhereEq("plaid_detailed", plaidDetailed).
		First(client.Context())
	if err != nil {
		t.Fatalf("category %s: %v", plaidDetailed, err)
	}

	return category
}

func cursorOf(item models.PlaidItem) string {
	if item.SyncCursor == nil {
		return "<nil>"
	}

	return *item.SyncCursor
}

func reloadItem(t *testing.T, client *laraveltest.Client, item models.PlaidItem) models.PlaidItem {
	t.Helper()

	return findItem(t, client, item.ItemID)
}

// categorizeManually gives a transaction a user-made category and notes, as
// the owner would on the transactions page.
func categorizeManually(t *testing.T, client *laraveltest.Client, plaidID, categoryName, notes string) models.Category {
	t.Helper()

	tx := findTx(t, client, plaidID)
	category := models.Category{UserGroupID: tx.UserGroupID, Name: categoryName, Kind: models.KindExpense}
	if err := model.Create(client.Context(), &category); err != nil {
		t.Fatal(err)
	}
	err := model.Update(client.Context(), &tx, db.Values{
		"category_id": category.ID, "category_source": models.CategorySourceManual, "notes": notes,
	})
	if err != nil {
		t.Fatal(err)
	}

	return category
}

func TestSyncInsertsAddedTransactionsAcrossPages(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fake := fakeSync(client,
		syncPage{Added: []plaidTx{coffee("txn-1"), coffee("txn-2")}, Next: "cursor-1", HasMore: true}.answer(),
		syncPage{Added: []plaidTx{{ID: "txn-3", Amount: "-1234.56", Name: "Payroll", Primary: "INCOME", Detailed: "INCOME_WAGES"}}, Next: "cursor-2"}.answer(),
	)

	result := syncNow(t, client, item)

	if result.Added != 3 || result.Modified != 0 || result.Removed != 0 {
		t.Errorf("result = %+v, want 3 added", result)
	}
	if !result.Complete || result.UpdateStatus != historyComplete {
		t.Errorf("result = %+v, want the history complete", result)
	}
	client.AssertDatabaseCount("transactions", 3)
	if got := sentCursors(fake); len(got) != 2 || got[0] != "" || got[1] != "cursor-1" {
		t.Errorf("cursors sent = %q, want [\"\" \"cursor-1\"]", got)
	}

	saved := reloadItem(t, client, item)
	if saved.SyncCursor == nil || cursorOf(saved) != "cursor-2" {
		t.Errorf("sync_cursor = %v, want cursor-2", saved.SyncCursor)
	}
	if saved.UpdateStatus != historyComplete || saved.LastSyncedAt == nil || saved.LastError != nil {
		t.Errorf("item = %+v, want update status, last_synced_at and no last_error", saved)
	}

	payroll := findTx(t, client, "txn-3")
	if !payroll.Amount.Equal(numeric.MustParse("-1234.56")) {
		t.Errorf("amount = %s, want -1234.56", payroll.Amount)
	}
	if payroll.UserGroupID != item.UserGroupID || payroll.Source != models.SourcePlaid || payroll.Date.String() != "2026-11-30" {
		t.Errorf("transaction = %+v", payroll)
	}
	if payroll.AuthorizedDate == nil || payroll.AuthorizedDate.String() != "2026-11-29" || payroll.MerchantName != nil {
		t.Errorf("authorized_date = %v, merchant_name = %v", payroll.AuthorizedDate, payroll.MerchantName)
	}
	if payroll.PlaidCategoryDetailed != "INCOME_WAGES" || payroll.PlaidCategoryConfidence != "VERY_HIGH" {
		t.Errorf("plaid category = %s %s", payroll.PlaidCategoryDetailed, payroll.PlaidCategoryConfidence)
	}
	if payroll.Raw == nil || !strings.Contains(string(payroll.Raw.V), `"txn-3"`) {
		t.Errorf("raw = %v, want Plaid's payload", payroll.Raw)
	}
}

func TestSyncAppliesModifiedAndRemoved(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fake := fakeSync(client,
		syncPage{Added: []plaidTx{coffee("txn-1"), coffee("txn-2")}, Next: "cursor-1"}.answer(),
		syncPage{
			Modified: []plaidTx{{ID: "txn-1", Amount: "20.00", Name: "Blue Bottle", Primary: "FOOD_AND_DRINK", Detailed: "FOOD_AND_DRINK_COFFEE"}},
			Removed:  []string{"txn-2"},
			Next:     "cursor-2",
		}.answer(),
	)
	syncNow(t, client, item)

	result := syncNow(t, client, item)

	if result.Added != 0 || result.Modified != 1 || result.Removed != 1 {
		t.Errorf("result = %+v, want 1 modified and 1 removed", result)
	}
	if got := sentCursors(fake); len(got) != 2 || got[1] != "cursor-1" {
		t.Errorf("cursors sent = %q, want the second sync to send cursor-1", got)
	}
	modified := findTx(t, client, "txn-1")
	if !modified.Amount.Equal(numeric.MustParse("20.00")) || modified.Name != "Blue Bottle" {
		t.Errorf("modified transaction = %s %s", modified.Amount, modified.Name)
	}
	client.AssertDatabaseCount("transactions", 1)
	client.AssertDatabaseMissing("transactions", db.Values{"plaid_transaction_id": "txn-2"})
}

func TestSyncRestartsOnMutationDuringPagination(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client, func(i *models.PlaidItem) { i.SyncCursor = new("cursor-0") })
	fake := fakeSync(client,
		syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1", HasMore: true}.answer(),
		plaidError("TRANSACTIONS_ERROR", "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION"),
		syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1", HasMore: true}.answer(),
		syncPage{Added: []plaidTx{coffee("txn-2")}, Next: "cursor-2"}.answer(),
	)

	result := syncNow(t, client, item)

	want := []string{"cursor-0", "cursor-1", "cursor-0", "cursor-1"}
	if got := sentCursors(fake); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("cursors sent = %q, want %q", got, want)
	}
	if result.Added != 2 {
		t.Errorf("added = %d, want 2", result.Added)
	}
	client.AssertDatabaseCount("transactions", 2)
	if saved := reloadItem(t, client, item); cursorOf(saved) != "cursor-2" {
		t.Errorf("sync_cursor = %s, want cursor-2", cursorOf(saved))
	}
}

func TestSyncGivesUpAfterThreeRestarts(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client, func(i *models.PlaidItem) { i.SyncCursor = new("cursor-0") })
	mutation := plaidError("TRANSACTIONS_ERROR", "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION")
	fake := fakeSync(client, mutation, mutation, mutation, mutation)

	_, err := banksync.SyncItem(client.Context(), item.ID)

	if err == nil || !strings.Contains(err.Error(), "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION") {
		t.Fatalf("err = %v, want the mutation error", err)
	}
	fake.AssertSentCount(4)
	if saved := reloadItem(t, client, item); cursorOf(saved) != "cursor-0" {
		t.Errorf("sync_cursor = %s, want cursor-0 kept", cursorOf(saved))
	}
}

func TestManualCategorySurvivesModified(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fakeSync(client,
		syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1"}.answer(),
		syncPage{Modified: []plaidTx{{ID: "txn-1", Amount: "15.00", Primary: "GENERAL_MERCHANDISE", Detailed: "GENERAL_MERCHANDISE_BOOKSTORES_AND_NEWSSTANDS"}}, Next: "cursor-2"}.answer(),
	)
	syncNow(t, client, item)
	treats := categorizeManually(t, client, "txn-1", "Treats", "birthday")

	syncNow(t, client, item)

	tx := findTx(t, client, "txn-1")
	if tx.CategoryID == nil || *tx.CategoryID != treats.ID || tx.CategorySource != models.CategorySourceManual {
		t.Errorf("category = %v (%s), want Treats (manual)", tx.CategoryID, tx.CategorySource)
	}
	if tx.Notes == nil || *tx.Notes != "birthday" {
		t.Errorf("notes = %v, want birthday", tx.Notes)
	}
	if !tx.Amount.Equal(numeric.MustParse("15.00")) || tx.PlaidCategoryDetailed != "GENERAL_MERCHANDISE_BOOKSTORES_AND_NEWSSTANDS" {
		t.Errorf("Plaid's fields weren't updated: %s %s", tx.Amount, tx.PlaidCategoryDetailed)
	}
}

func TestPlaidCategoryFollowsModified(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fakeSync(client,
		syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1"}.answer(),
		syncPage{Modified: []plaidTx{{ID: "txn-1", Primary: "FOOD_AND_DRINK", Detailed: "FOOD_AND_DRINK_RESTAURANT"}}, Next: "cursor-2"}.answer(),
	)
	syncNow(t, client, item)

	syncNow(t, client, item)

	restaurant := findCategory(t, client, item.UserGroupID, "FOOD_AND_DRINK_RESTAURANT")
	if tx := findTx(t, client, "txn-1"); tx.CategoryID == nil || *tx.CategoryID != restaurant.ID || tx.CategorySource != models.CategorySourcePlaid {
		t.Errorf("category = %v (%s), want Restaurant (plaid)", tx.CategoryID, tx.CategorySource)
	}
}

func TestPendingToPostedCarriesManualCategoryAcrossPages(t *testing.T) {
	posted := plaidTx{ID: "txn-posted", PendingID: "txn-pending", Amount: "42.10", Primary: "GENERAL_MERCHANDISE", Detailed: "GENERAL_MERCHANDISE_GIFTS_AND_NOVELTIES"}

	orders := map[string][]syncPage{
		"posted on page 1, pending removed on page 2": {
			{Added: []plaidTx{posted}, Next: "cursor-2", HasMore: true},
			{Removed: []string{"txn-pending"}, Next: "cursor-3"},
		},
		"pending removed on page 1, posted on page 2": {
			{Removed: []string{"txn-pending"}, Next: "cursor-2", HasMore: true},
			{Added: []plaidTx{posted}, Next: "cursor-3"},
		},
	}

	for name, pages := range orders {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			item := newSyncItem(t, client)
			fakeSync(client,
				syncPage{Added: []plaidTx{{ID: "txn-pending", Pending: true, Amount: "40.00", Primary: "GENERAL_MERCHANDISE", Detailed: "GENERAL_MERCHANDISE_OTHER_GENERAL_MERCHANDISE"}}, Next: "cursor-1"}.answer(),
				pages[0].answer(),
				pages[1].answer(),
			)
			syncNow(t, client, item)
			gifts := categorizeManually(t, client, "txn-pending", "Gifts", "gift")

			result := syncNow(t, client, item)

			if result.Added != 1 || result.Removed != 1 {
				t.Errorf("result = %+v, want 1 added and 1 removed", result)
			}
			client.AssertDatabaseMissing("transactions", db.Values{"plaid_transaction_id": "txn-pending"})
			tx := findTx(t, client, "txn-posted")
			if tx.CategoryID == nil || *tx.CategoryID != gifts.ID || tx.CategorySource != models.CategorySourceManual {
				t.Errorf("category = %v (%s), want Gifts (manual)", tx.CategoryID, tx.CategorySource)
			}
			if tx.Notes == nil || *tx.Notes != "gift" {
				t.Errorf("notes = %v, want gift", tx.Notes)
			}
			if tx.Pending || tx.PendingTransactionID == nil || *tx.PendingTransactionID != "txn-pending" {
				t.Errorf("posted row = pending %v, pending_transaction_id %v", tx.Pending, tx.PendingTransactionID)
			}
		})
	}
}

func TestPendingToPostedWithoutManualCategoryUsesPlaid(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fakeSync(client,
		syncPage{Added: []plaidTx{{ID: "txn-pending", Pending: true, Primary: "FOOD_AND_DRINK", Detailed: "FOOD_AND_DRINK_COFFEE"}}, Next: "cursor-1"}.answer(),
		syncPage{Added: []plaidTx{{ID: "txn-posted", PendingID: "txn-pending", Primary: "FOOD_AND_DRINK", Detailed: "FOOD_AND_DRINK_RESTAURANT"}}, Removed: []string{"txn-pending"}, Next: "cursor-2"}.answer(),
	)
	syncNow(t, client, item)

	syncNow(t, client, item)

	restaurant := findCategory(t, client, item.UserGroupID, "FOOD_AND_DRINK_RESTAURANT")
	if tx := findTx(t, client, "txn-posted"); tx.CategoryID == nil || *tx.CategoryID != restaurant.ID || tx.CategorySource != models.CategorySourcePlaid || tx.Notes != nil {
		t.Errorf("posted row = %v (%s) notes %v, want Restaurant (plaid) without notes", tx.CategoryID, tx.CategorySource, tx.Notes)
	}
}

func TestPendingToPostedKeepsPostedNotesWhenPendingHadNone(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	posted := plaidTx{ID: "txn-posted", PendingID: "txn-pending", Primary: "FOOD_AND_DRINK", Detailed: "FOOD_AND_DRINK_COFFEE"}
	fakeSync(client,
		syncPage{Added: []plaidTx{{ID: "txn-pending", Pending: true}, posted}, Next: "cursor-1"}.answer(),
		syncPage{Modified: []plaidTx{posted}, Removed: []string{"txn-pending"}, Next: "cursor-2"}.answer(),
	)
	syncNow(t, client, item)
	pending := findTx(t, client, "txn-pending")
	gifts := models.Category{UserGroupID: item.UserGroupID, Name: "Gifts", Kind: models.KindExpense}
	if err := model.Create(client.Context(), &gifts); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(client.Context(), &pending, db.Values{"category_id": gifts.ID, "category_source": models.CategorySourceManual}); err != nil {
		t.Fatal(err)
	}
	postedRow := findTx(t, client, "txn-posted")
	if err := model.Update(client.Context(), &postedRow, db.Values{"notes": "split with Sam"}); err != nil {
		t.Fatal(err)
	}

	syncNow(t, client, item)

	tx := findTx(t, client, "txn-posted")
	if tx.CategoryID == nil || *tx.CategoryID != gifts.ID {
		t.Errorf("category = %v, want Gifts carried from the pending row", tx.CategoryID)
	}
	if tx.Notes == nil || *tx.Notes != "split with Sam" {
		t.Errorf("notes = %v, want the posted row's own notes", tx.Notes)
	}
}

func TestFirstSightCreatesCategoryTree(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fakeSync(client,
		syncPage{Added: []plaidTx{coffee("txn-1"), {ID: "txn-unknown"}}, Next: "cursor-1"}.answer(),
		syncPage{Added: []plaidTx{coffee("txn-2"), {ID: "txn-3", Primary: "FOOD_AND_DRINK", Detailed: "FOOD_AND_DRINK_RESTAURANT"}}, Next: "cursor-2"}.answer(),
	)

	syncNow(t, client, item)

	parent := findCategory(t, client, item.UserGroupID, "FOOD_AND_DRINK")
	child := findCategory(t, client, item.UserGroupID, "FOOD_AND_DRINK_COFFEE")
	if parent.Name != "Food and Drink" || parent.ParentID != nil || parent.Kind != models.KindExpense {
		t.Errorf("parent = %+v", parent)
	}
	if child.Name != "Coffee" || child.ParentID == nil || *child.ParentID != parent.ID || child.Kind != models.KindExpense {
		t.Errorf("child = %+v", child)
	}
	if tx := findTx(t, client, "txn-1"); tx.CategoryID == nil || *tx.CategoryID != child.ID || tx.CategorySource != models.CategorySourcePlaid {
		t.Errorf("txn-1 category = %v (%s), want Coffee (plaid)", tx.CategoryID, tx.CategorySource)
	}
	if tx := findTx(t, client, "txn-unknown"); tx.CategoryID != nil || tx.CategorySource != models.CategorySourcePlaid {
		t.Errorf("a transaction without a Plaid category got %v (%s)", tx.CategoryID, tx.CategorySource)
	}
	client.AssertDatabaseCount("categories", 2)

	// The owner renames Coffee; the next sync still finds it by its Plaid code.
	if err := model.Update(client.Context(), &child, db.Values{"name": "Cafés"}); err != nil {
		t.Fatal(err)
	}
	syncNow(t, client, item)

	client.AssertDatabaseCount("categories", 3)
	if tx := findTx(t, client, "txn-2"); tx.CategoryID == nil || *tx.CategoryID != child.ID {
		t.Errorf("txn-2 category = %v, want the renamed Coffee", tx.CategoryID)
	}
	restaurant := findCategory(t, client, item.UserGroupID, "FOOD_AND_DRINK_RESTAURANT")
	if restaurant.ParentID == nil || *restaurant.ParentID != parent.ID || restaurant.Name != "Restaurant" {
		t.Errorf("restaurant = %+v, want a child of Food and Drink", restaurant)
	}
}

func TestTransferCategoriesGetTransferKind(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fakeSync(client, syncPage{Added: []plaidTx{
		{ID: "txn-1", Primary: "TRANSFER_IN", Detailed: "TRANSFER_IN_ACCOUNT_TRANSFER"},
		{ID: "txn-2", Primary: "TRANSFER_OUT", Detailed: "TRANSFER_OUT_SAVINGS"},
		{ID: "txn-3", Primary: "LOAN_PAYMENTS", Detailed: "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT"},
		{ID: "txn-4", Primary: "LOAN_PAYMENTS", Detailed: "LOAN_PAYMENTS_CAR_PAYMENT"},
		{ID: "txn-5", Primary: "INCOME", Detailed: "INCOME_WAGES"},
	}, Next: "cursor-1"}.answer())

	syncNow(t, client, item)

	kinds := map[string]string{
		"TRANSFER_IN":                       models.KindTransfer,
		"TRANSFER_IN_ACCOUNT_TRANSFER":      models.KindTransfer,
		"TRANSFER_OUT":                      models.KindTransfer,
		"TRANSFER_OUT_SAVINGS":              models.KindTransfer,
		"LOAN_PAYMENTS":                     models.KindExpense,
		"LOAN_PAYMENTS_CREDIT_CARD_PAYMENT": models.KindTransfer,
		"LOAN_PAYMENTS_CAR_PAYMENT":         models.KindExpense,
		"INCOME":                            models.KindIncome,
		"INCOME_WAGES":                      models.KindIncome,
	}
	for code, kind := range kinds {
		if got := findCategory(t, client, item.UserGroupID, code).Kind; got != kind {
			t.Errorf("%s kind = %s, want %s", code, got, kind)
		}
	}
}

func TestSyncWritesOnlyIntoItemsGroup(t *testing.T) {
	client := tests.New(t)
	ownerA, groupA := createOwner(t, client)
	ownerB, groupB := createOwner(t, client)
	itemA := createItem(client, ownerA, groupA)
	itemB := createItem(client, ownerB, groupB)
	// Group B already has a coffee category, an account and a transaction
	// whose Plaid IDs show up in item A's sync.
	client.Create(factories.Account.For("plaid_item", itemB), func(a *models.Account) {
		a.PlaidAccountID = new("acc-of-group-b")
		a.Name = "B's Checking"
	})
	client.Create(factories.Transaction.Recycle(ownerB, groupB), func(tx *models.Transaction) {
		tx.PlaidTransactionID = new("txn-of-group-b")
		tx.Amount = numeric.MustParse("7.00")
	})
	coffeeB := models.Category{UserGroupID: groupB.ID, Name: "Coffee", PlaidDetailed: new("FOOD_AND_DRINK_COFFEE"), Kind: models.KindExpense}
	if err := model.Create(client.Context(), &coffeeB); err != nil {
		t.Fatal(err)
	}
	fakeSync(client, syncPage{
		Added: []plaidTx{
			coffee("txn-a"),
			{ID: "txn-on-b-account", Account: "acc-of-group-b"},
			{ID: "txn-of-group-b", Amount: "999.00"},
		},
		Removed:      []string{"txn-of-group-b"},
		OtherAccount: "acc-of-group-b",
		Next:         "cursor-1",
	}.answer())

	result := syncNow(t, client, itemA)

	if result.Added != 1 || result.Removed != 0 {
		t.Errorf("result = %+v, want only txn-a added", result)
	}
	for _, table := range []string{"accounts", "categories", "transactions"} {
		count, err := db.Table(table).WhereEq("user_group_id", groupA.ID).Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		if count == 0 {
			t.Errorf("sync wrote no %s into group A", table)
		}
		mixed, err := db.Table(table).WhereNe("user_group_id", groupA.ID).WhereNe("user_group_id", groupB.ID).Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		if mixed != 0 {
			t.Errorf("%d %s belong to neither group", mixed, table)
		}
	}
	coffeeA := findCategory(t, client, groupA.ID, "FOOD_AND_DRINK_COFFEE")
	if coffeeA.ID == coffeeB.ID {
		t.Error("group A's transaction uses group B's category")
	}
	if tx := findTx(t, client, "txn-a"); tx.UserGroupID != groupA.ID || *tx.CategoryID != coffeeA.ID {
		t.Errorf("txn-a = %+v", tx)
	}
	client.AssertDatabaseMissing("transactions", db.Values{"plaid_transaction_id": "txn-on-b-account"})
	if tx := findTx(t, client, "txn-of-group-b"); tx.UserGroupID != groupB.ID || !tx.Amount.Equal(numeric.MustParse("7.00")) {
		t.Errorf("group B's transaction was changed: %+v", tx)
	}
	client.AssertDatabaseHas("accounts", db.Values{"plaid_account_id": "acc-of-group-b", "user_group_id": groupB.ID, "plaid_item_id": itemB.ID, "name": "B's Checking"})
	client.AssertDatabaseHas("accounts", db.Values{"plaid_account_id": syncAccountID, "user_group_id": groupA.ID, "plaid_item_id": itemA.ID})
}

func TestTransactionsOfUnknownAccountsAreSkipped(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fakeSync(client, syncPage{Added: []plaidTx{coffee("txn-1"), {ID: "txn-2", Account: "acc-not-listed"}}, Next: "cursor-1"}.answer())

	result := syncNow(t, client, item)

	if result.Added != 1 {
		t.Errorf("added = %d, want 1", result.Added)
	}
	client.AssertDatabaseCount("transactions", 1)
	client.AssertDatabaseMissing("transactions", db.Values{"plaid_transaction_id": "txn-2"})
	if saved := reloadItem(t, client, item); cursorOf(saved) != "cursor-1" {
		t.Errorf("sync_cursor = %s, want cursor-1", cursorOf(saved))
	}
}

func TestAccountsBalancesUpdatedFromSync(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client)
	fakeSync(client,
		syncPage{Balance: "110.25", Next: "cursor-1"}.answer(),
		syncPage{Balance: "95.10", Next: "cursor-2"}.answer(),
	)
	syncNow(t, client, item)
	client.AssertDatabaseHas("accounts", db.Values{"plaid_account_id": syncAccountID, "plaid_item_id": item.ID, "user_group_id": item.UserGroupID, "name": "Plaid Checking"})
	_, err := model.Query[models.Account]().WhereEq("plaid_account_id", syncAccountID).Update(client.Context(), db.Values{"hidden": true})
	if err != nil {
		t.Fatal(err)
	}

	syncNow(t, client, item)

	account, err := model.Query[models.Account]().WhereEq("plaid_account_id", syncAccountID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if account.CurrentBalance == nil || !account.CurrentBalance.Equal(numeric.MustParse("95.10")) {
		t.Errorf("current_balance = %v, want 95.10", account.CurrentBalance)
	}
	if !account.Hidden {
		t.Error("sync unhid the account")
	}
}

func TestLoginRequiredMarksItem(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	item := newSyncItem(t, client)
	fakeSync(client, plaidError("ITEM_ERROR", "ITEM_LOGIN_REQUIRED"))

	client.Attempt(jobs.SyncItem{PlaidItemID: item.ID}).AssertSucceeded()

	saved := reloadItem(t, client, item)
	if saved.Status != models.ItemLoginRequired || saved.LastError == nil || *saved.LastError != "ITEM_LOGIN_REQUIRED" {
		t.Errorf("item status = %s, last_error = %v", saved.Status, saved.LastError)
	}
	queued.AssertNothingPushed()
}

func TestOtherPlaidErrorIsRecordedAndRetried(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	item := newSyncItem(t, client)
	fakeSync(client, plaidError("INSTITUTION_ERROR", "INSTITUTION_DOWN"))

	client.Attempt(jobs.SyncItem{PlaidItemID: item.ID}).AssertFailed()

	saved := reloadItem(t, client, item)
	if saved.Status != models.ItemActive || saved.LastError == nil || *saved.LastError != "INSTITUTION_DOWN" {
		t.Errorf("item status = %s, last_error = %v", saved.Status, saved.LastError)
	}
	if saved.LastError != nil && strings.Contains(*saved.LastError, "invented") {
		t.Errorf("last_error = %q, want the error code only, without the message", *saved.LastError)
	}
}

func TestSyncItemJobOptions(t *testing.T) {
	options := jobs.SyncItem{}.JobOptions()

	if options.Tries != 3 || options.Timeout != 5*time.Minute ||
		len(options.Backoff) != 2 || options.Backoff[0] != 30*time.Second || options.Backoff[1] != 2*time.Minute {
		t.Errorf("options = %+v", options)
	}
}

func TestIncompleteHistoryRedispatchesWithDelay(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	item := newSyncItem(t, client)
	fakeSync(client, syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1", Status: "INITIAL_UPDATE_COMPLETE"}.answer())

	client.Attempt(jobs.SyncItem{PlaidItemID: item.ID}).AssertSucceeded()

	queued.AssertPushedTimes[jobs.SyncItem](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool {
		return job.Job.PlaidItemID == item.ID && job.Delay == 5*time.Minute
	})
	if saved := reloadItem(t, client, item); saved.UpdateStatus != "INITIAL_UPDATE_COMPLETE" {
		t.Errorf("update_status = %s", saved.UpdateStatus)
	}
}

func TestCompleteHistoryDoesNotRedispatch(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	item := newSyncItem(t, client)
	fakeSync(client, syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1"}.answer())

	client.Attempt(jobs.SyncItem{PlaidItemID: item.ID}).AssertSucceeded()

	queued.AssertNothingPushed()
	client.AssertDatabaseCount("transactions", 1)
}

func TestConcurrentSyncIsRejected(t *testing.T) {
	t.Run("while the lock is held", func(t *testing.T) {
		client := tests.New(t)
		queued := queuetest.New(client)
		item := newSyncItem(t, client, func(i *models.PlaidItem) { i.SyncCursor = new("cursor-0") })
		fake := fakeSync(client, syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1"}.answer())
		lock := cache.Lock("banksync:item:"+item.ID.String(), 10*time.Minute)
		if acquired, err := lock.Acquire(client.Context()); err != nil || !acquired {
			t.Fatalf("acquire = %v, %v", acquired, err)
		}

		_, err := banksync.SyncItem(client.Context(), item.ID)

		if !errors.Is(err, banksync.ErrSyncInProgress) {
			t.Fatalf("err = %v, want ErrSyncInProgress", err)
		}
		client.Attempt(jobs.SyncItem{PlaidItemID: item.ID}).AssertReleasedAfter(time.Minute)
		fake.AssertNothingSent()
		queued.AssertNothingPushed()
		if saved := reloadItem(t, client, item); cursorOf(saved) != "cursor-0" || saved.LastError != nil {
			t.Errorf("item = cursor %s, last_error %v; want it untouched", cursorOf(saved), saved.LastError)
		}

		if _, err := lock.Release(client.Context()); err != nil {
			t.Fatal(err)
		}
		syncNow(t, client, item)
		client.AssertDatabaseCount("transactions", 1)
	})

	t.Run("while another sync is talking to Plaid", func(t *testing.T) {
		client := tests.New(t)
		item := newSyncItem(t, client)
		var concurrentErr error
		page := syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1"}.answer()
		fake := fakeSync(client, httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			// A webhook or "Sync now" arrives while the first sync waits on Plaid.
			_, concurrentErr = banksync.SyncItem(client.Context(), item.ID)

			return page
		}))

		syncNow(t, client, item)

		if !errors.Is(concurrentErr, banksync.ErrSyncInProgress) {
			t.Errorf("concurrent sync err = %v, want ErrSyncInProgress", concurrentErr)
		}
		fake.AssertSentCount(1)
		if saved := reloadItem(t, client, item); cursorOf(saved) != "cursor-1" {
			t.Errorf("sync_cursor = %s, want cursor-1", cursorOf(saved))
		}
		if locked, err := cache.Lock("banksync:item:"+item.ID.String(), time.Minute).IsLocked(client.Context()); err != nil || locked {
			t.Errorf("lock still held after the sync (%v)", err)
		}
	})
}

func TestSandboxItemNotSyncedInProductionMode(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "production"}))
	queued := queuetest.New(client)
	item := newSyncItem(t, client) // the factory links items in sandbox
	fake := httpclienttest.New(client).PreventStrayRequests()

	result, err := banksync.SyncItem(client.Context(), item.ID)

	if err != nil || result != (banksync.Result{}) {
		t.Errorf("SyncItem = %+v, %v; want a zero result and no error", result, err)
	}
	client.Attempt(jobs.SyncItem{PlaidItemID: item.ID}).AssertSucceeded()
	fake.AssertNothingSent()
	queued.AssertNothingPushed()
	if saved := reloadItem(t, client, item); saved.LastSyncedAt != nil || saved.Status != models.ItemActive {
		t.Errorf("item = %+v, want it untouched", saved)
	}
}

func TestInactiveItemIsNotSynced(t *testing.T) {
	for _, status := range []string{models.ItemLoginRequired, models.ItemError, models.ItemRemoved} {
		t.Run(status, func(t *testing.T) {
			client := tests.New(t)
			queued := queuetest.New(client)
			item := newSyncItem(t, client, func(i *models.PlaidItem) { i.Status = status })
			fake := httpclienttest.New(client).PreventStrayRequests()

			client.Attempt(jobs.SyncItem{PlaidItemID: item.ID}).AssertSucceeded()

			fake.AssertNothingSent()
			queued.AssertNothingPushed()
		})
	}
}

func TestSyncOfMissingItemIsDeleted(t *testing.T) {
	client := tests.New(t)
	client.Attempt(jobs.SyncItem{PlaidItemID: uuid.NewV7()}).AssertDeleted()
}
