package nlu

import (
	"slices"
	"sort"
	"strings"
)

var honorifics = map[string]bool{}

func init() {
	for _, w := range strings.Fields("ji bhaiya bhaia bhaiyya bhai didi di aunty anty uncle sahab saab seth akka anna amma chacha chachi mausi madam sir babu bhabhi ಅಂಕಲ್ ಆಂಟಿ அங்கிள் ஆன்ட்டி") {
		honorifics[Canon(w)] = true
	}
}

// Candidate is something the owner might be naming.
type Candidate struct {
	ID      int64
	Name    string
	Aliases []string
	Detail  string // for the model only: a product's unit and packs, "kilo; 1 bori = 50 kilo"
}

// Match is a ranked candidate with the token span it matched.
type Match struct {
	ID     int64
	Name   string
	Phrase string
	Score  float64
	Start  int
	End    int
}

func similar(a, b string) bool {
	if a == b {
		return true
	}
	la, lb := len([]rune(a)), len([]rune(b))
	if la == lb && la >= 3 && obliqueOf(a, b) {
		return true
	}
	if la < 4 || lb < 4 {
		return false
	}
	allowed := 1
	if la >= 7 && lb >= 7 {
		allowed = 2
	}
	return levenshtein(a, b) <= allowed
}

// obliqueOf matches Hindi word endings that change with grammar: aata/aate, kela/kele, ladka/ladke.
func obliqueOf(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	n := len(ra)
	if string(ra[:n-1]) != string(rb[:n-1]) {
		return false
	}
	ends := "aei"
	return strings.ContainsRune(ends, ra[n-1]) && strings.ContainsRune(ends, rb[n-1])
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// FindNames scores every candidate against the tokens. A candidate scores by how many words of
// one of its names appear in order; honorifics ("ji", "bhaiya") count half and never match alone.
func FindNames(toks []string, cands []Candidate) []Match {
	canon := make([]string, len(toks))
	bare := make([][]string, len(toks))
	for i, t := range toks {
		canon[i] = Canon(t)
		for _, b := range caseStems(t, caseEndings) {
			bare[i] = append(bare[i], Canon(b))
		}
	}
	var out []Match
	for _, c := range cands {
		best := Match{ID: c.ID, Name: c.Name}
		phrases := append([]string{c.Name}, c.Aliases...)
		for _, p := range phrases {
			words := strings.Fields(Translit(strings.ToLower(p)))
			score, start, end := matchPhrase(canon, bare, words)
			if score > best.Score {
				best.Score, best.Start, best.End, best.Phrase = score, start, end, p
			}
		}
		if best.Score >= 1 {
			out = append(out, best)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// matchPhrase finds words in order in canon. A word may carry a Kannada or Tamil case ending,
// bare being each word without it, so "Ravige" and "ರವಿಗೆ" still name Ravi.
func matchPhrase(canon []string, bare [][]string, words []string) (float64, int, int) {
	var bestScore float64
	bestStart, bestEnd := -1, -1
	for i := range canon {
		score, real := 0.0, 0
		j, k := 0, i
		start := -1
		for j < len(words) && k < len(canon) {
			w := Canon(words[j])
			if (similar(canon[k], w) || slices.ContainsFunc(bare[k], func(b string) bool { return similar(b, w) })) && (!honorifics[canon[k]] || honorifics[w]) {
				if start < 0 {
					start = k
				}
				if honorifics[w] {
					score += 0.5
				} else {
					score++
					real++
				}
				j++
				k++
				continue
			}
			if start < 0 {
				break
			}
			j++
		}
		if real > 0 && score > bestScore {
			bestScore, bestStart, bestEnd = score, start, k
		}
	}
	return bestScore, bestStart, bestEnd
}

// SaidName is the name a match covers as the owner said it, without a Kannada or Tamil case
// ending the last word took ("Ravige" is Ravi). A name that only looks like it has one ("Meena")
// is kept whole.
func SaidName(toks []string, m Match, first bool) string {
	end := m.End
	if first {
		end = m.Start + 1
	}
	words := append([]string(nil), toks[m.Start:end]...)
	last := words[len(words)-1]
	phrase := strings.Fields(Translit(strings.ToLower(m.Phrase)))
	said := func(word string) bool {
		return slices.ContainsFunc(phrase, func(w string) bool { return similar(Canon(word), Canon(w)) })
	}
	if !said(last) {
		for _, bare := range caseStems(last, caseEndings) {
			if said(bare) {
				words[len(words)-1] = bare
				break
			}
		}
	}
	return strings.TrimSpace(strings.Join(words, " "))
}

// Resolve picks a single match, or returns several when the top ones tie.
func Resolve(matches []Match) (one *Match, ties []Match) {
	if len(matches) == 0 {
		return nil, nil
	}
	top := matches[0].Score
	for _, m := range matches {
		if m.Score == top {
			ties = append(ties, m)
		}
	}
	if len(ties) == 1 {
		return &ties[0], nil
	}
	return nil, ties
}
