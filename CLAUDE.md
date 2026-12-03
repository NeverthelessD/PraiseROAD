# PraiseROAD — Claude 작업 규칙

- 이 앱을 고칠 때는 **road-mac-app 스킬을 먼저 읽고 따를 것** (디자인 작업이면 app-visual-design · apple-glass-motion 도).
- **PROJECT_NOTES.md 를 먼저 읽고**, 작업이 끝날 때마다 업데이트할 것.
- 사용자(Nevertheless_D)는 프로그래머가 아니에요. 한국어로, 쉬운 말로. 터미널을 쓰라고 하지 않아요. 사용자가 보는 화면 · 가이드에 GitHub · 저장소 이름을 쓰지 않아요.
- 구조: PaperROAD 와 같은 Dock 앱 (Swift 껍데기 `app/shell/main.swift` → 지킴이 → Go 엔진 `engine/`).
  맥 기능(Vision 글자 인식 · FoundationModels 맥 안의 AI)은 Swift 도우미 `app/kit/praisekit.swift` 가 맡고, 엔진이 자식 프로그램으로 불러요.
- **유료 AI(API) 를 쓰지 않아요 (사용자 결정).** 맥 안의 AI 가 없으면 주제 사전(engine/themes.go) 으로 대신해요.
- 사용자 악보(저작권 있는 악보 그림)는 저장소에 올리지 않아요. 맥 빌드 서버 시험은 praisekit selftest 가 그린 그림으로 해요.
- 앱은 맥에서만 빌드돼요: main 에 app/ · engine/ · VERSION 이 바뀌면 `.github/workflows/build-mac.yml`(macos-26) 이 빌드 · 시험하고 결과를 `ci-results` 브랜치에 올려요.
- 리눅스 시험: `PRAISEROAD_KIT=<가짜 도우미>` 로 엔진을 켜고 Playwright 로 화면을 봐요 (PROJECT_NOTES.md 참고). 시험에서 `pkill -f` 금지 → `pkill -x`.
- 글은 낱말 사이에서만 줄이 바뀌게 (`word-break: keep-all`).
- 커밋 작성자: Nevertheless_D <NeverthelessD@users.noreply.github.com>
