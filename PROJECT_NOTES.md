이 파일을 읽은 Claude는 작업이 끝날 때마다 이 파일을 업데이트할 것

# PraiseROAD

악보 이미지(jpg · png) 폴더를 읽어 곡 라이브러리(제목 · 키 · 코드 · 가사 · 주제)를 만들고,
예배 주제를 입력하면 키 흐름 · 분위기 흐름까지 고려한 찬양 콘티를 만들어 주는 맥 앱.

## 진행 상황
- 2026-12-03 인식 테스트: 5장(감사해요D, 은혜C, 감사함으로G, 주의친절한팔에안기세F, 나의소망D) 모두 제목 · 키 · 코드 · 가사 정확.
  - 악보 키와 파일 이름 끝의 키가 모두 일치 → 교차 확인에 사용.
  - 여러 장짜리 곡 있음(나의소망 1페이지만 / `-1.png` 등) → 같은 곡 묶기 필요.
  - 같은 곡 여러 키 버전(갈길을밝히보이시니 A · Bb) → 키 흐름 맞출 때 활용.
  - 파일 이름 변형: `(A)`, `G3`, `D2`, `수정됨_`, `_편곡`, 공백 · 밑줄.
- 사용자 악보 폴더: ~/Desktop/찬양콘티/악보 (약 915장, jpg 844 · png 48 · jpeg 19 · pdf 5)
- 2026-12-03 디자인 시안 3방향(A 주보 · B 악보대 · C 새벽빛) → 사용자가 **A 주보** 선택.
  A 방향으로 라이브러리 · 곡 확인 / 처음 켤 때 악보 읽기 / 설정 화면 시안 추가 → 2026-12-03 사용자 확정
  시안: https://claude.ai/artifact/PqvhxVkcpJ8mn6qBX1twHf
- 2026-12-03 사용자 결정: **유료 AI(API) 쓰지 않고 무료 방식**.
  - 악보 읽기: 맥 내장 Vision 글자 인식(오프라인 · 무료, 한국어 지원). 키는 파일 이름 + 악보 조표로 교차 확인.
  - 주제 · 콘티: 맥 안의 AI(Apple Intelligence, Foundation Models 프레임워크, macOS 26+ · M칩 · 한국어 지원)를 쓰고,
    꺼져 있거나 없으면 앱 안의 규칙(주제 낱말 사전 + 키 연결 + 분위기 흐름)으로 대신.
  - Vision 한글 악보 인식 정확도는 아직 실제 맥에서 시험 못 함 → 첫 빌드에서 확인. (사용자 악보는 공개 저장소에 올리지 않음)

- 2026-12-03 사용자 확인: 이 맥은 Apple Intelligence 켜져 있음(M칩).
  파일 이름 끝의 키(사용자는 '코드'라고 부름)를 **기본 키 정보**로 씀. 악보 조표 인식은 보조 확인.
  파일 이름 규칙 예: `은혜C.jpg`, `갈보리산위에Bb.jpg`, `값비싼향유를주께드린Ab.jpg`, `나의갈길다가도록G3.jpg`(뒤 숫자 = 버전/장),
  `참아름다워라D2.jpg`, `구주를생각만해도g3G.jpg`, `비_준비하시니 (A)-1.png`(괄호 키 + -1 = 1장), `태산을넘어험곡에가도G_편곡.jpg`, `수정됨_…`, `어노인팅_…`(키 없음 → 악보에서 읽기)

## 디자인 (A 주보 — 2026-12-03 확정)
- 색(라이트/다크): 바탕 #F6F2EA/#1E1B19 · 사이드 #EFE9DE/#242120 · 면 #FFFDF8/#2A2623 · 글자 #24201B/#F1ECE4 · 보조 #6B635A/#A89F94 · 선 #E3DCCF/#3A3531 · 대표(와인) #8C2F3B/#DB7783 · 옅은 대표 #F5E6E4/#3D2629 · 경고 #8A5A12/#E0A85A
- 글꼴: 제목 Gowun Batang(OFL) · 본문 IBM Plex Sans KR(OFL)
- 포인트: 콘티 제목 아래 키 흐름(G → D → D → C → F)을 명조로 크게
- 화면: 지난 콘티 사이드바 | 주제 입력 | 결과(주보 순서지처럼)

## 릴리스
- 2026-12-03 v1.0.0 내보냄 (맥 빌드 서버 macOS 26.7 · build=ok · smoke=ok, Vision 한글 · 코드 인식 시험 통과, 창 옮기기 M1 통과)
  내려받기: https://github.com/NeverthelessD/PraiseROAD/raw/main/download/PraiseROAD.zip
  ROAD 공통 기능 처음부터 포함: ⌫ · ⌘[ 뒤로 가기, 창 맨 위 잡아 옮기기(DragStrip), 자동 업데이트 · 되돌리기, 진단 정보, 사용 가이드 이미지

## 구조 (v1.0.0)
- `app/shell/main.swift` Dock 앱 껍데기 (PaperROAD 에서 가져옴: DragStrip 52pt, 도구 막대 = 라이브러리 · 설정, 메뉴 ⌘N 새 콘티 · ⌘L 라이브러리 · ⌘, 설정, 악보 폴더 고르기 창)
- `app/kit/praisekit.swift` 도우미: `ocr` (Vision, ko-KR+en-US, accurate, 언어 교정 끔, 긴 쪽 3200px 로 줄여 읽기), `ai-status`, `ai` (FoundationModels, macOS 26+, weak link), `selftest` (시험 악보 그림)
- `engine/` Go: names.go(파일 이름 → 제목 · 키 · 쪽) · sheetparse.go(글자 인식 → 제목 · 코드 · 가사 · 빠르기 · 찬송가 번호, 코드로 키 짐작) · library.go(라이브러리, Support/library.json, 도우미 3개 동시 · 6장씩) ·
  themes.go(주제 사전 22개 · 빠르기 짐작 · 주제 글 분석) · conti.go(자리별 빔 탐색: 주제 점수 + 빠르기 맞춤 + 키 연결, 같은 키 3곡 연속 감점, 다른 키 버전 자동 선택, AI 로 제목 · 까닭 다듬기, Support/contis/*.json) ·
  export.go(콘티 악보 PDF: A4 한 쪽에 한 장, 악보 폴더 옆 '콘티 PDF' 폴더) · kit.go(도우미 부르기) · update/supervise/diag(PaperROAD 그대로)
- 포트 47941 · 저장소 releases/latest.json 으로 자동 업데이트
- 글꼴: Gowun Batang(woff2 로 바꿈, OFL) · IBM Plex Sans KR(OFL)
- 아이콘: 와인색 둥근 사각형 + 크림색 명조 P + 오선 · 사분음표 (`app/AppIcon.png`, PIL 로 그림)

## 리눅스 시험 방법
- 가짜 도우미: `/home/claude/devtools/fakekit.py` (파일 이름으로 그럴듯한 OCR 결과, FAKEKIT_AI=1 이면 AI 흉내) — 세션이 바뀌면 다시 만들어야 해요
- `PRAISEROAD_SUPPORT=/tmp/prsup PRAISEROAD_TOKEN=tok PRAISEROAD_KIT=<fakekit> PRAISEROAD_PORT=47950 go run ./engine` → `http://127.0.0.1:47950/?t=tok`
- Playwright: chromium 대신 `/usr/bin/google-chrome` (executable_path)
- 가이드 이미지: `CHROME=/usr/bin/google-chrome python3 scripts/guide.py`

## 아직 확인 못 한 것
- 실제 한글 악보(사용자 폴더 915장)에서 Vision 인식 정확도 — 사용자가 첫 실행 뒤 '확인 필요' 수를 알려 주면 sheetparse.go 를 다듬기
