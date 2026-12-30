package documents

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitdocs/internal/domain"
	"github.com/kipit-labs/kipitdocs/internal/ids"
)

const (
	maxRules    = 100
	maxRuleText = 100
)

var ErrInvalidRule = domain.Coded(domain.ErrInvalid, "invalid_tag_rule",
	"a rule needs words of 100 characters at most and a tag of 40 at most; a person has 100 rules at most")

func (s *Service) TagRules(ctx context.Context, owner string) ([]domain.TagRule, error) {
	return s.repo.ListTagRules(ctx, owner)
}

// AddTagRule has the documents read from now on tagged tag when they have the words of text.
func (s *Service) AddTagRule(ctx context.Context, owner, text, tag string) error {
	text = strings.Join(strings.Fields(text), " ")
	tag, ok := cleanTag(tag)
	if !ok || len(domain.Words(text)) == 0 || utf8.RuneCountInString(text) > maxRuleText {
		return ErrInvalidRule
	}
	rules, err := s.repo.ListTagRules(ctx, owner)
	if err != nil {
		return err
	}
	if len(rules) >= maxRules {
		return ErrInvalidRule
	}
	return s.repo.AddTagRule(ctx, owner, domain.TagRule{ID: ids.New(), Text: text, Tag: tag})
}

func (s *Service) DeleteTagRule(ctx context.Context, owner, id string) error {
	return s.repo.DeleteTagRule(ctx, owner, id)
}

// ApplyTagRule tags the documents read before the rule too.
func (s *Service) ApplyTagRule(ctx context.Context, owner, id string) error {
	return s.repo.ApplyTagRule(ctx, owner, id)
}

// cleanTag is a tag as it is kept, and whether it can be one.
func cleanTag(tag string) (string, bool) {
	tag = strings.Join(strings.Fields(tag), " ")
	n := utf8.RuneCountInString(tag)
	return tag, n > 0 && n <= MaxTag
}
