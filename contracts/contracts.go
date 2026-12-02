// Package contracts embeds the canonical API specifications in the server binary.
package contracts

import "embed"

//go:embed rest/*.yaml
var Files embed.FS
