package main

// 콘티 만들기
//   1) 주제 글 → 주제 무게 + 찾을 낱말 (맥 안의 AI 가 있으면 주제를 더 잘 골라요)
//   2) 곡마다 주제와 얼마나 닿는지 점수
//   3) 자리(여는 찬양 → 고백 → 경배 → 응답)마다 빠르기가 맞고, 키가 자연스럽게 이어지는 순서를 찾아요 (빔 탐색)
//   4) 곡마다 고른 까닭 · 곡 사이 키 연결 안내 (AI 가 있으면 문장을 다듬어요)

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type ContiSong struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Key      string   `json:"key"`
	Feel     string   `json:"feel"`
	FeelText string   `json:"feelText"`
	Role     string   `json:"role"`
	Chords   string   `json:"chords"`
	Why      string   `json:"why"`
	Link     string   `json:"link,omitempty"`     // 다음 곡으로: "G → D"
	LinkNote string   `json:"linkNote,omitempty"` // "5도 아래, 바로 이어 부르기 좋아요"
	Themes   []string `json:"themes"`
	Pages    int      `json:"pages"`
	Hymn     int      `json:"hymn,omitempty"`
	Tempo    int      `json:"tempo,omitempty"`
	Versions []string `json:"versions,omitempty"` // 다른 키 버전
}

type Conti struct {
	ID      string      `json:"id"`
	Title   string      `json:"title"`
	Topic   string      `json:"topic"`
	Verse   string      `json:"verse"`
	Kind    string      `json:"kind"`
	Date    string      `json:"date"` // 예배 날짜 2026-12-07
	Count   int         `json:"count"`
	Songs   []ContiSong `json:"songs"`
	Minutes int         `json:"minutes"`
	AI      bool        `json:"ai"`
	Created int64       `json:"created"`
	Updated int64       `json:"updated"`
	Saved   bool        `json:"saved"`
}

// ---------------------------------------------------------------- 자리

type slot struct {
	Role string
	Feel string
}

func slotsFor(n int, kind string) []slot {
	var s []slot
	switch {
	case n <= 3:
		s = []slot{{"여는 찬양", "fast"}, {"고백", "mid"}, {"경배", "slow"}}
	case n == 4:
		s = []slot{{"여는 찬양", "fast"}, {"고백", "mid"}, {"경배", "slow"}, {"응답", "slow"}}
	case n == 5:
		s = []slot{{"여는 찬양", "fast"}, {"고백", "mid"}, {"고백", "mid"}, {"경배", "slow"}, {"응답", "slow"}}
	case n == 6:
		s = []slot{{"여는 찬양", "fast"}, {"여는 찬양", "fast"}, {"고백", "mid"}, {"고백", "mid"}, {"경배", "slow"}, {"응답", "slow"}}
	default:
		s = []slot{{"여는 찬양", "fast"}, {"여는 찬양", "fast"}, {"고백", "mid"}, {"고백", "mid"}, {"경배", "slow"}, {"경배", "slow"}, {"응답", "slow"}}
	}
	if kind == "새벽 예배" || kind == "금요 기도회" {
		for i := range s {
			if s[i].Feel == "fast" {
				s[i].Feel = "mid"
			}
		}
		if kind == "금요 기도회" && len(s) > 3 {
			s[len(s)-2].Role = "기도"
		}
	}
	return s
}

func feelFit(want, got string) float64 {
	if want == got {
		return 1
	}
	if want == "mid" || got == "mid" {
		return 0.45
	}
	return 0
}

// ---------------------------------------------------------------- 키 연결

func keyStep(a, b string) (int, bool) {
	ra, ok1 := keyRoot(a)
	rb, ok2 := keyRoot(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return ((rb - ra) % 12 + 12) % 12, true
}

func keyFlow(a, b string) float64 {
	d, ok := keyStep(a, b)
	if !ok {
		return 0.35
	}
	switch d {
	case 0:
		return 1
	case 5, 7:
		return 0.9
	case 10:
		return 0.8 // 한 음 내려 차분하게
	case 2:
		return 0.7
	case 1:
		return 0.6 // 반음 올려 끌어올리기
	case 3, 9:
		return 0.45
	default:
		return 0.25
	}
}

func linkNote(a, b string, nextRole string) string {
	d, ok := keyStep(a, b)
	if !ok {
		return "키를 몰라서 악보를 보고 이어 주세요"
	}
	switch d {
	case 0:
		return "같은 키, 쉬지 않고 이어 부르기 좋아요"
	case 7:
		return "5도 위, 자연스럽게 이어져요"
	case 5:
		if nextRole == "응답" || nextRole == "경배" {
			return "4도 위, 안정감 있게 마무리로 넘어가요"
		}
		return "5도 아래, 바로 이어 부르기 좋아요"
	case 10:
		return "한 음 내려 분위기를 차분하게 · 간주 2~4마디"
	case 2:
		return "한 음 올려 분위기를 끌어올려요 · 간주 2마디"
	case 1:
		return "반음 올려 힘 있게 · 마지막 화음 뒤 바로"
	case 11:
		return "반음 내려요 · 짧은 간주로 이어 주세요"
	default:
		return "키가 멀어요 · 간주 4마디로 새 키를 들려 주세요"
	}
}

// ---------------------------------------------------------------- 점수

type cand struct {
	s     *Song
	rel   float64 // 주제와 닿는 정도 (0~)
	hits  []string
	group string
}

func relevance(s *Song, tp Topic) (float64, []string) {
	text := compact(s.Title + " " + lyricText(s.Lyrics))
	sc := 0.0
	var hits []string
	themeSet := map[string]int{}
	for i, t := range s.Themes {
		themeSet[t] = i
	}
	for th, w := range tp.Themes {
		if i, ok := themeSet[th]; ok {
			sc += w * (1.2 - 0.2*float64(i))
			hits = append(hits, th)
		}
	}
	// 사전 점수도 조금 (AI 가 고른 주제에 빠졌어도 가사에 많이 나오면)
	ds := themeScores(s.Title, lyricText(s.Lyrics))
	for th, w := range tp.Themes {
		if v := ds[th]; v > 0 {
			sc += w * math.Min(v, 4) * 0.12
		}
	}
	for _, wd := range tp.Words {
		if n := strings.Count(text, compact(wd)); n > 0 {
			sc += 0.4 * math.Min(float64(n), 3)
			hits = append(hits, wd)
		}
	}
	return sc, uniq(hits)
}

func uniq(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

type MakeReq struct {
	Topic   string   `json:"topic"`
	Verse   string   `json:"verse"`
	Count   int      `json:"count"`
	Kind    string   `json:"kind"`
	Date    string   `json:"date"`
	Exclude []string `json:"exclude"` // '다시 만들기': 지난 결과의 곡을 덜 고르기
	Keep    []string `json:"keep"`
}

// buildConti chooses songs. recent: 최근 4주에 부른 곡 묶음(group) → 덜 고르기
func buildConti(all []*Song, req MakeReq, tp Topic, recent map[string]bool) ([]ContiSong, error) {
	slots := slotsFor(req.Count, req.Kind)
	exclude := map[string]bool{}
	for _, id := range req.Exclude {
		exclude[id] = true
	}
	var cands []cand
	byGroup := map[string][]*Song{}
	for _, s := range all {
		if s.ReadAt == 0 && s.Status == "new" {
			continue
		}
		byGroup[s.Group] = append(byGroup[s.Group], s)
	}
	for _, s := range all {
		if s.ReadAt == 0 && s.Status == "new" {
			continue
		}
		rel, hits := relevance(s, tp)
		if recent[s.Group] {
			rel -= 1.2
		}
		if exclude[s.ID] {
			rel -= 2.5
		}
		if s.Key == "" {
			rel -= 0.5
		}
		cands = append(cands, cand{s: s, rel: rel, hits: hits, group: s.Group})
	}
	if len(cands) < len(slots) {
		return nil, fmt.Errorf("곡이 %d곡뿐이라 %d곡 콘티를 만들 수 없어요. 악보를 먼저 읽어 주세요", len(cands), len(slots))
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].rel > cands[j].rel })
	pool := cands
	if len(pool) > 60 {
		pool = pool[:60]
	}
	maxRel := math.Max(pool[0].rel, 1)

	type state struct {
		seq   []int
		score float64
		used  map[string]bool
	}
	beam := []state{{used: map[string]bool{}}}
	for si, sl := range slots {
		var next []state
		weight := 1.0
		if sl.Role == "경배" {
			weight = 1.3
		}
		for _, st := range beam {
			for ci, c := range pool {
				if st.used[c.group] {
					continue
				}
				sc := st.score + weight*3*(c.rel/maxRel) + 1.2*feelFit(sl.Feel, c.s.Feel)
				if si > 0 {
					prev := pool[st.seq[len(st.seq)-1]]
					sc += 1.4 * keyFlow(prev.s.Key, c.s.Key)
					// 같은 키가 세 곡 넘게 이어지면 지루해요
					if len(st.seq) >= 2 && sameKey(prev.s.Key, c.s.Key) && sameKey(pool[st.seq[len(st.seq)-2]].s.Key, c.s.Key) {
						sc -= 0.9
					}
				}
				used := make(map[string]bool, len(st.used)+1)
				for k := range st.used {
					used[k] = true
				}
				used[c.group] = true
				next = append(next, state{seq: append(append([]int(nil), st.seq...), ci), score: sc, used: used})
			}
		}
		sort.Slice(next, func(i, j int) bool { return next[i].score > next[j].score })
		if len(next) > 160 {
			next = next[:160]
		}
		beam = next
	}
	if len(beam) == 0 {
		return nil, errors.New("콘티를 만들지 못했어요")
	}
	best := beam[0]
	var out []ContiSong
	for i, ci := range best.seq {
		c := pool[ci]
		// 같은 곡의 다른 키 버전 중 앞뒤 곡과 더 잘 이어지는 것이 있으면 바꿔요
		s := c.s
		if vs := byGroup[c.group]; len(vs) > 1 && i > 0 {
			prevKey := out[i-1].Key
			bestV, bestF := s, keyFlow(prevKey, s.Key)
			for _, v := range vs {
				if f := keyFlow(prevKey, v.Key); f > bestF+0.05 {
					bestV, bestF = v, f
				}
			}
			s = bestV
		}
		var vers []string
		for _, v := range byGroup[c.group] {
			if v.ID != s.ID && v.Key != "" {
				vers = append(vers, prettyKey(v.Key))
			}
		}
		out = append(out, ContiSong{ID: s.ID, Title: s.Title, Key: s.Key, Feel: s.Feel, FeelText: feelText(s), Role: slots[i].Role,
			Chords: chordSummary(s.Chords), Themes: s.Themes, Pages: len(s.Files), Hymn: s.Hymn, Tempo: s.Tempo, Versions: vers,
			Why: templateWhy(s, c.hits, slots[i].Role, i, tp)})
	}
	fillLinks(out)
	return out, nil
}

func fillLinks(out []ContiSong) {
	for i := range out {
		out[i].Link, out[i].LinkNote = "", ""
		if i+1 < len(out) {
			out[i].Link = prettyKey(orQ(out[i].Key)) + " → " + prettyKey(orQ(out[i+1].Key))
			if sameKey(out[i].Key, out[i+1].Key) {
				out[i].Link = prettyKey(out[i].Key) + " = " + prettyKey(out[i+1].Key)
			}
			out[i].LinkNote = linkNote(out[i].Key, out[i+1].Key, out[i+1].Role)
		}
	}
}

func orQ(k string) string {
	if k == "" {
		return "?"
	}
	return k
}

func feelText(s *Song) string {
	t := feelLabel[s.Feel]
	if s.Tempo > 0 {
		t += fmt.Sprintf(" ♩=%d", s.Tempo)
	}
	return t
}

func chordSummary(cs []string) string {
	seen := map[string]bool{}
	var out []string
	for _, c := range cs {
		if !seen[c] {
			seen[c] = true
			out = append(out, prettyChord(c))
		}
		if len(out) >= 7 {
			break
		}
	}
	return strings.Join(out, "  ")
}

var reFlat = regexp.MustCompile(`([A-G])b`)

func prettyChord(c string) string {
	return reFlat.ReplaceAllString(strings.ReplaceAll(c, "#", "♯"), "$1♭")
}

func templateWhy(s *Song, hits []string, role string, i int, tp Topic) string {
	var themeHits []string
	for _, h := range hits {
		if themeNames[h] {
			themeHits = append(themeHits, h)
		}
	}
	var parts []string
	if s.Hymn > 0 {
		parts = append(parts, fmt.Sprintf("찬송가 %d장.", s.Hymn))
	}
	if len(themeHits) > 0 {
		parts = append(parts, "‘"+strings.Join(themeHits[:min(2, len(themeHits))], "’ · ‘")+"’의 고백이 담긴 곡이에요.")
	} else if len(hits) > 0 {
		parts = append(parts, "가사에 담긴 ‘"+hits[0]+"’의 고백이 주제와 닿아 있어요.")
	} else {
		parts = append(parts, "흐름과 키가 잘 맞아서 골랐어요.")
	}
	switch role {
	case "여는 찬양":
		if i == 0 {
			parts = append(parts, "밝게 예배의 문을 열어요.")
		}
	case "경배":
		parts = append(parts, "주제와 가장 가까운 자리에 두었어요.")
	case "응답":
		parts = append(parts, "말씀 뒤 응답으로 마무리해요.")
	}
	return strings.Join(parts, " ")
}

// ---------------------------------------------------------------- 맥 안의 AI 로 다듬기

// aiTopic: 주제 글을 읽고 사전의 주제 이름으로 무게를 정해요
func aiTopic(k *Kit, topic, verse string, base Topic) Topic {
	instr := "너는 교회 찬양 인도자를 돕는 도우미야. 예배 주제를 읽고 어울리는 찬양 주제를 고른다. 반드시 JSON 하나로만 답한다."
	prompt := fmt.Sprintf("예배 주제: %s\n본문 말씀: %s\n\n이 목록에서 어울리는 주제를 중요한 순서로 2~5개 고르고, 가사에서 찾으면 좋을 낱말 3~6개를 적어:\n%s\n"+
		`답 형식: {"themes":["…"],"words":["…"]}`, topic, orNone(verse), themeList())
	ans, err := k.Ask(instr, prompt, 45*time.Second)
	if err != nil {
		log.Printf("ai topic: %v", err)
		return base
	}
	var r struct {
		Themes []string `json:"themes"`
		Words  []string `json:"words"`
	}
	if extractJSON(ans, &r) != nil {
		return base
	}
	out := Topic{Themes: map[string]float64{}, Words: base.Words}
	for k, v := range base.Themes {
		out.Themes[k] = v
	}
	for i, t := range r.Themes {
		if themeNames[t] {
			out.Themes[t] += 1.6 - 0.25*float64(i)
		}
	}
	for _, w := range r.Words {
		w = strings.TrimSpace(w)
		if len([]rune(w)) >= 2 && len([]rune(w)) <= 8 && !stopWords[w] {
			out.Words = append(out.Words, w)
		}
	}
	out.Words = uniq(out.Words)
	return out
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(없음)"
	}
	return s
}

// aiPolish: 콘티 제목과 곡마다 한 문장 까닭
func aiPolish(k *Kit, c *Conti, lib *Library) {
	var b strings.Builder
	for i, s := range c.Songs {
		ly := ""
		if full := lib.Get(s.ID); full != nil {
			ly = lyricText(full.Lyrics)
			if r := []rune(ly); len(r) > 160 {
				ly = string(r[:160])
			}
		}
		fmt.Fprintf(&b, "%d. %s (키 %s, %s, 자리: %s) 가사 일부: %s\n", i+1, s.Title, orQ(s.Key), s.FeelText, s.Role, ly)
	}
	instr := "너는 교회 찬양 인도자를 돕는 도우미야. 따뜻하고 짧은 한국어로 쓴다. 반드시 JSON 하나로만 답한다."
	prompt := fmt.Sprintf("예배 주제: %s\n본문: %s\n콘티 곡 순서:\n%s\n"+
		"1) 이 콘티의 제목을 주제를 담아 12자 안으로 지어 (따옴표 없이)\n"+
		"2) 곡마다 왜 이 자리에 어울리는지 45자 안의 한 문장\n"+
		`답 형식: {"title":"…","why":["1번 곡 까닭","2번 곡 까닭"]}`, c.Topic, orNone(c.Verse), b.String())
	ans, err := k.Ask(instr, prompt, 60*time.Second)
	if err != nil {
		log.Printf("ai polish: %v", err)
		return
	}
	var r struct {
		Title string   `json:"title"`
		Why   []string `json:"why"`
	}
	if extractJSON(ans, &r) != nil {
		return
	}
	if t := strings.Trim(strings.TrimSpace(r.Title), "\"'“”‘’"); t != "" && len([]rune(t)) <= 20 {
		c.Title = t
	}
	if len(r.Why) == len(c.Songs) {
		for i := range c.Songs {
			w := strings.TrimSpace(r.Why[i])
			if w != "" && len([]rune(w)) <= 90 {
				if c.Songs[i].Hymn > 0 && !strings.Contains(w, "찬송가") {
					w = fmt.Sprintf("찬송가 %d장. ", c.Songs[i].Hymn) + w
				}
				c.Songs[i].Why = w
			}
		}
	}
	c.AI = true
}

// fallbackTitle: "감사와 은혜 — 지나온 …" → "감사와 은혜"
func fallbackTitle(topic string) string {
	t := strings.TrimSpace(topic)
	for _, sep := range []string{"—", " - ", "–", ",", ".", "\n", ":"} {
		if i := strings.Index(t, sep); i > 0 {
			t = strings.TrimSpace(t[:i])
		}
	}
	if r := []rune(t); len(r) > 20 {
		t = string(r[:20]) + "…"
	}
	if t == "" {
		t = "새 콘티"
	}
	return t
}

func estimateMinutes(songs []ContiSong) int {
	m := 0.0
	for _, s := range songs {
		switch s.Feel {
		case "fast":
			m += 4.2
		case "slow":
			m += 5.2
		default:
			m += 4.6
		}
	}
	return int(math.Round(m))
}

// ---------------------------------------------------------------- 저장

type Contis struct {
	dir string
	mu  sync.Mutex
}

func NewContis(support string) *Contis {
	d := filepath.Join(support, "contis")
	os.MkdirAll(d, 0o755)
	return &Contis{dir: d}
}

func (cs *Contis) path(id string) string { return filepath.Join(cs.dir, id+".json") }

func validID(id string) bool {
	if len(id) < 4 || len(id) > 40 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

func (cs *Contis) Save(c *Conti) error {
	if !validID(c.ID) {
		return errors.New("잘못된 콘티예요")
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	c.Updated = time.Now().UnixMilli()
	c.Saved = true
	b, _ := json.MarshalIndent(c, "", "  ")
	writeFileAtomic(cs.path(c.ID), b, 0o644)
	return nil
}

func (cs *Contis) Get(id string) (*Conti, error) {
	if !validID(id) {
		return nil, errors.New("잘못된 콘티예요")
	}
	b, err := os.ReadFile(cs.path(id))
	if err != nil {
		return nil, errors.New("콘티를 찾지 못했어요")
	}
	var c Conti
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, errors.New("콘티 파일이 망가졌어요")
	}
	return &c, nil
}

func (cs *Contis) List() []*Conti {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	ents, _ := os.ReadDir(cs.dir)
	var out []*Conti
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(cs.dir, e.Name()))
		if err != nil {
			continue
		}
		var c Conti
		if json.Unmarshal(b, &c) == nil && c.ID != "" {
			out = append(out, &c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		return out[i].Created > out[j].Created
	})
	return out
}

func (cs *Contis) Delete(id string) error {
	if !validID(id) {
		return errors.New("잘못된 콘티예요")
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return os.Remove(cs.path(id))
}

// recentGroups: 최근 4주 안의 예배에 부른 곡 묶음
func (cs *Contis) recentGroups(lib *Library, exceptID string) map[string]bool {
	out := map[string]bool{}
	cut := time.Now().AddDate(0, 0, -28).Format("2006-01-02")
	for _, c := range cs.List() {
		if c.ID == exceptID || c.Date < cut {
			continue
		}
		for _, s := range c.Songs {
			if full := lib.Get(s.ID); full != nil {
				out[full.Group] = true
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- 화면 요청

func nextSunday() string {
	d := time.Now()
	for d.Weekday() != time.Sunday {
		d = d.AddDate(0, 0, 1)
	}
	return d.Format("2006-01-02")
}

func (a *App) handleContiMake(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MakeReq
		ID string `json:"id"`
	}
	if err := readJSON(r, &in); err != nil {
		jsonError(w, 400, "bad request")
		return
	}
	req := in.MakeReq
	req.Topic = strings.TrimSpace(req.Topic)
	if req.Topic == "" {
		jsonError(w, 400, "이번 예배의 주제를 적어 주세요")
		return
	}
	if req.Count < 3 || req.Count > 7 {
		req.Count = a.Settings().DefaultCount
	}
	if req.Kind == "" {
		req.Kind = "주일 예배"
	}
	if req.Date == "" {
		req.Date = nextSunday()
	}
	st := a.Settings()
	useAI := st.UseAI && a.kit.Status().Available
	tp := analyzeTopic(req.Topic, req.Verse)
	if useAI {
		tp = aiTopic(a.kit, req.Topic, req.Verse, tp)
	}
	recent := map[string]bool{}
	if st.AvoidRecent {
		recent = a.contis.recentGroups(a.lib, in.ID)
	}
	songs, err := buildConti(a.lib.All(), req, tp, recent)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	id := in.ID
	if !validID(id) {
		id = time.Now().Format("20060102-150405") + "-" + randID(2)
	}
	c := &Conti{ID: id, Title: fallbackTitle(req.Topic), Topic: req.Topic, Verse: req.Verse, Kind: req.Kind, Date: req.Date, Count: req.Count,
		Songs: songs, Minutes: estimateMinutes(songs), Created: time.Now().UnixMilli()}
	if useAI {
		aiPolish(a.kit, c, a.lib)
	}
	if err := a.contis.Save(c); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "conti": c, "topic": tp})
}

// handleContiAlternatives: 한 자리에 넣을 수 있는 다른 곡 (같은 빠르기 · 주제 · 키 연결 순)
func (a *App) handleContiAlternatives(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID    string `json:"id"`
		Index int    `json:"index"`
		Query string `json:"q"`
	}
	readJSON(r, &in)
	c, err := a.contis.Get(in.ID)
	if err != nil || in.Index < 0 || in.Index >= len(c.Songs) {
		jsonError(w, 404, "콘티를 찾지 못했어요")
		return
	}
	tp := analyzeTopic(c.Topic, c.Verse)
	used := map[string]bool{}
	for _, s := range c.Songs {
		if full := a.lib.Get(s.ID); full != nil {
			used[full.Group] = true
		}
	}
	slot := slotsFor(c.Count, c.Kind)
	want := "mid"
	if in.Index < len(slot) {
		want = slot[in.Index].Feel
	}
	type alt struct {
		ID    string  `json:"id"`
		Title string  `json:"title"`
		Key   string  `json:"key"`
		Feel  string  `json:"feel"`
		Note  string  `json:"note"`
		score float64 `json:"-"`
	}
	q := compact(strings.ToLower(in.Query))
	var out []alt
	for _, s := range a.lib.All() {
		if used[s.Group] || (s.ReadAt == 0 && s.Status == "new") {
			continue
		}
		if q != "" && !strings.Contains(compact(strings.ToLower(s.Title+" "+lyricText(s.Lyrics))), q) {
			continue
		}
		rel, hits := relevance(s, tp)
		sc := rel + feelFit(want, s.Feel)
		note := feelLabel[s.Feel]
		if in.Index > 0 {
			sc += keyFlow(c.Songs[in.Index-1].Key, s.Key)
		}
		if in.Index+1 < len(c.Songs) {
			sc += keyFlow(s.Key, c.Songs[in.Index+1].Key)
		}
		if len(hits) > 0 {
			note += " · " + strings.Join(hits[:min(2, len(hits))], " · ")
		}
		out = append(out, alt{ID: s.ID, Title: s.Title, Key: prettyKey(s.Key), Feel: s.Feel, Note: note, score: sc})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].score > out[j].score })
	if len(out) > 8 {
		out = out[:8]
	}
	writeJSON(w, map[string]any{"items": out})
}

// handleContiSave: 순서 바꾸기 · 곡 바꾸기 · 제목 고치기 뒤 저장 (키 연결 안내는 다시 계산)
func (a *App) handleContiSave(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID    string   `json:"id"`
		Title *string  `json:"title"`
		Date  *string  `json:"date"`
		Order []string `json:"order"` // 곡 id 순서 (바꾼 곡 포함)
		Roles []string `json:"roles"`
	}
	if err := readJSON(r, &in); err != nil {
		jsonError(w, 400, "bad request")
		return
	}
	c, err := a.contis.Get(in.ID)
	if err != nil {
		jsonError(w, 404, err.Error())
		return
	}
	if in.Title != nil && strings.TrimSpace(*in.Title) != "" {
		c.Title = strings.TrimSpace(*in.Title)
	}
	if in.Date != nil && len(*in.Date) == 10 {
		c.Date = *in.Date
	}
	if len(in.Order) > 0 {
		old := map[string]ContiSong{}
		for _, s := range c.Songs {
			old[s.ID] = s
		}
		tp := analyzeTopic(c.Topic, c.Verse)
		var songs []ContiSong
		for i, id := range in.Order {
			if s, ok := old[id]; ok {
				songs = append(songs, s)
			} else if full := a.lib.Get(id); full != nil {
				_, hits := relevance(full, tp)
				var vers []string
				for _, v := range a.lib.Versions(full.Group, full.ID) {
					if v.Key != "" {
						vers = append(vers, prettyKey(v.Key))
					}
				}
				role := "고백"
				if i < len(c.Songs) {
					role = c.Songs[i].Role
				}
				songs = append(songs, ContiSong{ID: full.ID, Title: full.Title, Key: full.Key, Feel: full.Feel, FeelText: feelText(full), Role: role,
					Chords: chordSummary(full.Chords), Themes: full.Themes, Pages: len(full.Files), Hymn: full.Hymn, Tempo: full.Tempo, Versions: vers,
					Why: templateWhy(full, hits, role, i, tp)})
			}
		}
		for i := range songs {
			if i < len(in.Roles) && in.Roles[i] != "" {
				songs[i].Role = in.Roles[i]
			}
		}
		fillLinks(songs)
		c.Songs = songs
		c.Count = len(songs)
		c.Minutes = estimateMinutes(songs)
	}
	a.contis.Save(c)
	writeJSON(w, map[string]any{"ok": true, "conti": c})
}

func (a *App) handleContiList(w http.ResponseWriter, r *http.Request) {
	type brief struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Date  string `json:"date"`
		Kind  string `json:"kind"`
		Count int    `json:"count"`
	}
	var out []brief
	for _, c := range a.contis.List() {
		out = append(out, brief{c.ID, c.Title, c.Date, c.Kind, len(c.Songs)})
	}
	writeJSON(w, map[string]any{"items": out})
}

func (a *App) handleContiGet(w http.ResponseWriter, r *http.Request) {
	c, err := a.contis.Get(r.URL.Query().Get("id"))
	if err != nil {
		jsonError(w, 404, err.Error())
		return
	}
	writeJSON(w, map[string]any{"conti": c})
}

func (a *App) handleContiDelete(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	readJSON(r, &in)
	if err := a.contis.Delete(in.ID); err != nil {
		jsonError(w, 400, "지우지 못했어요")
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}
