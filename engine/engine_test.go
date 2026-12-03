package main

import (
	"strings"
	"testing"
)

func TestParseName(t *testing.T) {
	cases := []struct{ in, title, key string; page int }{
		{"은혜C.jpg", "은혜", "C", 0},
		{"갈보리산위에Bb.jpg", "갈보리산위에", "Bb", 0},
		{"값비싼향유를주께드린Ab.jpg", "값비싼향유를주께드린", "Ab", 0},
		{"나의갈길다가도록G3.jpg", "나의갈길다가도록", "G", 0},
		{"구주를생각만해도g3G.jpg", "구주를생각만해도", "G", 0},
		{"비_준비하시니 (A)-1.png", "비 준비하시니", "A", 1},
		{"수정됨_그 날이 도적같이 (A)-1.jpg", "그 날이 도적같이", "A", 1},
		{"태산을넘어험곡에가도G_편곡.jpg", "태산을넘어험곡에가도", "G", 0},
		{"어노인팅_나같은_죄인_살리신.jpg", "나같은 죄인 살리신", "", 0},
		{"하나님의_은혜E-1.png", "하나님의 은혜", "E", 1},
		{"내_영혼에_햇빛_비치니+(Akey).jpg", "내 영혼에 햇빛 비치니", "A", 0},
		{"하나님의 열심 멜로디 A key_페이지_2.jpg", "하나님의 열심 멜로디", "A", 2},
		{"왕되신주앞에F성탄.jpg", "왕되신주앞에", "F", 0},
		{"십자가군병되어서d2.png", "십자가군병되어서", "D", 0},
		{"주님한분만을위하여E.jpg.png", "주님한분만을위하여", "E", 0},
		{"그사랑GG.jpg", "그사랑", "G", 0},
		{"내가소망하는아버지나라Bbn.jpg", "내가소망하는아버지나라", "Bb", 0},
		{"예수를나의구주삼고C 4:4.jpeg", "예수를나의구주삼고", "C", 0},
		{"Amazing Grace.jpg", "Amazing Grace", "", 0},
	}
	for _, c := range cases {
		ni := parseName(c.in)
		if ni.Title != c.title || ni.Key != c.key || ni.Page != c.page {
			t.Errorf("%s → %q %q p%d (want %q %q p%d)", c.in, ni.Title, ni.Key, ni.Page, c.title, c.key, c.page)
		}
	}
}

// 은혜C.jpg 를 맥 글자 인식이 읽었을 때와 비슷한 줄들
func sampleOCR() OCRPage {
	return OCRPage{File: "은혜C.jpg", W: 780, H: 950, Lines: []OCRLine{
		{T: "은 혜", X: 0.45, Y: 0.02, W: 0.1, H: 0.05},
		{T: "손경민", X: 0.88, Y: 0.07, W: 0.08, H: 0.02},
		{T: "♩=68", X: 0.08, Y: 0.1, W: 0.05, H: 0.015},
		{T: "C G/B Am7 G/B", X: 0.3, Y: 0.12, W: 0.5, H: 0.015},
		{T: "내 가 누 려 왔 던 모 든 것 들 이", X: 0.2, Y: 0.2, W: 0.7, H: 0.02},
		{T: "C G/B Am7 C/E F C/E Dm7 F/G", X: 0.05, Y: 0.3, W: 0.9, H: 0.015},
		{T: "당 연 한 것 아 니 라 은 혜 였 소", X: 0.05, Y: 0.4, W: 0.8, H: 0.02},
		{T: "모 든 것 이 은 혜 은 혜 였 소", X: 0.05, Y: 0.6, W: 0.8, H: 0.02},
		{T: "F F/G C", X: 0.05, Y: 0.7, W: 0.5, H: 0.015},
	}}
}

func TestParseSheet(t *testing.T) {
	st := parseSheet([]OCRPage{sampleOCR()})
	if st.Title != "은혜" || st.Composer != "손경민" || st.Tempo != 68 {
		t.Fatalf("title/composer/tempo: %q %q %d", st.Title, st.Composer, st.Tempo)
	}
	if len(st.Chords) < 8 || st.Chords[0] != "C" || st.Chords[len(st.Chords)-1] != "C" {
		t.Fatalf("chords: %v", st.Chords)
	}
	if guessKey(st.Chords) != "C" {
		t.Fatalf("guessKey: %s", guessKey(st.Chords))
	}
	if len(st.Lyrics) != 3 || !strings.Contains(st.Lyrics[1], "은혜였소") {
		t.Fatalf("lyrics: %q", st.Lyrics)
	}
	p2 := sampleOCR()
	p2.Lines = append([]OCRLine{{T: "은 혜", X: 0.45, Y: 0.02, W: 0.1, H: 0.05}, {T: "손경민", X: 0.88, Y: 0.07, W: 0.08, H: 0.02}}, p2.Lines[3:]...)
	st2 := parseSheet([]OCRPage{sampleOCR(), p2})
	for _, l := range st2.Lyrics {
		if strings.Contains(l, "손경민") || l == "은혜" {
			t.Fatalf("page 2 title/composer in lyrics: %q", st2.Lyrics)
		}
	}
	s := &Song{Group: normTitle("은혜"), NameTitle: "은혜", Title: "은혜", Key: "C", NameKey: "C", Files: []SheetFile{{Rel: "은혜C.jpg"}}}
	applyOCR(s, []OCRPage{sampleOCR()})
	if s.Title != "은혜" || s.Status != "ok" || s.Feel != "slow" || s.Themes[0] != "은혜" {
		t.Fatalf("applyOCR: %+v", s)
	}
}

func TestChordTokens(t *testing.T) {
	for _, c := range []string{"C", "G/B", "Am7", "F#m7", "Bbmaj7", "Dmaj7", "D#dim", "Csus4", "B♭", "C7", "Em/G", "/C#", "A7(b9)"} {
		if !isChordToken(c) {
			t.Errorf("chord %q not recognised", c)
		}
	}
	for _, c := range []string{"Copyright", "All", "Music", "Hoffman"} {
		if isChordToken(c) {
			t.Errorf("%q should not be a chord", c)
		}
	}
}

func lib(songs ...*Song) []*Song {
	for _, s := range songs {
		s.ID = songID(s.Group, s.Key, "")
		s.ReadAt = 1
		s.Status = "ok"
		s.Files = []SheetFile{{Rel: s.Title + s.Key + ".jpg"}}
	}
	return songs
}

func TestBuildConti(t *testing.T) {
	all := lib(
		&Song{Title: "감사함으로", Group: "감사함으로", Key: "G", Feel: "fast", Themes: []string{"감사", "경배"}, Lyrics: []string{"감사함으로 그 문에 들어가며"}},
		&Song{Title: "감사해요", Group: "감사해요", Key: "D", Feel: "mid", Themes: []string{"감사", "사랑"}, Lyrics: []string{"감사해요 주님의 사랑"}},
		&Song{Title: "나의 소망", Group: "나의소망", Key: "D", Feel: "mid", Themes: []string{"소망"}, Lyrics: []string{"나의 소망은 나의 바램은"}},
		&Song{Title: "은혜", Group: "은혜", Key: "C", Feel: "slow", Themes: []string{"은혜", "감사"}, Lyrics: []string{"모든 것이 은혜 은혜였소"}},
		&Song{Title: "주의 친절한 팔에 안기세", Group: "주의친절한팔에안기세", Key: "F", Feel: "slow", Themes: []string{"평안", "믿음"}, Lyrics: []string{"영원하신 팔에 안기세"}},
		&Song{Title: "성령이여 오소서", Group: "성령이여오소서", Key: "A", Feel: "slow", Themes: []string{"성령"}, Lyrics: []string{"성령이여 임하소서"}},
		&Song{Title: "기뻐하며 왕께", Group: "기뻐하며왕께", Key: "E", Feel: "fast", Themes: []string{"기쁨"}, Lyrics: []string{"기뻐하며 노래해"}},
	)
	tp := analyzeTopic("감사와 은혜 — 지나온 모든 순간이 주의 은혜였음을 고백하는 예배", "시편 100:4")
	if tp.Themes["감사"] == 0 || tp.Themes["은혜"] == 0 {
		t.Fatalf("topic: %+v", tp)
	}
	out, err := buildConti(all, MakeReq{Topic: "감사와 은혜", Count: 5, Kind: "주일 예배"}, tp, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 5 || out[0].Title != "감사함으로" {
		t.Fatalf("conti: %+v", out)
	}
	seen := map[string]bool{}
	hasGrace := false
	for _, s := range out {
		if seen[s.ID] {
			t.Fatalf("same song twice")
		}
		seen[s.ID] = true
		if s.Title == "은혜" {
			hasGrace = true
		}
		t.Logf("%s %s %s %s · %s | %s %s", s.Role, s.Title, s.Key, s.FeelText, s.Why, s.Link, s.LinkNote)
	}
	if !hasGrace {
		t.Fatalf("은혜 should be chosen")
	}
	if out[len(out)-1].Link != "" || out[0].Link == "" {
		t.Fatalf("links: %+v", out)
	}
	if linkNote("D", "C", "경배") == "" || keyFlow("G", "D") < 0.8 || keyFlow("D", "D") != 1 {
		t.Fatal("key flow")
	}
	if fallbackTitle("감사와 은혜 — 지나온") != "감사와 은혜" {
		t.Fatal(fallbackTitle("감사와 은혜 — 지나온"))
	}
}
