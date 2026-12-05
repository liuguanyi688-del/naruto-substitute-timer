package hudtext

import "testing"

func TestFooterAccountLooseAcceptsBadgeAndOneGlyph(t *testing.T) {
	names := []string{"柳贯一亦贯一", "耍老师"}
	for _, tc := range []struct {
		raw  [variants]string
		want string
	}{
		// Whole strip equal: same as the strict rule.
		{[variants]string{"柳贯一亦贯一", "柳贯一亦贯一", ""}, "柳贯一亦贯一"},
		// A rank badge and loading percentage sit beside the account.
		{[variants]string{"柳贯一亦贯一44", "柳贯一亦贯一44", ""}, "柳贯一亦贯一"},
		{[variants]string{"92%柳贯一亦贯一", "92%柳贯一亦贯一", ""}, "柳贯一亦贯一"},
		// One misread glyph is tolerated, in two of three views.
		{[variants]string{"雯老师", "雯老师", "雯老师"}, "耍老师"},
		// A prefix of the real name is not the name.
		{[variants]string{"柳贯一亦", "柳贯一亦", "柳贯一亦"}, ""},
		// Two glyphs off is too much.
		{[variants]string{"柳冠二亦贯二", "柳冠二亦贯二", "柳冠二亦贯二"}, ""},
		// A longer string that merely contains the name is not the account.
		{[variants]string{"柳贯一亦贯一号", "柳贯一亦贯一号", "柳贯一亦贯一号"}, ""},
		// A rank or title alone is never an account.
		{[variants]string{"忍界大战", "忍界大战", "忍界大战"}, ""},
		{[variants]string{"44", "44", "44"}, ""},
		{[variants]string{"92%", "92%", "92%"}, ""},
		// One view only is not confirmation.
		{[variants]string{"柳贯一亦贯一", "", ""}, ""},
	} {
		if got := footerAccountLoose(tc.raw, names); got != tc.want {
			t.Fatalf("%q: got %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestFooterAccountLooseRejectsOverlongConfiguredName(t *testing.T) {
	// The game caps account names at six characters; a longer configured name
	// is not an account and must not be matched loosely.
	long := "一二三四五六七"
	if got := footerAccountLoose([variants]string{long, long, long}, []string{long}); got != "" {
		t.Fatalf("overlong name accepted: %q", got)
	}
	if got := footerAccountLoose([variants]string{"", "", ""}, []string{"柳贯一亦贯一"}); got != "" {
		t.Fatalf("empty text accepted: %q", got)
	}
}
