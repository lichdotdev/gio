// SPDX-License-Identifier: Unlicense OR MIT

package text

import (
	"slices"
	"unicode"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/shaping"
)

const (
	emojiSelector   = '️'
	keycapMark      = '⃣'
	zeroWidthJoiner = '‍'
	regionalFirst   = '\U0001F1E6'
	regionalLast    = '\U0001F1FF'
	skinToneFirst   = '\U0001F3FB'
	skinToneLast    = '\U0001F3FF'
	tagFirst        = '\U000E0020'
	tagLast         = '\U000E007F'
	emojiWitness    = '\U0001F600'
)

// isColorEmojiFace reports whether f draws emoji as color bitmaps, the kind of
// emoji font the shaper paints (Bitmaps).
func isColorEmojiFace(f *font.Face) bool {
	gid, ok := f.NominalGlyph(emojiWitness)
	if !ok {
		return false
	}
	_, isBitmap := f.GlyphData(gid).(font.GlyphBitmap)
	return isBitmap
}

// splitEmoji gives every emoji sequence in text the color emoji face, which
// rune-by-rune face resolution misses: a text font earlier in the collection
// often covers the sequence's first rune (a smiley, a warning sign, a digit),
// and the variation selector asking for the emoji follows the rune it applies
// to. A sequence the face resolution had cut in two becomes one run again, for
// the emoji font to join it into one glyph.
func (s *shaperImpl) splitEmoji(text []rune, inputs []shaping.Input) []shaping.Input {
	if s.emoji == nil {
		return inputs
	}
	s.emojiSpans = s.emojiSpans[:0]
	for i := 0; i < len(text); {
		end, isEmoji := emojiSequence(text, i)
		if _, covered := s.emoji.NominalGlyph(text[i]); isEmoji && covered {
			s.emojiSpans = append(s.emojiSpans, [2]int{i, end})
		}
		i = end
	}
	if len(s.emojiSpans) == 0 {
		return spacesInTextFace(inputs, text, holdsEmoji, s.ResolveFace)
	}
	out := s.emojiScratch[:0]
	for _, in := range inputs {
		for i := in.RunStart; i < in.RunEnd; {
			end, face := in.RunEnd, in.Face
			for _, span := range s.emojiSpans {
				if span[1] <= i {
					continue
				}
				if span[0] <= i {
					end, face = min(span[1], in.RunEnd), s.emoji
				} else {
					end = min(span[0], in.RunEnd)
				}
				break
			}
			out = appendRun(out, cut(in, i, end, face))
			i = end
		}
	}
	s.emojiScratch = out
	return spacesInTextFace(out, text, holdsEmoji, s.ResolveFace)
}

// holdsEmoji reports whether f has emoji: the collection's emoji face, or a
// system one face resolution found first.
func holdsEmoji(f *font.Face) bool {
	if f == nil {
		return false
	}
	_, ok := f.NominalGlyph(emojiWitness)
	return ok
}

// spacesInTextFace gives the spaces of the runs in a face isEmoji names the
// face resolve finds for them. Face resolution leaves a space in the run beside
// it, and an emoji face's own space is as wide as an emoji.
func spacesInTextFace(inputs []shaping.Input, text []rune, isEmoji func(*font.Face) bool, resolve func(rune) *font.Face) []shaping.Input {
	inEmoji := func(in shaping.Input) bool {
		return slices.ContainsFunc(text[in.RunStart:in.RunEnd], unicode.IsSpace) && isEmoji(in.Face)
	}
	if !slices.ContainsFunc(inputs, inEmoji) {
		return inputs
	}
	out := make([]shaping.Input, 0, len(inputs)+2)
	for _, in := range inputs {
		if !inEmoji(in) {
			out = appendRun(out, in)
			continue
		}
		for i := in.RunStart; i < in.RunEnd; i++ {
			face := in.Face
			if unicode.IsSpace(text[i]) {
				face = resolve(text[i])
			}
			out = appendRun(out, cut(in, i, i+1, face))
		}
	}
	return out
}

// appendRun appends in to runs, into the last run when it continues it.
func appendRun(runs []shaping.Input, in shaping.Input) []shaping.Input {
	if n := len(runs); n > 0 {
		last := &runs[n-1]
		if last.RunEnd == in.RunStart && last.Face == in.Face && last.Direction == in.Direction &&
			last.Script == in.Script && last.Language == in.Language {
			last.RunEnd = in.RunEnd
			return runs
		}
	}
	return append(runs, in)
}

func cut(in shaping.Input, start, end int, face *font.Face) shaping.Input {
	in.RunStart, in.RunEnd, in.Face = start, end, face
	return in
}

// emojiSequence is where the emoji sequence that may start at text[i] ends, and
// whether it is one asking to be drawn as an emoji: a rune that is an emoji by
// default, one followed by the emoji variation selector, a keycap, a skin tone,
// a flag, or pictographs joined into one. A single rune that is none of these
// ends at i+1, not an emoji.
func emojiSequence(text []rune, i int) (end int, isEmoji bool) {
	end, isEmoji = emojiElement(text, i)
	for end+1 < len(text) && text[end] == zeroWidthJoiner && unicode.Is(unicode.So, text[i]) {
		next, _ := emojiElement(text, end+1)
		end, isEmoji = next, true
	}
	return end, isEmoji
}

// emojiElement is one base rune or flag of a sequence with the modifiers after
// it.
func emojiElement(text []rune, i int) (end int, isEmoji bool) {
	r := text[i]
	end = i + 1
	if isRegional(r) && end < len(text) && isRegional(text[end]) {
		return end + 1, true
	}
	isEmoji = unicode.Is(emojiPresentation, r)
	for ; end < len(text); end++ {
		switch c := text[end]; {
		case c == emojiSelector, c == keycapMark, c >= skinToneFirst && c <= skinToneLast:
			isEmoji = true
		case c >= tagFirst && c <= tagLast:
		default:
			return end, isEmoji
		}
	}
	return end, isEmoji
}

func isRegional(r rune) bool { return r >= regionalFirst && r <= regionalLast }
