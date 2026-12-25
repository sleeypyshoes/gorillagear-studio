package suite

// ownFile is always true on Windows, where the shared folder is inside the
// person's own profile and its files have no owner bits to read.
func ownFile(string) bool { return true }
