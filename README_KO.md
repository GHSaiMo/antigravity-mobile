# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <b>한국어</b> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**자리를 비워도 휴대폰에서 Antigravity 작업을 이어 가세요.**

Multigravity는 Google Antigravity를 위해 독립적으로 개발한 MIT 라이선스의 오픈 소스 앱입니다. 휴대폰에서 코드 변경 사항을 검토하고 잠금 화면이나 Apple Watch에서 명령을 승인하세요. 위젯으로 5시간 및 주간 한도를 확인할 수 있습니다.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / 안정판 v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/ko.html) · [미디어 키트](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> 호스트가 없다면 모바일 앱에서 오프라인 데모를 체험하세요.

<p align="center">
  <img src="images/ko/hero.jpg" alt="Multigravity — Google Antigravity를 위한 네이티브 모바일 컴패니언" width="760" />
</p>

## ⚡ 빠른 시작

**1.** 컴퓨터나 서버를 온라인으로 유지하고 Antigravity 데스크톱 앱에 로그인한 상태로 실행해 두세요. 화면 없는 서버에서는 CLI 서버를 시작하세요. `agy` 대화형 화면만 열어서는 연결할 수 없습니다. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** 한 가지 방법으로 게이트웨이를 설치하고 `mgy` 를 포그라운드에서 계속 실행하세요. 이미 서비스가 실행 중이면 바로 페어링하세요.

- **PC AI에게 원클릭 설치 요청 (추천)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
https://multigravity.app/install.md 를 읽고 이 컴퓨터에 Multigravity (mgy)를 백그라운드 서비스로 설치한 뒤, 페어링 QR 코드나 링크를 보여주세요.
```

- macOS / Linux / Git Bash · [install.sh](scripts/install.sh)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

- Windows x64 · [PowerShell](scripts/install.ps1) / [ZIP](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

- 선택 · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- 선택 · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** 앱에서 QR 코드를 스캔하거나 브라우저에서 게이트웨이에 표시된 주소를 여세요. 처음 포그라운드에서 실행할 때 연결된 기기가 없으면 코드가 표시됩니다. 코드가 만료되거나 표시되지 않는 경우 또는 서비스로 실행 중인 경우 호스트에서 `mgy service status` 로 확인하고 `mgy pair` 를 실행하세요.

원하는 호스트의 대화를 여세요. 목록이 비어 있으면 작업 공간과 계정, 연결을 확인하세요. 코드는 기본적으로 5분간 한 번만 사용할 수 있습니다. QR 코드와 링크는 다른 사람과 공유하지 마세요.

> 페어링 시 휴대폰에 Google 비밀번호를 입력할 필요가 없습니다. 릴레이를 거치는 세션은 기기와 본인의 게이트웨이 사이에서 종단 간 암호화됩니다. [보안](SECURITY.md) · [개인정보 처리방침](PRIVACY.md)

## ✨ 핵심 기능

Multigravity는 LAN, Tailscale, IPv6 또는 직접 운영할 수 있는 릴레이로 작업 공간에 연결합니다. PTY 터미널, Git 커밋 및 푸시, 전이중 음성, Dynamic Island를 제공하며 화면과 알림은 20개 언어를 지원합니다.

https://github.com/user-attachments/assets/7d1760cd-dd2e-4908-b21f-6d0c1e35b1e7

<details>
<summary>화면 예시</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_01_home_apns.jpg" alt="통합 홈 & 네이티브 APNs 푸시" /><br/><b>통합 홈 & APNs 푸시</b><br/><sub>네이티브 APNs 승인 알림, 상태 배지, 백그라운드 작업 및 상단 5시간 할당량 바</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_02_island_widget.jpg" alt="Dynamic Island & 홈 화면 위젯" /><br/><b>Dynamic Island & 위젯</b><br/><sub>컴팩트 Dynamic Island 상태 + 4×4 할당량 및 활성 대화 홈 위젯</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_03_island_approval.jpg" alt="Dynamic Island 원탭 승인" /><br/><b>Dynamic Island 원탭 승인</b><br/><sub>길게 눌러 확장한 뒤 자리 밖에서도 고위험 명령을 즉시 허용/거부</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_04_lockscreen_live.jpg" alt="잠금 화면 Live Activity & APNs" /><br/><b>잠금 화면 Live Activity</b><br/><sub>실시간 단계 추적 및 네이티브 APNs와 연동된 즉시 허용/거부 버튼</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_05_quota_accounts.jpg" alt="실시간 할당량 & 멀티 계정 전환" /><br/><b>계정 및 할당량</b><br/><sub>5시간 / 주간 소비 속도 게이지 및 Ultra / Pro / Free 원탭 계정 전환</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_06_token_history.jpg" alt="20주 토큰 히스토리 히트맵" /><br/><b>토큰 기록 & 소비 분석</b><br/><sub>20주 히트맵, 캐시 적중률 및 Gemini 4 Neon / Opus 5.5 모델별 분석</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_07_model_picker.jpg" alt="2열 Gemini 4 Neon 모델 선택기" /><br/><b>2열 모델 선택기</b><br/><sub>Gemini 4 Neon (Extra/High), Orchestrator, Claude Opus 5.5 슬라이드 전환</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_08_cmd_approval.jpg" alt="프로덕션 고위험 명령 승인 게이트" /><br/><b>보안 승인 게이트</b><br/><sub>읽기 전용 사전 점검 요약 + 정확한 실행 명령 미리보기 및 허용/거부</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_09_swarm_hive.jpg" alt="네이티브 Swarm 하이브 픽셀 그래프" /><br/><b>네이티브 Swarm 하이브</b><br/><sub>데스크톱급 `/teamwork` 하이브 토폴로지, 픽셀 벌 & 실시간 협업 보드</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_10_plan_mermaid.jpg" alt="계획 검토, Mermaid & 즉시 진행" /><br/><b>계획 검토 & 즉시 진행</b><br/><sub>오프라인 Mermaid 아키텍처 다이어그램 + 원탭 진행(Proceed) 실행</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_11_workflow_subagents.jpg" alt="병렬 멀티 에이전트 서브에이전트" /><br/><b>멀티 에이전트 워크플로</b><br/><sub>병렬 서브에이전트 상태 카드, 실시간 단계 카운트 및 즉시 상세 진입</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ko/screen_12_changes_diff.jpg" alt="세션 변경 사항 & 코드 Diff 검토" /><br/><b>세션 변경 & 코드 Diff</b><br/><sub>컴팩트 변경 파일 서랍, 라인 증감 통계 및 인라인 코드 Diff 검토</sub></td>
  </tr>
</table>

> 화면 예시 · Demo Mode · Antigravity 2.36.0

### 📱 네이티브 iPhone Duo 폴더블 완벽 지원

**iPhone Duo** 및 iOS 27.1+ 전용으로 설계되었습니다: 접힌 커버 화면에서는 네이티브 우측 수직 레일과 중앙 정렬 타이틀을 제공하고, 완전히 펼치면 `342pt` 비례 듀얼 패널 워크스페이스와 통합 상단 크롬으로 전환됩니다. **90° 북(Book) 자세**에서는 `ReservedRegion (.division)`을 통해 분할선이 물리적 힌지 접힘선에 정확히 정렬되며, `ChatSessionStore`가 접힘·펼침·회전 전환 중에도 스트림·초안·스크롤 위치를 끊김 없이 유지합니다.

<p align="center">
  <img src="images/ko/duo_showcase.jpg" alt="iPhone Duo용 Multigravity — 커버 레일 및 90도 북 자세 힌지 정렬 듀얼 패널" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/ko/duo_01_inner_workflow.jpg" alt="iPhone Duo 펼침 듀얼 패널 병렬 서브에이전트" /><br/><b>펼침 듀얼 · 서브에이전트</b><br/><sub>342pt 사이드바 + 통합 상단 바: 전체 세션·5시간 할당량과 병렬 에이전트 동시 추적</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ko/duo_02_inner_mermaid.jpg" alt="iPhone Duo 펼침 오프라인 Mermaid 계획 검토" /><br/><b>펼침 듀얼 · Mermaid 계획</b><br/><sub>넓은 캔버스에서 오프라인 다크 Mermaid 아키텍처와 지표를 검토하고 즉시 진행</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ko/duo_03_inner_step_plan.jpg" alt="iPhone Duo 펼침 단계 계획 카드 및 라이브 포커스" /><br/><b>펼침 듀얼 · 단계 계획</b><br/><sub>데스크톱과 동일한 실시간 단계 체크리스트, 경과 타이머 & 백그라운드 작업 나란히 표시</sub></td>
  </tr>
</table>

</details>

<details>
<summary>기타 기능</summary>

- **2단계 새 대화 런치패드 & 계정별 모델 동기화**: 컴팩트 포커스 / 확장 탐색 모드 간 부드러운 전환, 고정 슬래시 명령·프롬프트 템플릿·워크플로 실행기 및 기기 간 단축키 동기화; **계정별 주력·보조 모델 설정**을 모든 기기에서 동기화.
- **데스크톱급 단계 계획 카드, 오프라인 KaTeX & 온디맨드 전체 화면 입력기**: 네이티브 **단계 계획 카드**, 확장형 `Working` 진행 행, **입력 손실 없는 전체 화면 에디터**, **대화 정렬 모드**, **수동 스크롤 시 자동 추종 일시 중지**, **전체 세션 턴 개요·테일 윈도 디스크 캐시** 및 >64 MiB 스트리밍 디코딩; 180+ 언어 구문 강조, 단어 단위 인라인 Diff, **오프라인 KaTeX 수식 렌더링(`mhchem` 및 내장 폰트)**, Mermaid 자동 복구, **2단계 HD 이미지 미리보기**, **인터랙티브 HTML 아티팩트 카드**, 테마 연동 **MCP Apps(`ui://`) / Generative UI**, 지연 로드 PDF 미리보기.
- **인터랙티브 의사결정 카드, 대화별 권한 오버라이드 & 고위험 Diff 미리보기**: 단일·**다중 선택 `ask_question`**, 요약 헤더와 접이식 Diff를 갖춘 고위험 명령 승인, **Agent Inbox 승인 고정**, 범위 지정 쓰기 승인, **대화별 권한 모드 오버라이드**(`Review` / `Auto` / `Turbo`), 플러그인 권한 철회 및 신뢰되지 않은 워크스페이스 원클릭 승인 완벽 지원.
- **계획 승인, `/btw` 분기 서랍, 다중 슬래시 명령 & 아카이빙**: 원클릭 `Proceed` 실행, **대화 아카이빙**, Fork/Worktree 분기, 코드 롤백, 메시지당 **다중 순서 `/slash` 명령**; 리디자인된 **`/btw` 트리 분기 서랍**(원탭 메인 대화 삽입) 및 `/skill` 칩 미리보기.
- **동적 워크플로 라이프사이클(`run_workflow`)**: 내장 템플릿 즉시 실행, Python 오케스트레이션 스크립트 보안 승인 인터셉트, 단계 파이프라인 시각화, 각 에이전트의 **실제 런타임 모델**을 표시하는 병렬 서브에이전트 그리드, 터미널 로그 및 구조화 JSON 아티팩트 제공. 실행 중인 서브에이전트 상태 바를 탭해 상세 화면으로 즉시 점프.
- **Swarm 보드 & 라이브 터미널**: 페이징·**중첩 Markdown 리스트·플로팅 최하단 이동 버튼**을 갖춘 데스크톱급 `/swarm` 협업 보드 및 **움직이는 픽셀 벌 배지로 활성 Swarm 세션 상단 부상**; 네이티브 PTY 터미널 WebSocket 스트림, 동적 MCP 서버 토글, Agent Memories CRUD, 브라우저 서브에이전트 제어.
- **데스크톱 정렬 자동화 & 글로벌 작업 센터**: 전 플랫폼에서 **프롬프트로 생성(Create-with-Prompt)** 또는 cron 편집기로 자동화 생성(예약 프롬프트 말풍선 기본 접힘·탭 확장, 오프라인 로컬 스캔 백업, "지금 실행" 트리거); 실시간 터미널 로그 테일링과 함께 글로벌 백그라운드 작업 모니터링.
- **실시간 음성 통화, 받아쓰기 & 답변 낭독**: 전 플랫폼 Antigravity 전이중 실시간 음성 프로토콜 지원(iOS 하드웨어 음향 에코 제거 AEC 내장); 스트리밍 음성 입력, 답변 음성 낭독, 실시간 자막, 대화 중 끼어들기(barge-in) 및 배속 재생.
- **실시간 컨텍스트 분석, 토큰 요약 & 처리량**: 상단 바에 실시간 컨텍스트 사용률 링, **클릭 점프 가능한 Top-3 소비 단계 컨텍스트 분석**, 세션 토큰 요약, 압축 상한 안내 및 `TTFT / TPS` 속도 표시, 한계 근접 시 원탭 `/compact` 구조 카드 자동 제공.
- **풀사이즈 할당량·활성 대화 위젯 + CarPlay Live Activities (iOS)**: `QuotaStatusWidget`(`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) 및 **`AgentStatusWidget`(활성 대화 `Small`–`Large`)**로 iPhone·iPad·스탠바이·iOS 26 CarPlay 위젯·macOS 데스크톱 전 영역 지원 — 5시간/7일 잔량, 실시간 리셋 카운트다운, 원탭 새로고침 및 멀티 세션 현황 표시; CarPlay 대시보드와 Apple Watch 스마트 스택에도 고대비 2줄 실시간 실행 단계 및 승인 알림 표시.
- **코드 & 워크스페이스 관리**: 홈 목록 인라인 프로젝트/대화 필터링, 로컬 워크스페이스 생성, **로컬 폴더 선택·디렉터리 생성·비동기 진행·자동 등록을 갖춘 GitHub 저장소 클론**, SQLite FTS5 전체 대화 초고속 전문 검색, Markdown 내보내기, `Changes` Diff, 고속 캐시 `git status` + 네이티브 `Commit & Push` 및 브랜치 관리. 대화 목록과 말풍선에 **실시간 GitHub PR 상태 배지 및 상세 팝업** 자동 표시, `/slash` 명령·제스처 가이드·MCP/스킬 헬스 보드 제공.
- **크로스 디바이스 커서 & 물리 주변기기**: Follow-Me 커서 엔진이 데스크톱과 모바일 간 활성 세션을 지능적으로 조율합니다. `integrations/yoooclaw/` 하드웨어 연동으로 웨어러블 푸시-투-토크 버튼에서 음성을 활성 세션으로 즉시 주입할 수 있습니다.

</details>

## 📊 Multigravity iOS & Android Google Antigravity 할당량 추적 위젯 (5시간·주간 한도)

Multigravity는 **iOS**(`WidgetKit`: 잠금 화면, 홈 화면 Small–ExtraLarge, 스탠바이, iPad, CarPlay, Apple Watch 컴플리케이션)와 **Android** 홈 화면용 네이티브 **5시간·주간 할당량 위젯**을 제공합니다:

- **5시간 및 주간 한도 실시간 확인:** Gemini와 Claude 잔여 비율, 초기화 카운트다운, 소진 속도 게이지를 앱을 열지 않고 한눈에 확인합니다.
- **선제적 푸시 알림:** 기본 `≤20%` 주의 / `≤5%` 위험 알림과 조기 보너스 리셋 알림을 한국어로 받아보세요.
- **로컬 우선 신뢰 구조:** 기본 사용 시 `mgy` 게이트웨이가 LAN, Tailscale, IPv6 또는 `mgy-e2ee-v1` 종단간 암호화 중계를 통해 본인 컴퓨터의 Antigravity에 직접 연결되며 휴대폰에 Google 로그인을 요구하지 않습니다. [할당량 위젯 가이드](https://multigravity.app/ko-quota-widget.html) · [보안 및 E2EE](https://multigravity.app/ko-security.html)

## 🔔 Multigravity 잠금 화면·Dynamic Island 명령 승인 및 Google Antigravity `/swarm` 모니터링

원격 데스크톱(VNC/RDP)이나 모바일 SSH/tmux 없이 **iPhone, iPad, Apple Watch, Android**에서 Google Antigravity `/swarm` 멀티 에이전트 작업을 추적하고 터미널 명령을 승인할 수 있습니다:

- **잠금 화면, Dynamic Island 및 Apple Watch 원탭 승인:** 에이전트가 셸 명령이나 파일 수정 승인을 요청하면 APNs/FCM 푸시가 즉시 도착하며, 백그라운드에서도 끊김 없이 Diff를 확인하고 승인·거부할 수 있습니다.
- **네이티브 `/swarm` 하이브 보드 (iPad 분할 화면 지원):** 병렬 워커 상태(`working`, `waiting`, `stopped`)와 실제 실행 모델 배지(Gemini 4 Neon, Hydrogen, Carbon, Claude)를 확인하고 각 워커 대화를 바로 열어볼 수 있습니다.
- **끊김 없는 원격 제어:** Host Sleep Guard가 작업 중 호스트 절전을 방지하며, `mgy-e2ee-v1` 암호화 중계가 Wi-Fi와 셀룰러 전환 시에도 연결을 안정적으로 유지합니다. [`/swarm` 및 잠금 화면 승인 가이드](https://multigravity.app/ko-swarm-mobile.html) · [공식 앱 vs Multigravity 비교](https://multigravity.app/ko-mobile-guide.html)

## ❓ 자주 묻는 질문 (FAQ)

**컴퓨터를 꺼도 되나요?**

로컬 작업 공간에 접근하려면 호스트가 온라인이어야 합니다. Google Remote Agents는 컴퓨터가 꺼져도 클라우드에서 실행됩니다. Google Remote Control은 암호화된 WebRTC로 온라인 호스트에 직접 또는 릴레이를 통해 연결합니다. [Remote Control](https://antigravity.google/docs/remote-control/)

**휴대폰에서도 Google에 로그인해야 하나요?**

자신의 게이트웨이와 페어링하면 됩니다. 선택 기능인 계정 전환은 로컬 OAuth 인증 정보를 읽고 Google에 갱신을 요청하거나 Antigravity를 재시작할 수 있습니다. 선택한 모델 제공업체가 요청을 처리할 수 있습니다.

알림을 켜면 푸시 릴레이가 내용을 잠시 처리한 뒤 Apple 또는 Google이 전송합니다. 엄격한 가림 처리는 기본적으로 꺼져 있습니다. `MGY_PUSH_REDACT=1` 을 설정하거나 푸시를 끄세요. 외부 AI와 웹후크에는 설정한 데이터가 전달됩니다. [보안](SECURITY.md) · [개인정보 처리방침](PRIVACY.md)

**외부에서 100 MiB 파일을 올릴 수 없는 이유는 무엇인가요?**

직접 연결은 파일당 기본 200 MiB이며 조정할 수 있습니다. 릴레이는 64 MiB와 설정값 중 낮은 쪽을 적용합니다. 클라이언트, 파일 형식, 상위 서비스가 추가로 제한할 수 있습니다.

**어떤 버전을 사용해야 하나요?**

평소에는 안정판을 권장합니다. 테스트 파일은 Beta 페이지에서 확인하세요. iOS 테스트는 TestFlight를 사용하세요. 그룹별로 제공 빌드가 다릅니다. [안정판](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Beta의 Assets에 `*-unsigned.ipa` 가 있는 경우에만 직접 서명할 수 있습니다. 직접 서명한 버전에서는 공식 APNs 푸시와 실시간 현황 원격 업데이트를 사용할 수 없습니다.
- **Android** · Google Play 버전은 스토어 업데이트, 시스템 사진 선택기, 표준 FCM 알림을 사용합니다. Direct는 앱 내 업데이트, 내장 선택기, dataSync 포그라운드 서비스를 제공합니다. Beta APK는 Direct에 속합니다. 별개 패키지이므로 같은 채널에서 서명과 버전 코드 조건이 맞아야 덮어쓸 수 있습니다. Direct v1.2.6 이하는 서명이 다릅니다. 먼저 백업한 후 한 번 삭제하고 다시 설치하세요.
- **Beta** · 선택 사항인 5시간 한도 예열은 기본적으로 꺼져 있습니다. 켜면 요청을 보내 한도를 소모할 수 있습니다.

## 공식 Google Antigravity Mobile · Remote Control vs Multigravity (iPhone · Android)

네이티브 앱을 기준으로 비교합니다. 네트워크, 스토어 지역, 조직 정책에 따라 이용 가능 여부가 달라집니다. · 2026-12-26

| 비교 항목 | Google Antigravity Mobile(공식) | Multigravity(무료 · MIT 네이티브) |
| :--- | :--- | :--- |
| **지원 OS 및 기기** | iOS / iPadOS 26+ · Android 14+(휴대폰·폴더블·태블릿, 기기 언어 지원) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA(20개 언어) |
| **원격 제어 및 승인** | 승인, Android 알림 답장, Diff, localhost 미리 보기, 받아쓰기, Swarm; PC 오프 시 클라우드 Remote Agents | APNs / FCM 잠금 화면·Dynamic Island 원탭 승인, Apple Watch 2단계 승인, Diff, localhost 미리 보기, `/swarm` Hive |
| **할당량 및 로컬 도구** | [Google 개요](https://antigravity.google/docs/mobile/overview/) · [워크플로](https://antigravity.google/docs/mobile/workflows/) | 5시간/주간 할당량 위젯(현재 계정 로컬 조회·예비 계정 요청 시 갱신·자동 전환 기본 꺼짐), 예약 전송, PTY, Git Commit / Push, 실시간 음성 |
| **연결 및 지역 제한** | Google Cloud / 암호화 WebRTC; EEA·영국·스위스 제한, Gemini Enterprise 미지원 | 로컬 `mgy` 게이트웨이(LAN / Tailscale / IPv6 / `mgy-e2ee-v1`·자체 릴레이); EEA·영국·스위스·Enterprise 지원([전체 비교](https://multigravity.app/ko-mobile-guide.html)) |

Google 네이티브 앱은 유럽 경제 지역, 영국, 스위스에서 제한되며 Gemini Enterprise는 지원하지 않습니다. 대상 Gemini Team 및 사용량 기반 Workspace 계정은 관리자 승인이 필요할 수 있습니다. 웹은 별도 조건이 적용됩니다. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ CLI 명령어 및 설정

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[안정판 · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [설치 및 문제 해결](docs/installation_and_testing_guide_ko.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

독립 설치 시 `mgy update` 는 더 새로운 안정판을, `mgy update --beta` 는 테스트 버전을 선택합니다. 최신 Beta에서 자동으로 다운그레이드되지 않습니다. 다음 안정판을 기다리거나 수동 복귀 전에 백업하고 호환성을 확인하세요. Homebrew는 `brew upgrade mgy` 를, WinGet은 `winget upgrade GHSaiMo.Multigravity` 를 사용합니다.

<details>
<summary>Beta · Bash / PowerShell</summary>

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Beta
```

</details>

<details>
<summary>🏛️ 아키텍처 개요</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

기본 릴레이는 cloudflared 수동 설정이 필요 없습니다. 설치 프로그램이 예비용으로 내려받을 수 있습니다.

```bash
mgy service install  # OS 네이티브 자동 실행 백그라운드 서비스 등록 (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # 데몬 상태 및 로그 조회 (start / stop / restart / logs -f / uninstall 지원)
mgy pair             # 새 페어링 QR 코드 생성 (-copy / -uri / -hub 6자리 Hub 코드 지원)
mgy hub              # 멀티 호스트 Hub 시작 (LAN 내 mgy 호스트 자동 스캔; -headless 지원)
mgy hub pair <name>  # 6자리 확인 코드로 LAN 내 mgy 호스트 페어링
mgy cockpit          # Cockpit 리포트 서비스 및 액세스 토큰 설정
mgy cloudflare       # Cloudflare 터널 설정 (별칭: mgy cf)
mgy list             # 페어링된 기기 목록 조회
mgy help             # 전체 명령어 및 시작 옵션 보기
```

- **기본 설정 경로**: `~/.multigravity/.env` (구 `~/.antigravity-mobile/` 자동 마이그레이션).
- **고급 문서**: [문서 허브](docs/README.md) — [Antigravity CLI (`agy`) 연동 가이드](docs/agy_cli_guide_en.md), [자체 호스팅 릴레이(BYO-Relay) 가이드](docs/self_hosted_relay_guide_en.md), [IPv6 직결 가이드](docs/ipv6_direct_guide_en.md), [멀티 호스트 Hub 가이드](docs/hub_guide_en.md), [설치 및 운영 가이드](docs/installation_and_testing_guide_ko.md), [iOS 빌드 가이드](docs/ios_build_guide_en.md), [`language_server` RPC 노트](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>제거</summary>

> **제거** · 자동 시작 서비스만 제거하려면 `mgy service uninstall` 을 실행하세요. 포그라운드 프로세스는 별도로 종료하세요. 제거 스크립트는 기본적으로 설정과 페어링을 삭제하며 다른 cloudflared 터널을 중단할 수도 있습니다. 먼저 내려받아 내용을 확인하세요. 아래 예시는 설정과 cloudflared를 모두 유지합니다. Homebrew는 `brew uninstall mgy` 를, WinGet은 `winget uninstall GHSaiMo.Multigravity` 를 사용합니다.

macOS / Linux / Git Bash · [uninstall.sh](scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

</details>

## 소스 빌드 및 기여

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [보안](SECURITY.md) · [개인정보 처리방침](PRIVACY.md)

호환되는 Go 도구 모음을 사용하거나 자동 선택을 켜세요. `make test` 는 cmd와 internal을, `go test ./...` 는 web까지 테스트합니다.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [미디어 키트](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 커뮤니티 생태계

공식 경량 `mgy` CLI 게이트웨이 외에도 커뮤니티 개발자가 공식 [CLI v1 `--json` 규약](docs/cli_json_contract.md)을 기반으로 독립 오픈소스 보조 도구를 구축했습니다:

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (by [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [소개 #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  공식 `mgy` 게이트웨이용 경량 GUI 및 시스템 트레이 클라이언트(Tauri v2 + Rust + React)입니다. 게이트웨이 핵심 로직을 수정하지 않고 공식 `mgy` 바이너리와 `~/.multigravity` 데이터 디렉터리를 그대로 재사용합니다. 시스템 트레이 상주(창 닫힘 시 WebView 자동 해제), 콘솔 창 없는 프로세스 관리 및 고아 프로세스 방지, 외부 인스턴스/백그라운드 서비스 원클릭 인계, 고해상도 QR 페어링 및 실시간 확인, 온라인/오프라인 기기 해지, 마스킹된 실시간 로그, 허용 목록 기반 `.env` 시각적 편집, 공식 `mgy` 원클릭 다운로드(SHA-256 검증), 프록시/미러 가속을 지원하며 `mgy`와 동일한 **20개 언어** UI 및 트레이(아랍어·히브리어 RTL 포함)를 제공합니다. **Windows (x64)** 설치/포터블 패키지, **macOS (Apple Silicon)** `.dmg`, **Linux (x64)** `.deb` / `.AppImage`를 제공합니다.

> ℹ️ 위 프로젝트는 커뮤니티 기여자가 독립적으로 유지관리하며 본 저장소의 공식 릴리스 산출물이 아닙니다. 사용 문의나 기능 제안은 해당 프로젝트 저장소에 직접 Issue로 등록해 주세요.

---

<a id="telegram-group"></a>
## 💬 커뮤니티 & 피드백

### ✈️ Telegram 그룹 (글로벌)

공식 Telegram 그룹 **[t.me/mgyapp](https://t.me/mgyapp)**에서 버그 제보, 기능 제안, 토론 및 최신 릴리스 소식을 함께 나누세요!

<a id="wechat-group"></a>
### 💬 WeChat 사용자 그룹

먼저 WeChat에서 아래 QR 코드를 스캔해 친구를 추가하고, **친구 요청 메모에 `mgy`를 입력**하면 **mgy WeChat 사용자 그룹**으로 초대해 드립니다. 추가할 수 없는 경우 아래 예비 QR 코드를 펼쳐 주세요:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Multigravity WeChat 사용자 그룹 QR 코드 (mgy 메모 시 그룹 초대)" width="260" />
</p>

<details>
  <summary>추가할 수 없나요? 예비 WeChat QR 코드 보기</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Multigravity 예비 WeChat QR 코드 (mgy 메모 시 그룹 초대)" width="260" /><br/>
    <sub>위 WeChat 계정을 추가할 수 없으면 예비 QR 코드를 스캔하고 메모에 <b>mgy</b>를 입력해 주세요.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ 후원 & 지원

**Multigravity**는 완전 무료·오픈소스·무광고이며 핵심 기능에 유료 장벽이 없습니다. 매일의 개발 워크플로에 도움이 되었다면 **Ko-fi**(PayPal / Visa / Mastercard, 플랫폼 수수료 0%) 또는 **Afdian**(WeChat Pay / Alipay)으로 커피 한 잔을 후원해 주세요 — 모든 후원금은 지속적인 인프라 유지 비용에 전액 사용됩니다:

- 🌐 **글로벌 다중 리전 영지식 릴레이 풀 (`mgy-relay`)** 및 VPS 대역폭
- 🔔 **APNs / 푸시 알림 릴레이**, Cloudflare 인프라 및 공식 도메인 유지
- 🍎 **Apple Developer Program 연간 멤버십** (공식 iOS App Store 및 TestFlight 배포 유지)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Ko-fi에서 Multigravity 후원하기" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge&logo=afdian&logoColor=white" alt="Afdian에서 Multigravity 후원하기" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 감사의 말

Multigravity가 첫 아이디어에서 지금의 멀티 플랫폼 컴패니언으로 성장하기까지 영감과 응원을 보내주고 직접 기여해 주신 커뮤니티와 동료분들께 깊이 감사드립니다:

- **[@k7airos](https://github.com/k7airos) (아캉 / Akang · '자오자오지스 / 早早集市' 커뮤니티 운영자)**: Multigravity의 탄생 토대가 된 '早早集市' 기술 커뮤니티를 만들고 이끌어 주셔서 감사합니다. 2026년 9월 Antigravity와 AI 도구를 둘러싼 활발한 교류 속에서 첫 아이디어와 네이티브 프로토타입, 최초 오픈소스 공개가 이루어졌고, 초기 테스터들과 원격 네트워크 연결 방안을 함께 다듬어 나갔습니다. 아캉 님은 본 저장소의 첫 번째 커뮤니티 PR([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1))을 직접 제출하여 iOS 셀룰러 환경에서 Tailscale/VPN 엔드포인트로 자동 전환되도록 핵심 라우팅 문제도 해결해 주셨습니다.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: 초기 핵심 테스터이자 서포터로서 푸시 알림 E2EE와 멀티 노드 통합 허브(`mgy hub`)의 핵심 설계 아이디어를 제안해 주셨으며, Hub 아키텍처와 보안 경계에 대한 깊이 있는 감사 피드백([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54))에도 참여해 주셨습니다.
- **[@SKBL5694](https://github.com/SKBL5694) (바이토우샹 / 白头像)**: 초기 핵심 서포터이자 공동 구축자로서 저장소 [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)번 PR부터 꾸준히 함께하며 실사용 환경에서 다수의 크로스 플랫폼 심층 버그 분석([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128))을 제공해 주셨고, iOS 긴 대화 입력 지연 근본 해결, 컴팩션 후 컨텍스트 복원(Post-Compact Rehydration) 강화 및 프로젝트별 범위 필터, 읽기 전용 Lifecycle Hooks 뷰어, iOS 알림 권한 동기화 및 라이브 액티비티 좀비 카드 개선 등 핵심 안정성 향상에 주도적으로 기여해 주셨습니다([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) 등).
- **[@iamtmac](https://github.com/iamtmac) (39)**: 초기 핵심 테스터이자 서포터로서 2026년 11월부터 실환경 트러블슈팅에 참여해 모바일 플러그인 탭 크래시 수정과 Cockpit Tools v1.4 SQLite 계정 인덱스 호환([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6))을 기여해 주셨으며, 이후 Hub 데이터 레이스 및 노드 IP 마이그레이션 덮어쓰기 방지, Relay 탐색 정렬 일관성, 할당량 패널 캐시 정합성, Inspector 프로세스 비정상 판정, Windows 로그 로테이션 등 핵심 백엔드 경계 문제를 집중적으로 해결해 주셨습니다([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (바이야 / Baiya)**: 핵심 오픈소스 기여자로서 Multigravity 전 영역, 특히 **iOS 프런트엔드 UX와 인터랙션 디테일 완성도** 향상에 크게 기여해 주셨습니다 — 반투명 글래스 제자리 전체화면 입력창, 커서 기준 `@` 멘션 및 전송 직후 오작동 중지 방지 가드, 하단 스크롤 점프 버튼 오표시 수정, 대화별 권한 모드 개별 지정, 펼칠 때만 동작하는 단계/사고 과정 지연 번역, 120Hz 좌측 스와이프 정밀 타임스탬프 및 AI 응답 소요 시간 표시, 드래그 앤 드롭 대화 정렬, iOS 18+ 하위 호환, `@Observable` 렌더링 최적화, 자체 서명 빌드 파라미터화를 폭넓게 다듬어 주셨으며, 크로스 디바이스 로밍 초안 엔진, 커스텀 AI 어시스트 API, Desktop/Web 로컬라이제이션 및 Go 게이트웨이 동시성·보안·성능 강화에도 깊이 기여해 주셨습니다.

또한 코드 기여, 버그 제보, 다국어 문서 개선 및 커뮤니티 피드백 공유로 Multigravity를 함께 키워 주시는 **[모든 오픈소스 기여자 여러분](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)**께도 진심으로 감사드립니다.

---

## 📄 라이선스

본 프로젝트는 [MIT 라이선스](LICENSE)로 배포됩니다. Issue와 Pull Request를 언제나 환영합니다!
