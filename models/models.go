// Package models embeds the domain definitions shipped with open-mdm.
package models

import "embed"

//go:embed *.json
var FS embed.FS
