package main

// 주제 사전 — 맥 안의 AI 가 없어도 콘티를 만들 수 있게, 찬양 가사에 자주 나오는 낱말로 주제를 찾아요.

import (
	"sort"
	"strings"
)

type Theme struct {
	Name  string
	Words []string
}

var themeDict = []Theme{
	{"감사", []string{"감사"}},
	{"은혜", []string{"은혜", "은총", "긍휼", "자비"}},
	{"십자가", []string{"십자가", "갈보리", "골고다", "못 박", "가시관", "고난"}},
	{"보혈", []string{"보혈", "피 흘", "흘리신 피", "그 피", "보배로운 피", "씻기"}},
	{"성령", []string{"성령", "임재", "기름 부", "기름부", "불 같", "생수", "바람"}},
	{"회개", []string{"회개", "용서", "죄인", "죄를", "죄에서", "돌아가", "상한 마음", "깨끗"}},
	{"소망", []string{"소망", "희망", "바라보", "기대"}},
	{"천국", []string{"천국", "하늘나라", "하늘 나라", "본향", "저 높은", "영원한 나라", "새 예루살렘", "그 날", "다시 오"}},
	{"사랑", []string{"사랑"}},
	{"경배", []string{"경배", "높임", "높이", "영광", "거룩", "왕이신", "만왕", "엎드", "존귀", "찬양하"}},
	{"결단", []string{"따르", "드리", "헌신", "순종", "결단", "가리라", "살리라", "나아가", "주께 드", "내 삶", "제물"}},
	{"평안", []string{"평안", "평강", "쉼", "위로", "안식", "품에", "안기", "눈물"}},
	{"믿음", []string{"믿음", "믿으", "신뢰", "의지", "신실"}},
	{"기도", []string{"기도", "부르짖", "간구", "응답"}},
	{"기쁨", []string{"기쁨", "기뻐", "즐거", "춤", "노래하", "환호"}},
	{"인도", []string{"인도", "목자", "길 되", "갈 길", "나의 길", "동행", "함께 하"}},
	{"치유", []string{"치유", "고치", "회복", "새 힘", "일으키"}},
	{"복음", []string{"복음", "열방", "전하", "땅 끝", "땅끝", "민족", "구원"}},
	{"교회", []string{"교회", "하나 되", "형제", "자매", "공동체"}},
	{"성탄", []string{"성탄", "베들레헴", "구유", "아기 예수", "목자들", "탄생", "임마누엘", "기쁘다 구주"}},
	{"부활", []string{"부활", "다시 사", "살아나", "사망 권세", "무덤"}},
	{"창조", []string{"창조", "하늘과 땅", "만물", "온 땅", "자연"}},
}

var themeNames = func() map[string]bool {
	m := map[string]bool{}
	for _, t := range themeDict {
		m[t.Name] = true
	}
	return m
}()

// compact: 띄어쓰기를 없애 비교해요 (악보 가사는 띄어쓰기가 들쭉날쭉해서)
func compact(s string) string { return strings.Join(strings.Fields(s), "") }

// themeScores counts dictionary words in text. title hits count three times.
func themeScores(title, text string) map[string]float64 {
	ct, cx := compact(title), compact(text)
	out := map[string]float64{}
	for _, th := range themeDict {
		for _, w := range th.Words {
			cw := compact(w)
			if cw == "" {
				continue
			}
			n := float64(strings.Count(cx, cw))
			if strings.Contains(ct, cw) {
				n += 3
			}
			if n > 0 {
				out[th.Name] += n
			}
		}
	}
	return out
}

// pickThemes: 점수가 높은 주제 3~4개
func pickThemes(sc map[string]float64, max int) []string {
	type kv struct {
		k string
		v float64
	}
	var xs []kv
	for k, v := range sc {
		if v >= 2 {
			xs = append(xs, kv{k, v})
		}
	}
	sort.Slice(xs, func(i, j int) bool {
		if xs[i].v != xs[j].v {
			return xs[i].v > xs[j].v
		}
		return xs[i].k < xs[j].k
	})
	var out []string
	for i, x := range xs {
		if i >= max {
			break
		}
		out = append(out, x.k)
	}
	return out
}

// guessFeel: 빠르기 표시가 있으면 그것으로, 없으면 주제로 짐작해요 (fast | mid | slow)
func guessFeel(tempo int, themes []string, text string) string {
	if tempo > 0 {
		switch {
		case tempo >= 100:
			return "fast"
		case tempo <= 78:
			return "slow"
		default:
			return "mid"
		}
	}
	has := map[string]bool{}
	for _, t := range themes {
		has[t] = true
	}
	c := compact(text)
	if has["기쁨"] || strings.Contains(c, "찬양하라") || strings.Contains(c, "외치") || strings.Contains(c, "손뼉") || strings.Contains(c, "춤") {
		return "fast"
	}
	if has["십자가"] || has["보혈"] || has["회개"] || has["평안"] {
		return "slow"
	}
	return "mid"
}

var feelLabel = map[string]string{"fast": "빠르게", "mid": "보통", "slow": "느리게"}

// ---------------------------------------------------------------- 주제 글 읽기

var stopWords = map[string]bool{"예배": true, "하는": true, "있는": true, "모든": true, "우리": true, "주의": true, "주님": true, "하나님": true,
	"예수": true, "그리고": true, "위한": true, "통해": true, "대한": true, "이번": true, "주일": true, "말씀": true, "찬양": true, "고백": true, "고백하는": true}

type Topic struct {
	Themes map[string]float64 `json:"themes"` // 주제 → 무게
	Words  []string           `json:"words"`  // 가사에서 찾을 낱말
}

func analyzeTopic(text, verse string) Topic {
	tp := Topic{Themes: map[string]float64{}}
	sc := themeScores("", text+" "+verse)
	for k, v := range sc {
		tp.Themes[k] = 1 + v*0.3
	}
	// 주제 이름을 그대로 쓴 경우 (예: "감사와 은혜")
	for _, th := range themeDict {
		if strings.Contains(text, th.Name) {
			tp.Themes[th.Name] += 1
		}
	}
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(text, func(r rune) bool { return !isHangul(r) }) {
		w := trimJosa(f)
		if len([]rune(w)) >= 2 && !stopWords[w] && !seen[w] {
			seen[w] = true
			tp.Words = append(tp.Words, w)
		}
	}
	verseThemes(verse, tp.Themes)
	return tp
}

// trimJosa: "은혜였음을" → "은혜", "감사와" → "감사" (흔한 조사 · 어미만 짧게 떼어요)
func trimJosa(w string) string {
	for _, suf := range []string{"였음을", "이었음을", "였음", "으로", "에서", "에게", "와", "과", "을", "를", "이", "가", "은", "는", "의", "도", "로", "에", "였소", "이다", "하는", "한"} {
		if strings.HasSuffix(w, suf) && len([]rune(w))-len([]rune(suf)) >= 2 {
			return strings.TrimSuffix(w, suf)
		}
	}
	return w
}

// verseThemes: 자주 쓰는 본문 몇 곳은 주제를 더해 줘요
func verseThemes(verse string, th map[string]float64) {
	v := compact(verse)
	add := func(names ...string) {
		for _, n := range names {
			th[n] += 0.8
		}
	}
	switch {
	case strings.HasPrefix(v, "시편100") || strings.HasPrefix(v, "시100"):
		add("감사", "경배", "기쁨")
	case strings.HasPrefix(v, "시편23") || strings.HasPrefix(v, "시23"):
		add("인도", "평안")
	case strings.HasPrefix(v, "요한복음3:16") || strings.HasPrefix(v, "요3:16"):
		add("사랑", "십자가", "복음")
	case strings.HasPrefix(v, "사도행전2") || strings.HasPrefix(v, "행2"):
		add("성령", "교회")
	case strings.HasPrefix(v, "누가복음2") || strings.HasPrefix(v, "눅2"):
		add("성탄")
	case strings.HasPrefix(v, "고린도전서13") || strings.HasPrefix(v, "고전13"):
		add("사랑")
	case strings.HasPrefix(v, "로마서8") || strings.HasPrefix(v, "롬8"):
		add("성령", "소망", "사랑")
	}
}
