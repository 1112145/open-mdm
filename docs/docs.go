// Package docs holds the part of the guide that the server itself gives out.
package docs

import _ "embed"

// Integration explains to programmers how other systems send and read records.
//
//go:embed integration.md
var Integration string
