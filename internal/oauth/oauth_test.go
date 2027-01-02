package oauth

import (
	"net/url"
	"testing"
)

func TestAssistantIsKnownByItsCallback(t *testing.T) {
	for redirect, want := range map[string]string{
		"https://claude.ai/api/mcp/auth_callback":                                             Claude,
		"https://claude.com/api/mcp/auth_callback":                                            Claude,
		"https://chatgpt.com/connector_platform_oauth_redirect":                               ChatGPT,
		"https://chatgpt.com/connector/oauth/g_7aB-2":                                         ChatGPT,
		"https://oauth-redirect.googleusercontent.com/r/user_bound_custom-mcp-0a1b2c":         Gemini,
		"https://oauth-redirect-sandbox.googleusercontent.com/a/user_bound_custom-mcp-0a1b2c": Gemini,
		"https://antigravity.google/oauth-callback":                                           Gemini,
		"https://antigravity.google.com/oauth/callback":                                       Gemini,
		"http://localhost:51234/callback":                                                     Computer,
		"http://127.0.0.1:7777/oauth/callback":                                                Computer,
		"http://[::1]:7777/callback":                                                          Computer,
		"http://localhost/callback":                                                           Computer,

		// Any customer of Google can receive what is sent to these.
		"https://oauth-redirect.googleusercontent.com/r/some-project":      "",
		"https://oauth-redirect.googleusercontent.com/r/user_bound_":       "",
		"https://oauth-redirect.googleusercontent.com/r/user_bound_a/../b": "",
		"http://claude.ai/api/mcp/auth_callback":                           "",
		"https://claude.ai.example.com/api/mcp/auth_callback":              "",
		"https://claude.ai@example.com/api/mcp/auth_callback":              "",
		"https://claude.ai/api/mcp/auth_callback/../../share":              "",
		"https://claude.ai/api/mcp/auth_callback?next=https://example.com": "",
		"https://claude.ai/api/mcp/auth_callback\n":                        "",
		"https://chatgpt.com/connector/oauth/a/b":                          "",
		"https://localhost/callback":                                       "",
		"http://localhost.example.com/callback":                            "",
		"http://localhost:80@example.com/callback":                         "",
		"http://localhost:51234/callback#x":                                "",
		"cursor://anysphere.cursor-retrieval/oauth/callback":               "",
		"": "",
	} {
		if got := Assistant(redirect); got != want {
			t.Errorf("%q belongs to %q, want %q", redirect, got, want)
		}
	}
}

func TestClientIDs(t *testing.T) {
	for client, want := range map[string]bool{
		Claude: true,
		"https://claude.ai/oauth/claude-code-client-metadata": true,
		ChatGPT:                        false,
		"":                             false,
		"app-1":                        false,
		"https://example.com":          false,
		"https://example.com/":         false,
		"http://example.com/client":    false,
		"https://a:b@example.com/c":    false,
		"https://example.com/client#a": false,
		"javascript:alert(1)":          false,
	} {
		if got := ValidClient(Claude, client); got != want {
			t.Errorf("client ID %q: %v, want %v", client, got, want)
		}
	}
}

func TestRedirectsOfApps(t *testing.T) {
	for redirect, want := range map[string]bool{
		"https://vertexaisearch.cloud.google.com/oauth-redirect": true,
		"https://example.com/callback?tenant=1":                  true,
		"http://localhost:8080/callback":                         true,
		"http://example.com/callback":                            false,
		"https://example.com/callback#":                          false,
		"https://a:b@example.com/callback":                       false,
		"https:///callback":                                      false,
		"javascript:alert(1)":                                    false,
		"/callback":                                              false,
		"":                                                       false,
	} {
		if got := ValidRedirect(redirect); got != want {
			t.Errorf("redirect %q: %v, want %v", redirect, got, want)
		}
	}
}

// The example of RFC 7636, appendix B.
func TestProof(t *testing.T) {
	const verifier, challenge = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk", "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if !ValidChallenge(challenge) || !Proves(verifier, challenge) {
		t.Error("the right verifier was refused")
	}
	if Proves(verifier+"x", challenge) || Proves("", challenge) || Proves(challenge, challenge) {
		t.Error("a wrong verifier was accepted")
	}
	for _, c := range []string{"", challenge[1:], challenge + "A", challenge[1:] + "="} {
		if ValidChallenge(c) {
			t.Errorf("challenge %q was accepted", c)
		}
	}
}

func TestScope(t *testing.T) {
	for scope, want := range map[string][2]bool{
		"": {true, true}, "mdm.read": {}, "mdm.write": {true, false}, "mdm.read mdm.write": {true, false}, "openid email": {true, true},
		"mdm.read offline_access": {}, "mdm.read mdm.setup": {false, true}, "mdm.setup mdm.write": {true, true},
	} {
		if got := [2]bool{Asks(scope, Write), Asks(scope, Setup)}; got != want {
			t.Errorf("scope %q asks to write and to set up: %v, want %v", scope, got, want)
		}
	}
	for want, got := range map[string]string{"mdm.read": Scope(false, false), "mdm.read mdm.write": Scope(true, false),
		"mdm.read mdm.setup": Scope(false, true), "mdm.read mdm.write mdm.setup": Scope(true, true)} {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestAnswer(t *testing.T) {
	got := Answer("https://example.com/callback?tenant=1", url.Values{"code": {"a+b"}, "state": {"x y&z=ü"}})
	if want := "https://example.com/callback?code=a%2Bb&state=x+y%26z%3D%C3%BC&tenant=1"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if !Same("https://MDM.example.com/mcp/", "https://mdm.example.com/mcp") || Same("https://mdm.example.com/", "https://mdm.example.com/mcp") {
		t.Error("addresses were compared wrongly")
	}
}
