// Package uuidv7 generates RFC 9562 UUID version 7 identifiers (time-ordered).
// See doc/framework-design-detail.md §9.
package uuidv7

import guuid "github.com/gofrs/uuid/v5"

// New returns a new UUID v7 suitable for public / cross-system identifiers.
func New() (guuid.UUID, error) {
	return guuid.NewV7()
}
