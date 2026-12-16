package ical

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/teambition/rrule-go"
)

// ParseRule vérifie uniquement les nouvelles règles saisies au clavier.
// Les dates de début et les exceptions se règlent en dehors de la règle.
func ParseRule(text string) (string, error) {
	if strings.ContainsAny(text, "\r\n") {
		return "", fmt.Errorf("write one recurrence rule on a single line")
	}
	rule := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(text)), "RRULE:")
	seen := map[string]bool{}
	for _, part := range ruleParts(rule) {
		if seen[part.key] {
			return "", fmt.Errorf("repeated %s", part.key)
		}
		seen[part.key] = true
		switch part.key {
		case "DTSTART":
			return "", fmt.Errorf("set the start separately")
		case "COUNT", "INTERVAL":
			if n, err := strconv.ParseUint(part.value, 10, 31); err != nil || n < 1 {
				return "", fmt.Errorf("%s must be a positive integer", part.key)
			}
		}
	}
	if seen["COUNT"] && seen["UNTIL"] {
		return "", fmt.Errorf("choose either COUNT or UNTIL")
	}
	if _, err := rrule.StrToRRule(rule); err != nil {
		return "", err
	}
	return rule, nil
}

// A recurrence rule is edited in place, as text.
//
// Round-tripping a rule through a parser would normalise it: parts reordered,
// defaults dropped, a rule the user typed coming back spelled differently. Since
// the only edits the CLI makes are to COUNT and UNTIL, they are made to the text
// and everything else survives exactly as it was written.

type rulePart struct{ key, value string }

func ruleParts(rule string) []rulePart {
	var out []rulePart
	for _, part := range strings.Split(rule, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, value, _ := strings.Cut(part, "=")
		out = append(out, rulePart{key: strings.TrimSpace(key), value: value})
	}
	return out
}

func joinRule(parts []rulePart) string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, p.key+"="+p.value)
	}
	return strings.Join(out, ";")
}

// RuleValue returns the value of one rule part, or "".
func RuleValue(rule, key string) string {
	for _, p := range ruleParts(rule) {
		if strings.EqualFold(p.key, key) {
			return p.value
		}
	}
	return ""
}

// RuleWith sets a rule part, replacing it where it already appears and appending
// it where it does not.
func RuleWith(rule, key, value string) string {
	parts := ruleParts(rule)
	for i := range parts {
		if strings.EqualFold(parts[i].key, key) {
			parts[i].value = value
			return joinRule(parts)
		}
	}
	return joinRule(append(parts, rulePart{key: key, value: value}))
}

// RuleWithout removes rule parts.
func RuleWithout(rule string, keys ...string) string {
	parts := ruleParts(rule)
	kept := parts[:0]
	for _, p := range parts {
		drop := false
		for _, k := range keys {
			if strings.EqualFold(p.key, k) {
				drop = true
				break
			}
		}
		if !drop {
			kept = append(kept, p)
		}
	}
	return joinRule(kept)
}

// ruleCount is the rule's COUNT, or 0 when it does not end after a fixed number
// of occurrences.
func ruleCount(rule string) int {
	n, err := strconv.ParseUint(RuleValue(rule, "COUNT"), 10, 31)
	if err != nil {
		return 0
	}
	return int(n)
}
