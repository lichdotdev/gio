// SPDX-License-Identifier: Unlicense OR MIT

package text

import "testing"

func TestEmojiSequence(t *testing.T) {
	cases := []struct {
		text    string
		end     int
		isEmoji bool
	}{
		{"😀a", 1, true},
		{"⚠️a", 2, true},
		{"⚠a", 1, false},
		{"©a", 1, false},
		{"1️⃣a", 3, true},
		{"1a", 1, false},
		{"👍🏽a", 2, true},
		{"🇧🇷🇯🇵", 2, true},
		{"👨‍👩‍👧‍👦a", 7, true},
		{"🏳️‍🌈a", 4, true},
		{"🏴\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007Fa", 7, true},
		{"a", 1, false},
		{"क्‍ष", 1, false},
	}
	for _, c := range cases {
		end, isEmoji := emojiSequence([]rune(c.text), 0)
		if end != c.end || isEmoji != c.isEmoji {
			t.Errorf("emojiSequence(%q) = %d, %v; want %d, %v", c.text, end, isEmoji, c.end, c.isEmoji)
		}
	}
}
