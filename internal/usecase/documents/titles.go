package documents

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// machineWords are what phones, scanners and chats call their files, besides numbers.
var machineWords = words(`img dsc dscn dscf pxl mvimg wa scan scans scanned document documents doc docs image images photo
	photos picture screenshot capture écran ecran d file fichier numérisation numerisation untitled sans titre whatsapp signal
	telegram camscanner adobe new nouveau page at à am pm mp hdr night portrait copy copie of de to`)

func words(s string) map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(s) {
		out[w] = true
	}
	return out
}

var hex = regexp.MustCompile(`^[0-9a-f]*[0-9][0-9a-f]*$`)

// isMachineName says a title tells nothing of its document: IMG 20261114 183022, scan0012, a UUID.
func isMachineName(title string) bool {
	for _, token := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		if hex.MatchString(token) {
			continue
		}
		if word := strings.TrimFunc(token, unicode.IsNumber); word != "" && !machineWords[word] {
			return false
		}
	}
	return true
}

var (
	// What a letter says it is about.
	subject = regexp.MustCompile(`(?im)^[ \t]*(?:objet|subject|concerne|re)[ \t]*:[ \t]*(\S.*)$`)
	// A line that opens with what the paper is.
	kind = regexp.MustCompile(`(?im)^[ \t]*((?:votre |your )?(?:facture|relevé|releve|quittance|attestation|contrat|avis|bulletin|certificat|devis|reçu|` +
		`ordonnance|convocation|invoice|receipt|statement|contract|agreement|certificate|payslip|bill|quote)(?:[ \t].*)?)$`)
	// Two columns of one line.
	column = regexp.MustCompile(`[ \t]{3,}|\t`)
	// How a letter speaks to someone: no sender.
	greeting = regexp.MustCompile(`(?i)^(?:madame|monsieur|mme|mr?\.?|dear|bonjour|hello|page|objet|subject|date)\b`)
)

const maxFoundTitle = 120

// FindTitle is a title for a document of text: who it is from, then what it is about; "" when neither shows.
func FindTitle(text string) string {
	about := ""
	for _, r := range []*regexp.Regexp{subject, kind} {
		if m := r.FindStringSubmatch(text); m != nil {
			about = firstColumn(m[1])
			break
		}
	}
	from := sender(text)
	title := from
	if about != "" && !strings.Contains(strings.ToLower(from), strings.ToLower(about)) {
		title = strings.TrimPrefix(from+", "+about, ", ")
	}
	if r := []rune(title); len(r) > maxFoundTitle {
		title = strings.TrimSpace(string(r[:maxFoundTitle-1])) + "…"
	}
	return title
}

// sender is the first of the text's first lines that reads as a name, as a letterhead does.
func sender(text string) string {
	seen := 0
	for line := range strings.Lines(text) {
		line = firstColumn(line)
		if line == "" {
			continue
		}
		if seen++; seen > 5 {
			break
		}
		if isName(line) {
			return line
		}
	}
	return ""
}

// isName says a line is mostly letters, with a word long enough to be one: no date, amount, address or noise.
func isName(line string) bool {
	letters, others, longest := 0, 0, 0
	for _, w := range strings.Fields(line) {
		n := 0
		for _, r := range w {
			if unicode.IsLetter(r) {
				n++
			} else {
				others++
			}
		}
		letters, longest = letters+n, max(longest, n)
	}
	return longest >= 3 && letters >= 4*others && utf8.RuneCountInString(line) <= 60 && !greeting.MatchString(line)
}

func firstColumn(line string) string {
	return strings.Trim(column.Split(strings.TrimSpace(line), 2)[0], " \t\r\n:-–—|_.,;")
}
