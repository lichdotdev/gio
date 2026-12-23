// SPDX-License-Identifier: Unlicense OR MIT

package text

import (
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/shaping"
)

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

// A space beside an emoji is as wide as any other of the text's: the emoji
// face has a space of its own, as wide as an emoji.
func TestSpaceAfterEmojiKeepsTheTextFace(t *testing.T) {
	textFace, emojiFace := new(font.Face), new(font.Face)
	txt := []rune("a🚀 b")
	in := func(start, end int, f *font.Face) shaping.Input {
		return shaping.Input{Text: txt, RunStart: start, RunEnd: end, Face: f}
	}
	resolve := func(rune) *font.Face { return textFace }
	got := spacesInTextFace([]shaping.Input{in(0, 1, textFace), in(1, 3, emojiFace), in(3, 4, textFace)}, txt, func(f *font.Face) bool { return f == emojiFace }, resolve)
	want := []shaping.Input{in(0, 1, textFace), in(1, 2, emojiFace), in(2, 4, textFace)}
	if len(got) != len(want) {
		t.Fatalf("%d runs, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].RunStart != want[i].RunStart || got[i].RunEnd != want[i].RunEnd || got[i].Face != want[i].Face {
			t.Errorf("run %d is [%d,%d), want [%d,%d) in the right face", i, got[i].RunStart, got[i].RunEnd, want[i].RunStart, want[i].RunEnd)
		}
	}
}
