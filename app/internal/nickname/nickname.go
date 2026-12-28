// Package nickname says what an account may be called. Project files name
// accounts by nickname, never by address, and each PC links it to a login.
package nickname

import "regexp"

var pattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// Valid reports whether name is lowercase letters, numbers and hyphens. That
// rules out an email address.
func Valid(name string) bool { return pattern.MatchString(name) }
