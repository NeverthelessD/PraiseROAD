package main

// 맥 글자 인식(Vision) 결과 → 제목 · 코드 · 가사 · 빠르기 · 찬송가 번호
//   글자 인식은 줄마다 글자와 위치(0~1, 왼쪽 위 기준)를 줘요. 악보는 '코드 줄 → 오선 → 가사 줄'이 되풀이돼요.

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type OCRLine struct {
	T string  `json:"t"`
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
	C float64 `json:"c"`
}

type OCRPage struct {
	File  string    `json:"file"`
	W     int       `json:"w"`
	H     int       `json:"h"`
	Lines []OCRLine `json:"lines"`
	Error string    `json:"error,omitempty"`
}

type SheetText struct {
	Title    string
	Composer string
	Hymn     int
	Tempo    int
	Chords   []string
	Lyrics   []string // 줄마다 (띄어 쓴 음절을 붙여요)
}

var (
	reChord   = regexp.MustCompile(`^\(?([A-G])([#b♭♯]?)(maj|Maj|M|m|min|dim|aug|sus|add|°|ø|\+)?(\d{0,2})(sus\d?|add\d{1,2}|maj\d?|M\d?|[#b♭♯+-]\d{1,2}|\(?[#b♭♯]?\d{1,2}\)?)*(/([A-G])([#b♭♯]?))?\)?$`)
	reSlashOn = regexp.MustCompile(`^/([A-G])([#b♭♯]?)$`) // "/C#" (앞 코드에 붙는 베이스)
	reHymn    = regexp.MustCompile(`(?:찬송가|새찬송가|통일)\s*(\d{1,3})\s*장`)
	reTempo   = regexp.MustCompile(`(?:♩|♪|J|j|d|」)\s*[=＝]\s*(\d{2,3})`)
	reNoise   = regexp.MustCompile(`(?i)(copyright|©|\(c\)|all rights|used by|permission|www\.|\.com|\.co\.kr|distributed|administered|music by|words? by|arranged|arr\.|ccli|역$|편곡|작사|작곡|^tov|music$)`)
)

func isChordToken(t string) bool {
	t = strings.Trim(t, "|:.,")
	if t == "" {
		return false
	}
	return reChord.MatchString(t) || reSlashOn.MatchString(t)
}

func normChord(t string) string {
	t = strings.Trim(t, "|:.,()")
	t = strings.NewReplacer("♭", "b", "♯", "#").Replace(t)
	return t
}

func hangulCount(s string) int {
	n := 0
	for _, r := range s {
		if isHangul(r) {
			n++
		}
	}
	return n
}

// chordLine: 띄어 쓴 낱말 대부분이 코드면 코드 줄이에요
func chordTokens(s string) ([]string, bool) {
	f := strings.Fields(s)
	if len(f) == 0 || hangulCount(s) > 0 {
		return nil, false
	}
	var out []string
	bad := 0
	for _, t := range f {
		if isChordToken(t) {
			out = append(out, normChord(t))
		} else if strings.Trim(t, "|:.,-") != "" {
			bad++
		}
	}
	if len(out) == 0 || bad*2 > len(out) {
		return nil, false
	}
	return out, true
}

// squeezeLyric: "감 사 해 요 - 주 님 의 사 랑 —" → "감사해요 주님의사랑"
func squeezeLyric(s string) string {
	s = strings.NewReplacer("—", " ", "–", " ", "-", " ", "_", " ", "~", " ").Replace(s)
	var b strings.Builder
	words := strings.Fields(s)
	for i, w := range words {
		if i > 0 {
			prev := []rune(words[i-1])
			cur := []rune(w)
			// 한 글자씩 띄어 쓴 음절은 붙이고, 두 글자 이상 덩어리 사이는 띄어요
			if !(len(prev) <= 2 && len(cur) <= 2) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(w)
	}
	return strings.TrimSpace(b.String())
}

// squeezeTitle: 글자 사이를 띄운 제목("은 혜", "감 사 해 요")은 붙여요
func squeezeTitle(t string) string {
	f := strings.Fields(t)
	single := 0
	for _, w := range f {
		if len([]rune(w)) == 1 {
			single++
		}
	}
	if len(f) >= 2 && single*10 >= len(f)*7 {
		return strings.Join(f, "")
	}
	return strings.Join(f, " ")
}

func parseSheet(pages []OCRPage) SheetText {
	var st SheetText
	for pi, pg := range pages {
		lines := append([]OCRLine(nil), pg.Lines...)
		sort.SliceStable(lines, func(i, j int) bool {
			if d := lines[i].Y - lines[j].Y; d < -0.006 || d > 0.006 {
				return lines[i].Y < lines[j].Y
			}
			return lines[i].X < lines[j].X
		})
		// 제목: 첫 쪽 위 18% 안에서 가장 큰 한글 줄
		titleIdx := -1
		if pi == 0 {
			best := 0.0
			for i, l := range lines {
				if l.Y < 0.18 && hangulCount(l.T) >= 1 && l.H > best && !reNoise.MatchString(l.T) && !reHymn.MatchString(l.T) {
					best, titleIdx = l.H, i
				}
			}
			if titleIdx >= 0 {
				st.Title = squeezeTitle(lines[titleIdx].T)
			}
		}
		// 가사 줄 높이 기준 (가장 흔한 한글 줄 높이)
		var hs []float64
		for _, l := range lines {
			if hangulCount(l.T) >= 2 {
				hs = append(hs, l.H)
			}
		}
		sort.Float64s(hs)
		medH := 0.0
		if len(hs) > 0 {
			medH = hs[len(hs)/2]
		}
		for i, l := range lines {
			t := strings.TrimSpace(l.T)
			if t == "" || i == titleIdx {
				continue
			}
			// 둘째 쪽부터: 위쪽에 되풀이된 제목 · 작곡자는 건너뛰어요
			if pi > 0 && l.Y < 0.18 && (normTitle(t) == normTitle(st.Title) || (st.Composer != "" && normTitle(t) == normTitle(st.Composer)) || (medH > 0 && l.H > medH*1.4)) {
				continue
			}
			if m := reHymn.FindStringSubmatch(t); m != nil {
				st.Hymn, _ = strconv.Atoi(m[1])
				continue
			}
			if m := reTempo.FindStringSubmatch(t); m != nil && st.Tempo == 0 {
				st.Tempo, _ = strconv.Atoi(m[1])
				if hangulCount(t) == 0 {
					continue
				}
			}
			if cs, ok := chordTokens(t); ok {
				st.Chords = append(st.Chords, cs...)
				continue
			}
			if reNoise.MatchString(t) {
				if pi == 0 && l.Y < 0.2 && st.Composer == "" && hangulCount(t) > 0 {
					st.Composer = strings.TrimSpace(reNoise.ReplaceAllString(t, ""))
				}
				continue
			}
			hc := hangulCount(t)
			if hc == 0 {
				continue
			}
			// 위쪽 오른편의 짧은 이름 = 작곡자
			if pi == 0 && l.Y < 0.2 && l.X > 0.55 && hc <= 6 && st.Composer == "" {
				st.Composer = strings.TrimSpace(t)
				continue
			}
			// 너무 크거나 작은 글자(제목 · 쪽 번호 · 작은 설명)는 가사에서 빼요
			if medH > 0 && (l.H > medH*1.8 || l.H < medH*0.5) {
				continue
			}
			if ly := squeezeLyric(t); ly != "" {
				st.Lyrics = append(st.Lyrics, ly)
			}
		}
	}
	st.Chords = dedupeRun(st.Chords)
	return st
}

func dedupeRun(xs []string) []string {
	var out []string
	for _, x := range xs {
		if len(out) == 0 || out[len(out)-1] != x {
			out = append(out, x)
		}
	}
	return out
}

// chordRoot: "F#m7/C#" → 6, true
func chordRoot(c string) (int, bool, bool) {
	c = normChord(c)
	if c == "" || c[0] == '/' {
		return 0, false, false
	}
	k := c[:1]
	rest := c[1:]
	if len(rest) > 0 && (rest[0] == 'b' || rest[0] == '#') {
		k += rest[:1]
		rest = rest[1:]
	}
	r, ok := keyRoots[k]
	minor := strings.HasPrefix(rest, "m") && !strings.HasPrefix(rest, "maj")
	return r, minor, ok
}

var rootNames = []string{"C", "Db", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}

// guessKey: 마지막 코드(대개 으뜸화음) · 첫 코드 · 가장 많이 나온 코드로 키를 짐작해요
func guessKey(chords []string) string {
	if len(chords) < 3 {
		return ""
	}
	count := map[int]int{}
	for _, c := range chords {
		if r, minor, ok := chordRoot(c); ok && !minor {
			count[r]++
		}
	}
	last, lm, ok1 := chordRoot(chords[len(chords)-1])
	first, fm, ok2 := chordRoot(chords[0])
	if ok1 && ok2 && last == first && lm == fm {
		if lm {
			return rootNames[last] + "m"
		}
		return rootNames[last]
	}
	if ok1 && !lm && count[last] >= 2 {
		return rootNames[last]
	}
	if ok2 && !fm && count[first] >= 2 {
		return rootNames[first]
	}
	best, bn := -1, 0
	for r, n := range count {
		if n > bn {
			best, bn = r, n
		}
	}
	if best >= 0 {
		return rootNames[best]
	}
	return ""
}

func sameKey(a, b string) bool {
	ra, ok1 := keyRoot(a)
	rb, ok2 := keyRoot(b)
	return ok1 && ok2 && ra == rb
}

// lyricText: 가사 줄을 한 덩어리로 (주제 찾기용)
func lyricText(ls []string) string { return strings.Join(ls, " ") }

func onlyLetters(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
