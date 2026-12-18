package frame

import (
	"regexp"
	"strings"
)

var (
	subAllocParenPattern   = regexp.MustCompile(`(?i)\(\s*(?:\d+\.\d+|\.\d+|\d+\s*(?:hrs?|hours?|h|mins?|minutes?|m))\s*(?:hrs?|hours?|h|mins?|minutes?|m)?\s*\)`)
	subAllocBracketPattern = regexp.MustCompile(`(?i)\[\s*(?:\d+\.\d+|\.\d+|\d+\s*(?:hrs?|hours?|h|mins?|minutes?|m))\s*(?:hrs?|hours?|h|mins?|minutes?|m)?\s*\]`)
	subAllocInlinePattern  = regexp.MustCompile(`(?i)(?:^|[\s\-–—:,])(?:\d+\.\d+|\.\d+|\d+)\s*(?:hrs?|hours?|h|mins?|minutes?)\b`)
	subAllocExtractPattern = regexp.MustCompile(`(?i)(?:\(\s*(\d+(?:\.\d+)?|\.\d+)\s*(hrs?|hours?|h|mins?|minutes?|m)?\s*\)|\[\s*(\d+(?:\.\d+)?|\.\d+)\s*(hrs?|hours?|h|mins?|minutes?|m)?\s*\]|(?:^|[\s\-–—:,])(\d+(?:\.\d+)?|\.\d+)\s*(hrs?|hours?|h|mins?|minutes?)\b)`)
	numberedLinePattern    = regexp.MustCompile(`^\s*\d+[.)]\s+\S`)
)

func splitSemicolonClauses(s string) []string {
	var parts []string
	start := 0
	inQuotes := false
	parenDepth := 0
	bracketDepth := 0

	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch ch {
		case '"':
			inQuotes = !inQuotes
		case '(':
			if !inQuotes {
				parenDepth++
			}
		case ')':
			if !inQuotes && parenDepth > 0 {
				parenDepth--
			}
		case '[':
			if !inQuotes {
				bracketDepth++
			}
		case ']':
			if !inQuotes && bracketDepth > 0 {
				bracketDepth--
			}
		case ';':
			if inQuotes || parenDepth > 0 || bracketDepth > 0 {
				continue
			}
			// Ignore HTML entities like &amp;, &sect;, &#167;
			if isHTMLEntitySemi(s, i) {
				continue
			}
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func isHTMLEntitySemi(s string, semiIdx int) bool {
	if semiIdx <= 1 {
		return false
	}
	limit := semiIdx - 12
	if limit < 0 {
		limit = 0
	}
	for j := semiIdx - 1; j >= limit; j-- {
		c := s[j]
		if c == '&' {
			return j+1 < semiIdx
		}
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '#'
		if !isAlphaNum {
			return false
		}
	}
	return false
}

func parseSubTimeE4(numStr, unitStr string) (int64, bool) {
	v, err := ParseScaledE4(numStr)
	if err != nil || v < 0 {
		return 0, false
	}
	u := strings.ToLower(strings.TrimSpace(unitStr))
	if strings.HasPrefix(u, "m") {
		return v / 60, true
	}
	return v, true
}

func clauseHasSubAllocation(clause string, unitsE4 int64) (int64, bool) {
	matches := subAllocExtractPattern.FindAllStringSubmatch(clause, -1)
	if len(matches) == 0 {
		if subAllocParenPattern.MatchString(clause) || subAllocBracketPattern.MatchString(clause) || subAllocInlinePattern.MatchString(clause) {
			return 0, true
		}
		return 0, false
	}
	var clauseSum int64
	validAny := false
	for _, m := range matches {
		numStr, unitStr := m[1], m[2]
		if numStr == "" {
			numStr, unitStr = m[3], m[4]
		}
		if numStr == "" {
			numStr, unitStr = m[5], m[6]
		}
		// Require decimal or explicit unit in parens/brackets (plain integers without unit are section numbers).
		if unitStr == "" && !strings.Contains(numStr, ".") {
			continue
		}
		v, ok := parseSubTimeE4(numStr, unitStr)
		if !ok {
			continue
		}
		if unitsE4 > 0 && v > unitsE4+1000 {
			// Single value exceeds line units by >0.1h (likely a section/statute number such as Section (4.2)).
			return 0, false
		}
		clauseSum += v
		validAny = true
	}
	return clauseSum, validAny
}

// IsBlockBilled detects block-billed fee descriptions lacking plausible itemized time sub-allocations.
// Callers typically guard with unitsE4 >= 10000 (1.0h).
func IsBlockBilled(desc string, unitsE4 int64) bool {
	parts := splitSemicolonClauses(desc)
	clauses := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			clauses = append(clauses, t)
		}
	}

	if len(clauses) < 2 {
		lines := strings.Split(desc, "\n")
		var numbered []string
		for _, ln := range lines {
			t := strings.TrimSpace(ln)
			if numberedLinePattern.MatchString(t) {
				numbered = append(numbered, t)
			}
		}
		if len(numbered) < 2 {
			return false
		}
		clauses = numbered
	}

	var totalSubE4 int64
	withSubAlloc := 0
	for _, c := range clauses {
		subE4, ok := clauseHasSubAllocation(c, unitsE4)
		if ok {
			withSubAlloc++
			totalSubE4 += subE4
		}
	}
	if withSubAlloc < len(clauses) {
		return true
	}
	if unitsE4 > 0 && totalSubE4 > 0 {
		diff := totalSubE4 - unitsE4
		if diff < 0 {
			diff = -diff
		}
		tol := unitsE4 / 5
		if tol < 2000 {
			tol = 2000
		}
		if diff > tol {
			return true
		}
	}
	return false
}
