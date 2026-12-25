# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <b>한국어</b> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **Google Antigravity AI Agent를 위한 풀스택 모바일 및 원격 컴패니언.**  
> 언제 어디서나 iPhone, iPhone Duo, iPad, Android 또는 모바일 브라우저에서 실시간 대화, 명령 승인, 멀티 에이전트 워크플로 제어, 컨텍스트 수위 및 할당량 모니터링을 수행하세요.  
> ✨ **핵심 특징**: 네이티브 **iOS·Android 5시간/주간 할당량 위젯**, **Dynamic Island 및 잠금화면 원탭 승인**, **독립 Apple Watch 앱(`v1.3.9`)**, 그리고 **모바일 localhost 실시간 미리보기 및 요소 피커** 지원 — 20개 언어·100% 무료 MIT 오픈소스.  
> 🔒 **공식 로컬 ConnectRPC 브리지 · 자격 증명 탈취 제로**: 로컬 Go 게이트웨이가 내 컴퓨터에서 실행 중인 정품 Antigravity 런타임과 로컬 **ConnectRPC**로 직접 통신합니다 — **Google OAuth 토큰을 절대 추출하지 않으며 API 프록시나 자동 계정 풀링(account pooling) 도구로 동작하지 않습니다**. 원격 릴레이 구간은 영지식 E2EE(`mgy-e2ee-v1`)를 강제하며, 선택형 예비 계정 할당량 조회는 백그라운드 폴링 없이 요청 시에만 지연 로드(lazy-load)됩니다.  
> 
> *저장소 이름은 `antigravity-mobile`, 공식 제품 브랜드는 **Multigravity**, 글로벌 CLI 도구는 **`mgy`**입니다.*

[![Release](https://img.shields.io/github/v/release/GHSaiMo/antigravity-mobile?color=blue&style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Beta Channel](https://img.shields.io/badge/Beta%20Channel-Pre--release-F59E0B?style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
[![App Store](https://img.shields.io/badge/App%20Store-iOS%20Official-0D96F6?style=flat-square&logo=apple&logoColor=white)](https://apps.apple.com/app/id6835508934)
[![TestFlight](https://img.shields.io/badge/TestFlight-Public%20Beta-007AFF?style=flat-square&logo=apple&logoColor=white)](https://testflight.apple.com/join/YM7f4aSK)
[![Google Play](https://img.shields.io/badge/Google%20Play-Android%20Official-0F766E?style=flat-square&logo=googleplay&logoColor=white)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)
[![Android](https://img.shields.io/badge/Android-APK%20Direct%20Install-3DDC84?style=flat-square&logo=android&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20NAS-FCC624?style=flat-square&logo=linux&logoColor=black)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%2B%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Windows](https://img.shields.io/badge/Windows-x86__64-0078D6?style=flat-square&logo=windows&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Kotlin](https://img.shields.io/badge/Kotlin-2.2+-7F52FF?style=flat-square&logo=kotlin&logoColor=white)](https://kotlinlang.org)
[![Swift](https://img.shields.io/badge/Swift-6.0-F05138?style=flat-square&logo=swift&logoColor=white)](https://swift.org)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![X](https://img.shields.io/badge/X-@MultigravityApp-000000?style=flat-square&logo=x&logoColor=white)](https://x.com/MultigravityApp)
[![Telegram](https://img.shields.io/badge/Telegram-@mgyapp-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/mgyapp)
[![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)](LICENSE)

<p align="center">
  <img src="images/ko/hero.jpg" alt="Multigravity — Google Antigravity를 위한 네이티브 모바일 컴패니언" width="760" />
</p>

<p align="center">
  🌐 <b>공식 사이트</b>: <a href="https://multigravity.app/ko.html">multigravity.app/ko.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>: <a href="https://apps.apple.com/app/id6835508934">iOS 다운로드</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>: <a href="https://testflight.apple.com/join/YM7f4aSK">공개 베타</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>: <a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Android 다운로드</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">최신 릴리스 v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">베타 채널 (Beta)</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">WeChat 그룹</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">후원하기</a>
</p>

> 🎉 **iOS용 Multigravity가 Apple App Store에 정식 출시되었습니다!**  
> 수동 빌드나 자체 서명 없이 **[App Store](https://apps.apple.com/app/id6835508934)**에서 바로 다운로드할 수 있으며(미국·한국 포함 174개 국가 및 지역 지원, 별도 설정 없이 체험 가능한 **오프라인 데모 모드** 내장), 최신 기능을 먼저 써보려면 **[TestFlight 공개 베타](https://testflight.apple.com/join/YM7f4aSK)**에 참여하세요.

https://github.com/user-attachments/assets/575a40d2-853c-4a61-86c7-2919594180aa

---

## ⚡ 빠른 시작

### 1. 데스크톱 / 서버 게이트웨이(`mgy`) 설치

**macOS (Apple Silicon / Intel)**, **Linux (x86_64 / NAS / 헤드리스 서버)**, **Windows (x86_64)**를 지원합니다. 설치·제거 스크립트가 로컬 프록시를 자동 감지하고 지역 및 연결성에 따라 GitHub 직결 또는 고속 미러를 선택합니다:

**Homebrew (macOS / Linux — 권장):**
```bash
brew install GHSaiMo/tap/mgy
```

**원라인 스크립트 (macOS / Linux / Windows Git Bash):**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**AI 에이전트에게 설치 맡기기 (Antigravity / Claude Code / Cursor / Codex):**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>또는 내장 Agent Skill 직접 로드: [`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 중국 본토 네트워크 사용자용 (미러 가속)</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **GUI 및 시스템 트레이를 선호하시나요?** 커뮤니티에서 독립적으로 유지관리하는 오픈소스 데스크톱 컴패니언 **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** 을 사용해 보세요 (Windows / macOS / Linux 지원, 20개 언어 UI·트레이, 콘솔 창 없이 공식 `mgy` 관리 — [자세히 보기](#community-ecosystem)).

### 2. 모바일 / 웹 클라이언트 설치 또는 열기
- **iOS**: 🎉 Apple App Store 정식 출시! **[App Store](https://apps.apple.com/app/id6835508934)**에서 원탭 설치 (**한국어 / English / 简体中文 / 繁體中文 / 日本語 / Türkçe / Tiếng Việt / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu 20개 언어 네이티브 UI**), **[TestFlight 공개 베타](https://testflight.apple.com/join/YM7f4aSK)** 참여, 또는 **[베타 채널](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)**에서 최신 `Multigravity-*-unsigned.ipa` 사이드로드 가능(미서명 IPA는 베타 채널에만 제공되며 안정판 iOS는 App Store 배포; 소스 빌드는 [iOS 로컬 빌드 가이드](docs/ios_build_guide_en.md) 참고).
- **Android**: 🎉 **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** 정식 출시(`v1.3.9`, 177개 국가/지역, 오프라인 데모 모드 내장). 또는 [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)에서 `Multigravity-v1.3.9.apk`를 직접 다운로드하세요(고정 릴리스 키스토어 서명, **설정 → 정보 → 버전** 내 SHA-256 검증 앱 내 자동 업데이트 및 [Obtainium](https://github.com/ImranR98/Obtainium) 추적 지원; `v1.2.7`–`v1.3.8` 사용자는 바로 덮어쓰기 업그레이드 가능하며 `v1.2.6` 이하 버전은 1회 삭제 후 설치 필요).
- **PC 데스크톱 웹 / 모바일 PWA**: 앱 설치 불필요. `mgy` 콘솔에 표시된 영구 전용 서브도메인(`https://<8hex>.multigravity.app`)을 열면 PC에서 풀 **데스크톱 워크벤치(비 PWA)**를, 모바일에서는 홈 화면에 **PWA(`/?view=pwa`)**를 추가해 사용할 수 있으며 전 구간 E2EE 및 노드 전환 자동 추적을 지원합니다.
- **🧪 상시 베타 채널 (미리보기 / 사이드로드)**: 고정 주소 **[GitHub Beta Channel](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)**에서 최신 프리뷰 게이트웨이, 동일 서명 키의 Android 베타 APK 및 **iOS 미서명 IPA**를 바로 다운로드할 수 있습니다. 데스크톱에서는 `mgy update --beta`로 베타를 추적하며, 안정판 사용자에게 영향을 주지 않고 `mgy update`로 언제든 안정판으로 복귀할 수 있습니다.

### 3. 실행 및 QR 코드 스캔으로 페어링
```bash
mgy
```
포그라운드로 실행하면 `mgy`가 다중 리전 E2EE 릴레이 풀에 자동 연결되며(**`cloudflared` 불필요**), **영구 전용 서브도메인(`https://<8hex>.multigravity.app`)**과 모바일·PC 브라우저 페어링용 일회성 QR 코드를 출력합니다.

- **2번째 호스트 / 헤드리스 Linux 서버 추가하기**: 추가 컴퓨터에서 `mgy`를 실행하거나(SSH 환경에서는 `mgy pair -uri`로 단일 줄 `agy://pair?...` 링크 출력), 모바일 앱의 대화 목록에서 **상단 `Multigravity` 제목을 길게 눌러** 호스트 선택기를 연 뒤 **호스트 추가**를 탭하세요. QR 스캔, 하단의 **페어링 링크 입력 또는 붙여넣기**로 원탭 붙여넣기, 또는 `agy://pair?...` 링크를 직접 열어 기존 호스트를 해제하지 않고 추가 페어링할 수 있습니다.

---

## 🖼️ 인터페이스 갤러리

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

> *위 스크린샷은 모두 내장된 **오프라인 데모 모드**(네이티브 다크 한국어 UI, Antigravity 2.36.0 프로토콜 및 실시간 iOS Dynamic Island·잠금 화면 Live Activity·홈 화면 위젯 정렬)에서 촬영되었습니다 — 페어링 전 바로 체험해 보세요.*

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

---

## ✨ 핵심 기능

### 1. 전 플랫폼 일관된 실시간 스트리밍, 런치패드 & AI 어시스트 스위트
- **4개 플랫폼 커버리지, 20개 언어 네이티브 UI & 독립 멀티 게이트웨이**: 네이티브 **iOS**(SwiftUI / Swift 6, **iPhone Duo** 폴더블 및 홈 화면 빠른 동작 포함), 네이티브 **Android**(Jetpack Compose Material 3), 무빌드 임베디드 **PWA Web**, **데스크톱 워크벤치(`/`)** — **20개 언어(한국어 / English / 简体中文 / 繁體中文 / 日本語 / Türkçe / Tiếng Việt / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu)** 자동 협상(기타 로케일은 영어 폴백), **독립 멀티 호스트 전환**(상단 제목 가로 스와이프, 중앙 슬라이드 피커, 비활성 호스트 승인 알림), **설정 → 정보 → 호스트 업데이트**에서 원탭 원격 **`mgy` 게이트웨이 자체 업데이트** 지원.
- **2단계 새 대화 런치패드 & 계정별 모델 동기화**: 컴팩트 포커스 / 확장 탐색 모드 간 부드러운 전환, 고정 슬래시 명령·프롬프트 템플릿·워크플로 실행기 및 기기 간 단축키 동기화; **계정별 주력·보조 모델 설정**을 모든 기기에서 동기화.
- **AI 어시스트 스위트**: 로컬 Antigravity RPC 기반 무상태 동작(추가 세션 생성 없음, 기기 간 토글 동기화) 및 **사용자 지정 API 키·게이트웨이 프로바이더 카탈로그·원격 `/models` 실시간 선택** 지원: **스마트 번역**(제목·개요 자동 번역, **토큰 폭증을 막는 펼침 시 지연 번역**, Live Focus 및 iOS Live Activity 번역), **다음 프롬프트 제안**(탭하여 입력 + 1.2초 길게 눌러 바로 전송 진행 바), **`/compact` 이후 컨텍스트 복원**(경량 로컬 `PreInvocation` 훅).
- **데스크톱급 단계 계획 카드, 오프라인 KaTeX & 온디맨드 전체 화면 입력기**: 네이티브 **단계 계획 카드**, 확장형 `Working` 진행 행, **입력 손실 없는 전체 화면 에디터**, **대화 정렬 모드**, **수동 스크롤 시 자동 추종 일시 중지**, **전체 세션 턴 개요·테일 윈도 디스크 캐시** 및 >64 MiB 스트리밍 디코딩; 180+ 언어 구문 강조, 단어 단위 인라인 Diff, **오프라인 KaTeX 수식 렌더링(`mhchem` 및 내장 폰트)**, Mermaid 자동 복구, **2단계 HD 이미지 미리보기**, **인터랙티브 HTML 아티팩트 카드**, 테마 연동 **MCP Apps(`ui://`) / Generative UI**, 지연 로드 PDF 미리보기.

### 2. 핵심 의사결정, Antigravity 2.36.0 완전 대응 & 모델 시너지
- **인터랙티브 의사결정 카드, 대화별 권한 오버라이드 & 고위험 Diff 미리보기**: 단일·**다중 선택 `ask_question`**, 요약 헤더와 접이식 Diff를 갖춘 고위험 명령 승인, **Agent Inbox 승인 고정**, 범위 지정 쓰기 승인, **대화별 권한 모드 오버라이드**(`Review` / `Auto` / `Turbo`), 플러그인 권한 철회 및 신뢰되지 않은 워크스페이스 원클릭 승인 완벽 지원.
- **Antigravity 2.36.0 기능 100% 정렬**: **Gemini 4 Neon**(`XHigh` 추론), 서브메뉴 그룹형 **Orchestrator (Neon / Carbon / Argon)**, Hydrogen, Carbon, Claude 5.5 모델 및 인라인 풀 할당량 지원; **브라우저 라이브 뷰 및 터치 제어권 인수**, **원격 SSH 호스트 관리**, **Marketplace 탐색 및 Plugin/MCP OAuth 완결**, 워크스페이스 파일/코드 검색, 아티팩트 스냅샷, Worktree PR 및 `agy CLI` 음성 릴레이 자동 감지.
- **계획 승인, `/btw` 분기 서랍, 다중 슬래시 명령 & 아카이빙**: 원클릭 `Proceed` 실행, **대화 아카이빙**, Fork/Worktree 분기, 코드 롤백, 메시지당 **다중 순서 `/slash` 명령**; 리디자인된 **`/btw` 트리 분기 서랍**(원탭 메인 대화 삽입) 및 `/skill` 칩 미리보기.

### 3. 멀티 에이전트 워크플로, Swarm 보드, 터미널 & 자동화
- **동적 워크플로 라이프사이클(`run_workflow`)**: 내장 템플릿 즉시 실행, Python 오케스트레이션 스크립트 보안 승인 인터셉트, 단계 파이프라인 시각화, 각 에이전트의 **실제 런타임 모델**을 표시하는 병렬 서브에이전트 그리드, 터미널 로그 및 구조화 JSON 아티팩트 제공. 실행 중인 서브에이전트 상태 바를 탭해 상세 화면으로 즉시 점프.
- **Swarm 보드 & 라이브 터미널**: 페이징·**중첩 Markdown 리스트·플로팅 최하단 이동 버튼**을 갖춘 데스크톱급 `/swarm` 협업 보드 및 **움직이는 픽셀 벌 배지로 활성 Swarm 세션 상단 부상**; 네이티브 PTY 터미널 WebSocket 스트림, 동적 MCP 서버 토글, Agent Memories CRUD, 브라우저 서브에이전트 제어.
- **데스크톱 정렬 자동화 & 글로벌 작업 센터**: 전 플랫폼에서 **프롬프트로 생성(Create-with-Prompt)** 또는 cron 편집기로 자동화 생성(예약 프롬프트 말풍선 기본 접힘·탭 확장, 오프라인 로컬 스캔 백업, "지금 실행" 트리거); 실시간 터미널 로그 테일링과 함께 글로벌 백그라운드 작업 모니터링.

### 4. 전이중 실시간 음성 & 멀티모달 인터랙션
- **실시간 음성 통화, 받아쓰기 & 답변 낭독**: 전 플랫폼 Antigravity 전이중 실시간 음성 프로토콜 지원(iOS 하드웨어 음향 에코 제거 AEC 내장); 스트리밍 음성 입력, 답변 음성 낭독, 실시간 자막, 대화 중 끼어들기(barge-in) 및 배속 재생.
- **멀티모달 입력 & 아티팩트**: `@` 컨텍스트 멘션, **슬라이드 다중 선택 & 가장자리 자동 스크롤** 앨범 피커, **실시간 진행률·멱등 재시도 지원 스트리밍 E2EE `req-bin2`** 기반 오디오/비디오(`≤200MB`, `.amr` 음성 포함) 및 일반 파일(`≤50MB`) 업로드; **스마트 WeChat 채팅 기록 ZIP 추출·오프라인 캐시·네이티브 타이포그래피 렌더링**; 크로스플랫폼 자유 텍스트 선택 팝업; iOS 문서 스캔; AI 이미지 생성; 7종 엄선 테마(Solarized Light, Nord 등) 원클릭 롱이미지 포스터 공유.

### 5. 컨텍스트 분석 & 할당량 대시보드
- **실시간 컨텍스트 분석, 토큰 요약 & 처리량**: 상단 바에 실시간 컨텍스트 사용률 링, **클릭 점프 가능한 Top-3 소비 단계 컨텍스트 분석**, 세션 토큰 요약, 압축 상한 안내 및 `TTFT / TPS` 속도 표시, 한계 근접 시 원탭 `/compact` 구조 카드 자동 제공.
- **저위험 할당량 갱신, 예비 리셋 카드, 고전 도서 이스터에그 & 스와이프 토큰 차트**: Claude / Gemini(5시간 & 주간) 및 Argon 실시간 할당량과 읽기 전용 **예비 할당량 리셋 카드** 모니터링; 활성 계정은 로컬 LS에서 직접 읽고 예비 계정은 백그라운드 폴링 없이 **Cockpit Tools v1.5+** 로컬 WebSocket으로 **10분 온디맨드 지연 갱신**. **본인 소유 계정의 수동 전환**(자동 계정 풀링 없음), 동적 비용·할당량 추정, **3뷰 스와이프 토큰 히스토리 캐러셀**, **다국어 세계 고전 도서 토큰 이스터에그**, WYSIWYG 리포트 포스터 포함.
- **풀사이즈 할당량·활성 대화 위젯 + CarPlay Live Activities (iOS)**: `QuotaStatusWidget`(`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) 및 **`AgentStatusWidget`(활성 대화 `Small`–`Large`)**로 iPhone·iPad·스탠바이·iOS 26 CarPlay 위젯·macOS 데스크톱 전 영역 지원 — 5시간/7일 잔량, 실시간 리셋 카운트다운, 원탭 새로고침 및 멀티 세션 현황 표시; CarPlay 대시보드와 Apple Watch 스마트 스택에도 고대비 2줄 실시간 실행 단계 및 승인 알림 표시.

### 6. 모바일 엔지니어링 루프 & 하드웨어 생태계
- **코드 & 워크스페이스 관리**: 홈 목록 인라인 프로젝트/대화 필터링, 로컬 워크스페이스 생성, **로컬 폴더 선택·디렉터리 생성·비동기 진행·자동 등록을 갖춘 GitHub 저장소 클론**, SQLite FTS5 전체 대화 초고속 전문 검색, Markdown 내보내기, `Changes` Diff, 고속 캐시 `git status` + 네이티브 `Commit & Push` 및 브랜치 관리. 대화 목록과 말풍선에 **실시간 GitHub PR 상태 배지 및 상세 팝업** 자동 표시, `/slash` 명령·제스처 가이드·MCP/스킬 헬스 보드 제공.
- **크로스 디바이스 커서 & 물리 주변기기**: Follow-Me 커서 엔진이 데스크톱과 모바일 간 활성 세션을 지능적으로 조율합니다. `integrations/yoooclaw/` 하드웨어 연동으로 웨어러블 푸시-투-토크 버튼에서 음성을 활성 세션으로 즉시 주입할 수 있습니다.

### 7. 영지식 E2EE, 다중 리전 릴레이 풀 & 보안 푸시
- **영구 전용 서브도메인, 다중 리전 E2EE 릴레이 풀 & 재페어링 없는 SSO**: `cloudflared` 없이 즉시 영지식 다중 VPS E2EE 릴레이 풀에 자동 연결(패킷 손실 반영 다중 샘플 RTT 측정, 히스테리시스 고정, 절전 해제 즉시 탐지, 자동 페일오버)하며 **영구 서브도메인(`https://<8hex>.multigravity.app`)**으로 PC 데스크톱 워크벤치(비 PWA)에 바로 접속(중앙 SSO 볼트 및 노드 전환 503 자동 복구); **[자체 호스팅 릴레이(BYO-Relay)](docs/self_hosted_relay_guide_en.md)**, **[IPv6 직결](docs/ipv6_direct_guide_en.md)**, LAN Wi-Fi, Tailscale도 지원.
- **기기별 20개 언어 푸시, 3모드 Live Activity 개인정보 보호, 잠금 화면 승인 & 5개 풀 할당량 수호**: 네이티브 **iOS APNs·잠금 화면 빠른 승인·Live Activities**(일반 APNs 30초 스로틀링 및 **3모드 요약 개인정보 보호: 모두 표시 / 잠금 시 숨김 / 모두 숨김**)와 **Android FCM**을 **페어링된 각 기기 언어**(20개 언어: 한국어 / English / 简体中文 / 繁體中文 / 日本語 / Türkçe / Tiếng Việt / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu)로 네이티브 전송; **푸시 내용 마스킹(`MGY_PUSH_REDACT`)**, 알림 세부 설정, 작업 정체 경고, 데스크톱 처리 완료 배너 자동 무음 해제, 5개 할당량 풀 감시 및 작업 중 호스트 절전 방지 지원.
- **영지식 E2EE v2 & 로컬 우선 보안**: **E2EE v2**(ECDH P-256 + HKDF-SHA256 + AES-256-GCM, 리플레이 및 WebSocket 시퀀스 보호), 강제 E2EE, 릴레이 구간 평문 원천 거부(`HTTP 426`), Keychain / EncryptedSharedPreferences 보안 저장, 민감 경로 차단 목록 및 WebSocket 속도 제한 구현.

---

## 🏛️ 아키텍처 개요

```text
모바일 클라이언트 (iOS / Android / PWA) ──[LAN / Tailscale / Zero-Knowledge E2EE Relay / Cloudflare HTTPS]──▶ mgy Go Gateway ──▶ Antigravity Core (language_server)
```

| 계층 | 핵심 구성 요소 | 설명 |
| :--- | :--- | :--- |
| **모바일 클라이언트** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | 완전한 대화형 UI, 투명 E2EE 전송, 음성 통화, 워크플로 보드, 할당량·토큰 감사 |
| **로컬 게이트웨이 (`mgy`)** | 단일 Go 바이너리 (`cmd/gateway` / `internal/`) | 자가 치유 인스턴스 탐색, E2EE 릴레이/WS/ConnectRPC 프록시, FTS5 검색, 할당량·푸시 엔진 |
| **원격 & 하드웨어** | Zero-Knowledge Relay (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | 다중 리전 E2EE 릴레이 풀, Cloudflare 자동 폴백, 동시 지연 측정, 웨어러블 하드웨어 음성 브리지 |

---

## 🛠️ CLI 명령어 및 설정

```bash
mgy                  # 포그라운드로 게이트웨이 시작 및 페어링 QR 출력 (한국어: mgy --lang ko)
mgy service install  # OS 네이티브 자동 실행 백그라운드 서비스 등록 (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # 데몬 상태 및 로그 조회 (start / stop / restart / logs -f / uninstall 지원)
mgy update           # mgy 게이트웨이 버전 확인 및 자체 업데이트 (버전 지정 가능, 예: mgy update v1.3.9)
mgy pair             # 새 페어링 QR 코드 생성 (-copy / -uri / -hub 6자리 Hub 코드 지원)
mgy hub              # 멀티 호스트 Hub 시작 (LAN 내 mgy 호스트 자동 스캔; -headless 지원)
mgy hub pair <name>  # 6자리 확인 코드로 LAN 내 mgy 호스트 페어링
mgy cockpit          # Cockpit 리포트 서비스 및 액세스 토큰 설정
mgy cloudflare       # Cloudflare 터널 설정 (별칭: mgy cf)
mgy list             # 페어링된 기기 목록 조회
mgy clear all        # 모든 페어링 기기 해제 (또는: mgy clear <dev_id>)
mgy help             # 전체 명령어 및 시작 옵션 보기
```

- **기본 설정 경로**: `~/.multigravity/.env` (구 `~/.antigravity-mobile/` 자동 마이그레이션).
- **주요 환경 변수**: `MULTIGRAVITY_PORT` (`58900`), `CF_TUNNEL_ENABLED` (`1`), `APNS_ENABLED` (`1`), `MGY_PREVENT_SLEEP` (`1` 작업 중 절전 방지), `MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms` 자동 감지), `MULTIGRAVITY_LOG_LEVEL` (`info`).
- **고급 문서**: [문서 허브](docs/README.md) — [Antigravity CLI (`agy`) 연동 가이드](docs/agy_cli_guide_en.md), [자체 호스팅 릴레이(BYO-Relay) 가이드](docs/self_hosted_relay_guide_en.md), [IPv6 직결 가이드](docs/ipv6_direct_guide_en.md), [멀티 호스트 Hub 가이드](docs/hub_guide_en.md), [설치 및 운영 가이드](docs/installation_and_testing_guide_en.md), [iOS 빌드 가이드](docs/ios_build_guide_en.md), [`language_server` RPC 노트](docs/ls_rpc_integration_notes.md).

<details>
<summary>🗑️ 게이트웨이 완전 삭제 및 설정 정리</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(설정을 유지하려면 `--keep-config`, Cloudflare 엔진을 유지하려면 `--keep-cf` 옵션 사용)*
</details>

---

## 💻 소스에서 직접 빌드

```bash
make build          # bin/mgy 컴파일
make run            # 로컬 테스트 인스턴스 실행
make install-local  # ~/.local/bin/mgy 경로에 설치
make test           # Go 단위 및 통합 테스트 실행
```

---

## ⚖️ 모바일에서 Google Antigravity를 사용하는 방법 비교

| 기능 | 공식 Antigravity Mobile & Web | 원격 데스크톱 (RDP / RustDesk / VNC) | 서드파티 멀티 에이전트 래퍼 | **Multigravity (네이티브 로컬 컴패니언 · MIT)** |
| :--- | :--- | :--- | :--- | :--- |
| **OS·기기·지역 지원** | iOS 26+ / Android 14+ 필수(Android Wi-Fi 태블릿 미지원); EEA·영국·스위스·Gemini Enterprise 제외 | 범용 화면 스트리밍 뷰어 | 별도 래퍼 UI (제품별 상이) | **iOS 17+ / iPad / iPhone Duo(App Store), Android 8.0+(폰·태블릿·Google Play/서명 APK) 및 Web; EEA/영국/Enterprise 포함 전 세계 사용 가능** |
| **언어 및 AI 어시스트** | 영어 UI 전용 | 데스크톱 화면 그대로 미러링 | 벤더별 상이 | **UI·푸시 20개 언어 네이티브 지원(한국어 포함) + 내장 AI 지연 번역 및 다음 프롬프트 제안** |
| **잠금 화면 승인 & Dynamic Island** | 민감 정보 가림 일반 푸시만 지원; Dynamic Island·실시간 현황·홈 위젯 없음 | 없음 (화면 뷰어 실행 필요) | 제한적 / 플랫폼별 상이 | **네이티브 APNs 잠금 화면 원탭 허용/거부, Dynamic Island 실시간 단계, 실시간 현황, CarPlay 및 독립형 watchOS(`v1.3.9`)** |
| **5시간/주간 할당량·캐시·멀티 계정** | 5시간/주간 위젯, 토큰 히트맵, 계정 빠른 전환 없음 | 데스크톱 화면에서만 확인 | Antigravity 실제 할당량 동기화 누락 잦음 | **5개 풀 5h/7d 게이지, iOS/Android 홈·잠금 위젯, 20주 히트맵, 컨텍스트 분석 및 본인 다계정 전환** |
| **파워 유저 워크벤치 도구** | PTY 터미널, Git Commit/Push, Fork/롤백, 양방향 Live Voice, `/btw` 사이드 챗, 영상/음성/ZIP 업로드 미지원 | 전체 데스크톱 GUI (핀치 줌 필요) | 하네스·MCP·스킬 대체 또는 래핑 | **PTY 터미널, Git Commit & Push, 롤백/Fork, 전이중 음성 통화, `/btw` 서랍, 자동화, 200MB 미디어/ZIP 및 `/swarm` Hive** |
| **아키텍처·클라우드 vs 로컬·프라이버시** | 비공개 Google 클라우드 릴레이·WebRTC; 노트북 꺼도 실행되는 클라우드 Remote Agents 강점(Workspace 기본 꺼짐) | 그래픽 데스크톱 유지 및 업체 릴레이 의존 | 외부 벤더 API/백엔드 의존 | **셀프호스트 ConnectRPC(macOS/Linux/NAS/Windows) + OAuth 토큰 비노출 영지식 E2EE(`mgy-e2ee-v1`); PC 계정 전환 시 재로그인 불필요, LAN/Tailscale/IPv6/`mgy-relay` Docker(`v1.3.9`) 및 Hub** |
| **라이선스·비용·오프라인 체험** | 무료 (Google 계정 필요); 비공개 소스 | 무료 / 유료 | 무료 / 구독제 | **100% 무료 MIT 오픈소스, 추적·페이월 없음, 5초 내장 오프라인 데모 모드** |

## ❓ 자주 묻는 질문 (FAQ)

- **Google 공식 Antigravity Mobile 앱이 출시되었는데, 왜 Multigravity를 선택하거나 함께 쓰나요?**  
  Google은 2026년 12월 공식 네이티브 **Antigravity Mobile**(`iOS 26+` / `Android 14+`)을 출시했으며, 노트북을 끈 채 Google 클라우드에서 **Remote Agents**를 돌릴 때 매우 편리합니다. **Multigravity**(`GHSaiMo/antigravity-mobile`, [multigravity.app/ko.html](https://multigravity.app/ko.html))는 공식 앱과 충돌 없이 보완하는 **100% 무료 MIT 오픈소스·로컬 우선 파워 유저 워크벤치**로, **EEA·영국·스위스, Gemini Enterprise 또는 원격 제어가 잠긴 Workspace 환경**, **iOS 17–25·Android 8–13·Android 태블릿·[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)(`v1.3.9`, 177개 지역) 또는 직접 서명 APK 설치**, **한국어·일본어·히브리어 포함 20개 언어 네이티브 UI 및 AI 자동 번역**, **Dynamic Island 원탭 승인·잠금 화면 실시간 현황·iOS/Android 5h/7d 할당량 위젯·20주 히트맵·계정 전환**, 모바일 **PTY 터미널·Git Commit & Push·코드 되돌리기·양방향 음성·`/btw`·200MB 미디어/ZIP 업로드**, 그리고 LAN/Tailscale/IPv6/자체 릴레이 기반 **영지식 E2EE**가 필요할 때 최적입니다. *(참고: 스토어의 동명 "Antigravity" 드론 앱과는 무관합니다.)*
- **Multigravity는 `multigravity-pro`나 T3 Code 같은 서드파티 래퍼와 어떻게 다른가요?**  
  Multigravity는 사용자의 공식 로컬 Antigravity IDE/CLI를 위한 순수 **모바일 및 원격 컴패니언**(CLI 바이너리 `mgy`, 공식 사이트 [multigravity.app/ko.html](https://multigravity.app/ko.html))입니다. 데스크톱 멀티 프로필 런처(`multigravity-pro`)나 서드파티 코딩 하네스가 아니며, 모든 모델 호출·스킬·MCP 서버·`/swarm` 워커는 내 컴퓨터의 공식 Antigravity가 그대로 실행합니다.
- **내 소스 코드나 Google 계정 자격 증명이 외부 클라우드에 업로드되나요?**  
  아니요. Multigravity는 Google 인증 토큰을 추출하거나 Google API를 프록시하지 않습니다. 모든 대화, 코드 Diff, 첨부 파일은 내 휴대폰과 내 컴퓨터의 로컬 `mgy` 게이트웨이 사이에서만 전송되며, 원격 릴레이 연결은 종단간 암호화(`mgy-e2ee-v1`: ECDH P-256 + HKDF-SHA256 + AES-256-GCM; 평문은 HTTP 426으로 차단)를 강제합니다. 선택형 APNs 푸시 릴레이(`push.multigravity.app`) 역시 완전 무상태로 데이터베이스나 메시지 로그를 일절 저장하지 않습니다.
- **데스크톱 게이트웨이를 설치하기 전에 먼저 체험해 볼 수 있나요?**  
  네. 공식 **[iOS App Store 버전](https://apps.apple.com/app/id6835508934)**과 **[Google Play(`v1.3.9`)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** 모두 별도 설정 없는 **오프라인 데모 모드**가 내장되어 있어 페어링 전에도 대화 UI, 승인 카드, `/swarm` 하이브, Mermaid 계획 검토, 할당량/토큰 대시보드를 바로 체험할 수 있습니다.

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

### ✈️ Telegram 그룹 (글로벌 · EN / KO / JP)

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
