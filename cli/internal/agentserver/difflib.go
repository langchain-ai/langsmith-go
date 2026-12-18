package agentserver

// No langgraph_cli counterpart: difflib.get_close_matches from Python's
// standard library, which config.py's get_unknown_keys uses to suggest the
// key a misspelt one was meant to be.

// closestMatch is difflib.get_close_matches(word, possibilities, n=1) with
// the default cutoff of 0.6: the possibility most similar to word, and of
// equally similar ones the one that sorts last, or "" when none is similar
// enough.
func closestMatch(word string, possibilities []string) string {
	const cutoff = 0.6
	best, bestScore := "", -1.0
	for _, candidate := range possibilities {
		score := sequenceRatio([]rune(candidate), []rune(word))
		if score < cutoff {
			continue
		}
		if score > bestScore || (score == bestScore && candidate > best) {
			best, bestScore = candidate, score
		}
	}
	return best
}

// sequenceRatio is difflib.SequenceMatcher(None, a, b).ratio(): twice the
// number of matching characters over the total length. The sequences here are
// far shorter than the 200 items at which SequenceMatcher starts treating
// popular ones as junk.
func sequenceRatio(a, b []rune) float64 {
	total := len(a) + len(b)
	if total == 0 {
		return 1.0
	}
	return 2.0 * float64(matchingCharacters(a, b)) / float64(total)
}

// matchingCharacters sums SequenceMatcher's matching blocks: the longest
// common run, then the same again on each side of it.
func matchingCharacters(a, b []rune) int {
	bestI, bestJ, bestSize := 0, 0, 0
	// Of equally long runs the first in a wins, then the first in b, which is
	// what scanning in this order with a strict comparison keeps.
	for i := range a {
		for j := range b {
			size := 0
			for i+size < len(a) && j+size < len(b) && a[i+size] == b[j+size] {
				size++
			}
			if size > bestSize {
				bestI, bestJ, bestSize = i, j, size
			}
		}
	}
	if bestSize == 0 {
		return 0
	}
	return matchingCharacters(a[:bestI], b[:bestJ]) + bestSize +
		matchingCharacters(a[bestI+bestSize:], b[bestJ+bestSize:])
}
