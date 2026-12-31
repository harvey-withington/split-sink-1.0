// Package recipes holds the recipes that come with the app, and nothing that
// needs rclone or Windows.
package recipes

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
)

//go:embed *.yaml
var files embed.FS

// IDs lists them in the order the user sees.
var IDs = []string{"folder", "s3", "sftp", "webdav", "ftp"}

// Read returns one as it is in its file.
func Read(id string) ([]byte, error) { return files.ReadFile(id + ".yaml") }

// Hash tells one version of a recipe from another.
func Hash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// VariantOptions are the options that say which kind of a service it is, such as
// Cloudflare for S3.
var VariantOptions = []string{"provider", "vendor"}
