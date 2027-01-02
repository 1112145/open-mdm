// Package oauth has the rules by which AI assistants and other apps get permission to work for a
// person. It follows OAuth 2.1 and the authorization part of the Model Context Protocol.
package oauth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The assistants that people can connect without an administrator adding them one by one.
const (
	Claude  = "claude"
	ChatGPT = "chatgpt"
	Gemini  = "gemini"
	// Computer stands for every program on the person's own computer, such as Claude Code. Any
	// program can claim any name there, so they are not told apart.
	Computer = "computer"
)

// Assistants has all of them, in the order in which the pages show them.
var Assistants = []string{Claude, ChatGPT, Gemini, Computer}

const (
	Read  = "mdm.read"
	Write = "mdm.write"
	// Setup is for loading records and connecting other systems.
	Setup = "mdm.setup"
)

const (
	CodeLife   = 10 * time.Minute
	AccessLife = time.Hour
	// RefreshLife is how long a connection lasts without use. It also ends when
	// the person has not signed in for that long, because open-mdm hears only at
	// the sign-in that the provider has closed an account.
	RefreshLife = 30 * 24 * time.Hour
	// Grace is how long a used refresh token still works. An assistant that never received the
	// answer has to try again.
	Grace = 5 * time.Minute
)

// An assistant is known by the address to which the permission is sent, which nobody else can
// receive. Its client ID proves nothing, because anyone can use it.
var callbacks = map[string]*regexp.Regexp{
	Claude:  regexp.MustCompile(`^https://claude\.(ai|com)/api/mcp/auth_callback$`),
	ChatGPT: regexp.MustCompile(`^https://chatgpt\.com/(connector_platform_oauth_redirect|connector/oauth/[A-Za-z0-9_-]+)$`),
	// Google forwards the other addresses under /r/ to projects of its customers.
	Gemini: regexp.MustCompile(`^https://(oauth-redirect(-sandbox|-test)?\.googleusercontent\.com/[ar]/user_bound_[A-Za-z0-9._-]+` +
		`|antigravity\.google/oauth-callback|antigravity\.google\.com/oauth/callback)$`),
	Computer: regexp.MustCompile(`^http://(localhost|127\.0\.0\.1|\[::1\])(:[0-9]{1,5})?(/[A-Za-z0-9._~/-]*)?$`),
}

// Assistant returns whose address this is, or an empty string.
func Assistant(redirect string) string {
	for _, a := range Assistants {
		if callbacks[a].MatchString(redirect) {
			return a
		}
	}
	return ""
}

// ValidClient reports whether an assistant may use this client ID. It is either the one that it
// got by registering, or the address of a document about the assistant. That document would only
// repeat what is known from the callback address, so it is never fetched.
func ValidClient(assistant, client string) bool {
	if client == assistant {
		return true
	}
	u, err := url.Parse(client)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Path != "" && u.Path != "/" &&
		u.Fragment == "" && len(client) <= 500
}

// ValidRedirect reports whether an administrator may add an app with this callback address.
func ValidRedirect(redirect string) bool {
	if callbacks[Computer].MatchString(redirect) {
		return true
	}
	u, err := url.Parse(redirect)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && !strings.Contains(redirect, "#") && len(redirect) <= 500
}

// Rotates reports whether an assistant gets a new refresh token each time. That reveals a stolen
// one. Gemini keeps the first one, and would lose the connection after an hour. Apps with a secret
// do not need it.
func Rotates(assistant string) bool { return assistant != "" && assistant != Gemini }

var challenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func ValidChallenge(c string) bool { return challenge.MatchString(c) }

// Proves reports whether the verifier belongs to the challenge, by the S256 method of RFC 7636.
func Proves(verifier, challenge string) bool {
	h := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(h[:])), []byte(challenge)) == 1
}

// Asks reports whether a request is for this permission too. One without a scope asks for
// everything.
func Asks(scope, permission string) bool {
	all := strings.Fields(scope)
	ours := func(s string) bool { return s == Read || s == Write || s == Setup }
	return slices.Contains(all, permission) || !slices.ContainsFunc(all, ours)
}

func Scope(write, setup bool) string {
	s := Read
	if write {
		s += " " + Write
	}
	if setup {
		s += " " + Setup
	}
	return s
}

// Same compares two addresses of a site. Some assistants add a slash at the end.
func Same(a, b string) bool {
	return strings.TrimRight(strings.ToLower(a), "/") == strings.TrimRight(strings.ToLower(b), "/")
}

// Answer adds parameters to a callback address.
func Answer(redirect string, values url.Values) string {
	u, err := url.Parse(redirect)
	if err != nil {
		return ""
	}
	q := u.Query()
	for k, v := range values {
		q[k] = v
	}
	u.RawQuery = q.Encode()
	return u.String()
}
