// Package categories manages a user group's category tree.
package categories

import (
	"context"
	"strings"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// EnsurePlaidCategory returns the group's category for Plaid's detailed
// category, creating it on first sight under a parent for the primary
// category. Categories are found by plaid_detailed, so a category the owner
// renamed or moved keeps receiving its Plaid category.
//
// The parent stores the primary code (such as "FOOD_AND_DRINK") in
// plaid_detailed. Plaid's detailed codes always extend their primary code
// with a suffix, so the two never collide in the (user_group_id,
// plaid_detailed) unique index, and the parent is found again after a rename.
func EnsurePlaidCategory(ctx context.Context, userGroupID uuid.UUID, primary, detailed string) (uuid.UUID, error) {
	child, err := model.Query[models.Category]().
		WhereEq("user_group_id", userGroupID).
		WhereEq("plaid_detailed", detailed).
		First(ctx)
	if err == nil {
		return child.ID, nil
	}
	if !db.IsNotFound(err) {
		return uuid.UUID{}, err
	}

	parentName, childName := DisplayName(primary, detailed)
	parent, _, err := model.FirstOrCreate[models.Category](ctx,
		db.Values{"user_group_id": userGroupID, "plaid_detailed": primary},
		db.Values{"name": parentName, "kind": DefaultKind(primary, "")},
	)
	if err != nil {
		return uuid.UUID{}, err
	}

	child, _, err = model.FirstOrCreate[models.Category](ctx,
		db.Values{"user_group_id": userGroupID, "plaid_detailed": detailed},
		db.Values{"name": childName, "kind": DefaultKind(primary, detailed), "parent_id": parent.ID},
	)

	return child.ID, err
}

// DefaultKind is the kind a new category for a Plaid category gets. Card
// payments and transfers between accounts are transfers, so they never count
// as spending twice; other loan payments (mortgage, car) are expenses. Pass
// an empty detailed for the primary category's own node.
func DefaultKind(primary, detailed string) string {
	switch {
	case detailed == "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT", primary == "TRANSFER_IN", primary == "TRANSFER_OUT":
		return models.KindTransfer
	case primary == "INCOME":
		return models.KindIncome
	default:
		return models.KindExpense
	}
}

// DisplayName turns Plaid's codes into readable names: "FOOD_AND_DRINK" and
// "FOOD_AND_DRINK_COFFEE" become "Food and Drink" and "Coffee".
func DisplayName(primary, detailed string) (parent, child string) {
	return words(primary), words(strings.TrimPrefix(detailed, primary+"_"))
}

func words(code string) string {
	parts := strings.Split(strings.ToLower(code), "_")
	for i, word := range parts {
		if word == "and" && i > 0 {
			continue
		}
		if word != "" {
			parts[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}

	return strings.Join(parts, " ")
}
