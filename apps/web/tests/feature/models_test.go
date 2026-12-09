package feature_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAccessTokenIsEncryptedAtRest(t *testing.T) {
	client := tests.New(t)
	item := client.Create(factories.PlaidItem, func(item *models.PlaidItem) {
		item.AccessToken = crypt.NewEncrypted("access-sandbox-123")
	})

	stored, err := db.Table("plaid_items").WhereEq("id", item.ID).Value[string](client.Context(), "access_token")
	if err != nil {
		t.Fatal(err)
	}
	if stored == "" || strings.Contains(stored, "access-sandbox-123") {
		t.Fatal("the access_token column holds the plain token")
	}

	found, err := model.Find[models.PlaidItem](client.Context(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if found.AccessToken.Value != "access-sandbox-123" {
		t.Fatal("the access token doesn't decrypt to the stored value")
	}
}

func TestAccessTokenNotSerialized(t *testing.T) {
	client := tests.New(t)
	item := client.Create(factories.PlaidItem, func(item *models.PlaidItem) {
		item.AccessToken = crypt.NewEncrypted("access-sandbox-123")
	})

	data, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "access-sandbox") || strings.Contains(string(data), "access_token") {
		t.Fatal("the plaid item's JSON includes its access token")
	}
}

func TestTransactionAmountRoundTrip(t *testing.T) {
	client := tests.New(t)

	for _, amount := range []string{"1234.56", "-0.10", "999999999999.99"} {
		created := client.Create(factories.Transaction, func(tx *models.Transaction) {
			tx.Amount = numeric.MustParse(amount)
		})

		found, err := model.Find[models.Transaction](client.Context(), created.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !found.Amount.Equal(numeric.MustParse(amount)) {
			t.Errorf("amount %s read back as %s", amount, found.Amount)
		}
	}
}

func TestTransactionDatesAndRawRoundTrip(t *testing.T) {
	client := tests.New(t)
	authorized := mustDate(t, "2026-11-28")
	created := client.Create(factories.Transaction, func(tx *models.Transaction) {
		tx.Date = mustDate(t, "2026-11-30")
		tx.AuthorizedDate = &authorized
		tx.Raw = new(db.NewJSON(jsontext.Value(`{"transaction_id":"txn-invented-1","amount":12.5}`)))
	})

	found, err := model.Find[models.Transaction](client.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if found.Date.String() != "2026-11-30" {
		t.Errorf("date = %s, want 2026-11-30", found.Date)
	}
	if found.AuthorizedDate == nil || found.AuthorizedDate.String() != "2026-11-28" {
		t.Errorf("authorized_date = %v, want 2026-11-28", found.AuthorizedDate)
	}
	if found.Raw == nil || !strings.Contains(string(found.Raw.V), `"txn-invented-1"`) {
		t.Errorf("raw = %v, want the stored payload", found.Raw)
	}
}

func mustDate(t *testing.T, s string) date.Date {
	t.Helper()

	d, err := date.Parse(s)
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func TestUniquePlaidIDs(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	tx := client.Create(factories.Transaction)

	_, err := factories.Transaction.Recycle(tx.Account).Create(ctx, func(dup *models.Transaction) {
		dup.PlaidTransactionID = tx.PlaidTransactionID
	})
	if err == nil {
		t.Error("a second transaction with the same plaid_transaction_id was saved")
	}

	_, err = factories.Account.Create(ctx, func(dup *models.Account) {
		dup.PlaidAccountID = tx.Account.PlaidAccountID
	})
	if err == nil {
		t.Error("a second account with the same plaid_account_id was saved")
	}

	item, err := model.Find[models.PlaidItem](ctx, *tx.Account.PlaidItemID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = factories.PlaidItem.Create(ctx, func(dup *models.PlaidItem) {
		dup.ItemID = item.ItemID
	})
	if err == nil {
		t.Error("a second plaid item with the same item_id was saved")
	}

	// Manual transactions have no Plaid ID: NULLs never collide.
	client.CreateMany(2, factories.Transaction.Recycle(tx.Account), func(manual *models.Transaction) {
		manual.Source = models.SourceManual
		manual.PlaidTransactionID = nil
	})
	client.AssertDatabaseCount("transactions", 3)
}

func TestCategoryPlaidDetailedIsUniquePerGroup(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	_, first := createOwner(t, client)
	_, second := createOwner(t, client)

	category := func(group models.UserGroup, detailed *string) error {
		return model.Create(ctx, &models.Category{
			UserGroupID:   group.ID,
			Name:          "Coffee",
			PlaidDetailed: detailed,
			Kind:          models.KindExpense,
		})
	}

	coffee := "FOOD_AND_DRINK_COFFEE"
	if err := category(first, &coffee); err != nil {
		t.Fatal(err)
	}
	if err := category(second, &coffee); err != nil {
		t.Fatalf("another group can't map the same Plaid category: %v", err)
	}
	if err := category(first, &coffee); err == nil {
		t.Error("a group mapped the same Plaid category to two categories")
	}

	// User-made categories have no Plaid category: NULLs never collide.
	for range 2 {
		if err := category(first, nil); err != nil {
			t.Fatal(err)
		}
	}
	client.AssertDatabaseCount("categories", 4)
}

func TestFactoriesKeepOneTenant(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	tx := client.Create(factories.Transaction)
	item, err := model.Find[models.PlaidItem](ctx, *tx.Account.PlaidItemID)
	if err != nil {
		t.Fatal(err)
	}
	if tx.UserGroupID != tx.Account.UserGroupID || tx.Account.UserGroupID != item.UserGroupID {
		t.Fatalf("groups differ: transaction %s, account %s, item %s", tx.UserGroupID, tx.Account.UserGroupID, item.UserGroupID)
	}
	if tx.Account.UserID != item.UserID {
		t.Fatalf("account user %s, item user %s", tx.Account.UserID, item.UserID)
	}
	client.AssertDatabaseHas("user_group_members", map[string]any{
		"user_group_id": item.UserGroupID,
		"user_id":       item.UserID,
	})

	owner, group := createOwner(t, client)
	tx = client.Create(factories.Transaction.Recycle(owner, group))
	if tx.UserGroupID != group.ID || tx.Account.UserGroupID != group.ID || tx.Account.UserID != owner.ID {
		t.Fatal("Recycle(owner, group) didn't put the transaction and its account in the owner's group")
	}

	// A user of one group can't own an item in another.
	if _, err := factories.PlaidItem.Recycle(owner).Create(ctx); err == nil {
		t.Fatal("the factory gave a new group an item owned by a user of another group")
	}
}

func TestDeleteRules(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	tx := client.Create(factories.Transaction)

	category := models.Category{UserGroupID: tx.UserGroupID, Name: "Groceries", Kind: models.KindExpense}
	if err := model.Create(ctx, &category); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &tx, db.Values{"category_id": category.ID, "category_source": models.CategorySourceManual}); err != nil {
		t.Fatal(err)
	}

	// Deleting a category leaves its transactions uncategorized.
	if err := model.Delete(ctx, &category); err != nil {
		t.Fatal(err)
	}
	found, err := model.Find[models.Transaction](ctx, tx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if found.CategoryID != nil {
		t.Errorf("category_id = %s after deleting the category, want NULL", found.CategoryID)
	}

	// Financial rows are never deleted as a side effect.
	account := *tx.Account
	if err := model.Delete(ctx, &account); err == nil {
		t.Error("deleting an account with transactions was allowed")
	}
	group := models.UserGroup{ID: tx.UserGroupID}
	if err := model.Delete(ctx, &group); err == nil {
		t.Error("deleting a user group with finance data was allowed")
	}
}
