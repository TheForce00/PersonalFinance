package factories

import (
	"fmt"

	"go.laravel.com/factory"

	"app/models"
)

// Account makes a Plaid checking account. Its user group and user always
// come from its item, so an account never crosses tenants.
var Account = factory.New(func(fake *factory.Faker) models.Account {
	balance := fake.Decimal(0, 5000, 2)

	return models.Account{
		Source:           models.SourcePlaid,
		PlaidAccountID:   new(fake.Unique().Alphanumeric(37)),
		Name:             "Plaid Checking",
		OfficialName:     fake.Company() + " Everyday Checking",
		Mask:             fmt.Sprintf("%04d", fake.Number(0, 9999)),
		Type:             "depository",
		Subtype:          "checking",
		CurrentBalance:   &balance,
		AvailableBalance: &balance,
		ISOCurrencyCode:  "USD",
	}
}).For("plaid_item", PlaidItem).AfterMaking(func(account *models.Account) {
	if account.PlaidItem != nil {
		account.UserGroupID = account.PlaidItem.UserGroupID
		account.UserID = account.PlaidItem.UserID
	}
})
