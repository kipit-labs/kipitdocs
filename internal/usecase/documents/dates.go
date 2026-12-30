package documents

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// months by their first letters, accents gone, in French and English: "jui" alone would be two.
var months = []struct {
	prefix string
	month  time.Month
}{{"jan", 1}, {"fev", 2}, {"feb", 2}, {"mar", 3}, {"avr", 4}, {"apr", 4}, {"mai", 5}, {"may", 5}, {"juin", 6}, {"jun", 6},
	{"juil", 7}, {"jul", 7}, {"aou", 8}, {"aug", 8}, {"sep", 9}, {"oct", 10}, {"nov", 11}, {"dec", 12}}

const monthName = `(jan(?:vier|uary)?|fev(?:rier)?|feb(?:ruary)?|mar(?:s|ch)?|avr(?:il)?|apr(?:il)?|mai|may|juin|june?|juil(?:let)?|july?|aout|aug(?:ust)?|sep(?:t|tembre|tember)?|oct(?:obre|ober)?|nov(?:embre|ember)?|dec(?:embre|ember)?)\.?`

var (
	// The alternatives: 2026-11-14; 14/11/2026, day first as both French and British papers have it; 14 novembre 2026;
	// November 14, 2026.
	datePattern = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b|\b(\d{1,2})[/.-](\d{1,2})[/.-](\d{4}|\d{2})\b|\b(\d{1,2})(?:er|st|nd|rd|th)? ` +
		monthName + ` (\d{4})\b|\b` + monthName + ` (\d{1,2})(?:st|nd|rd|th)?,? (\d{4})\b`)
	plain = strings.NewReplacer("é", "e", "è", "e", "û", "u", "É", "e", "Û", "u")
)

// FindDate is the first date in text that a document could be of (not after tomorrow, nor before 1970), as
// YYYY-MM-DD; "" for none.
func FindDate(text string, now time.Time) string {
	text = strings.Join(strings.Fields(strings.ToLower(plain.Replace(text))), " ")
	for _, m := range datePattern.FindAllStringSubmatch(text, -1) {
		var y, mo, d string
		switch {
		case m[1] != "":
			y, mo, d = m[1], m[2], m[3]
		case m[4] != "":
			y, mo, d = m[6], m[5], m[4]
			if len(y) == 2 {
				y = "20" + y
			}
		case m[7] != "":
			y, mo, d = m[9], monthNumber(m[8]), m[7]
		default:
			y, mo, d = m[12], monthNumber(m[10]), m[11]
		}
		month, _ := strconv.Atoi(mo)
		day, _ := strconv.Atoi(d)
		// Parsed, not built: 31/02 is no date, rather than 3 March.
		t, err := time.Parse(time.DateOnly, fmt.Sprintf("%s-%02d-%02d", y, month, day))
		if err == nil && t.Year() >= 1970 && t.Before(now.AddDate(0, 0, 1)) {
			return t.Format(time.DateOnly)
		}
	}
	return ""
}

func monthNumber(name string) string {
	for _, m := range months {
		if strings.HasPrefix(name, m.prefix) {
			return strconv.Itoa(int(m.month))
		}
	}
	return "0"
}
