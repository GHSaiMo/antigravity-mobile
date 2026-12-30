# คู่มือการติดตั้ง การทดสอบ และการปฏิบัติการ Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | **ไทย** | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

คู่มือนี้ครอบคลุมวงจรการใช้งานทั้งหมดของเกตเวย์เดสก์ท็อป/เซิร์ฟเวอร์ **Multigravity (`mgy`)** (รุ่นเสถียรปัจจุบัน: **`v1.4.0`**) บน **macOS, Linux และ Windows** ทั้งการติดตั้งบรรทัดเดียว การอัปเดตตัวเอง โครงสร้างไฟล์ตั้งค่า ขั้นตอนการตรวจสอบในเครื่อง บริการเบื้องหลัง การถอนการติดตั้งอย่างหมดจด และการแก้ไขปัญหา

---

## สารบัญ

1. [การติดตั้งบรรทัดเดียว การอัปเดตอัตโนมัติ และหลักการทำงาน](#1-การติดตั้งบรรทัดเดียว-การอัปเดตอัตโนมัติ-และหลักการทำงาน)
2. [โครงสร้างไดเรกทอรีการตั้งค่าและข้อมูล](#2-โครงสร้างไดเรกทอรีการตั้งค่าและข้อมูล)
3. [คู่มือการตรวจสอบและทดสอบในเครื่อง](#3-คู่มือการตรวจสอบและทดสอบในเครื่อง)
4. [การถอนการติดตั้งอย่างสมบูรณ์](#4-การถอนการติดตั้งอย่างสมบูรณ์)
5. [ตารางไฟล์รุ่นเผยแพร่อย่างเป็นทางการ](#5-ตารางไฟล์รุ่นเผยแพร่อย่างเป็นทางการ)
6. [คำถามที่พบบ่อยและการแก้ไขปัญหา](#6-คำถามที่พบบ่อยและการแก้ไขปัญหา)

---

## 1. การติดตั้งบรรทัดเดียว การอัปเดตอัตโนมัติ และหลักการทำงาน

### 1.1 คำสั่งติดตั้งที่แนะนำ

ภาษาของสคริปต์ติดตั้ง: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

ให้คอมพิวเตอร์หรือเซิร์ฟเวอร์ออนไลน์อยู่เสมอ เปิดแอป Antigravity บนเดสก์ท็อปและลงชื่อเข้าใช้ บนเครื่องที่ไม่มีหน้าจอให้เริ่มเซิร์ฟเวอร์ CLI การเปิดเฉพาะหน้าต่างโต้ตอบ `agy` ยังไม่เพียงพอ [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 ให้ AI บนคอมติดตั้งให้ (แนะนำ)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
โปรดอ่าน https://multigravity.app/install.md ติดตั้งและตั้งค่า Multigravity (mgy) เป็นบริการเบื้องหลังบนเครื่องนี้ จากนั้นแสดงรหัส QR หรือลิงก์จับคู่ให้ฉันเชื่อมต่อมือถือ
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

#### 📦 ตัวจัดการแพ็กเกจ (ตัวเลือกเสริม)

- ตัวเลือกเสริม · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- ตัวเลือกเสริม · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · ใช้รุ่นเสถียรในชีวิตประจำวัน ตรวจไฟล์ทดสอบที่หน้า Beta สำหรับ iOS แนะนำ TestFlight รุ่นที่ใช้ได้ขึ้นอยู่กับกลุ่มทดสอบ

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 การอัปเดตตัวเองของการติดตั้งที่มีอยู่

หากติดตั้งแยก ใช้ `mgy update` เพื่อรับรุ่นเสถียรที่ใหม่กว่า หรือ `mgy update --beta` เพื่อรับรุ่นทดสอบ Beta ที่ใหม่กว่าจะไม่ลดรุ่นเอง รอรุ่นเสถียรถัดไปหรือสำรองและตรวจสอบความเข้ากันได้ก่อนย้อนรุ่นด้วยตนเอง หากใช้ Homebrew ให้ใช้ `brew upgrade mgy` หรือหากใช้ WinGet ให้ใช้ `winget upgrade GHSaiMo.Multigravity`

สำรองไฟล์ตั้งค่าก่อนย้อนรุ่น ตรวจสอบรุ่นเป้าหมายและความเข้ากันได้ แทนที่แท็กที่มีอยู่จริงในคำสั่ง `mgy update <tag>` เฉพาะเมื่อติดตั้งแยกเท่านั้น หากใช้ Homebrew ให้ใช้ `brew uninstall mgy` หรือหากใช้ WinGet ให้ใช้ `winget uninstall GHSaiMo.Multigravity`

#### 💻 สร้างและติดตั้งจากซอร์สโค้ด (ต้องใช้ Go 1.26.9)

ใช้ชุดเครื่องมือ Go รุ่นที่ตรงกันหรือเปิดการเลือกอัตโนมัติ `make test` ทดสอบ cmd และ internal ส่วน `go test ./...` รวม web ด้วย [go.mod](../go.mod)

บนโค้ดสะอาดที่เช็กเอาต์จากแท็กเป้าหมาย ให้ดึงหมายเลขรุ่นจาก Git ใช้บิลด์พัฒนาสำหรับคอมมิตที่ไม่มีแท็ก คำสั่งเหล่านี้จะสร้างไฟล์ไบนารีในเครื่องโดยไม่ทับเกตเวย์ที่ติดตั้งไว้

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
# การพัฒนา
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 สถาปัตยกรรมตัวติดตั้ง

```mermaid
flowchart TD
    Start(["เริ่มการติดตั้ง"]) --> CheckOS{"ตรวจจับระบบปฏิบัติการและสถาปัตยกรรม CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["ตรวจสอบพร็อกซีในเครื่องและเครือข่าย"]
    DetectProxy --> Download["ดาวน์โหลดไบนารีเฉพาะสถาปัตยกรรมและตรวจสอบ"]
    Download -- หมดเวลา / ผิดพลาด --> FallbackMirror["สลับอัตโนมัติไปยังมิเรอร์ / ไบนารี Universal"]

    Download & FallbackMirror --> Extract["ติดตั้งลงใน ~/.local/bin/mgy"]
    Extract --> Security{"ตั้งค่าความปลอดภัยตามแพลตฟอร์ม"}
    Security -- macOS --> Codesign["ลบ xattr กักกัน + ลงนาม Ad-hoc"]
    Security -- Windows --> WinApps["ลงทะเบียน PATH ของผู้ใช้"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["เริ่มต้นไฟล์ ~/.multigravity/.env"]
    CheckEnv --> Done(["ติดตั้งเสร็จสมบูรณ์"])
```

---

## 2. โครงสร้างไดเรกทอรีการตั้งค่าและข้อมูล

การตั้งค่า ข้อมูลยืนยันตัวตน และบันทึกล็อกทั้งหมดของเกตเวย์จะเก็บไว้ใน `~/.multigravity/` (บน Windows คือ `%USERPROFILE%\.multigravity\` และจะย้ายข้อมูลจาก `~/.antigravity-mobile/` รุ่นเก่าให้อัตโนมัติ):

| พาธ | หน้าที่ | สิทธิ์ |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | ไบนารีเกตเวย์แบบรวม (ฝังไฟล์ Web/PWA ไว้ภายใน) | `0755` |
| `~/.multigravity/.env` | การตั้งค่าตัวแปรสภาพแวดล้อมส่วนกลาง | `0600` |
| `~/.multigravity/admin_token` | โทเค็นลับสำหรับผู้ดูแลระบบ (สร้างอัตโนมัติเมื่อเปิดใช้งานครั้งแรก) | `0600` |
| `~/.multigravity/auth_salt` | ค่า Salt สำหรับแฮชโทเค็นของอุปกรณ์ที่จับคู่แล้ว | `0600` |
| `~/.multigravity/auth_store.json` | ทะเบียนอุปกรณ์ที่ได้รับอนุญาต (ชื่อ คีย์ E2EE ภาษา กิจกรรมล่าสุด) | `0600` |
| `~/.multigravity/hub_*.json` | สถานะและการอนุญาตแบบหลายโฮสต์ของ `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | บันทึกล็อกแบบหมุนเวียนของบริการเบื้องหลัง (`service.log`) | `0755` |

### ตัวแปรสภาพแวดล้อมหลัก (`~/.multigravity/.env`)

| ตัวแปร | ค่าเริ่มต้น | คำอธิบาย |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | พอร์ตหลักสำหรับรับการเชื่อมต่อ HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | ที่อยู่ที่ผูกพอร์ต (ค่าว่าง = ทุกอินเทอร์เฟซ IPv4; `127.0.0.1` = เฉพาะ loopback) |
| `MGY_LANG` | อัตโนมัติ | ภาษาของ CLI และบันทึกล็อก (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | เปิดใช้งานรีเลย์สาธารณะระยะไกล (`0` ปิดรีเลย์คลาวด์สำหรับการใช้งานเฉพาะ LAN/เชื่อมต่อตรง) |
| `APNS_ENABLED` | `1` | เปิดใช้งานพุช APNs แบบเนทีฟบน iOS และการอัปเดต Live Activity จากระยะไกล |
| `MGY_PUSH_REDACT` | `0` | ตั้งเป็น `1` เพื่อปกปิดชื่อเรื่อง คำสั่ง และพาธออกจากข้อความพุช |
| `MGY_PUSH_RICH_COMPLETION` | `0` | ตั้งเป็น `1` เพื่อแสดงชื่อบทสนทนา จำนวนขั้นตอน และตัวอย่างคำตอบสุดท้ายที่จัดรูปแบบแล้วในการแจ้งเตือนเมื่องานเสร็จ (ถูกระงับเมื่อเปิด `MGY_PUSH_REDACT=1`) |
| `MGY_PREVENT_SLEEP` | `1` | ป้องกันเครื่องหลับระหว่างมีงานรันอยู่ (ยอมให้หน้าจอพักได้ และปล่อยคืนหลังว่าง 2 นาที) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | เปิดการรับฟังแบบ Dual-Stack IPv4/IPv6 (ดู [คู่มือ IPv6 Direct](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | ว่าง / `58943` | ห่วงโซ่ใบรับรอง HTTPS เนทีฟของเกตเวย์ คีย์ส่วนตัว และพอร์ต TLS เฉพาะ |
| `MGY_CUSTOM_RELAY_*` | ว่าง | การตั้งค่ารีเลย์แบบ Zero-Knowledge ที่โฮสต์เอง (ดู [คู่มือ BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | ระดับความละเอียดของล็อก (`debug` / `info` / `warn` / `error`) |

---

## 3. คู่มือการตรวจสอบและทดสอบในเครื่อง

### กรณีทดสอบที่ 1: การติดตั้งออนไลน์ใหม่และตรวจหมายเลขรุ่น

เรียกใช้คำสั่งต่อไปนี้ทีละคำสั่งตามความจำเป็น หยุดอินสแตนซ์ที่รันในเบื้องหน้าก่อนติดตั้งบริการ ใช้บัญชีชั่วคราวหรือเครื่องเสมือน (VM) สำหรับทดสอบการติดตั้งใหม่

```bash
mgy version
mgy service status
```

[รุ่นเสถียร · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### กรณีทดสอบที่ 2: การเปิดใช้งานครั้งแรกจากเครื่องใหม่

เลือกวิธีติดตั้งหนึ่งวิธี แล้วเปิด `mgy` ทิ้งไว้ในเบื้องหน้า ถ้าบริการกำลังทำงานอยู่ให้ไปขั้นตอนจับคู่ รีเลย์เริ่มต้นไม่ต้องตั้งค่า cloudflared ด้วยตนเอง ตัวติดตั้งอาจดาวน์โหลดไว้สำรอง

สแกน QR ในแอปหรือเปิดที่อยู่ที่เกตเวย์แสดงในเบราว์เซอร์ การเปิดครั้งแรกในเบื้องหน้าจะแสดงรหัสหากยังไม่มีอุปกรณ์ที่จับคู่ หากรหัสหมดอายุ ไม่ปรากฏ หรือใช้บริการเบื้องหลัง ให้ตรวจ `mgy service status` แล้วเรียก `mgy pair` บนโฮสต์

ลองเปิดแชตบนโฮสต์ที่ต้องการ หากรายการว่าง ให้ตรวจพื้นที่ทำงาน บัญชี และการเชื่อมต่อ ตามค่าเริ่มต้นรหัสใช้ได้ครั้งเดียวใน 5 นาที อย่าแชร์ QR หรือลิงก์จับคู่

การจับคู่ไม่ต้องกรอกรหัสผ่าน Google บนมือถือ เซสชันผ่านรีเลย์เข้ารหัสแบบต้นทางถึงปลายทางระหว่างอุปกรณ์และเกตเวย์ของคุณ จับคู่กับเกตเวย์ของคุณได้เลย ฟังก์ชันสลับบัญชีที่เลือกใช้ได้อาจอ่านข้อมูลยืนยันตัวตน OAuth ในเครื่อง ติดต่อ Google เพื่อรีเฟรชและรีสตาร์ต Antigravity ผู้ให้บริการโมเดลที่เลือกอาจประมวลผลคำขอ [ความเป็นส่วนตัว](../PRIVACY.md) · [ความปลอดภัย](../SECURITY.md)

### กรณีทดสอบที่ 3: ตรวจสอบผ่านเครือข่ายมือถือ 5G และเว็บเวิร์กเบนช์บนพีซี
1. **ทดสอบผ่านเครือข่ายมือถือ**: ปิด Wi-Fi บนมือถือ (ใช้ 5G/4G) สแกนรหัส QR ด้วย Multigravity และตรวจว่าตัวบ่งชี้รีเลย์ E2EE ระยะไกลเป็นสีเขียวใน **การตั้งค่า → เครือข่าย**;
2. **ทดสอบบนเบราว์เซอร์พีซี**: เปิด `https://<8hex>.multigravity.app` ในเบราว์เซอร์เดสก์ท็อปใดก็ได้แล้วกรอกรหัสจับคู่ 6 ตัวอักษร เพื่อเข้าสู่ **Desktop Workbench แบบ E2EE เต็มรูปแบบ (ไม่ใช่ PWA)** (เติม `/?view=pwa` หากต้องการดูตัวอย่างมุมมอง PWA มือถือ);
3. **ตรวจสอบการป้องกันการลดระดับเป็นข้อความธรรมดา**: ยืนยันว่าคำขอที่ไม่ได้เข้ารหัสไปยังปลายทางรีเลย์ถูกปฏิเสธ (`HTTP 426`)

### กรณีทดสอบที่ 4: คำสั่ง CLI หลักและบริการเบื้องหลังเปิดอัตโนมัติ

เรียกใช้คำสั่งต่อไปนี้ทีละคำสั่งตามความจำเป็น หยุดอินสแตนซ์ที่รันในเบื้องหน้าก่อนติดตั้งบริการ ใช้บัญชีชั่วคราวหรือเครื่องเสมือน (VM) สำหรับทดสอบการติดตั้งใหม่

- `mgy pair` · สร้าง QR Code และรหัส 6 ตัวอักษรชุดใหม่ที่ใช้ได้ 5 นาที (`-hub` สำหรับรหัส Hub)
- `mgy list` · แสดงรายการอุปกรณ์มือถือและเว็บที่จับคู่ไว้
- `mgy cockpit` · ตั้งค่าการรายงานโควตา Cockpit และนโยบายการรีเฟรชความเสี่ยงต่ำ
- `mgy hub scan` · ค้นหาโฮสต์ `mgy` ใน LAN สำหรับรวมศูนย์ผ่าน Multi-Host Hub
- `mgy service install` · ลงทะเบียนและเริ่มบริการเบื้องหลัง
- `mgy service status` · ตรวจสอบสถานะบริการและการตรวจสุขภาพในเครื่อง
- `mgy service logs -f` · ติดตาม `~/.multigravity/logs/service.log` แบบเรียลไทม์
- `mgy service restart` · รีสตาร์ตหลังอัปเกรดหรือแก้ไขไฟล์ `.env`
- `mgy service uninstall` · หยุดและถอนการติดตั้งบริการเบื้องหลัง

---

## 4. การถอนการติดตั้งอย่างสมบูรณ์

> **ถอนการติดตั้ง** · ใช้ `mgy service uninstall` หากต้องการลบเฉพาะบริการเริ่มอัตโนมัติ ให้หยุดโปรเซสเบื้องหน้าแยกต่างหาก ตามค่าเริ่มต้นสคริปต์จะลบการตั้งค่าและข้อมูลจับคู่ และอาจหยุดอุโมงค์ cloudflared อื่น ดาวน์โหลดและตรวจสคริปต์ก่อน ตัวอย่างนี้เก็บทั้งการตั้งค่าและ cloudflared หากใช้ Homebrew ให้ใช้ `brew uninstall mgy` หรือหากใช้ WinGet ให้ใช้ `winget uninstall GHSaiMo.Multigravity`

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

หากต้องการลบการตั้งค่าและข้อมูลจับคู่ออกด้วย ให้ละแฟล็กคงข้อมูลทั้งสองเฉพาะหลังจากสำรองข้อมูลและตรวจสอบอุโมงค์อื่นเรียบร้อยแล้ว การเก็บเฉพาะตัวเอ็นจินอาจไม่รักษาสำเนาที่อยู่ในไดเรกทอรีการตั้งค่าไว้

สำรองไฟล์ตั้งค่าก่อนย้อนรุ่น ตรวจสอบรุ่นเป้าหมายและความเข้ากันได้ แทนที่แท็กที่มีอยู่จริงในคำสั่ง `mgy update <tag>` เฉพาะเมื่อติดตั้งแยกเท่านั้น หากใช้ Homebrew ให้ใช้ `brew uninstall mgy` หรือหากใช้ WinGet ให้ใช้ `winget uninstall GHSaiMo.Multigravity`

### ล้างค่า PATH ในเชลล์ (ตัวเลือกเสริม)
แก้ไข `~/.zshrc` หรือ `~/.bashrc` แล้วลบบรรทัด `# Multigravity CLI PATH` และ `export PATH="$HOME/.local/bin:$PATH"` หากไม่มีเครื่องมืออื่นใช้งาน `~/.local/bin`

---

## 5. ตารางไฟล์รุ่นเผยแพร่อย่างเป็นทางการ

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

ลงนามเองได้เฉพาะเมื่อมี `*-unsigned.ipa` ใน Assets ของหน้า Beta รุ่นที่ลงนามเองไม่รองรับการแจ้งเตือน APNs อย่างเป็นทางการและการอัปเดต Live Activity จากระยะไกล [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

รุ่น Google Play อัปเดตผ่านร้านค้า ใช้ตัวเลือกรูปภาพของระบบและการแจ้งเตือน FCM มาตรฐาน รุ่น Direct รองรับการอัปเดตและเลือกรูปในแอป รวมถึงบริการเบื้องหน้า dataSync ไฟล์ Beta APK เป็นรุ่น Direct แพ็กเกจแยกกัน การติดตั้งทับต้องเป็นช่องทางเดียวกัน ลายเซ็นตรงกันและรหัสรุ่นรองรับ Direct v1.2.6 และเก่ากว่าใช้ลายเซ็นต่างกัน ให้สำรองข้อมูลก่อนถอนการติดตั้งแล้วติดตั้งใหม่หนึ่งครั้ง

| ไฟล์ | แพลตฟอร์มเป้าหมาย | หมายเหตุ |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | APK รุ่น Direct ที่ลงนามด้วยคีย์เผยแพร่ส่วนตัวของเรา (รองรับตัวอัปเดต SHA-256 ในแอปและ Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | ไบนารีสถาปัตยกรรมเดียว |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | ไบนารีสถาปัตยกรรมเดียว |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | ไบนารีรวม arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | รองรับเดสก์ท็อป, NAS และเซิร์ฟเวอร์ไร้หน้าจอ |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | ภายในมี `mgy.exe` (งดเผยแพร่ Windows ARM64 ที่ยังไม่ผ่านการทดสอบโดยเจตนา) |

---

## 6. คำถามที่พบบ่อยและการแก้ไขปัญหา

ดาวน์โหลดสคริปต์จากคลังโปรเจกต์โดยตรง หากเข้าถึง GitHub ไม่ได้ ให้ดาวน์โหลดไฟล์รุ่นเผยแพร่ผ่านการเชื่อมต่อที่เชื่อถือได้แล้วเทียบค่า SHA-256 กับเช็กซัมทางการ เช็กซัมของไฟล์ไบนารีไม่สามารถรับรองความถูกต้องของสคริปต์ที่ดึงมาจากมิเรอร์บุคคลที่สามได้ [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1: พบ `mgy: command not found` ทันทีหลังติดตั้ง?
เปิดแท็บเทอร์มินัลใหม่ หรือโหลดโปรไฟล์เชลล์อีกครั้ง (`source ~/.zshrc` หรือ `source ~/.bashrc`)

### Q2: พบ `bind: address already in use` บนพอร์ต `58900`?
มีอินสแตนซ์ `mgy` อื่น (มักจะเป็น `mgy service`) กำลังทำงานอยู่แล้ว ตรวจสอบด้วย `mgy service status` หรือ `lsof -i :58900` และสั่ง `mgy service stop` ก่อนเปิดทำงานในเบื้องหน้า

### Q3: พบคำเตือน macOS Gatekeeper หรือ Linux ไม่อนุญาตให้รันหลังคัดลอกไฟล์ด้วยตนเอง?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: การจับคู่ QR บนมือถือหมดเวลาหรือเชื่อมต่อผ่าน 5G ไม่ได้?
1. **Wi-Fi เดียวกัน**: ตรวจสอบว่าปิดการแยกไคลเอนต์ AP บนเราเตอร์แล้ว และอนุญาตสิทธิ์เครือข่ายท้องถิ่นบน macOS แล้ว;
2. **เครือข่ายมือถือ 5G**: ตรวจสอบว่า `mgy` กำลังทำงานอยู่และแสดงซับโดเมนถาวรของคุณ (`https://<8hex>.multigravity.app`) โดยไม่ได้ตั้ง `CF_TUNNEL_ENABLED=0`;
3. **เส้นทางระยะไกลที่โฮสต์เอง**: ดูเพิ่มเติมที่ [คู่มือรีเลย์ที่โฮสต์เอง (BYO-Relay)](self_hosted_relay_guide_en.md) หรือ [คู่มือ IPv6 Direct](ipv6_direct_guide_en.md)
