package gitops

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

var promptURLPattern = regexp.MustCompile(`https?://[^\s']+`)

// Answer returns the value git should use for an askpass prompt. The host is
// taken from the URL in the prompt, so a token is only ever offered to the
// host it was configured for.
func Answer(prompt string, credentials map[string]Credential) string {
	credential, ok := CredentialForPrompt(prompt, credentials)
	if !ok {
		return ""
	}
	if strings.Contains(strings.ToLower(prompt), "username") {
		if credential.Username != "" {
			return credential.Username
		}
		return credential.Token
	}
	// An empty username means the token is used as the username, which is how
	// Gitea and Forgejo accept a token. The password must then stay empty.
	if credential.Username == "" {
		return ""
	}
	return credential.Token
}

// CredentialForPrompt finds the credential matching the URL git is asking
// about. Prompts look like "Username for 'https://gitlab.com': ".
func CredentialForPrompt(prompt string, credentials map[string]Credential) (Credential, bool) {
	match := promptURLPattern.FindString(prompt)
	if match == "" {
		return Credential{}, false
	}
	parsed, err := url.Parse(match)
	if err != nil {
		return Credential{}, false
	}
	if credential, ok := credentials[strings.ToLower(parsed.Host)]; ok {
		return credential, true
	}
	if credential, ok := credentials[strings.ToLower(parsed.Hostname())]; ok {
		return credential, true
	}
	return Credential{}, false
}

// DecodeCredentials reads the JSON map the runner passes to its askpass child.
func DecodeCredentials(raw string) map[string]Credential {
	var credentials map[string]Credential
	if err := json.Unmarshal([]byte(raw), &credentials); err != nil {
		return nil
	}
	return credentials
}
