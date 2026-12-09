package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_09_141615_create_user_groups_table", Run: createUserGroupsTable},
	{Name: "2026_12_09_141618_create_user_group_members_table", Run: createUserGroupMembersTable},
	{Name: "2026_12_09_142941_create_invitations_table", Run: createInvitationsTable},
}
