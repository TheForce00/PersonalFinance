package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_09_141615_create_user_groups_table", Run: createUserGroupsTable},
	{Name: "2026_12_09_141618_create_user_group_members_table", Run: createUserGroupMembersTable},
	{Name: "2026_12_09_142941_create_invitations_table", Run: createInvitationsTable},
	{Name: "2026_12_09_145022_create_plaid_items_table", Run: createPlaidItemsTable},
	{Name: "2026_12_09_145027_create_accounts_table", Run: createAccountsTable},
	{Name: "2026_12_09_145030_create_categories_table", Run: createCategoriesTable},
	{Name: "2026_12_09_145033_create_transactions_table", Run: createTransactionsTable},
	{Name: "2026_12_09_154038_add_warning_to_plaid_items_table", Run: addWarningToPlaidItemsTable},
}
