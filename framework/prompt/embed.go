package prompt

import "embed"

// Templates stores all prompt template assets bundled at build time.
//
//go:embed templates/**/*.tmpl
var Templates embed.FS
