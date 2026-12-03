package main

// praisekit — 맥 기능을 쓰는 작은 도우미 (Swift, app/kit/praisekit.swift)
//   ocr <그림>…   : 맥 글자 인식(Vision)으로 줄마다 글자 · 위치를 JSON 한 줄씩
//   ai-status     : 맥 안의 AI(Apple Intelligence)를 쓸 수 있는지
//   ai            : 표준 입력의 {"instructions","prompt"} 로 맥 안의 AI 에게 물어봐요
//   엔진의 자식 프로그램으로만 돌고, 앱이 끝나면 함께 끝나요. 인터넷을 쓰지 않아요.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type AIStatus struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
	Checked   bool   `json:"checked"`
}

type Kit struct {
	path string

	mu     sync.Mutex
	status *AIStatus
	procs  map[*exec.Cmd]bool
}

func NewKit() *Kit {
	k := &Kit{procs: map[*exec.Cmd]bool{}}
	if p := env("KIT"); p != "" {
		k.path = p
	} else if exe, err := os.Executable(); err == nil {
		k.path = filepath.Join(filepath.Dir(exe), "praisekit")
	}
	return k
}

func (k *Kit) Ready() bool { return k.path != "" && fileExists(k.path) }

func (k *Kit) run(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	if !k.Ready() {
		return nil, errors.New("도우미(praisekit)를 찾지 못했어요")
	}
	cmd := exec.CommandContext(ctx, k.path, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	k.mu.Lock()
	k.procs[cmd] = true
	k.mu.Unlock()
	err := cmd.Run()
	k.mu.Lock()
	delete(k.procs, cmd)
	k.mu.Unlock()
	if err != nil {
		e := strings.TrimSpace(errb.String())
		if len(e) > 300 {
			e = e[:300]
		}
		return out.Bytes(), errors.New(strings.TrimSpace(err.Error() + " " + e))
	}
	return out.Bytes(), nil
}

// StopAll: 앱이 끝날 때 도우미도 모두 끝내요
func (k *Kit) StopAll() {
	k.mu.Lock()
	defer k.mu.Unlock()
	for c := range k.procs {
		if c.Process != nil {
			c.Process.Kill()
		}
	}
}

// OCR reads several pictures in one run (도우미를 한 번 켜서 여러 장).
func (k *Kit) OCR(files []string) (map[string]OCRPage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(30+20*len(files))*time.Second)
	defer cancel()
	out, err := k.run(ctx, nil, append([]string{"ocr"}, files...)...)
	res := map[string]OCRPage{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var p OCRPage
		if json.Unmarshal(sc.Bytes(), &p) == nil && p.File != "" {
			res[p.File] = p
		}
	}
	if len(res) == 0 && err != nil {
		return nil, err
	}
	return res, nil
}

// Status: 맥 안의 AI 상태 (처음 한 번만 물어보고 기억해요)
func (k *Kit) Status() AIStatus {
	k.mu.Lock()
	if k.status != nil {
		s := *k.status
		k.mu.Unlock()
		return s
	}
	k.mu.Unlock()
	st := AIStatus{Checked: true, Reason: "이 맥에서는 쓸 수 없어요"}
	if k.Ready() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		out, err := k.run(ctx, nil, "ai-status")
		cancel()
		if err == nil {
			json.Unmarshal(bytes.TrimSpace(out), &st)
			st.Checked = true
		} else {
			log.Printf("ai-status: %v", err)
		}
	} else {
		st.Reason = "도우미가 없어요"
	}
	k.mu.Lock()
	k.status = &st
	k.mu.Unlock()
	log.Printf("맥 안의 AI: %v (%s)", st.Available, st.Reason)
	return st
}

// Ask sends one prompt to the on-device model and returns its text answer.
func (k *Kit) Ask(instructions, prompt string, timeout time.Duration) (string, error) {
	if !k.Status().Available {
		return "", errors.New("맥 안의 AI 를 쓸 수 없어요")
	}
	in, _ := json.Marshal(map[string]string{"instructions": instructions, "prompt": prompt})
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := k.run(ctx, in, "ai")
	if err != nil {
		return "", err
	}
	var r struct {
		OK    bool   `json:"ok"`
		Text  string `json:"text"`
		Error string `json:"error"`
	}
	if json.Unmarshal(bytes.TrimSpace(out), &r) != nil {
		return "", errors.New("AI 답을 읽지 못했어요")
	}
	if !r.OK {
		return "", errors.New(r.Error)
	}
	return r.Text, nil
}

// extractJSON: AI 답에서 첫 { … } 덩어리를 꺼내요 (앞뒤 설명 · ```json 표시가 붙어도 괜찮게)
func extractJSON(s string, v any) error {
	i := strings.Index(s, "{")
	j := strings.LastIndex(s, "}")
	if i < 0 || j <= i {
		return errors.New("JSON 없음")
	}
	return json.Unmarshal([]byte(s[i:j+1]), v)
}
