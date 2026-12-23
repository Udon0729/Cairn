// Package docs embeds the same migration guide that users read in the repository.
package docs

import _ "embed"

//go:embed migration.md
var MigrationGuide string
