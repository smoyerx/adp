package grammar

import (
	"strings"
	"testing"
)

// #54's spec §3.2, SL1–SL7, and the edges of step 4's cut.
func TestSlug(t *testing.T) {
	tests := []struct {
		id, title, want string
	}{
		{"SL1", "Card refunds", "card-refunds"},
		{"SL2", "ADP skills for specs, designs, ADRs and tickets", "adp-skills-for-specs-designs-adrs-and-tickets"},
		{"SL3", `  --Fix: the "pay" API (v2)!  `, "fix-the-pay-api-v2"},
		{"SL4", "Retry failed payment webhooks with exponential backoff and jitter", "retry-failed-payment-webhooks-with-exponential"},
		{"SL5", strings.Repeat("x", 60), strings.Repeat("x", 50)},
		{"SL6", "Café crème", "cafe-creme"},
		{"SL7/bang", "!!!", "change"},
		{"SL7/empty", "", "change"},
		{"exactly 50", strings.Repeat("a", 50), strings.Repeat("a", 50)},
		{"hyphen at the 51st character keeps 50", strings.Repeat("a", 50) + " b", strings.Repeat("a", 50)},
		{"word ends past 51", "ab " + strings.Repeat("c", 60), "ab"},
		{"compatibility forms", "ﬁle Ⅻ ２", "file-xii-2"},
		{"other scripts are separators", "Δ ok 漢字", "ok"},
		{"uppercase accented", "ÉLAN", "elan"},
		{"apostrophe in a word", "Keep ADP's documents", "keep-adps-documents"},
		{"apostrophe in a contraction", "Don't retry", "dont-retry"},
		{"curly apostrophe", "Don’t retry", "dont-retry"},
		{"apostrophes at a word's edge", "The users' 'quoted' words", "the-users-quoted-words"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			if got := Slug(tt.title); got != tt.want {
				t.Errorf("Slug(%q) = %q, want %q", tt.title, got, tt.want)
			}
		})
	}
}
