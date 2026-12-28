package secretplaces

// SetClaimTag installs the hook every branch reports its row to.
func SetClaimTag(f func(row string)) { claimTag = f }
