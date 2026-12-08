package hudtext

import (
	"image"
	"math"
	"strings"

	"narutotimer/internal/detect"
)

// Both the three-ninja opening and the one-ninja death swap put the account
// on this footer line. Exclude the avatar/loading percentage, rank and title.
func vsNameRegions(area detect.ContentArea, bounds image.Rectangle) ([2]image.Rectangle, bool) {
	return vsNameRegionsFor([2][4]float64{{.11, .905, .08, .05}, {.828, .905, .085, .05}}, area, bounds)
}

// vsNameRegionsTeam3 is the 3v3 team VS. Measured on a 2560x1440 client: the
// left account spans 123-435px and the right one 2141-2500px of the width, so
// both strips must reach further out than the standard footer. Each box stops
// just short of the rank badge (left 87-96px, right past 2500px) and the
// loading percentage (477-641px), because a stray glyph from either turns the
// account into a longer string the matcher must reject.
func vsNameRegionsTeam3(area detect.ContentArea, bounds image.Rectangle) ([2]image.Rectangle, bool) {
	return vsNameRegionsFor([2][4]float64{{.045, .912, .129, .038}, {.833, .912, .1364, .038}}, area, bounds)
}

func vsNameRegionsFor(regions [2][4]float64, area detect.ContentArea, bounds image.Rectangle) ([2]image.Rectangle, bool) {
	var out [2]image.Rectangle
	scale := area.HUDScale(960, 540)
	for i, r := range regions {
		side := "left"
		if i == 1 {
			side = "right"
		}
		x0 := area.MapHUDNormalized(r[0], 0, side, 960, 540).X
		x1 := area.MapHUDNormalized(r[0]+r[2], 0, side, 960, 540).X
		bottom := area.Y + area.H
		y0 := bottom - int(math.Round((1-r[1])*540*scale))
		y1 := bottom - int(math.Round((1-r[1]-r[3])*540*scale))
		out[i] = image.Rect(x0, y0, x1, y1).Intersect(bounds)
		if out[i].Dx() < 16 || out[i].Dy() < 8 {
			return out, false
		}
	}
	return out, true
}

// A footer has no account parentheses. Only a complete configured name in two
// views is evidence: never a substring, a rank/percentage, or an unknown word
// interpreted as the opponent (a decorative title could otherwise flip sides).
func footerAccount(raw [variants]string, names []string) string {
	votes := map[string]int{}
	for _, text := range raw {
		text = strings.Join(strings.Fields(text), "")
		for _, name := range names {
			if text != "" && text == name {
				votes[text]++
				if votes[text] >= 2 {
					return text
				}
				break
			}
		}
	}
	return ""
}

// footerAccountLoose is the 3v3 team footer fallback. A wide strip can carry a
// rank badge or loading percentage beside the account, and OCR can misread one
// glyph, so an exact whole-strip match would reject names that are visibly
// present. It accepts a configured name only as a whole token run of at most
// maxAccountRunes, never as a prefix of a longer string.
func footerAccountLoose(raw [variants]string, names []string) string {
	name, _ := footerAccountLooseText(raw, names)
	return name
}

// footerAccountLooseText returns the configured name and the text that was
// actually read for it. Glyph evidence must be taken from the read text: after
// a one-glyph tolerance the configured spelling is not present in the OCR
// output, so searching for it would find no proof and the value would never be
// accepted.
func footerAccountLooseText(raw [variants]string, names []string) (string, string) {
	type hit struct{ name, text string }
	votes := map[string]hit{}
	for _, text := range raw {
		text = strings.Join(strings.Fields(text), "")
		if text == "" {
			continue
		}
		for _, name := range names {
			read, ok := looseAccountRead(text, name)
			if !ok {
				continue
			}
			h := votes[name]
			h.name, h.text = name, read
			votes[name] = h
			if countLooseVotes(raw, names, name) >= 2 {
				return name, read
			}
		}
	}
	return "", ""
}

func countLooseVotes(raw [variants]string, names []string, name string) int {
	count := 0
	for _, text := range raw {
		text = strings.Join(strings.Fields(text), "")
		if text == "" {
			continue
		}
		if _, ok := looseAccountRead(text, name); ok {
			count++
		}
	}
	return count
}

// maxAccountRunes is the game's account-name limit. A longer candidate is a
// rank or title, never an account.
const maxAccountRunes = 6

// looseAccountMatch reports whether text holds name as a complete account.
// Two shapes are accepted:
//   - the whole strip is the name, or differs from it by one glyph (a single
//     OCR misread, e.g. 耍 -> 雯);
//   - the strip is the name plus a trailing rank badge or a leading loading
//     percentage, both purely numeric.
//
// A name embedded in a longer string of characters is rejected, so
// "柳贯一亦贯一号" is not the account "柳贯一亦贯一".
// looseAccountRead reports whether text holds name as a complete account, and
// returns the runes that were actually read for it. Two shapes are accepted:
//   - the whole strip is the name, or differs from it by one glyph (a single
//     OCR misread, e.g. 耍 -> 雯);
//   - the strip is the name plus a trailing rank badge or a leading loading
//     percentage, both purely numeric.
//
// A name embedded in a longer string of characters is rejected, so
// "柳贯一亦贯一号" is not the account "柳贯一亦贯一".
func looseAccountRead(text, name string) (string, bool) {
	nameRunes := []rune(name)
	if len(nameRunes) == 0 || len(nameRunes) > maxAccountRunes {
		return "", false
	}
	textRunes := []rune(text)
	if len(textRunes) == len(nameRunes) {
		if runesDifferByAtMostOne(textRunes, nameRunes) {
			return text, true
		}
		return "", false
	}
	// Extra runes are only allowed as a leading loading percentage or a
	// trailing rank badge, both purely numeric. A name embedded in a longer
	// run of characters is a different name or a title.
	trimmed := trimDigitsAndPercent(textRunes)
	if len(trimmed) != len(nameRunes) {
		return "", false
	}
	if !runesEqual(trimmed, nameRunes) {
		return "", false
	}
	return string(trimmed), true
}

func trimDigitsAndPercent(runes []rune) []rune {
	start, end := 0, len(runes)
	for start < end && isDigitOrPercent(runes[start]) {
		start++
	}
	for end > start && isDigitOrPercent(runes[end-1]) {
		end--
	}
	return runes[start:end]
}

func isDigitOrPercent(r rune) bool {
	return (r >= '0' && r <= '9') || r == '%' || r == '％'
}

func runesEqual(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func runesDifferByAtMostOne(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	diff := 0
	for i := range a {
		if a[i] != b[i] {
			diff++
			if diff > 1 {
				return false
			}
		}
	}
	return true
}
