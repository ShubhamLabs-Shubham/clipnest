package search

// SearchManager coordinates search configurations for the application.
// For V1, the search operations are handled directly at the SQLite repository layer for performance,
// but this package remains available for future fuzzy search or OCR indexing extensions.
type SearchManager struct{}

// NewSearchManager creates a new SearchManager instance.
func NewSearchManager() *SearchManager {
	return &SearchManager{}
}
