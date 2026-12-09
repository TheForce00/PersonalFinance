// Package transactions lists the current group's transactions.
package transactions

import (
	"uuid"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

const perPage = 25

// transaction is one row of the list. Amount keeps Plaid's sign (positive is
// money out) and is a string with two decimals, since the database may drop
// trailing zeros (12.50 comes back as 12.5).
type transaction struct {
	ID              uuid.UUID `json:"id"`
	Date            string    `json:"date"`
	Description     string    `json:"description"`
	AccountName     string    `json:"account_name"`
	AccountMask     string    `json:"account_mask"`
	CategoryName    *string   `json:"category_name"`
	Amount          string    `json:"amount"`
	Pending         bool      `json:"pending"`
	ISOCurrencyCode string    `json:"iso_currency_code"`
}

// Index lists the group's transactions, newest first. Hidden accounts are
// left out, and so are accounts of items linked in the other Plaid
// environment (sandbox items stay out of sight in production mode). Manual
// accounts have no item and are always listed.
func Index(r *web.Request) *web.Response {
	groupID, err := models.CurrentGroupID(r)
	if err != nil {
		return web.Fail(err)
	}
	env := services.From(r).Plaid.Env()

	page, err := model.Query[models.Transaction]().
		WhereEq("user_group_id", groupID).
		WhereHas("account", func(q *model.Builder[models.Account]) *model.Builder[models.Account] {
			return q.WhereEq("hidden", false).WhereDoesntHaveRelation("plaid_item", "environment", "!=", env)
		}).
		With("account", "category").
		OrderByDesc("date").
		OrderByDesc("created_at").
		OrderByDesc("id").
		Paginate(r, r.Page(perPage))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Transactions/Index", inertia.Props{
		"transactions": page.Map(row),
	})
}

func row(tx models.Transaction) transaction {
	description := tx.Name
	if tx.MerchantName != nil && *tx.MerchantName != "" {
		description = *tx.MerchantName
	}

	var category *string
	if tx.Category != nil {
		category = &tx.Category.Name
	}

	return transaction{
		ID:              tx.ID,
		Date:            tx.Date.String(),
		Description:     description,
		AccountName:     tx.Account.Name,
		AccountMask:     tx.Account.Mask,
		CategoryName:    category,
		Amount:          tx.Amount.Round(2).String(),
		Pending:         tx.Pending,
		ISOCurrencyCode: tx.ISOCurrencyCode,
	}
}
