package guardrails

import (
	"context"
	"regexp"
)

type PIIFilter struct {
	// В реальности здесь может быть Presidio или ML-модель,
	// но для MVP хватит регулярок.
	emailRegex *regexp.Regexp
	cardRegex  *regexp.Regexp
	phoneRegex *regexp.Regexp
}

func NewPIIFilter() *PIIFilter {
	return &PIIFilter{
		emailRegex: regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`),
		cardRegex:  regexp.MustCompile(`\b(?:\d[ \-]?){13,16}\b`),
		phoneRegex: regexp.MustCompile(`(?:\+7|8)[\s\-]?\(?\d{3}\)?[\s\-]?\d{3}[\s\-]?\d{2}[\s\-]?\d{2}`),
	}
}

func (f *PIIFilter) Name() string { return "pii" }

func (f *PIIFilter) Process(_ context.Context, text string) (string, bool, error) {
	original := text
	text = f.emailRegex.ReplaceAllString(text, "[EMAIL_REDACTED]")
	text = f.cardRegex.ReplaceAllString(text, "[CARD_REDACTED]")
	text = f.phoneRegex.ReplaceAllString(text, "[PHONE_REDACTED]")
	return text, text != original, nil
}
