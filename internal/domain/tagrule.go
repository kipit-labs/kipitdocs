package domain

import (
	"context"
	"strings"
	"unicode"
)

// TagRule gives a tag to the documents of its owner whose title or text has the words of Text, one after the other.
type TagRule struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Tag  string `json:"tag"`
	// Missing is how many documents it says that don't have the tag: those read before the rule, or untagged since.
	Missing int `json:"missing"`
}

// TagRuleRepository keeps the rules; SaveReading applies them to the document read.
type TagRuleRepository interface {
	ListTagRules(ctx context.Context, owner string) ([]TagRule, error)
	// AddTagRule does nothing when owner has the same rule.
	AddTagRule(ctx context.Context, owner string, r TagRule) error
	DeleteTagRule(ctx context.Context, owner, id string) error
	// ApplyTagRule tags the documents it says that lack the tag.
	ApplyTagRule(ctx context.Context, owner, id string) error
}

// Words are the words of s as the search sees them: letters and digits alone.
func Words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) })
}
