package factories

import (
	"time"

	"go.laravel.com/factory"

	"app/models"
)

// Transaction makes a posted, uncategorized Plaid purchase. Its user group
// always comes from its account, so a transaction never crosses tenants.
var Transaction = factory.New(func(fake *factory.Faker) models.Transaction {
	return models.Transaction{
		Source:                  models.SourcePlaid,
		PlaidTransactionID:      new(fake.Unique().Alphanumeric(37)),
		Amount:                  fake.Decimal(1, 250, 2),
		ISOCurrencyCode:         "USD",
		Date:                    fake.PastDate(90 * 24 * time.Hour),
		Name:                    fake.Company(),
		PlaidCategoryPrimary:    "GENERAL_MERCHANDISE",
		PlaidCategoryDetailed:   "GENERAL_MERCHANDISE_OTHER_GENERAL_MERCHANDISE",
		PlaidCategoryConfidence: "HIGH",
	}
}).For("account", Account).AfterMaking(func(tx *models.Transaction) {
	if tx.Account != nil {
		tx.UserGroupID = tx.Account.UserGroupID
	}
})
