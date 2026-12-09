package categories

import "testing"

func TestDisplayName(t *testing.T) {
	cases := []struct {
		primary, detailed string
		parent, child     string
	}{
		{"FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", "Food and Drink", "Coffee"},
		{"LOAN_PAYMENTS", "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT", "Loan Payments", "Credit Card Payment"},
		{"RENT_AND_UTILITIES", "RENT_AND_UTILITIES_GAS_AND_ELECTRICITY", "Rent and Utilities", "Gas and Electricity"},
		{"TRANSFER_IN", "TRANSFER_IN_ACCOUNT_TRANSFER", "Transfer In", "Account Transfer"},
		{"INCOME", "INCOME_WAGES", "Income", "Wages"},
		{"GENERAL_MERCHANDISE", "GENERAL_MERCHANDISE_OTHER_GENERAL_MERCHANDISE", "General Merchandise", "Other General Merchandise"},
		// "And" stays capitalized as the first word.
		{"FOOD_AND_DRINK", "FOOD_AND_DRINK_AND_MORE", "Food and Drink", "And More"},
		// A detailed code without its primary's prefix keeps all its words.
		{"TRAVEL", "LODGING", "Travel", "Lodging"},
	}

	for _, c := range cases {
		parent, child := DisplayName(c.primary, c.detailed)
		if parent != c.parent || child != c.child {
			t.Errorf("DisplayName(%q, %q) = %q, %q; want %q, %q", c.primary, c.detailed, parent, child, c.parent, c.child)
		}
	}
}

func TestDefaultKind(t *testing.T) {
	cases := []struct {
		primary, detailed string
		kind              string
	}{
		{"TRANSFER_IN", "TRANSFER_IN_ACCOUNT_TRANSFER", "transfer"},
		{"TRANSFER_OUT", "TRANSFER_OUT_SAVINGS", "transfer"},
		{"LOAN_PAYMENTS", "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT", "transfer"},
		{"LOAN_PAYMENTS", "LOAN_PAYMENTS_CAR_PAYMENT", "expense"},
		{"LOAN_PAYMENTS", "LOAN_PAYMENTS_MORTGAGE_PAYMENT", "expense"},
		{"INCOME", "INCOME_WAGES", "income"},
		{"FOOD_AND_DRINK", "FOOD_AND_DRINK_COFFEE", "expense"},
		// Parents: the primary alone.
		{"TRANSFER_IN", "", "transfer"},
		{"INCOME", "", "income"},
		{"LOAN_PAYMENTS", "", "expense"},
	}

	for _, c := range cases {
		if got := DefaultKind(c.primary, c.detailed); got != c.kind {
			t.Errorf("DefaultKind(%q, %q) = %q, want %q", c.primary, c.detailed, got, c.kind)
		}
	}
}
