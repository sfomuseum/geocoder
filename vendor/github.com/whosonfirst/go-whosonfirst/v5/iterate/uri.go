package iterate

import (
	"fmt"
	"net/url"
	"strings"
)

// sensitive_params are query parameter names (compared case-insensitively) whose values are redacted by ScrubURI.
var sensitive_params = []string{
	"access_token",
	"token",
	"api_key",
	"apikey",
	"key",
	"secret",
	"password",
	"passwd",
	"pwd",
	"auth",
	"authorization",
	"credentials",
	"dsn",
	"signature",
	"sig",
	"x-amz-signature",
	"x-amz-security-token",
	"x-amz-credential",
}

// ScrubURI attempts to redact sensitive data (the password in any userinfo and the values of well-known credential query parameters such as access_token, token, secret and dsn) from 'uri' and return a new string (URI)
// which is safe to include in logging messages.
func ScrubURI(uri string) (string, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return "", fmt.Errorf("Failed to parse URI, %w", err)
	}

	if u.User != nil {
		if _, has_password := u.User.Password(); has_password {
			u.User = url.UserPassword(u.User.Username(), "...")
		}
	}

	q := u.Query()

	for k := range q {

		if isSensitiveParam(k) {
			q.Set(k, "...")
		}
	}

	u.RawQuery = q.Encode()
	return u.String(), nil
}

// isSensitiveParam reports whether 'k' matches (case-insensitively) one of the names in sensitive_params.
func isSensitiveParam(k string) bool {

	k = strings.ToLower(k)

	for _, s := range sensitive_params {

		if k == s {
			return true
		}
	}

	return false
}
