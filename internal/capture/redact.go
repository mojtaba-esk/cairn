// Package capture builds bounded, redacted incident snapshots from logs and metrics.
package capture

import (
	"regexp"
	"unicode"
)

// RedactCounts reports how many secrets were masked. It never includes the secret values.
type RedactCounts struct {
	APIKeys     int `json:"api_keys"`
	Tokens      int `json:"tokens"`
	JWTs        int `json:"jwts"`
	PrivateKeys int `json:"private_keys"`
	URLSecrets  int `json:"url_secrets"`
	Emails      int `json:"emails"`
	Cards       int `json:"cards"`
}

// Total returns the sum of redaction counts.
func (c RedactCounts) Total() int {
	return c.APIKeys + c.Tokens + c.JWTs + c.PrivateKeys + c.URLSecrets + c.Emails + c.Cards
}

func (c *RedactCounts) add(other RedactCounts) {
	c.APIKeys += other.APIKeys
	c.Tokens += other.Tokens
	c.JWTs += other.JWTs
	c.PrivateKeys += other.PrivateKeys
	c.URLSecrets += other.URLSecrets
	c.Emails += other.Emails
	c.Cards += other.Cards
}

var (
	rePrivateKey = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----`)
	reJWT        = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`)
	reBearer     = regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._\-+/=]{8,}`)
	reAPIKey     = regexp.MustCompile(`(?i)\b((?:api[_-]?key|secret|token|password)\s*[:=]\s*)['"]?[A-Za-z0-9._\-+/=]{8,}`)
	reAWS        = regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)
	reGitHub     = regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}\b|\bgithub_pat_[A-Za-z0-9_]{20,}\b`)
	reSlack      = regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`)
	reOpenAI     = regexp.MustCompile(`\bsk-[A-Za-z0-9]{20,}\b`)
	reGoogle     = regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{20,}\b`)
	reBasic      = regexp.MustCompile(`(?i)\b(basic\s+)[A-Za-z0-9+/=]{8,}`)
	reURLPass    = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://[^/\s:@]+:)([^@\s/]+)(@)`)
	reEmail      = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	reCard       = regexp.MustCompile(`\b(?:\d[ -]*?){13,19}\b`)
)

// Redact masks secrets and PII in s.
func Redact(s string) (string, RedactCounts) {
	var n RedactCounts
	s, n.PrivateKeys = replaceCount(rePrivateKey, s, "[REDACTED_PRIVATE_KEY]")
	s, n.JWTs = replaceCount(reJWT, s, "[REDACTED_JWT]")
	s, extra := replaceCount(reBearer, s, "${1}[REDACTED_TOKEN]")
	n.Tokens += extra
	s, extra = replaceCount(reAPIKey, s, "${1}[REDACTED_SECRET]")
	n.APIKeys += extra
	s, extra = replaceCount(reAWS, s, "[REDACTED_API_KEY]")
	n.APIKeys += extra
	s, extra = replaceCount(reGitHub, s, "[REDACTED_API_KEY]")
	n.APIKeys += extra
	s, extra = replaceCount(reSlack, s, "[REDACTED_TOKEN]")
	n.Tokens += extra
	s, extra = replaceCount(reOpenAI, s, "[REDACTED_API_KEY]")
	n.APIKeys += extra
	s, extra = replaceCount(reGoogle, s, "[REDACTED_API_KEY]")
	n.APIKeys += extra
	s, extra = replaceCount(reBasic, s, "${1}[REDACTED_TOKEN]")
	n.Tokens += extra
	s, n.URLSecrets = replaceCount(reURLPass, s, "${1}[REDACTED]${3}")
	s, n.Emails = replaceCount(reEmail, s, "[REDACTED_EMAIL]")
	s, n.Cards = redactCards(s)
	return s, n
}

func replaceCount(re *regexp.Regexp, s, repl string) (string, int) {
	n := 0
	out := re.ReplaceAllStringFunc(s, func(m string) string {
		n++
		return re.ReplaceAllString(m, repl)
	})
	return out, n
}

func redactCards(s string) (string, int) {
	n := 0
	out := reCard.ReplaceAllStringFunc(s, func(m string) string {
		digits := 0
		for _, r := range m {
			if unicode.IsDigit(r) {
				digits++
			}
		}
		if digits < 13 || digits > 19 || !luhn(m) {
			return m
		}
		n++
		return "[REDACTED_CARD]"
	})
	return out, n
}

func luhn(s string) bool {
	var digits []int
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits = append(digits, int(r-'0'))
		}
	}
	if len(digits) < 13 {
		return false
	}
	sum := 0
	alt := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := digits[i]
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return sum%10 == 0
}

// LooksSecret reports whether s still contains a high-risk secret after redaction.
func LooksSecret(s string) bool {
	_, n := Redact(s)
	return n.Total() > 0
}
