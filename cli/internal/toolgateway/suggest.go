package toolgateway

import "strings"

// closest returns the candidate name most likely meant, or "" when none is
// near it. Case and punctuation don't count, so listIssues finds list_issues.
// It is only ever suggested: running a different tool than the one named could
// change the wrong thing.
func closest(name string, candidates []string) string {
	fold := func(s string) string { return strings.ReplaceAll(Slug(s), "-", "") }
	target := fold(name)
	best, bestDistance := "", 0
	for _, candidate := range candidates {
		folded := fold(candidate)
		distance := editDistance(target, folded)
		if distance > max(2, max(len(target), len(folded))*3/10) || distance >= len(target) {
			continue
		}
		if best == "" || distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			substitute := diagonal
			if a[i] != b[j] {
				substitute++
			}
			diagonal = row[j+1]
			row[j+1] = min(substitute, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
