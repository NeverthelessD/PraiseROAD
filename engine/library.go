package main

// 곡 라이브러리: 악보 폴더 → 곡 목록 (Support/library.json)
//   한 곡 = 같은 제목 · 같은 키의 악보 파일들 (여러 장이면 쪽 순서대로)
//   같은 제목의 다른 키 악보는 '다른 키 버전'으로 서로 이어 둬요.

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type SheetFile struct {
	Rel   string `json:"rel"` // 악보 폴더 안의 경로
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"`
	Page  int    `json:"page"`
}

type Song struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`     // 보여 줄 제목
	NameTitle string      `json:"nameTitle"` // 파일 이름의 제목
	Group     string      `json:"group"`     // 같은 곡 묶음 (비교용 제목)
	Key       string      `json:"key"`       // 콘티에 쓰는 키
	NameKey   string      `json:"nameKey"`   // 파일 이름의 키
	SheetKey  string      `json:"sheetKey"`  // 코드로 짐작한 키
	Variant   string      `json:"variant,omitempty"`
	Files     []SheetFile `json:"files"`
	Chords    []string    `json:"chords"`
	Lyrics    []string    `json:"lyrics"`
	Composer  string      `json:"composer,omitempty"`
	Hymn      int         `json:"hymn,omitempty"`
	Tempo     int         `json:"tempo,omitempty"`
	Feel      string      `json:"feel"` // fast | mid | slow
	Themes    []string    `json:"themes"`
	ThemesBy  string      `json:"themesBy"` // dict | ai | user
	Status    string      `json:"status"`   // new | ok | check | confirmed | error
	Notes     []string    `json:"notes"`    // 확인이 필요한 까닭
	ReadAt    int64       `json:"readAt"`
	Edited    bool        `json:"edited"` // 사용자가 고친 곡 (다시 읽어도 덮어쓰지 않아요)
}

type ScanProgress struct {
	State   string `json:"state"` // idle | listing | reading | tagging | paused | done | error
	Total   int    `json:"total"` // 읽을 파일 수
	Done    int    `json:"done"`
	Current string `json:"current"`
	OK      int    `json:"ok"`
	Check   int    `json:"check"`
	Merged  int    `json:"merged"` // 여러 장을 한 곡으로 묶은 수
	Songs   int    `json:"songs"`
	Files   int    `json:"files"`
	Started int64  `json:"started"`
	Error   string `json:"error,omitempty"`
	Recent  []struct {
		Title string `json:"title"`
		Key   string `json:"key"`
		Note  string `json:"note"`
		Warn  bool   `json:"warn"`
	} `json:"recent"`
	AI bool `json:"ai"`
}

type Library struct {
	support string
	kit     *Kit

	mu     sync.Mutex
	folder string
	songs  map[string]*Song
	prog   ScanProgress
	pause  bool
	runID  int
}

func NewLibrary(support string, kit *Kit) *Library {
	l := &Library{support: support, kit: kit, songs: map[string]*Song{}, prog: ScanProgress{State: "idle"}}
	l.load()
	return l
}

func (l *Library) path() string { return filepath.Join(l.support, "library.json") }

type libFile struct {
	Folder string  `json:"folder"`
	Songs  []*Song `json:"songs"`
}

func (l *Library) load() {
	b, err := os.ReadFile(l.path())
	if err != nil {
		return
	}
	var f libFile
	if json.Unmarshal(b, &f) != nil {
		os.Rename(l.path(), l.path()+".broken")
		return
	}
	l.folder = f.Folder
	for _, s := range f.Songs {
		l.songs[s.ID] = s
	}
	l.prog.Songs = len(l.songs)
}

// saveLocked writes library.json (call with l.mu held).
func (l *Library) saveLocked() {
	f := libFile{Folder: l.folder}
	for _, s := range l.songs {
		f.Songs = append(f.Songs, s)
	}
	sort.Slice(f.Songs, func(i, j int) bool { return f.Songs[i].ID < f.Songs[j].ID })
	b, _ := json.Marshal(f)
	writeFileAtomic(l.path(), b, 0o644)
}

func (l *Library) Reset() {
	l.mu.Lock()
	l.runID++
	l.songs = map[string]*Song{}
	l.folder = ""
	l.saveLocked()
	l.mu.Unlock()
}

// ForgetAll: 모두 다시 읽기 (사용자가 고친 곡은 남겨요)
func (l *Library) ForgetAll() {
	l.mu.Lock()
	for _, s := range l.songs {
		if !s.Edited {
			s.ReadAt = 0
			s.Status = "new"
		}
	}
	l.mu.Unlock()
}

func (l *Library) Pause() {
	l.mu.Lock()
	l.pause = true
	l.mu.Unlock()
}

func (l *Library) Progress() ScanProgress {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.prog
	p.Songs = len(l.songs)
	return p
}

func (l *Library) Folder() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.folder
}

func songID(group, key, variant string) string {
	h := sha1.Sum([]byte(group + "|" + key + "|" + variant))
	return hex.EncodeToString(h[:6])
}

func countSheets(folder string) (int, error) {
	n := 0
	err := filepath.WalkDir(folder, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if p == folder {
				return err
			}
			return nil
		}
		if d.IsDir() && p != folder && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if !d.IsDir() && isSheetFile(d.Name()) {
			n++
		}
		return nil
	})
	return n, err
}

// listSongs groups the folder's pictures into songs (파일 이름만 보고).
func listSongs(folder string) (map[string]*Song, int, error) {
	out := map[string]*Song{}
	files := 0
	err := filepath.WalkDir(folder, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if p == folder {
				return err
			}
			return nil
		}
		if d.IsDir() {
			if p != folder && (strings.HasPrefix(d.Name(), ".") || d.Name() == "콘티 PDF") {
				return filepath.SkipDir
			}
			return nil
		}
		if !isSheetFile(d.Name()) {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() < 2000 {
			return nil
		}
		rel, _ := filepath.Rel(folder, p)
		ni := parseName(d.Name())
		if ni.Norm == "" {
			return nil
		}
		files++
		id := songID(ni.Norm, ni.Key, ni.Variant)
		s := out[id]
		if s == nil {
			s = &Song{ID: id, Title: ni.Title, NameTitle: ni.Title, Group: ni.Norm, Key: ni.Key, NameKey: ni.Key, Variant: ni.Variant, Status: "new", Feel: "mid"}
			out[id] = s
		}
		// 같은 이름의 jpg · png 두 벌은 하나만 (큰 쪽)
		stem := strings.TrimSuffix(rel, filepath.Ext(rel))
		for i, f := range s.Files {
			if strings.TrimSuffix(f.Rel, filepath.Ext(f.Rel)) == stem {
				if info.Size() > f.Size {
					s.Files[i] = SheetFile{Rel: rel, Size: info.Size(), Mtime: info.ModTime().UnixMilli(), Page: ni.Page}
				}
				return nil
			}
		}
		s.Files = append(s.Files, SheetFile{Rel: rel, Size: info.Size(), Mtime: info.ModTime().UnixMilli(), Page: ni.Page})
		return nil
	})
	for _, s := range out {
		sort.SliceStable(s.Files, func(i, j int) bool {
			if s.Files[i].Page != s.Files[j].Page {
				return s.Files[i].Page < s.Files[j].Page
			}
			return s.Files[i].Rel < s.Files[j].Rel
		})
	}
	return out, files, err
}

func sameFiles(a, b []SheetFile) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Rel != b[i].Rel || a[i].Size != b[i].Size || a[i].Mtime != b[i].Mtime {
			return false
		}
	}
	return true
}

// Scan reads new or changed sheets. 이미 읽은 악보는 다시 읽지 않아요.
func (l *Library) Scan(folder string, useAI bool) {
	l.mu.Lock()
	if l.prog.State == "listing" || l.prog.State == "reading" || l.prog.State == "tagging" {
		l.mu.Unlock()
		return
	}
	l.runID++
	run := l.runID
	l.pause = false
	l.prog = ScanProgress{State: "listing", Started: time.Now().UnixMilli()}
	l.mu.Unlock()

	found, nfiles, err := listSongs(folder)
	if err != nil {
		l.mu.Lock()
		l.prog.State, l.prog.Error = "error", "악보 폴더를 열지 못했어요. 맥이 ‘폴더 접근 허용’을 물으면 허용을 눌러 주세요"
		l.mu.Unlock()
		log.Printf("scan list: %v", err)
		return
	}

	l.mu.Lock()
	if l.folder != folder {
		l.songs = map[string]*Song{}
		l.folder = folder
	}
	var todo []*Song
	for id, s := range found {
		old := l.songs[id]
		if old != nil && sameFiles(old.Files, s.Files) && old.ReadAt > 0 {
			continue
		}
		if old != nil && old.Edited {
			old.Files = s.Files
			continue
		}
		l.songs[id] = s
		todo = append(todo, s)
	}
	for id := range l.songs {
		if found[id] == nil {
			delete(l.songs, id)
		}
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i].NameTitle < todo[j].NameTitle })
	total := 0
	for _, s := range todo {
		total += len(s.Files)
	}
	l.prog.State, l.prog.Total, l.prog.Files = "reading", total, nfiles
	l.prog.AI = useAI && l.kit.Status().Available
	l.saveLocked()
	l.mu.Unlock()
	log.Printf("악보 읽기: 파일 %d개 중 새로 읽을 곡 %d개 (%d장)", nfiles, len(todo), total)

	// 맥 글자 인식: 도우미 3개를 함께 돌려요 (한 번에 6장씩)
	type job struct{ songs []*Song }
	jobs := make(chan job)
	var wg sync.WaitGroup
	workers := 3
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer recoverLog("ocr worker")
			for j := range jobs {
				var paths []string
				for _, s := range j.songs {
					for _, f := range s.Files {
						paths = append(paths, filepath.Join(folder, f.Rel))
					}
				}
				l.mu.Lock()
				if len(j.songs) > 0 {
					l.prog.Current = filepath.Base(j.songs[0].Files[0].Rel)
				}
				l.mu.Unlock()
				res, err := l.kit.OCR(paths)
				if err != nil {
					log.Printf("ocr: %v", err)
				}
				l.mu.Lock()
				if run != l.runID {
					l.mu.Unlock()
					return
				}
				for _, s := range j.songs {
					var pages []OCRPage
					for _, f := range s.Files {
						if p, ok := res[filepath.Join(folder, f.Rel)]; ok {
							pages = append(pages, p)
						}
					}
					applyOCR(s, pages)
					l.prog.Done += len(s.Files)
					if s.Status == "check" {
						l.prog.Check++
					} else {
						l.prog.OK++
					}
					if len(s.Files) > 1 {
						l.prog.Merged++
					}
					l.pushRecent(s)
				}
				l.mu.Unlock()
			}
		}()
	}
	var batch []*Song
	n := 0
	lastSave := time.Now()
	for _, s := range todo {
		l.mu.Lock()
		stop := l.pause || run != l.runID
		l.mu.Unlock()
		if stop {
			break
		}
		batch = append(batch, s)
		n += len(s.Files)
		if n >= 6 {
			jobs <- job{batch}
			batch, n = nil, 0
		}
		if time.Since(lastSave) > 15*time.Second {
			l.mu.Lock()
			l.saveLocked()
			l.mu.Unlock()
			lastSave = time.Now()
		}
	}
	if len(batch) > 0 {
		jobs <- job{batch}
	}
	close(jobs)
	wg.Wait()

	l.mu.Lock()
	if run != l.runID {
		l.mu.Unlock()
		return
	}
	paused := l.pause
	l.linkVersions()
	l.saveLocked()
	if paused {
		l.prog.State = "paused"
		l.mu.Unlock()
		return
	}
	l.prog.State = "tagging"
	l.mu.Unlock()

	if useAI && l.kit.Status().Available {
		l.aiTagAll(run)
	}
	l.mu.Lock()
	if run == l.runID {
		l.prog.State = "done"
		l.prog.Current = ""
		l.saveLocked()
	}
	l.mu.Unlock()
	log.Printf("악보 읽기 끝: 곡 %d개", len(l.songs))
}

func (l *Library) pushRecent(s *Song) {
	note := "잘 읽음"
	warn := s.Status == "check"
	if warn && len(s.Notes) > 0 {
		note = s.Notes[0]
	} else if len(s.Files) > 1 {
		note = fmt.Sprintf("%d장을 한 곡으로 묶음", len(s.Files))
	} else if s.Hymn > 0 {
		note = fmt.Sprintf("찬송가 %d장 · 잘 읽음", s.Hymn)
	}
	r := struct {
		Title string `json:"title"`
		Key   string `json:"key"`
		Note  string `json:"note"`
		Warn  bool   `json:"warn"`
	}{s.Title, prettyKey(s.Key), note, warn}
	l.prog.Recent = append([]struct {
		Title string `json:"title"`
		Key   string `json:"key"`
		Note  string `json:"note"`
		Warn  bool   `json:"warn"`
	}{r}, l.prog.Recent...)
	if len(l.prog.Recent) > 6 {
		l.prog.Recent = l.prog.Recent[:6]
	}
}

// applyOCR fills a song from the recognised pages and decides whether it needs a look.
func applyOCR(s *Song, pages []OCRPage) {
	s.ReadAt = time.Now().UnixMilli()
	s.Notes = nil
	if len(pages) == 0 {
		s.Status = "check"
		s.Notes = append(s.Notes, "악보를 읽지 못했어요")
		if s.Key == "" {
			s.Notes = append(s.Notes, "키를 몰라요")
		}
		return
	}
	st := parseSheet(pages)
	// 제목: 악보 제목이 파일 이름과 같은 곡이면 띄어쓰기가 있는 악보 쪽을 써요
	if st.Title != "" && normTitle(st.Title) == s.Group {
		s.Title = st.Title
	} else if st.Title != "" && s.NameTitle == "" {
		s.Title = st.Title
	}
	s.Chords, s.Lyrics, s.Composer, s.Hymn, s.Tempo = st.Chords, st.Lyrics, st.Composer, st.Hymn, st.Tempo
	s.SheetKey = guessKey(st.Chords)
	if s.NameKey == "" {
		s.Key = s.SheetKey
	}
	text := lyricText(st.Lyrics)
	s.Themes = pickThemes(themeScores(s.Title, text), 4)
	s.ThemesBy = "dict"
	s.Feel = guessFeel(st.Tempo, s.Themes, text)
	s.Status = "ok"
	if s.Key == "" {
		s.Notes = append(s.Notes, "키를 몰라요")
	} else if s.NameKey == "" {
		s.Notes = append(s.Notes, "키를 코드로 짐작했어요")
	}
	if len([]rune(compact(text))) < 15 {
		s.Notes = append(s.Notes, "가사를 거의 못 읽었어요")
	}
	if len(st.Chords) < 3 {
		s.Notes = append(s.Notes, "코드를 거의 못 읽었어요")
	}
	if s.NameKey != "" && s.SheetKey != "" && !sameKey(s.NameKey, s.SheetKey) {
		s.Notes = append(s.Notes, "파일 이름 키와 코드가 달라 보여요")
	}
	if len(s.Notes) > 0 {
		s.Status = "check"
	}
}

// linkVersions: 같은 제목의 다른 키 악보 — 따로 저장하지 않고 Group 으로 찾아요. (나중을 위해 자리만)
func (l *Library) linkVersions() {}

// aiTagAll: 맥 안의 AI 로 주제 · 빠르기를 다듬어요 (사전으로 찾은 것보다 정확해요)
func (l *Library) aiTagAll(run int) {
	l.mu.Lock()
	var todo []*Song
	for _, s := range l.songs {
		if s.ThemesBy == "dict" && !s.Edited && len(s.Lyrics) > 0 {
			todo = append(todo, s)
		}
	}
	l.prog.Total, l.prog.Done = len(todo), 0
	l.mu.Unlock()
	sort.Slice(todo, func(i, j int) bool { return todo[i].Title < todo[j].Title })
	lastSave := time.Now()
	for _, s := range todo {
		l.mu.Lock()
		stop := l.pause || run != l.runID
		title, text, tempo := s.Title, lyricText(s.Lyrics), s.Tempo
		l.prog.Current = title
		l.mu.Unlock()
		if stop {
			return
		}
		themes, feel, err := aiTags(l.kit, title, text, tempo)
		l.mu.Lock()
		if err == nil && len(themes) > 0 && !s.Edited {
			s.Themes, s.ThemesBy = themes, "ai"
			if feel != "" && tempo == 0 {
				s.Feel = feel
			}
		}
		l.prog.Done++
		if time.Since(lastSave) > 20*time.Second {
			l.saveLocked()
			lastSave = time.Now()
		}
		l.mu.Unlock()
	}
}

func themeList() string {
	var xs []string
	for _, t := range themeDict {
		xs = append(xs, t.Name)
	}
	return strings.Join(xs, ", ")
}

func aiTags(k *Kit, title, lyrics string, tempo int) ([]string, string, error) {
	if len([]rune(lyrics)) > 900 {
		lyrics = string([]rune(lyrics)[:900])
	}
	instr := "너는 교회 찬양팀을 돕는 도우미야. 찬양 가사를 읽고 주제와 빠르기를 고른다. 반드시 JSON 하나로만 답한다."
	prompt := fmt.Sprintf("곡 제목: %s\n가사(악보에서 읽어서 띄어쓰기가 틀릴 수 있음): %s\n\n"+
		"1) 이 목록에서 이 곡의 주제를 중요한 순서로 2~4개 고르기: %s\n"+
		"2) 빠르기를 fast, mid, slow 중 하나로 고르기\n"+
		`답 형식: {"themes":["…"],"feel":"mid"}`, title, lyrics, themeList())
	ans, err := k.Ask(instr, prompt, 60*time.Second)
	if err != nil {
		return nil, "", err
	}
	var r struct {
		Themes []string `json:"themes"`
		Feel   string   `json:"feel"`
	}
	if err := extractJSON(ans, &r); err != nil {
		return nil, "", err
	}
	var out []string
	for _, t := range r.Themes {
		t = strings.TrimSpace(t)
		if themeNames[t] && len(out) < 4 {
			out = append(out, t)
		}
	}
	if r.Feel != "fast" && r.Feel != "mid" && r.Feel != "slow" {
		r.Feel = ""
	}
	return out, r.Feel, nil
}

// ---------------------------------------------------------------- 찾아 쓰기

func (l *Library) Get(id string) *Song {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.songs[id]; s != nil {
		c := *s
		return &c
	}
	return nil
}

// All returns copies of every song that has been read.
func (l *Library) All() []*Song {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*Song, 0, len(l.songs))
	for _, s := range l.songs {
		c := *s
		out = append(out, &c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

func (l *Library) Versions(group, exceptID string) []*Song {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []*Song
	for _, s := range l.songs {
		if s.Group == group && s.ID != exceptID {
			c := *s
			out = append(out, &c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (l *Library) sheetPath(id string, page int) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.songs[id]
	if s == nil || page < 0 || page >= len(s.Files) || l.folder == "" {
		return "", errors.New("악보를 찾지 못했어요")
	}
	p := filepath.Join(l.folder, s.Files[page].Rel)
	if rel, err := filepath.Rel(l.folder, p); err != nil || strings.HasPrefix(rel, "..") {
		return "", errors.New("악보를 찾지 못했어요")
	}
	return p, nil
}

// ---------------------------------------------------------------- 화면 요청

type songBrief struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Key      string   `json:"key"`
	Feel     string   `json:"feel"`
	Themes   []string `json:"themes"`
	Status   string   `json:"status"`
	Hymn     int      `json:"hymn,omitempty"`
	Pages    int      `json:"pages"`
	Composer string   `json:"composer,omitempty"`
	Versions int      `json:"versions"`
	Search   string   `json:"q"` // 찾기용 (제목 · 가사 · 코드, 띄어쓰기 없이)
}

func (a *App) handleLibrary(w http.ResponseWriter, r *http.Request) {
	all := a.lib.All()
	groups := map[string]int{}
	for _, s := range all {
		groups[s.Group]++
	}
	out := make([]songBrief, 0, len(all))
	tags := map[string]int{}
	check, multi, hymns := 0, 0, 0
	for _, s := range all {
		if s.ReadAt == 0 && s.Status == "new" {
			continue
		}
		for _, t := range s.Themes {
			tags[t]++
		}
		if s.Status == "check" {
			check++
		}
		if groups[s.Group] > 1 {
			multi++
		}
		if s.Hymn > 0 {
			hymns++
		}
		q := compact(strings.ToLower(s.Title + " " + s.NameTitle + " " + lyricText(s.Lyrics) + " " + strings.Join(s.Chords, " ")))
		out = append(out, songBrief{ID: s.ID, Title: s.Title, Key: s.Key, Feel: s.Feel, Themes: s.Themes, Status: s.Status, Hymn: s.Hymn,
			Pages: len(s.Files), Composer: s.Composer, Versions: groups[s.Group] - 1, Search: q})
	}
	type tc struct {
		Name string `json:"name"`
		N    int    `json:"n"`
	}
	var tl []tc
	for k, v := range tags {
		tl = append(tl, tc{k, v})
	}
	sort.Slice(tl, func(i, j int) bool {
		if tl[i].N != tl[j].N {
			return tl[i].N > tl[j].N
		}
		return tl[i].Name < tl[j].Name
	})
	writeJSON(w, map[string]any{"songs": out, "tags": tl, "counts": map[string]int{"all": len(out), "check": check, "multi": multi, "hymn": hymns}, "folder": prettyPath(a.lib.Folder())})
}

func (a *App) handleSong(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s := a.lib.Get(id)
	if s == nil {
		jsonError(w, 404, "곡을 찾지 못했어요")
		return
	}
	var vers []map[string]string
	for _, v := range a.lib.Versions(s.Group, s.ID) {
		vers = append(vers, map[string]string{"id": v.ID, "key": v.Key})
	}
	writeJSON(w, map[string]any{"song": s, "versions": vers, "files": fileNames(s)})
}

func fileNames(s *Song) []string {
	var out []string
	for _, f := range s.Files {
		out = append(out, filepath.Base(f.Rel))
	}
	return out
}

func (a *App) handleSongSave(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID      string    `json:"id"`
		Title   *string   `json:"title"`
		Key     *string   `json:"key"`
		Feel    *string   `json:"feel"`
		Themes  *[]string `json:"themes"`
		Chords  *string   `json:"chords"`
		Lyrics  *string   `json:"lyrics"`
		Confirm bool      `json:"confirm"`
	}
	if err := readJSON(r, &in); err != nil {
		jsonError(w, 400, "bad request")
		return
	}
	l := a.lib
	l.mu.Lock()
	s := l.songs[in.ID]
	if s == nil {
		l.mu.Unlock()
		jsonError(w, 404, "곡을 찾지 못했어요")
		return
	}
	if in.Title != nil && strings.TrimSpace(*in.Title) != "" {
		s.Title = strings.TrimSpace(*in.Title)
	}
	if in.Key != nil {
		k := strings.TrimSpace(strings.NewReplacer("♭", "b", "♯", "#").Replace(*in.Key))
		if _, ok := keyRoot(k); ok || k == "" {
			s.Key = k
		} else {
			l.mu.Unlock()
			jsonError(w, 400, "키는 C, G, Bb, F# 처럼 적어 주세요")
			return
		}
	}
	if in.Feel != nil && (*in.Feel == "fast" || *in.Feel == "mid" || *in.Feel == "slow") {
		s.Feel = *in.Feel
	}
	if in.Themes != nil {
		var th []string
		for _, t := range *in.Themes {
			if t = strings.TrimSpace(t); t != "" {
				th = append(th, t)
			}
		}
		s.Themes, s.ThemesBy = th, "user"
	}
	if in.Chords != nil {
		var cs []string
		for _, c := range strings.Fields(*in.Chords) {
			cs = append(cs, normChord(c))
		}
		s.Chords = cs
	}
	if in.Lyrics != nil {
		var ls []string
		for _, x := range strings.Split(*in.Lyrics, "\n") {
			if x = strings.TrimSpace(x); x != "" {
				ls = append(ls, x)
			}
		}
		s.Lyrics = ls
	}
	s.Edited = true
	if in.Confirm {
		s.Status, s.Notes = "confirmed", nil
	}
	c := *s
	l.saveLocked()
	l.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "song": &c})
}

func (a *App) handleSongReread(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	readJSON(r, &in)
	l := a.lib
	l.mu.Lock()
	s := l.songs[in.ID]
	folder := l.folder
	var paths []string
	if s != nil {
		for _, f := range s.Files {
			paths = append(paths, filepath.Join(folder, f.Rel))
		}
	}
	l.mu.Unlock()
	if s == nil {
		jsonError(w, 404, "곡을 찾지 못했어요")
		return
	}
	res, err := a.kit.OCR(paths)
	if err != nil && len(res) == 0 {
		jsonError(w, 500, "악보를 다시 읽지 못했어요: "+err.Error())
		return
	}
	l.mu.Lock()
	var pages []OCRPage
	for _, p := range paths {
		if pg, ok := res[p]; ok {
			pages = append(pages, pg)
		}
	}
	s.Edited = false
	s.Title = s.NameTitle
	s.Key = s.NameKey
	applyOCR(s, pages)
	c := *s
	l.saveLocked()
	l.mu.Unlock()
	if a.Settings().UseAI && a.kit.Status().Available {
		if th, feel, err := aiTags(a.kit, c.Title, lyricText(c.Lyrics), c.Tempo); err == nil && len(th) > 0 {
			l.mu.Lock()
			s.Themes, s.ThemesBy = th, "ai"
			if feel != "" && s.Tempo == 0 {
				s.Feel = feel
			}
			c = *s
			l.saveLocked()
			l.mu.Unlock()
		}
	}
	writeJSON(w, map[string]any{"ok": true, "song": &c})
}

func (a *App) handleSheet(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("p"))
	p, err := a.lib.sheetPath(r.URL.Query().Get("id"), page)
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeFile(w, r, p)
}
