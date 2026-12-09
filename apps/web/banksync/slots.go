// Package banksync links Plaid items to user groups and keeps their
// accounts in step with Plaid.
package banksync

import (
	"context"

	"go.laravel.com/model"

	"app/models"
	"app/plaid"
)

// TrialLimit is how many production items Plaid's Trial plan allows. The
// count never goes down: removing an item doesn't give its slot back.
const TrialLimit = 10

// SlotsUsed counts the production items ever linked, in every user group and
// with every status, since the Trial cap is per Plaid account.
func SlotsUsed(ctx context.Context) (int, error) {
	count, err := model.Query[models.PlaidItem]().WhereEq("environment", plaid.Production).Count(ctx)

	return int(count), err
}
