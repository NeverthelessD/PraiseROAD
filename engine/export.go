package main

// 콘티 악보를 한 파일(PDF)로: 곡 순서대로 악보 그림을 A4 한 쪽에 하나씩 넣어요.
//   저장 위치: 악보 폴더 옆의 '콘티 PDF' 폴더 (쓸 수 없으면 다운로드 폴더) → Finder 에서 보여 줘요.

import (
	"bytes"
	"fmt"
	"image"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func safeFileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < 32 {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return strings.TrimSpace(s)
}

// readSheetBytes returns JPEG/PNG/GIF bytes (HEIC · WEBP 는 맥의 sips 로 JPEG 으로 바꿔요).
func readSheetBytes(p string) ([]byte, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil {
		return b, nil
	}
	if runtime.GOOS == "darwin" {
		tmp, _ := os.CreateTemp("", "praiseroad-*.jpg")
		tmp.Close()
		defer os.Remove(tmp.Name())
		if exec.Command("/usr/bin/sips", "-s", "format", "jpeg", p, "--out", tmp.Name()).Run() == nil {
			return os.ReadFile(tmp.Name())
		}
	}
	return nil, fmt.Errorf("%s 그림을 열지 못했어요", filepath.Base(p))
}

func (a *App) handleContiPDF(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	readJSON(r, &in)
	c, err := a.contis.Get(in.ID)
	if err != nil {
		jsonError(w, 404, err.Error())
		return
	}
	const pw, ph, margin = 210.0, 297.0, 8.0
	spec := &PrintSpec{Name: c.Title, W: pw, H: ph}
	cache := map[string][]byte{}
	for _, s := range c.Songs {
		song := a.lib.Get(s.ID)
		if song == nil {
			jsonError(w, 400, "‘"+s.Title+"’ 악보를 찾지 못했어요. 악보 폴더를 확인해 주세요")
			return
		}
		for pi := range song.Files {
			p, err := a.lib.sheetPath(song.ID, pi)
			if err != nil {
				jsonError(w, 400, err.Error())
				return
			}
			b, err := readSheetBytes(p)
			if err != nil {
				jsonError(w, 400, err.Error())
				return
			}
			key := song.ID + ":" + fmt.Sprint(pi)
			cache[key] = b
			cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
			if err != nil || cfg.Width == 0 || cfg.Height == 0 {
				jsonError(w, 400, filepath.Base(p)+" 그림을 열지 못했어요")
				return
			}
			// 쪽 안에 비율 그대로 꽉 맞게 (가운데)
			aw, ah := pw-2*margin, ph-2*margin
			iw, ih := float64(cfg.Width), float64(cfg.Height)
			sc := aw / iw
			if ih*sc > ah {
				sc = ah / ih
			}
			bw, bh := iw*sc, ih*sc
			spec.Pages = append(spec.Pages, PrintPage{Ops: []PrintOp{{Type: "image", ID: song.ID, P: pi, Box: []float64{(pw - bw) / 2, margin, bw, bh}}}})
		}
	}
	pdf, _, err := buildPDF(spec, func(id string, p int) ([]byte, error) {
		if b, ok := cache[id+":"+fmt.Sprint(p)]; ok {
			return b, nil
		}
		return nil, fmt.Errorf("악보를 찾지 못했어요")
	})
	if err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	name := safeFileName(c.Date+" "+c.Title) + ".pdf"
	var dirs []string
	if f := a.lib.Folder(); f != "" {
		dirs = append(dirs, filepath.Join(filepath.Dir(f), "콘티 PDF"))
	}
	home, _ := os.UserHomeDir()
	dirs = append(dirs, filepath.Join(home, "Downloads"))
	var saved string
	for _, d := range dirs {
		if os.MkdirAll(d, 0o755) != nil {
			continue
		}
		p := filepath.Join(d, name)
		if os.WriteFile(p, pdf, 0o644) == nil {
			saved = p
			break
		}
	}
	if saved == "" {
		jsonError(w, 500, "PDF를 저장할 곳을 찾지 못했어요")
		return
	}
	revealPaths([]string{saved})
	writeJSON(w, map[string]any{"ok": true, "path": saved, "where": prettyPath(filepath.Dir(saved)), "pages": len(spec.Pages)})
}
