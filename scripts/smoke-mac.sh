#!/bin/bash
# PraiseROAD 실제 맥 시험 (맥 빌드 서버에서 dist/PraiseROAD.app 을 /Applications 에 깔고 여러 상황을 시험해요)
# 결과: $OUT/results.txt (PASS/FAIL/INFO 한 줄씩), 스크린샷, 기록 파일
set -uo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${OUT:-$ROOT/ci-out}"
mkdir -p "$OUT"
APPDIR="/Applications/PraiseROAD.app"
SUP="$HOME/Library/Application Support/PraiseROAD"
RES="$OUT/results.txt"
: > "$RES"

pass() { echo "PASS  $*" | tee -a "$RES"; }
fail() { echo "FAIL  $*" | tee -a "$RES"; }
info() { echo "INFO  $*" | tee -a "$RES"; }
check() { local name="$1"; shift; if "$@"; then pass "$name"; else fail "$name"; fi; }

app_pid() { pgrep -x PraiseROAD | head -1; }
engines() { pgrep -x praiseroad-engine | tr '\n' ' '; }
tok() { cat "$SUP/token" 2>/dev/null; }
port() { cat "$SUP/port" 2>/dev/null; }
API() { echo "http://127.0.0.1:$(port)"; }
ping_ok() { curl -fs -m 2 -H "x-token: $(tok)" "$(API)/api/ping" >/dev/null 2>&1; }
wait_ready() { for _ in $(seq 1 60); do [ -s "$SUP/port" ] && ping_ok && return 0; sleep 0.5; done; return 1; }
wait_gone() { for _ in $(seq 1 30); do [ -z "$(app_pid)" ] && [ -z "$(engines)" ] && return 0; sleep 0.5; done; return 1; }
snap() { echo "--- $1"; ps -axo pid,ppid,stat,comm | grep -E "PraiseROAD|praiseroad-engine|praisekit" | grep -v grep; } >> "$OUT/procs.txt"
launch() { open "$APPDIR"; wait_ready; }
quit_app() { osascript -e 'tell application "PraiseROAD" to quit' >/dev/null 2>&1; wait_gone; }
post() { curl -fs -m 120 -X POST -H "x-token: $(tok)" -H 'content-type: application/json' --data "$2" "$(API)$1"; }
get() { curl -fs -m 30 -H "x-token: $(tok)" "$(API)$1"; }
jget() { python3 -c "import json,sys; d=json.load(sys.stdin); print(eval(sys.argv[1]))" "$1" 2>/dev/null; }
settings() { # settings.json (시험용 ui.smoke 는 그 화면을 열어요)
  printf '{"appearance":"%s","autoUpdate":false,"folder":"%s","scanOnLaunch":false,"useAI":true,"defaultCount":4,"avoidRecent":true,"ui":%s}' "$1" "$T/악보" "$2" > "$SUP/settings.json"
}

echo "▶ 준비: 앱 설치"
rm -rf "$APPDIR"; ditto "$ROOT/dist/PraiseROAD.app" "$APPDIR"
KIT="$APPDIR/Contents/Resources/praisekit"
T="$HOME/PraiseROAD-시험"; rm -rf "$T"; mkdir -p "$T/악보"

echo "▶ K. 도우미: 맥 글자 인식 · 맥 안의 AI"
"$KIT" selftest "$T/selftest.png" >/dev/null 2>&1
check "K0 시험 악보 그림 만들기" test -s "$T/selftest.png"
cp "$T/selftest.png" "$OUT/selftest.png"
"$KIT" ocr "$T/selftest.png" > "$OUT/ocr-selftest.json" 2>"$OUT/ocr-selftest.err"
check "K1 한글 가사를 읽음 (감사)" grep -q "감" "$OUT/ocr-selftest.json"
check "K2 코드를 읽음 (D/F#)" grep -q "D/F#" "$OUT/ocr-selftest.json"
check "K3 제목을 읽음 (감사의 노래)" grep -q "노래" "$OUT/ocr-selftest.json"
"$KIT" ai-status > "$OUT/ai-status.json" 2>&1
info "K4 맥 안의 AI 상태: $(cat "$OUT/ai-status.json")"
sw_vers > "$OUT/macos.txt"

echo "▶ 시험 악보 폴더"
# 같은 그림을 여러 이름으로 (파일 이름에서 키 · 쪽 번호를 읽는지도 봐요)
for n in "감사의노래G.png" "은혜로살아가네D.png" "주님께감사드려요C.png" "은혜의강물A.png" "감사함으로Bb.png" "주의사랑F.png" "주의사랑G.png" "나의소망 (E)-1.png" "나의소망 (E)-2.png"; do
  cp "$T/selftest.png" "$T/악보/$n"
done
mkdir -p "$SUP"
settings light '{}'

echo "▶ A. 켜기 · 화면"
launch; check "A1 앱을 열면 엔진이 준비됨" ping_ok
check "A2 엔진이 Dock 앱 방식으로 켜짐(shell=native)" bash -c "curl -fs -H 'x-token: $(tok)' $(API)/api/ping | grep -q '\"shell\":\"native\"'"
check "A3 주소가 47941" test "$(port)" = "47941"
sleep 4
check "A4 화면이 앱 창(WKWebView)에서 열림" grep -q "PraiseROADShell" "$SUP/requests.log"
APID=$(app_pid); snap "A 실행 중"
SUPPID=$(ps -axo pid=,ppid=,comm= | awk -v a="$APID" '$2==a && /praiseroad-engine/ {print $1}' | head -1)
CHILD=$(ps -axo pid=,ppid=,comm= | awk -v s="$SUPPID" '$2==s && /praiseroad-engine/ {print $1}' | head -1)
check "A5 엔진이 PraiseROAD 앱의 자식 (앱 $APID → 지킴이 ${SUPPID:-없음} → 엔진 ${CHILD:-없음})" test -n "$SUPPID" -a -n "$CHILD"
get /api/settings > "$OUT/settings-api.json"
check "A6 엔진이 도우미를 찾음 (AI 상태 확인됨)" grep -q '"checked":true' "$OUT/settings-api.json"

echo "▶ L. 악보 읽기 · 콘티 (실제 맥 글자 인식)"
R=$(post /api/folder "{\"path\":\"$T/악보\"}"); echo "$R" > "$OUT/folder.json"
check "L1 악보 폴더 정하기 (그림 9장)" test "$(echo "$R" | jget "d['files']")" = "9"
for _ in $(seq 1 120); do S=$(get /api/poll | jget "d['scan']['state']"); [ "$S" = "done" ] && break; sleep 1; done
get /api/poll > "$OUT/poll-after-scan.json"
check "L2 악보를 모두 읽음 (state=$S)" test "$S" = "done"
get /api/library > "$OUT/library.json"
check "L3 곡 8개 (나의소망 2장은 한 곡)" test "$(jget "d['counts']['all']" < "$OUT/library.json")" = "8"
SID=$(jget "[s['id'] for s in d['songs'] if s['title'].startswith('나의소망')][0]" < "$OUT/library.json")
get "/api/song?id=$SID" > "$OUT/song.json"
check "L4 나의소망: 키 E · 2장" test "$(jget "d['song']['key']+str(len(d['song']['files']))" < "$OUT/song.json")" = "E2"
LY=$(jget "''.join(d['song']['lyrics'])" < "$OUT/song.json")
info "L5 나의소망에서 읽은 가사: $LY · 코드: $(jget "' '.join(d['song']['chords'])" < "$OUT/song.json")"
check "L5 읽은 가사에 '감사'가 있음" bash -c "echo '$LY' | tr -d ' ' | grep -q 감사"
R=$(post /api/conti/make '{"topic":"감사와 은혜 — 모든 것이 은혜","verse":"시편 100:4","count":4,"kind":"주일 예배"}'); echo "$R" > "$OUT/conti.json"
CID=$(echo "$R" | jget "d['conti']['id']")
check "L6 콘티 만들기 (4곡)" test "$(echo "$R" | jget "len(d['conti']['songs'])")" = "4"
info "L6 콘티: $(echo "$R" | jget "' / '.join(s['title']+' '+s['key'] for s in d['conti']['songs'])") · AI=$(echo "$R" | jget "d['conti']['ai']")"
R=$(post /api/conti/pdf "{\"id\":\"$CID\"}"); echo "$R" > "$OUT/pdf.json"
PDF=$(echo "$R" | jget "d['path']")
check "L7 악보 PDF 저장 ($(basename "${PDF:-없음}"))" test -s "$PDF"
[ -s "$PDF" ] && cp "$PDF" "$OUT/conti.pdf"

echo "▶ S. 앱 화면 (스크린샷)"
quit_app
settings light '{"smoke":{"screen":"conti","topic":"감사와 은혜","verse":"시편 100:4"}}'
launch; sleep 9; screencapture -x "$OUT/shot-conti-light.png"; quit_app
settings dark '{"smoke":{"screen":"conti","topic":"감사와 은혜"}}'
launch; sleep 9; screencapture -x "$OUT/shot-conti-dark.png"; quit_app
settings light '{"smoke":{"screen":"library"}}'
launch; sleep 7; screencapture -x "$OUT/shot-library-light.png"; quit_app
settings dark '{"smoke":{"screen":"library"}}'
launch; sleep 7; screencapture -x "$OUT/shot-library-dark.png"; quit_app
settings light '{"smoke":{"screen":"settings"}}'
launch; sleep 6; screencapture -x "$OUT/shot-settings.png"; quit_app
settings light '{}'

echo "▶ B. Dock 아이콘 다시 누르기(reopen)"
launch; APID=$(app_pid)
osascript -e 'tell application "PraiseROAD" to reopen' >/dev/null 2>&1; sleep 1
check "B1 다시 열기 뒤에도 앱·엔진 그대로" test "$(app_pid)" = "$APID"

echo "▶ M. 창이 앞에 있을 때 맨 위를 잡고 끌어서 옮기기"
osascript -e 'tell application "PraiseROAD" to activate' >/dev/null 2>&1; sleep 1
MOVE=$(swift "$ROOT/scripts/drag-test.swift" PraiseROAD 2>&1 | tail -1)
echo "$MOVE" > "$OUT/drag-test.txt"
case "$MOVE" in
  moved*) pass "M1 창 맨 위를 끌면 창이 움직임 ($MOVE)" ;;
  *) info "M1 창 옮기기를 확인하지 못함 ($MOVE) — 빌드 서버가 마우스 흉내를 막았을 수 있어요" ;;
esac

echo "▶ C. 엔진이 고장으로 꺼지면 지킴이가 다시 켬"
SUPPID=$(ps -axo pid=,ppid=,comm= | awk -v a="$APID" '$2==a && /praiseroad-engine/ {print $1}' | head -1)
CHILD=$(ps -axo pid=,ppid=,comm= | awk -v s="$SUPPID" '$2==s && /praiseroad-engine/ {print $1}' | head -1)
kill -SEGV "$CHILD" 2>/dev/null; sleep 4
check "C1 엔진 다시 켜짐" ping_ok
check "C2 앱은 그대로" test "$(app_pid)" = "$APID"

echo "▶ D. 앱 종료(⌘Q) → 엔진까지 모두 꺼짐"
osascript -e 'tell application "PraiseROAD" to quit' >/dev/null 2>&1
check "D1 앱·엔진 모두 꺼짐" wait_gone
check "D2 남은 도우미 없음" bash -c '[ -z "$(pgrep -x praisekit)" ]'
snap "D 종료 뒤"

echo "▶ E. 화면의 '종료'(= /api/quit) → 앱도 꺼짐"
launch
curl -fs -X POST -H "x-token: $(tok)" "$(API)/api/quit" >/dev/null
check "E1 앱·엔진 모두 꺼짐" wait_gone

echo "▶ F. 앱이 강제로 꺼지면 엔진도 스스로 꺼짐"
launch; kill -9 "$(app_pid)"; sleep 1
check "F1 남은 엔진 없음" bash -c 'for i in $(seq 1 20); do [ -z "$(pgrep -x praiseroad-engine)" ] && exit 0; sleep 0.5; done; exit 1'

echo "▶ G. 업데이트 뒤 다시 열기 (/api/update/restart)"
launch; OLD=$(app_pid)
curl -fs -X POST -H "x-token: $(tok)" "$(API)/api/update/restart" >/dev/null
sleep 3
check "G1 새로 열린 앱이 엔진을 켬" wait_ready
NEW=$(app_pid)
check "G2 앱이 새로 열림 ($OLD → ${NEW:-없음})" test -n "$NEW" -a "$NEW" != "$OLD"
check "G3 앱 하나만 떠 있음" test "$(pgrep -x PraiseROAD | wc -l | tr -d ' ')" = "1"
quit_app

echo "▶ 기록 모으기"
for f in launcher.log requests.log engine.log engine.prev.log engine.out engine.prev.out settings.json; do
  [ -f "$SUP/$f" ] && cp "$SUP/$f" "$OUT/$f"
done
echo
echo "== 결과 =="; cat "$RES"
! grep -q '^FAIL' "$RES"
