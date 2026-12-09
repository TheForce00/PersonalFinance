package banksync

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/categories"
	"app/models"
	"app/plaid"
)

// chunkSize keeps each query's bound values well under SQLite's limit:
// Upsert and WhereIn bind every value in one statement.
const chunkSize = 500

// change is the last thing a sync's pages say about one transaction: its
// latest version, or that it was removed. Added records whether it first
// appeared in "added", for the Result's counts.
type change struct {
	tx      plaid.Transaction
	removed bool
	added   bool
}

// batch is one sync's pages, folded per account and per transaction in page
// order, so a later page wins over an earlier one.
type batch struct {
	accounts []plaid.Account
	ids      []string // transaction IDs in the order first seen
	changes  map[string]change
}

func fold(pages []plaid.SyncPage) batch {
	b := batch{changes: map[string]change{}}
	accountAt := map[string]int{}
	set := func(id string, c change) {
		previous, seen := b.changes[id]
		if !seen {
			b.ids = append(b.ids, id)
		}
		c.added = c.added || previous.added
		b.changes[id] = c
	}

	for _, page := range pages {
		for _, account := range page.Accounts {
			if i, ok := accountAt[account.AccountID]; ok {
				b.accounts[i] = account
			} else {
				accountAt[account.AccountID] = len(b.accounts)
				b.accounts = append(b.accounts, account)
			}
		}
		for _, tx := range page.Added {
			set(tx.TransactionID, change{tx: tx, added: true})
		}
		for _, tx := range page.Modified {
			set(tx.TransactionID, change{tx: tx})
		}
		for _, removed := range page.Removed {
			set(removed.TransactionID, change{removed: true})
		}
	}

	return b
}

// apply writes a sync's pages in one transaction: accounts and balances,
// then transactions, then the item's cursor. Every row is written into the
// item's group, and a Plaid ID that already belongs to another item or group
// is skipped rather than moved.
func apply(ctx context.Context, item *models.PlaidItem, pages []plaid.SyncPage) (Result, error) {
	last := pages[len(pages)-1]
	result := Result{UpdateStatus: last.UpdateStatus, Complete: last.UpdateStatus == HistoricalUpdateComplete}
	b := fold(pages)

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := SaveAccounts(ctx, item, b.accounts); err != nil {
			return err
		}

		w, err := newWriter(ctx, item, b)
		if err != nil {
			return err
		}
		if result.Added, result.Modified, err = w.upsert(ctx, b); err != nil {
			return err
		}
		if result.Removed, err = w.delete(ctx, b); err != nil {
			return err
		}

		values := db.Values{"update_status": last.UpdateStatus, "last_synced_at": date.Now(ctx), "last_error": nil}
		if last.NextCursor != "" {
			values["sync_cursor"] = last.NextCursor
		}

		return model.Update(ctx, item, values)
	})
	if err != nil {
		return Result{}, err
	}

	return result, nil
}

// writer writes one batch's transactions for an item.
type writer struct {
	item *models.PlaidItem
	// accounts maps the item's Plaid account IDs to their rows' IDs.
	accounts   map[string]uuid.UUID
	accountIDs []uuid.UUID
	// taken holds the Plaid IDs whose rows belong to another item or group.
	taken map[string]bool
	// existing holds the item's rows that the batch touches, by Plaid ID.
	existing map[string]models.Transaction
	// carried holds the removed pending rows the user categorized, by Plaid
	// ID, for the posted rows that replace them.
	carried map[string]models.Transaction
	// categoryIDs caches category IDs by Plaid detailed category.
	categoryIDs map[string]uuid.UUID
}

func newWriter(ctx context.Context, item *models.PlaidItem, b batch) (*writer, error) {
	w := &writer{
		item:        item,
		accounts:    map[string]uuid.UUID{},
		taken:       map[string]bool{},
		existing:    map[string]models.Transaction{},
		carried:     map[string]models.Transaction{},
		categoryIDs: map[string]uuid.UUID{},
	}

	accounts, err := model.Query[models.Account]().
		WhereEq("user_group_id", item.UserGroupID).
		WhereEq("plaid_item_id", item.ID).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		w.accountIDs = append(w.accountIDs, account.ID)
		if account.PlaidAccountID != nil {
			w.accounts[*account.PlaidAccountID] = account.ID
		}
	}

	for ids := range slices.Chunk(b.ids, chunkSize) {
		rows, err := model.Query[models.Transaction]().WhereIn("plaid_transaction_id", ids).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			id := *row.PlaidTransactionID
			if row.UserGroupID != item.UserGroupID || !slices.Contains(w.accountIDs, row.AccountID) {
				slog.WarnContext(ctx, "skipping a Plaid transaction that belongs to another item", "plaid_item_id", item.ID, "plaid_transaction_id", id)
				w.taken[id] = true

				continue
			}
			w.existing[id] = row
			if b.changes[id].removed && row.Pending && row.CategorySource == models.CategorySourceManual {
				w.carried[id] = row
			}
		}
	}

	return w, nil
}

// upsert writes the batch's added and modified transactions, returning how
// many of each it wrote.
func (w *writer) upsert(ctx context.Context, b batch) (added, modified int, err error) {
	var rows []models.Transaction
	for _, id := range b.ids {
		c := b.changes[id]
		if c.removed || w.taken[id] {
			continue
		}
		row, ok, err := w.row(ctx, c.tx)
		if err != nil {
			return 0, 0, err
		}
		if !ok {
			continue
		}
		rows = append(rows, row)
		if c.added {
			added++
		} else {
			modified++
		}
	}

	for chunk := range slices.Chunk(rows, chunkSize) {
		_, err := model.Upsert(ctx, chunk, []string{"plaid_transaction_id"},
			"pending_transaction_id", "pending", "amount", "iso_currency_code", "date", "authorized_date",
			"name", "merchant_name", "plaid_category_primary", "plaid_category_detailed", "plaid_category_confidence",
			"category_id", "category_source", "notes", "raw")
		if err != nil {
			return 0, 0, err
		}
	}

	return added, modified, nil
}

// row builds the row for a Plaid transaction, or reports false when its
// account isn't one of the item's.
func (w *writer) row(ctx context.Context, tx plaid.Transaction) (models.Transaction, bool, error) {
	accountID, ok := w.accounts[tx.AccountID]
	if !ok {
		slog.WarnContext(ctx, "skipping a Plaid transaction of an unknown account", "plaid_item_id", w.item.ID, "plaid_transaction_id", tx.TransactionID, "plaid_account_id", tx.AccountID)

		return models.Transaction{}, false, nil
	}

	day, err := date.Parse(tx.Date)
	if err != nil {
		return models.Transaction{}, false, fmt.Errorf("banksync: transaction %s: %w", tx.TransactionID, err)
	}
	row := models.Transaction{
		UserGroupID:             w.item.UserGroupID,
		AccountID:               accountID,
		Source:                  models.SourcePlaid,
		PlaidTransactionID:      new(tx.TransactionID),
		PendingTransactionID:    optional(tx.PendingTransactionID),
		Pending:                 tx.Pending,
		Amount:                  tx.Amount,
		ISOCurrencyCode:         tx.ISOCurrencyCode,
		Date:                    day,
		Name:                    tx.Name,
		MerchantName:            optional(tx.MerchantName),
		PlaidCategoryPrimary:    tx.Category.Primary,
		PlaidCategoryDetailed:   tx.Category.Detailed,
		PlaidCategoryConfidence: tx.Category.ConfidenceLevel,
		Raw:                     new(db.NewJSON(tx.Raw)),
	}
	if tx.AuthorizedDate != "" {
		authorized, err := date.Parse(tx.AuthorizedDate)
		if err != nil {
			return models.Transaction{}, false, fmt.Errorf("banksync: transaction %s: %w", tx.TransactionID, err)
		}
		row.AuthorizedDate = &authorized
	}

	if err := w.categorize(ctx, &row, tx); err != nil {
		return models.Transaction{}, false, err
	}

	return row, true, nil
}

// categorize sets the row's category. A category the user chose is never
// replaced: not when Plaid modifies the row, and not when Plaid replaces a
// pending row with its posted one. Otherwise the row gets Plaid's category,
// or none when Plaid sent none. Notes always stay: a posted row takes the
// pending row's notes only when the pending row had some.
func (w *writer) categorize(ctx context.Context, row *models.Transaction, tx plaid.Transaction) error {
	existing, exists := w.existing[tx.TransactionID]
	if exists {
		row.Notes = existing.Notes
	}

	if exists && existing.CategorySource == models.CategorySourceManual {
		row.CategoryID, row.CategorySource = existing.CategoryID, existing.CategorySource

		return nil
	}
	if pending, ok := w.carried[tx.PendingTransactionID]; ok {
		row.CategoryID, row.CategorySource = pending.CategoryID, models.CategorySourceManual
		if pending.Notes != nil {
			row.Notes = pending.Notes
		}

		return nil
	}

	row.CategorySource = models.CategorySourcePlaid
	if tx.Category.Primary == "" || tx.Category.Detailed == "" {
		return nil
	}
	id, ok := w.categoryIDs[tx.Category.Detailed]
	if !ok {
		var err error
		id, err = categories.EnsurePlaidCategory(ctx, w.item.UserGroupID, tx.Category.Primary, tx.Category.Detailed)
		if err != nil {
			return err
		}
		w.categoryIDs[tx.Category.Detailed] = id
	}
	row.CategoryID = &id

	return nil
}

// delete removes the batch's removed transactions among the item's rows.
func (w *writer) delete(ctx context.Context, b batch) (int, error) {
	var ids []string
	for _, id := range b.ids {
		if _, ok := w.existing[id]; ok && b.changes[id].removed {
			ids = append(ids, id)
		}
	}

	var removed int64
	for chunk := range slices.Chunk(ids, chunkSize) {
		count, err := model.Query[models.Transaction]().
			WhereEq("user_group_id", w.item.UserGroupID).
			WhereIn("account_id", w.accountIDs).
			WhereIn("plaid_transaction_id", chunk).
			Delete(ctx)
		if err != nil {
			return 0, err
		}
		removed += count
	}

	return int(removed), nil
}

func optional(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}
