// Package shared contains the processing catalog used by the API and editor.
package shared

import _ "embed"

//go:embed imagor-filters.json
var FilterCatalog []byte
