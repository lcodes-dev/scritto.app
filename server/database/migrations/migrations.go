package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "2026_12_07_000000_create_licences_table", Run: createLicencesTable},
	{Name: "2026_12_07_000001_create_feature_requests_table", Run: createFeatureRequestsTable},
	{Name: "2026_12_07_000002_create_trials_table", Run: createTrialsTable},
	{Name: "2026_12_28_000000_create_purchases_table", Run: createPurchasesTable},
	{Name: "2026_12_28_000001_add_computer_to_activated_computers", Run: addComputerToActivatedComputers},
	{Name: "2026_12_28_000002_add_shipped_in_to_feature_requests", Run: addShippedInToFeatureRequests},
}
