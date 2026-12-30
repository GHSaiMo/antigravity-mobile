# Multigravity (`mgy`) 설치, 테스트 및 운영 가이드

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | **한국어** | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

이 가이드는 **macOS, Linux, Windows** 환경에서 **Multigravity (`mgy`)** 데스크톱/서버 게이트웨이(현재 안정판: **`v1.4.0`**)의 전체 수명 주기를 다룹니다. 원라인 설치 및 자동 업데이트, 설정 디렉터리 구조, 로컬 검증 절차, 백그라운드 데몬 운영, 완전 제거 및 문제 해결 방법을 안내합니다.

---

## 목차

1. [원라인 설치, 자동 업데이트 및 동작 원리](#1-원라인-설치-자동-업데이트-및-동작-원리)
2. [설정 파일 및 데이터 디렉터리 구조](#2-설정-파일-및-데이터-디렉터리-구조)
3. [로컬 검증 및 테스트 플레이북](#3-로컬-검증-및-테스트-플레이북)
4. [완전 제거](#4-완전-제거)
5. [공식 릴리스 에셋 매트릭스](#5-공식-릴리스-에셋-매트릭스)
6. [자주 묻는 질문 및 문제 해결](#6-자주-묻는-질문-및-문제-해결)

---

## 1. 원라인 설치, 자동 업데이트 및 동작 원리

### 1.1 권장 설치 명령어

설치 스크립트 언어: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

컴퓨터나 서버를 온라인으로 유지하고 Antigravity 데스크톱 앱에 로그인한 상태로 실행해 두세요. 화면 없는 서버에서는 CLI 서버를 시작하세요. `agy` 대화형 화면만 열어서는 연결할 수 없습니다. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 PC AI에게 원클릭 설치 요청 (추천)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
https://multigravity.app/install.md 를 읽고 이 컴퓨터에 Multigravity (mgy)를 백그라운드 서비스로 설치한 뒤, 페어링 QR 코드나 링크를 보여주세요.
```

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows x64 (PowerShell / Windows Terminal)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

#### 📦 패키지 관리자 (선택)

- 선택 · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- 선택 · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · 평소에는 안정판을 권장합니다. 테스트 파일은 Beta 페이지에서 확인하세요. iOS 테스트는 TestFlight를 사용하세요. 그룹별로 제공 빌드가 다릅니다.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 기존 설치 자체 업데이트

독립 설치 시 `mgy update` 는 더 새로운 안정판을, `mgy update --beta` 는 테스트 버전을 선택합니다. 최신 Beta에서 자동으로 다운그레이드되지 않습니다. 다음 안정판을 기다리거나 수동 복귀 전에 백업하고 호환성을 확인하세요. Homebrew는 `brew upgrade mgy` 를, WinGet은 `winget upgrade GHSaiMo.Multigravity` 를 사용합니다.

롤백하기 전에 설정을 백업하고 대상 릴리스 내용과 호환성을 확인하세요. 독립 설치 환경에서만 `mgy update <tag>` 에 실제 존재하는 태그를 지정할 수 있습니다. Homebrew 설치는 `brew uninstall mgy` 를, WinGet 설치는 `winget uninstall GHSaiMo.Multigravity` 를 사용하세요.

#### 💻 소스에서 빌드 및 설치 (Go 1.26.9 필요)

호환되는 Go 도구 모음을 사용하거나 자동 선택을 켜세요. `make test` 는 cmd와 internal을, `go test ./...` 는 web까지 테스트합니다. [go.mod](../go.mod)

원하는 태그의 깨끗한 체크아웃에서 Git으로부터 버전을 추출해 빌드합니다. 태그가 없는 커밋에서는 개발 빌드를 사용하세요. 아래 명령은 이미 설치된 게이트웨이를 덮어쓰지 않고 현재 경로에 로컬 바이너리를 생성합니다.

```bash
# macOS / Linux
tag="$(git describe --tags --match 'v[0-9]*' --exact-match HEAD)" &&
  go build -ldflags="-s -w -X main.Version=${tag#v}" -o ./mgy ./cmd/gateway
```

```powershell
$tag = git describe --tags --match 'v[0-9]*' --exact-match HEAD
if ($LASTEXITCODE -ne 0) { throw "HEAD has no version tag" }
go build -ldflags="-s -w -X main.Version=$($tag.Substring(1))" -o .\mgy.exe ./cmd/gateway
```

```bash
# 개발 빌드
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 설치 프로그램 동작 흐름

```mermaid
flowchart TD
    Start([설치 시작]) --> CheckOS{"OS 및 CPU 아키텍처 감지"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["로컬 프록시 및 네트워크 탐색"]
    DetectProxy --> Download["단일 아키텍처 바이너리 다운로드 및 검증"]
    Download -- 시간 초과 / 오류 --> FallbackMirror["미러 / 유니버설 바이너리로 자동 전환"]

    Download & FallbackMirror --> Extract["~/.local/bin/mgy 경로에 설치"]
    Extract --> Security{"플랫폼별 보안 설정"}
    Security -- macOS --> Codesign["xattr 격리 속성 제거 + 애드혹 코드 서명"]
    Security -- Windows --> WinApps["사용자 PATH 등록"]
    Security -- Linux --> Chmod["실행 권한 부여 (chmod +x)"]

    Codesign & WinApps & Chmod --> CheckEnv["~/.multigravity/.env 초기화"]
    CheckEnv --> Done([설치 완료])
```

---

## 2. 설정 파일 및 데이터 디렉터리 구조

모든 게이트웨이 설정, 인증 정보 및 로그는 `~/.multigravity/` 에 저장됩니다(Windows는 `%USERPROFILE%\.multigravity\`, 기존 `~/.antigravity-mobile/` 는 자동으로 마이그레이션됩니다):

| 경로 | 용도 | 권한 |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | 통합 게이트웨이 바이너리 (Web/PWA 자산 내장) | `0755` |
| `~/.multigravity/.env` | 전역 환경 변수 설정 파일 | `0600` |
| `~/.multigravity/admin_token` | 관리자 비밀 토큰 (최초 실행 시 자동 생성) | `0600` |
| `~/.multigravity/auth_salt` | 페어링된 기기 토큰용 솔트 해시 비밀값 | `0600` |
| `~/.multigravity/auth_store.json` | 인가된 기기 목록 (기기명, E2EE 키, 언어, 활동 기록) | `0600` |
| `~/.multigravity/hub_*.json` | 멀티 호스트 `mgy hub` / `mgy node` 상태 및 권한 정보 | `0600` |
| `~/.multigravity/logs/` | 백그라운드 서비스 로테이션 로그 (`service.log`) | `0755` |

### 주요 환경 변수 (`~/.multigravity/.env`)

| 변수 | 기본값 | 설명 |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | 기본 HTTP / WebSocket 수신 포트 |
| `MULTIGRAVITY_HOST` | `""` | 바인드 주소 (비워 두면 모든 IPv4 인터페이스, `127.0.0.1` 은 루프백 전용) |
| `MGY_LANG` | 자동 | CLI 및 로그 언어 (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | 원격 공개 릴레이 활성화 (`0` 설정 시 LAN/직접 연결 전용으로 클라우드 릴레이 비활성화) |
| `APNS_ENABLED` | `1` | iOS 네이티브 APNs 푸시 및 원격 실시간 현황 업데이트 활성화 |
| `MGY_PUSH_REDACT` | `0` | `1` 로 설정하면 푸시 페이로드에서 제목, 명령, 경로를 가림 |
| `MGY_PUSH_RICH_COMPLETION` | `0` | `1` 로 설정하면 작업 완료 푸시에 대화 제목, 단계 수 부제목 및 정리된 최종 에이전트 응답 미리보기를 표시 (`MGY_PUSH_REDACT=1` 활성화 시 가림 처리 우선) |
| `MGY_PREVENT_SLEEP` | `1` | 작업 중 유휴 절전 방지 (화면 꺼짐은 허용, 2분 유휴 시 해제) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | IPv4/IPv6 듀얼 스택 수신 활성화 ([IPv6 직결 가이드](ipv6_direct_guide_en.md) 참고) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | 비어 있음 / `58943` | 게이트웨이 자체 HTTPS 인증서 체인, 개인 키 및 전용 TLS 포트 |
| `MGY_CUSTOM_RELAY_*` | 비어 있음 | 자체 호스팅 영지식 릴레이 설정 ([BYO-Relay 가이드](self_hosted_relay_guide_en.md) 참고) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | 로그 상세 수준 (`debug` / `info` / `warn` / `error`) |

---

## 3. 로컬 검증 및 테스트 플레이북

### 시나리오 1: 신규 온라인 설치 및 버전 확인

아래 명령은 필요에 따라 하나씩 실행하세요. 서비스를 설치하기 전에 포그라운드 실행 인스턴스를 먼저 종료하세요. 초기 설치 테스트에는 임시 계정이나 가상 머신을 사용하세요.

```bash
mgy version
mgy service status
```

[안정판 · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### 시나리오 2: 초기 상태 첫 실행

한 가지 방법으로 게이트웨이를 설치하고 `mgy` 를 포그라운드에서 계속 실행하세요. 이미 서비스가 실행 중이면 바로 페어링하세요. 기본 릴레이는 cloudflared 수동 설정이 필요 없습니다. 설치 프로그램이 예비용으로 내려받을 수 있습니다.

앱에서 QR 코드를 스캔하거나 브라우저에서 게이트웨이에 표시된 주소를 여세요. 처음 포그라운드에서 실행할 때 연결된 기기가 없으면 코드가 표시됩니다. 코드가 만료되거나 표시되지 않는 경우 또는 서비스로 실행 중인 경우 호스트에서 `mgy service status` 로 확인하고 `mgy pair` 를 실행하세요.

원하는 호스트의 대화를 여세요. 목록이 비어 있으면 작업 공간과 계정, 연결을 확인하세요. 코드는 기본적으로 5분간 한 번만 사용할 수 있습니다. QR 코드와 링크는 다른 사람과 공유하지 마세요.

페어링 시 휴대폰에 Google 비밀번호를 입력할 필요가 없습니다. 릴레이를 거치는 세션은 기기와 본인의 게이트웨이 사이에서 종단 간 암호화됩니다. 자신의 게이트웨이와 페어링하면 됩니다. 선택 기능인 계정 전환은 로컬 OAuth 인증 정보를 읽고 Google에 갱신을 요청하거나 Antigravity를 재시작할 수 있습니다. 선택한 모델 제공업체가 요청을 처리할 수 있습니다. [개인정보 처리방침](../PRIVACY.md) · [보안](../SECURITY.md)

### 시나리오 3: 5G 셀룰러 및 PC 데스크톱 워크벤치 점검
1. **모바일 셀룰러 테스트**: 휴대폰의 Wi-Fi를 끄고(5G/4G 사용) Multigravity로 QR 코드를 스캔한 뒤, **설정 → 네트워크**에서 원격 E2EE 릴레이 표시등이 녹색인지 확인합니다.
2. **PC 브라우저 테스트**: 데스크톱 브라우저에서 `https://<8hex>.multigravity.app` 을 열고 6자리 페어링 코드를 입력해 전체 E2EE **데스크톱 워크벤치(비 PWA)**에 접속합니다(모바일 PWA 화면을 미리 보려면 `/?view=pwa` 추가).
3. **평문 다운그레이드 차단 점검**: 릴레이 엔드포인트로 들어오는 비암호화 요청이 거부(`HTTP 426`)되는지 확인합니다.

### 시나리오 4: 핵심 CLI 및 자동 시작 백그라운드 서비스

아래 명령은 필요에 따라 하나씩 실행하세요. 서비스를 설치하기 전에 포그라운드 실행 인스턴스를 먼저 종료하세요. 초기 설치 테스트에는 임시 계정이나 가상 머신을 사용하세요.

- `mgy pair` · 5분간 유효한 새 QR 코드 및 6자리 코드 생성 (`-hub` 옵션으로 Hub 코드 발급)
- `mgy list` · 페어링된 모바일/웹 기기 목록 조회
- `mgy cockpit` · Cockpit 할당량 리포트 및 저위험 갱신 정책 구성
- `mgy hub scan` · 멀티 호스트 Hub 통합을 위해 LAN 내 mgy 호스트 탐색
- `mgy service install` · 백그라운드 자동 시작 서비스 등록 및 시작
- `mgy service status` · 서비스 상태 및 로컬 헬스 체크 확인
- `mgy service logs -f` · `~/.multigravity/logs/service.log` 실시간 추적
- `mgy service restart` · 업그레이드 또는 `.env` 수정 후 서비스 재시작
- `mgy service uninstall` · 백그라운드 서비스 중지 및 등록 해제

---

## 4. 완전 제거

> **제거** · 자동 시작 서비스만 제거하려면 `mgy service uninstall` 을 실행하세요. 포그라운드 프로세스는 별도로 종료하세요. 제거 스크립트는 기본적으로 설정과 페어링을 삭제하며 다른 cloudflared 터널을 중단할 수도 있습니다. 먼저 내려받아 내용을 확인하세요. 아래 예시는 설정과 cloudflared를 모두 유지합니다. Homebrew는 `brew uninstall mgy` 를, WinGet은 `winget uninstall GHSaiMo.Multigravity` 를 사용합니다.

macOS / Linux / Git Bash · [uninstall.sh](../scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](../scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

설정과 페어링까지 모두 삭제하려면 백업을 마치고 다른 터널에 영향이 없는지 확인한 뒤에만 두 보존 플래그를 생략하세요. 엔진만 유지하더라도 설정 디렉터리 내부 사본은 보존되지 않을 수 있습니다.

롤백하기 전에 설정을 백업하고 대상 릴리스 내용과 호환성을 확인하세요. 독립 설치 환경에서만 `mgy update <tag>` 에 실제 존재하는 태그를 지정할 수 있습니다. Homebrew 설치는 `brew uninstall mgy` 를, WinGet 설치는 `winget uninstall GHSaiMo.Multigravity` 를 사용하세요.

### 셸 PATH 정리 (선택)
다른 도구가 `~/.local/bin` 을 사용하지 않는다면 `~/.zshrc` 또는 `~/.bashrc` 에서 `# Multigravity CLI PATH` 와 `export PATH="$HOME/.local/bin:$PATH"` 줄을 제거하세요.

---

## 5. 공식 릴리스 에셋 매트릭스

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Beta의 Assets에 `*-unsigned.ipa` 가 있는 경우에만 직접 서명할 수 있습니다. 직접 서명한 버전에서는 공식 APNs 푸시와 실시간 현황 원격 업데이트를 사용할 수 없습니다. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Google Play 버전은 스토어 업데이트, 시스템 사진 선택기, 표준 FCM 알림을 사용합니다. Direct는 앱 내 업데이트, 내장 선택기, dataSync 포그라운드 서비스를 제공합니다. Beta APK는 Direct에 속합니다. 별개 패키지이므로 같은 채널에서 서명과 버전 코드 조건이 맞아야 덮어쓸 수 있습니다. Direct v1.2.6 이하는 서명이 다릅니다. 먼저 백업한 후 한 번 삭제하고 다시 설치하세요.

| 에셋 | 대상 플랫폼 | 설명 |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | 전용 비공개 릴리스 키로 서명된 Direct APK (앱 내 SHA-256 업데이터 및 Obtainium 지원) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | 단일 아키텍처 바이너리 |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | 단일 아키텍처 바이너리 |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | arm64 + amd64 통합 바이너리 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | 데스크톱, NAS 및 헤드리스 서버 지원 |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | `mgy.exe` 포함 (검증되지 않은 Windows ARM64는 의도적으로 제외됨) |

---

## 6. 자주 묻는 질문 및 문제 해결

스크립트는 프로젝트 저장소에서 직접 받으세요. GitHub에 접속할 수 없는 경우 신뢰할 수 있는 경로로 릴리스 아카이브를 내려받아 공식 체크섬과 SHA-256을 비교하세요. 바이너리 체크섬만으로는 서드파티 미러에서 받은 스크립트의 진위를 검증할 수 없습니다. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1: 설치 직후 `mgy: command not found` 오류가 발생하나요?
새 터미널 탭을 열거나 셸 프로필을 다시 불러오세요(`source ~/.zshrc` 또는 `source ~/.bashrc`).

### Q2: `58900` 포트에서 `bind: address already in use` 오류가 발생하나요?
다른 `mgy` 인스턴스(대부분 `mgy service`)가 이미 실행 중입니다. `mgy service status` 나 `lsof -i :58900` 으로 확인한 뒤, 포그라운드 실행 전에 `mgy service stop` 을 실행하세요.

### Q3: 수동 복사 후 macOS Gatekeeper 경고나 Linux 실행 권한 거부 오류가 뜨나요?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: 휴대폰 QR 페어링 시간이 초과되거나 5G 셀룰러에서 연결되지 않나요?
1. **동일 Wi-Fi 환경**: 공유기의 AP 격리 기능이 꺼져 있는지, macOS 로컬 네트워크 권한이 허용되어 있는지 확인하세요.
2. **5G 셀룰러 환경**: `CF_TUNNEL_ENABLED=0` 설정 없이 `mgy` 가 실행 중이며 고유 서브도메인(`https://<8hex>.multigravity.app`)이 표시되는지 확인하세요.
3. **자체 호스팅 원격 경로**: [자체 호스팅 릴레이(BYO-Relay) 가이드](self_hosted_relay_guide_en.md) 또는 [IPv6 직결 가이드](ipv6_direct_guide_en.md)를 참고하세요.
