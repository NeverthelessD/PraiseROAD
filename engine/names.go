package main

// 악보 파일 이름 읽기
//   사용자의 악보 이름은 대부분 "<제목><키>.jpg" 예요. 키는 사용자가 확인해 둔 값이라 가장 믿을 만해요.
//   예) 은혜C · 갈보리산위에Bb · 나의갈길다가도록G3 · 참아름다워라D2 · 구주를생각만해도g3G · 비_준비하시니 (A)-1
//       태산을넘어험곡에가도G_편곡 · 수정됨_그 날이 도적같이 (A)-1 · 어노인팅_나같은_죄인_살리신 (키 없음)

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type NameInfo struct {
	Title   string // 파일 이름의 제목 (밑줄은 띄어쓰기로)
	Norm    string // 비교용 (띄어쓰기 · 기호 없음, 소문자)
	Key     string // C, Bb, F#, Am … (없으면 "")
	Page    int    // -1, -2 … (없으면 0)
	Variant string // G3 의 3, 편곡 …
}

var (
	reExt       = regexp.MustCompile(`(?i)\.(jpe?g|png|jfif|gif|webp|heic|tiff?)$`)
	rePageWord  = regexp.MustCompile(`[_ ]?페이지[_ ]?(\d{1,2})$`)
	rePage      = regexp.MustCompile(`[-_ ]\(?(\d{1,2})\)?$`)
	reTimeSig   = regexp.MustCompile(`\s*\d/\d$|\s+\d:\d$`)
	reJamoTail  = regexp.MustCompile(`[\x{3131}-\x{318E}]+$`)
	reKeyWord   = regexp.MustCompile(`\(?\s*([A-Ga-g])\s*([#b♭♯]?)\s*(m?)\s*(?:key|Key|KEY|키)\s*\)?`)
	reParenKey  = regexp.MustCompile(`\(\s*([A-Ga-g])\s*([#b♭♯]?)\s*(m?)\s*\)`)
	reKeyTag    = regexp.MustCompile(`([\x{AC00}-\x{D7A3}])([A-G])([#b♭♯]?)[_ ]?([\x{AC00}-\x{D7A3}]{2,})$`)
	reMultiKey  = regexp.MustCompile(`([A-G])([#b♭♯]?)(?:[-~]?[A-G][#b♭♯]?)+$`)
	reTailKey   = regexp.MustCompile(`([A-G])([#b♭♯]?)(m?)[a-ln-z]?(\d{0,2})$`)
	reLowerKey  = regexp.MustCompile(`([\x{AC00}-\x{D7A3}])([a-g])(\d?)$`)
	reTagSuffix = regexp.MustCompile(`[_ ]?(편곡|악보|최종|수정|new)$`)
)

var sheetExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".jfif": true, ".gif": true, ".webp": true, ".heic": true, ".tif": true, ".tiff": true}

func isSheetFile(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "._") {
		return false
	}
	return sheetExts[strings.ToLower(filepath.Ext(name))]
}

func normKey(letter, acc, minor string) string {
	k := strings.ToUpper(letter)
	switch acc {
	case "b", "♭":
		k += "b"
	case "#", "♯":
		k += "#"
	}
	if minor == "m" {
		k += "m"
	}
	return k
}

func addVariant(ni *NameInfo, v string) {
	if v = strings.TrimSpace(v); v == "" {
		return
	}
	if ni.Variant != "" {
		ni.Variant = v + " " + ni.Variant
	} else {
		ni.Variant = v
	}
}

// keyOK: 키 앞 글자가 한글 · 띄어쓰기 · 기호 · 숫자일 때만 키로 봐요 (영어 제목 끝 글자를 키로 착각하지 않게)
func keyOK(before string) bool {
	if before == "" {
		return false
	}
	r := []rune(before)
	pr := r[len(r)-1]
	if isHangul(pr) || pr == ' ' || pr == '_' || pr == '+' || pr == ')' || pr == '-' || unicode.IsDigit(pr) {
		return true
	}
	return pr >= 'a' && pr <= 'z' && !hasLatinWord(before)
}

func parseName(file string) NameInfo {
	s := norm.NFC.String(filepath.Base(file))
	for reExt.MatchString(s) {
		s = reExt.ReplaceAllString(s, "")
	}
	s = strings.Trim(strings.TrimSpace(strings.ReplaceAll(s, "+", " ")), "_ ")
	var ni NameInfo
	for _, p := range []string{"수정됨_", "수정됨 ", "복사본 ", "사본_"} {
		s = strings.TrimPrefix(s, p)
	}
	if m := rePageWord.FindStringSubmatch(s); m != nil {
		ni.Page, _ = strconv.Atoi(m[1])
		s = strings.TrimSpace(s[:len(s)-len(m[0])])
	}
	s = reJamoTail.ReplaceAllString(s, "")
	s = strings.TrimSpace(reTimeSig.ReplaceAllString(s, ""))
	if m := reTagSuffix.FindStringSubmatch(s); m != nil {
		addVariant(&ni, m[1])
		s = strings.TrimSpace(s[:len(s)-len(m[0])])
	}
	// 끝의 쪽 번호: "-1", " (2)", "_2" (키 바로 뒤 숫자 G3 은 쪽이 아니라 버전으로 봐요)
	if m := rePage.FindStringSubmatchIndex(s); m != nil && ni.Page == 0 {
		n, _ := strconv.Atoi(s[m[2]:m[3]])
		ni.Page = n
		s = strings.TrimSpace(s[:m[0]])
	}
	cut := func(a, b int) { s = strings.TrimSpace(s[:a] + s[b:]) }
	switch {
	case reKeyWord.MatchString(s): // "A key", "(Akey)", "G키"
		m := reKeyWord.FindStringSubmatchIndex(s)
		ni.Key = normKey(s[m[2]:m[3]], s[m[4]:m[5]], s[m[6]:m[7]])
		cut(m[0], m[1])
	case reParenKey.MatchString(s): // "비_준비하시니 (A)"
		m := reParenKey.FindStringSubmatchIndex(s)
		ni.Key = normKey(s[m[2]:m[3]], s[m[4]:m[5]], s[m[6]:m[7]])
		cut(m[0], m[1])
	case reKeyTag.MatchString(s): // "왕되신주앞에F성탄", "참아름다워라D_아이자야"
		m := reKeyTag.FindStringSubmatchIndex(s)
		ni.Key = normKey(s[m[4]:m[5]], s[m[6]:m[7]], "")
		addVariant(&ni, s[m[8]:m[9]])
		s = strings.TrimSpace(s[:m[3]])
	default:
		if m := reMultiKey.FindStringSubmatchIndex(s); m != nil && m[1]-m[0] >= 2 && keyOK(s[:m[0]]) { // "C-D", "FGA", "GG"
			ni.Key = normKey(s[m[2]:m[3]], s[m[4]:m[5]], "")
			if v := s[m[0]:m[1]]; strings.Trim(v, v[:1]) != "" {
				addVariant(&ni, v)
			}
			s = strings.TrimSpace(s[:m[0]])
		} else if m := reTailKey.FindStringSubmatchIndex(s); m != nil && keyOK(s[:m[0]]) {
			ni.Key = normKey(s[m[2]:m[3]], s[m[4]:m[5]], s[m[6]:m[7]])
			if m[8] < m[9] {
				addVariant(&ni, s[m[8]:m[9]])
			}
			s = strings.TrimSpace(s[:m[0]])
			// "구주를생각만해도g3G" → 앞에 붙은 소문자 키 표시(g3) 도 지워요
			s = regexp.MustCompile(`[a-g][#b]?\d?$`).ReplaceAllString(s, "")
		} else if m := reLowerKey.FindStringSubmatchIndex(s); m != nil { // "십자가군병되어서d2"
			ni.Key = normKey(s[m[4]:m[5]], "", "")
			if m[6] < m[7] {
				addVariant(&ni, s[m[6]:m[7]])
			}
			s = strings.TrimSpace(s[:m[3]])
		}
	}
	for _, p := range []string{"어노인팅_", "마커스_", "제이어스_"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimSpace(strings.ReplaceAll(s, "_", " "))
	s = strings.Join(strings.Fields(s), " ")
	ni.Title = s
	ni.Norm = normTitle(s)
	return ni
}

func hasLatinWord(s string) bool {
	n := 0
	for _, r := range s {
		if r < 128 && unicode.IsLetter(r) {
			n++
			if n >= 3 {
				return true
			}
		} else {
			n = 0
		}
	}
	return false
}

func isHangul(r rune) bool { return r >= 0xAC00 && r <= 0xD7A3 }

// normTitle: 비교용 제목 — 한글 · 영문 · 숫자만, 소문자
func normTitle(s string) string {
	var b strings.Builder
	for _, r := range norm.NFC.String(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- 키 계산

var keyRoots = map[string]int{"C": 0, "C#": 1, "Db": 1, "D": 2, "D#": 3, "Eb": 3, "E": 4, "F": 5, "F#": 6, "Gb": 6, "G": 7, "G#": 8, "Ab": 8, "A": 9, "A#": 10, "Bb": 10, "B": 11, "Cb": 11}

// keyRoot returns 0..11 for a key name (minor keys use their relative major, so Am ≈ C).
func keyRoot(k string) (int, bool) {
	minor := strings.HasSuffix(k, "m")
	k = strings.TrimSuffix(k, "m")
	r, ok := keyRoots[k]
	if !ok {
		return 0, false
	}
	if minor {
		r = (r + 3) % 12
	}
	return r, true
}

// prettyKey: Bb → B♭, F# → F♯
func prettyKey(k string) string {
	if len(k) >= 2 && (k[1] == 'b') {
		return k[:1] + "♭" + k[2:]
	}
	if len(k) >= 2 && k[1] == '#' {
		return k[:1] + "♯" + k[2:]
	}
	return k
}
