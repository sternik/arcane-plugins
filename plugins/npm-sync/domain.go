package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	validLabel  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	validDomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	validHost   = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9._-]*[a-zA-Z0-9])?$`)
)

// parseDomainInput accepts a subdomain label or a full domain under the base domain.
func parseDomainInput(value, zone string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New(tr("empty hostname", "pusta nazwa hosta"))
	}
	if strings.Contains(value, ".") {
		return validateDomain(value, zone)
	}
	label := sanitizeLabel(value)
	if !validLabel.MatchString(label) {
		return "", fmt.Errorf(tr("invalid hostname %q", "nieprawidłowa nazwa hosta %q"), value)
	}
	return label + "." + zone, nil
}

func validateDomain(value, zone string) (string, error) {
	domain := normalizeDomain(value)
	if strings.Contains(domain, "://") || !validDomain.MatchString(domain) {
		return "", fmt.Errorf(tr("invalid domain %q", "nieprawidłowa domena %q"), value)
	}
	if !strings.HasSuffix(domain, "."+zone) {
		return "", fmt.Errorf(tr("domain %q is outside %s", "domena %q jest poza %s"), domain, zone)
	}
	return domain, nil
}

func normalizeDomain(value string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ".")
}

// Transliterates common accented characters so aliases like "zdjęcia" work in DNS.
var transliterations = map[rune]string{
	'ą': "a", 'ć': "c", 'ę': "e", 'ł': "l", 'ń': "n", 'ó': "o", 'ś': "s", 'ź': "z", 'ż': "z",
	'ä': "a", 'á': "a", 'à': "a", 'â': "a", 'ã': "a", 'å': "a", 'æ': "ae",
	'ç': "c", 'é': "e", 'è': "e", 'ê': "e", 'ë': "e",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'ñ': "n",
	'ö': "o", 'ô': "o", 'õ': "o", 'ø': "o", 'œ': "oe",
	'ü': "u", 'ú': "u", 'ù': "u", 'û': "u", 'ß': "ss",
	'ý': "y", 'ÿ': "y",
}

func sanitizeLabel(value string) string {
	var builder strings.Builder
	lastDash := false
	for _, char := range strings.ToLower(strings.TrimSpace(value)) {
		if replacement, ok := transliterations[char]; ok {
			builder.WriteString(replacement)
			lastDash = false
			continue
		}
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			builder.WriteRune(char)
			lastDash = false
		case char == '-' || char == '_' || char == '.' || char == ' ':
			if !lastDash && builder.Len() > 0 {
				builder.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(builder.String(), "-")
}
