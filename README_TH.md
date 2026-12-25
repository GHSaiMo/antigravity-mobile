# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <b>ไทย</b> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **แอปคู่ใจบนมือถือและรีโมตแบบครบวงจรสำหรับ Google Antigravity AI Agent**  
> แชทแบบเรียลไทม์ อนุมัติการตัดสินใจ เวิร์กโฟลว์หลาย Agent ติดตามสัดส่วนบริบท และตรวจสอบโควตาบน iPhone, iPhone Duo, iPad, Android หรือเบราว์เซอร์มือถือได้ทุกที่ทุกเวลา  
> ✨ **จุดเด่นหลัก**: วิดเจ็ตเนทีฟบน **iOS & Android สำหรับติดตามโควตา 5 ชั่วโมงและรายสัปดาห์**, **อนุมัติแตะเดียวผ่าน Dynamic Island และหน้าจอล็อก**, **Apple Watch แบบสแตนด์อโลน (`v1.3.9`)** และ **พรีวิว localhost แบบสดพร้อมตัวเลือกองค์ประกอบบนมือถือ** — ฟรี 100% และโอเพนซอร์ส MIT รองรับ 20 ภาษา  
> 🔒 **สะพานเชื่อมต่อ ConnectRPC ในเครื่องอย่างเป็นทางการ · ไม่ดึงข้อมูลประจำตัว**: Go Gateway ในเครื่องสื่อสารโดยตรงกับรันไทม์ Antigravity อย่างเป็นทางการบนคอมพิวเตอร์ของคุณผ่าน **ConnectRPC** ในเครื่อง — **ไม่เคยดึง Google OAuth Token ไม่เคยทำหน้าที่เป็น API Proxy และไม่ทำระบบรวมพูลบัญชีอัตโนมัติ (Account Pooling)** เส้นทาง Relay บังคับใช้การเข้ารหัส Zero-Knowledge E2EE (`mgy-e2ee-v1`) และการตรวจสอบโควตาบัญชีสำรองแบบเสริมจะโหลดเฉพาะเมื่อกดสั่ง (Lazy-Load) โดยไม่มีการดึงข้อมูลเบื้องหลัง  
> 
> *คลังโค้ดใช้ชื่อ `antigravity-mobile` ชื่อผลิตภัณฑ์อย่างเป็นทางการคือ **Multigravity** และเครื่องมือ CLI ส่วนกลางคือ **`mgy`**.*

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
  <img src="images/th/hero.jpg" alt="Multigravity — แอปคู่ใจบนมือถือแบบเนทีฟสำหรับ Google Antigravity" width="760" />
</p>

<p align="center">
  🌐 <b>เว็บไซต์</b>: <a href="https://multigravity.app/th.html">multigravity.app/th.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>: <a href="https://apps.apple.com/app/id6835508934">ดาวน์โหลดสำหรับ iOS</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>: <a href="https://testflight.apple.com/join/YM7f4aSK">เบต้าสาธารณะ</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>: <a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">ดาวน์โหลดสำหรับ Android</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">รุ่นล่าสุด v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">ช่องทาง Beta</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">กลุ่ม WeChat</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">สนับสนุน</a>
</p>

> 🎉 **Multigravity สำหรับ iOS เปิดให้ดาวน์โหลดอย่างเป็นทางการบน Apple App Store แล้ว!**  
> ไม่ต้องคอมไพล์เองหรือลงนามแอปด้วยตนเอง ดาวน์โหลดได้ทันทีจาก **[App Store](https://apps.apple.com/app/id6835508934)** (เปิดให้บริการใน 174 ประเทศและภูมิภาค รวมถึงประเทศไทยและสหรัฐอเมริกา มาพร้อม**โหมดสาธิตแบบออฟไลน์**ในตัวที่ลองใช้งานได้ทันทีโดยไม่ต้องตั้งค่า) หรือเข้าร่วม **[TestFlight เบต้าสาธารณะ](https://testflight.apple.com/join/YM7f4aSK)** เพื่อทดลองรุ่นใหม่ก่อนใคร

https://github.com/user-attachments/assets/83aaa90f-4ab8-4195-a150-7cc9c1d8fe61

---

## ⚡ เริ่มต้นใช้งานอย่างรวดเร็ว

### 1. ติดตั้งเดสก์ท็อป / เซิร์ฟเวอร์ Gateway (`mgy`)

รองรับ **macOS (Apple Silicon / Intel)**, **Linux (x86_64 / NAS / เซิร์ฟเวอร์แบบไม่มีหน้าจอ)** และ **Windows (x86_64)** พร้อมข้อความตัวติดตั้งและตัวถอนการติดตั้งภาษา **English / 简体中文 / 日本語** โดยตรวจจับพร็อกซีในเครื่องอัตโนมัติและเลือกดาวน์โหลดตรงจาก GitHub หรือใช้ Mirror เร่งความเร็วตามภูมิภาคและการเชื่อมต่อ:

**Homebrew (macOS / Linux — แนะนำ):**
```bash
brew install GHSaiMo/tap/mgy
```

**สคริปต์บรรทัดเดียว (macOS / Linux / Windows Git Bash):**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**ให้ AI Agent ช่วยติดตั้งให้คุณ (Antigravity / Claude Code / Cursor / Codex):**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>หรือโหลด Agent Skill ที่มาพร้อมคลังโค้ดโดยตรง: [`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 สำหรับผู้ใช้ในจีนแผ่นดินใหญ่ (Mirror เร่งความเร็ว)</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **ชอบใช้งานแบบ GUI และซิสเต็มเทรย์มากกว่าใช่ไหม?** ลองใช้แอปเดสก์ท็อปโอเพนซอร์สที่พัฒนาและดูแลโดยชุมชนอย่างอิสระ **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (รองรับ Windows / macOS / Linux อินเทอร์เฟซและเทรย์ 20 ภาษา จัดการ `mgy` ทางการโดยไม่ต้องเปิดหน้าต่างคอนโซล — [ดูรายละเอียด](#community-ecosystem))

### 2. ติดตั้งหรือเปิดไคลเอนต์มือถือ / เว็บ
- **iOS**: 🎉 เปิดตัวอย่างเป็นทางการบน Apple App Store แล้ว! ติดตั้งได้ในแตะเดียวผ่าน **[App Store](https://apps.apple.com/app/id6835508934)** (รองรับอินเทอร์เฟซเนทีฟ **20 ภาษา: 简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**), เข้าร่วม **[TestFlight เบต้าสาธารณะ](https://testflight.apple.com/join/YM7f4aSK)** หรือ Sideload ไฟล์ `Multigravity-*-unsigned.ipa` ล่าสุดจาก **[ช่องทาง Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** (ไฟล์ IPA ไม่ลงนามมีเฉพาะในช่องทาง Beta ส่วนรุ่นเสถียร iOS เผยแพร่ผ่าน App Store หากต้องการคอมไพล์จากซอร์สโค้ด โปรดดู [คู่มือการบิลด์และดีบัก iOS บนเครื่อง (EN)](docs/ios_build_guide_en.md))
- **Android**: 🎉 เปิดให้ดาวน์โหลดอย่างเป็นทางการบน **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** (`v1.3.9` ใน 177 ประเทศ/ภูมิภาค พร้อมโหมดสาธิตออฟไลน์) หรือดาวน์โหลด `Multigravity-v1.3.9.apk` โดยตรงจาก [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (ลงนามด้วยคีย์รุ่นเสถียรส่วนตัว พร้อมระบบอัปเดตในแอปที่ตรวจสอบ SHA-256 ภายใต้ **การตั้งค่า → เกี่ยวกับ → เวอร์ชัน** และรองรับการติดตามผ่าน [Obtainium](https://github.com/ImranR98/Obtainium) ผู้ใช้ `v1.2.7`–`v1.3.8` อัปเดตทับได้ทันที ส่วนผู้ใช้ `v1.2.6` หรือเก่ากว่าต้องถอนการติดตั้งก่อนหนึ่งครั้ง)
- **เว็บเดสก์ท็อปบน PC / PWA มือถือ**: ไม่ต้องติดตั้งแอป เพียงเปิดซับโดเมนถาวรส่วนตัว (`https://<8hex>.multigravity.app`) ที่แสดงในคอนโซล `mgy` เพื่อใช้งาน **Desktop Workbench (ไม่ใช่ PWA)** แบบเต็มรูปแบบบนคอมพิวเตอร์ หรือเพิ่ม PWA มือถือ (`/?view=pwa`) ไปยังหน้าจอโฮม — เข้ารหัส E2EE ตลอดเส้นทางและติดตามการสลับโหนดอัตโนมัติโดยไม่ต้องจับคู่ใหม่
- **🧪 ช่องทาง Beta แบบต่อเนื่อง (ทดลองล่วงหน้า / Sideload)**: เข้าไปที่ลิงก์ถาวร **[GitHub Beta Channel](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** เพื่อรับไบนารี Gateway รุ่นทดลองล่าสุด, Android Beta APK ที่ลงนามด้วยคีย์เดียวกัน และ **iOS IPA แบบไม่ลงนาม** บนเดสก์ท็อปสามารถรัน `mgy update --beta` (หรือติดตั้งด้วย `MGY_CHANNEL=beta`) เพื่อติดตามรุ่น Beta โดยไม่กระทบผู้ใช้รุ่นเสถียร และกลับสู่รุ่นเสถียรได้ทุกเมื่อด้วย `mgy update`

### 3. เปิดใช้งานและสแกน QR Code เพื่อจับคู่
```bash
mgy
```
เมื่อเปิดทำงานเบื้องหน้า `mgy` จะเชื่อมต่อกับพูล E2EE Relay หลายภูมิภาคโดยอัตโนมัติ (**ไม่ต้องใช้ `cloudflared`**) แสดง**ซับโดเมนถาวรส่วนตัว (`https://<8hex>.multigravity.app`)** และพิมพ์ QR Code แบบใช้ครั้งเดียวสำหรับสแกนจากมือถือหรือจับคู่บนเบราว์เซอร์ PC

- **จับคู่โฮสต์เครื่องที่ 2 หรือเซิร์ฟเวอร์ Linux แบบไม่มีหน้าจอ**: รัน `mgy` บนเครื่องเพิ่มเติม (หรือรัน `mgy pair -uri` ผ่าน SSH เพื่อรับลิงก์ `agy://pair?...` บรรทัดเดียว) ในหน้ารายการแชทของแอปมือถือ ให้**กดค้างที่ชื่อ `Multigravity` ด้านบน**เพื่อเปิดตัวเลือกโฮสต์ แล้วแตะ **เพิ่มโฮสต์** — สแกน QR Code, แตะ **กรอกหรือวางลิงก์จับคู่** ด้านล่างเพื่อนำเข้า `agy://pair?...` ในแตะเดียว หรือเปิดลิงก์ `agy://pair?...` โดยตรงได้ทันทีโดยไม่ต้องยกเลิกการจับคู่เครื่องเดิม

---

## 🖼️ แกลเลอรีอินเทอร์เฟซ

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_01_home_apns.jpg" alt="ภาพรวมและการแจ้งเตือน APNs แบบเนทีฟ" /><br/><b>ภาพรวมและการแจ้งเตือน APNs</b><br/><sub>แจ้งเตือนคำขออนุมัติผ่าน APNs เนทีฟ ป้ายสถานะ งานเบื้องหลัง และแถบโควตา 5 ชม.</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_02_island_widget.jpg" alt="Dynamic Island และวิดเจ็ตหน้าจอโฮม" /><br/><b>Dynamic Island และวิดเจ็ต</b><br/><sub>สถานะแบบกะทัดรัดบน Dynamic Island + วิดเจ็ตหน้าจอโฮม 4×4 แสดงโควตาและแชทที่ใช้งานอยู่</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_03_island_approval.jpg" alt="อนุมัติในแตะเดียวผ่าน Dynamic Island" /><br/><b>อนุมัติผ่าน Dynamic Island</b><br/><sub>กดค้างเพื่อขยายและแตะอนุญาตหรือปฏิเสธคำสั่งความเสี่ยงสูงได้แม้อยู่นอกโต๊ะทำงาน</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_04_lockscreen_live.jpg" alt="กิจกรรมสดบนหน้าจอล็อกและ APNs" /><br/><b>กิจกรรมสดบนหน้าจอล็อก</b><br/><sub>ติดตามขั้นตอนแบบสดและปุ่มอนุญาต/ปฏิเสธแบบโต้ตอบคู่กับการแจ้งเตือน APNs เนทีฟ</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_05_quota_accounts.jpg" alt="โควตาสดและตัวสลับหลายบัญชี" /><br/><b>บัญชีและโควตา</b><br/><sub>มาตรวัดจังหวะการใช้ 5 ชม./รายสัปดาห์ และสลับบัญชี Ultra / Pro / Free ในแตะเดียว</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_06_token_history.jpg" alt="ประวัติโทเค็นและแผนที่ความร้อน 20 สัปดาห์" /><br/><b>ประวัติโทเค็นและค่าใช้จ่าย</b><br/><sub>แผนที่ความร้อน 20 สัปดาห์ อัตรา Cache Hit และสัดส่วน Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_07_model_picker.jpg" alt="ตัวเลือกโมเดล Gemini 4 Neon สองคอลัมน์" /><br/><b>ตัวเลือกโมเดลสองคอลัมน์</b><br/><sub>เลื่อนเลือก Gemini 4 Neon (Extra/High), Orchestrator และ Claude Opus 5.5 อย่างรวดเร็ว</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_08_cmd_approval.jpg" alt="ด่านอนุมัติคำสั่งโปรดักชันความเสี่ยงสูง" /><br/><b>ด่านอนุมัติความปลอดภัย</b><br/><sub>สรุปล่วงหน้าแบบอ่านอย่างเดียว + ตัวอย่างคำสั่งจริงพร้อมปุ่มอนุญาต/ปฏิเสธ</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_09_swarm_hive.jpg" alt="กราฟรังผึ้ง Swarm แบบเนทีฟ" /><br/><b>รังผึ้ง Swarm เนทีฟ</b><br/><sub>แผนผังรังผึ้ง `/teamwork` ระดับเดสก์ท็อป ผึ้งพิกเซล และบอร์ดทำงานร่วมกันแบบสด</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_10_plan_mermaid.jpg" alt="ตรวจแผนงาน Mermaid และดำเนินการต่อ" /><br/><b>ตรวจแผนและดำเนินการต่อ</b><br/><sub>แผนภาพ Mermaid แบบออฟไลน์ + แผนการดำเนินงานพร้อมปุ่มดำเนินการต่อในแตะเดียว</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_11_workflow_subagents.jpg" alt="Subagent หลาย Agent แบบขนาน" /><br/><b>เวิร์กโฟลว์หลาย Agent</b><br/><sub>การ์ดสถานะ Subagent แบบขนาน ตัวนับขั้นตอนสด และแตะเจาะลึกได้ทันที</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/th/screen_12_changes_diff.jpg" alt="การเปลี่ยนแปลงในเซสชันและ Code Diff" /><br/><b>การเปลี่ยนแปลงและ Code Diff</b><br/><sub>ลิ้นชักไฟล์ที่แก้ไขแบบกะทัดรัดพร้อมสถิติบรรทัดที่เปลี่ยนและ Code Diff ในตัว</sub></td>
  </tr>
</table>

> *ภาพหน้าจอทั้งหมดด้านบนบันทึกจาก**โหมดสาธิตแบบออฟไลน์**ในตัว (อินเทอร์เฟซโหมดมืดภาษาไทยแบบเนทีฟ สอดคล้องกับโปรโตคอล Antigravity 2.36.0 พร้อม iOS Dynamic Island, กิจกรรมสดบนหน้าจอล็อก และวิดเจ็ตหน้าจอโฮม) — ทดลองใช้งานได้ทันทีโดยไม่ต้องจับคู่ก่อน*

### 📱 รองรับหน้าจอพับ iPhone Duo แบบเนทีฟ

ออกแบบมาโดยเฉพาะสำหรับ **iPhone Duo** และ iOS 27.1+: จอด้านนอกขนาดกะทัดรัดรองรับแถบเครื่องมือแนวตั้งด้านข้างแบบเนทีฟและชื่อห้องแชทตรงกลาง เมื่อกางจอออกเต็มที่จะสลับสู่พื้นที่ทำงานสองคอลัมน์สัดส่วน 342pt พร้อมแถบหัวข้อแนวนอนที่เชื่อมต่อกัน ส่วน**โหมด Book 90°** จะจัดแนวเส้นแบ่งให้ตรงกับรอยพับบานพับจริงผ่าน `ReservedRegion (.division)` ขณะที่ `ChatSessionStore` รักษาสตรีมที่กำลังรัน ฉบับร่าง และตำแหน่งการเลื่อนหน้าจอได้อย่างต่อเนื่องระหว่างการพับ กาง และหมุนจอ

<p align="center">
  <img src="images/th/duo_showcase.jpg" alt="Multigravity สำหรับ iPhone Duo — แถบข้างจอนอกกะทัดรัดและพื้นที่ทำงานโหมด Book แนบแนวรอยพับ" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/th/duo_01_inner_workflow.jpg" alt="iPhone Duo กางจอแบบสองคอลัมน์พร้อมเวิร์กโฟลว์ Subagent แบบขนาน" /><br/><b>กางจอสองฝั่ง · Subagent</b><br/><sub>แถบข้าง 342pt + แถบบนรวมศูนย์: ดูรายการแชททั้งหมดและโควตา 5 ชม. ควบคู่กับ Agent ที่ทำงานขนาน</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/th/duo_02_inner_mermaid.jpg" alt="iPhone Duo กางจอตรวจแผน Mermaid แบบออฟไลน์และแตะดำเนินการต่อ" /><br/><b>กางจอสองฝั่ง · แผน Mermaid</b><br/><sub>ตรวจแผนภาพสถาปัตยกรรม Mermaid โหมดมืดแบบออฟไลน์และตัวชี้วัดบนจอกว้าง แล้วแตะดำเนินการต่อได้ทันที</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/th/duo_03_inner_step_plan.jpg" alt="iPhone Duo กางจอแสดงการ์ดแผนขั้นตอนและตัวจับเวลาโฟกัสสด" /><br/><b>กางจอสองฝั่ง · แผนขั้นตอน</b><br/><sub>รายการตรวจสอบขั้นตอนสดระดับเดสก์ท็อป ตัวจับเวลาโฟกัส และงานเบื้องหลังเคียงข้างกัน</sub></td>
  </tr>
</table>

---

## ✨ ฟีเจอร์หลัก

### 1. สตรีมมิงเรียลไทม์ที่สม่ำเสมอ หน้าเริ่มแชท และชุดเครื่องมือ AI Assist ครบทุกแพลตฟอร์ม
- **ครอบคลุม 4 แพลตฟอร์ม อินเทอร์เฟซเนทีฟ 20 ภาษา และหลาย Gateway แยกอิสระ**: แอปเนทีฟ **iOS** (SwiftUI / Swift 6 พร้อมรองรับหน้าจอพับ **iPhone Duo** และทางลัดบนหน้าจอโฮม), แอปเนทีฟ **Android** (Jetpack Compose Material 3), **PWA Web** แบบฝังตัวไม่ต้องบิลด์ และ **Desktop Workbench (`/`)** — เลือกภาษาอัตโนมัติครบ **20 ภาษา (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** พร้อมภาษาสำรองเป็นภาษาอังกฤษที่เรียบร้อย, **สลับหลายโฮสต์แบบแยกอิสระ** (ปัดแถบชื่อโฮสต์แนวนอน ตัวเลือกโฮสต์ตรงกลาง และแจ้งเตือนคำขออนุมัติจากโฮสต์ที่ไม่ได้เปิดอยู่) รวมถึง **อัปเดต `mgy` Gateway ระยะไกลในแตะเดียว** ภายใต้ **การตั้งค่า → เกี่ยวกับ → การอัปเดตเครื่องโฮสต์**
- **หน้าเริ่มแชทสองสถานะและซิงก์โมเดลแยกตามบัญชี**: สลับอย่างลื่นไหลระหว่างโหมดโฟกัสกะทัดรัดและโหมดสำรวจแบบขยาย พร้อมคำสั่ง Slash ที่ปักหมุดไว้ เทมเพลต Prompt ตัวเปิด Workflow และทางลัดที่ซิงก์ข้ามอุปกรณ์ รวมถึงซิงก์**โมเดลหลักและโมเดลรองแยกตามบัญชี**ทุกเครื่อง
- **ชุดเครื่องมือ AI Assist**: ทำงานแบบไร้สถานะผ่าน Antigravity RPC ในเครื่อง (ไม่สร้างแชทเพิ่มและซิงก์สวิตช์ข้ามอุปกรณ์) รองรับ **API Key กำหนดเอง รายการผู้ให้บริการของ Gateway และการเลือก `/models` ระยะไกลแบบสด**: **การแปลอัจฉริยะ** (แปลชื่อแชท หัวข้อสารบัญ **แปลขั้นตอนและกระบวนการคิดแบบ Lazy เฉพาะเมื่อกดขยายเพื่อป้องกันการใช้โทเค็นเกินจำเป็น** แถบโฟกัสสด และกิจกรรมสดบน iOS — ปิดเป็นค่าเริ่มต้นบนอุปกรณ์ภาษาอังกฤษ และแปลเป็นภาษาไทย จีนตัวย่อ/ตัวเต็ม ญี่ปุ่น ตุรกี หรือภาษาท้องถิ่นอื่นๆ โดยอัตโนมัติ), **คำแนะนำ Prompt ถัดไป** (ชิปในหน้าแชทที่แตะเพื่อเติมข้อความและกดค้าง 1.2 วินาทีพร้อมแถบความคืบหน้าเพื่อส่งทันที) และ **การเติมบริบทกลับหลัง `/compact`** (Hook `PreInvocation` ขนาดเบาในเครื่องที่กู้คืนบริบทล่าสุดให้ครั้งเดียวหลังบีบอัด)
- **การ์ดแผนขั้นตอนระดับเดสก์ท็อป, KaTeX ออฟไลน์ และหน้าต่างพิมพ์เต็มจอตามต้องการ**: **การ์ดแผนขั้นตอน**แบบเนทีฟ, แถวความคืบหน้า `Working` ที่กดขยายได้, **หน้าต่างพิมพ์เต็มจอแบบไม่รบกวนเนื้อหาเดิม**, **โหมดจัดเรียงแชท**, **หยุดเลื่อนอัตโนมัติชั่วคราวเมื่อผู้ใช้เลื่อนเอง**, **สารบัญรอบสนทนาทั้งเซสชัน, แคชดิสก์ช่วงท้ายแชท** และถอดรหัสสตรีมขนาดใหญ่เกิน 64 MiB; ไฮไลต์ซินแทกซ์กว่า 180 ภาษา, โค้ดอินไลน์โหมดสว่างคมชัดสูง (`#D97706`), Code Diff ระดับคำ, **เรนเดอร์คณิตศาสตร์ KaTeX ออฟไลน์ (พร้อม `mhchem` และฟอนต์ในตัว)**, ซ่อมแซม Mermaid อัตโนมัติ, **พรีวิวรูปภาพ HD สองระดับ**, **การ์ดพรีวิวอาร์ติแฟกต์ HTML แบบโต้ตอบ**, **MCP Apps (`ui://`) / Generative UI** ที่ปรับตามธีม และพรีวิว PDF แบบโหลดตามต้องการ

### 2. การตัดสินใจสำคัญ ความสามารถระดับ Antigravity 2.36.0 และการประสานโมเดล
- **การ์ดตัดสินใจโต้ตอบ โหมดสิทธิ์เฉพาะแชท และพรีวิว Diff ความเสี่ยงสูง**: รองรับ **`ask_question` ทั้งแบบเลือกข้อเดียวและเลือกหลายข้อ**, การ์ดอนุมัติคำสั่งความเสี่ยงสูงพร้อมหัวข้อสรุปและพรีวิว Diff แบบพับได้, **ปักหมุดคำขออนุมัติใน Agent Inbox**, การอนุมัติเขียนไฟล์ตามขอบเขต, **กำหนดโหมดสิทธิ์แยกเฉพาะแชท** (`Review` / `Auto` / `Turbo` โดยแตะเพื่อวนเปลี่ยนหรือเปิดแถบเลือกจากด้านล่าง), เพิกถอนสิทธิ์ปลั๊กอิน และอนุญาต Workspace ที่ยังไม่เชื่อถือในคลิกเดียว
- **เทียบเท่า Antigravity 2.36.0 เต็มรูปแบบ**: รองรับเนทีฟสำหรับ **Gemini 4 Neon** (ระดับความพยายาม `XHigh`), **Orchestrator (Neon / Carbon / Argon)** แบบจัดกลุ่มเมนูย่อย, Hydrogen, Carbon และ Claude 5.5 พร้อมแสดงโควตาพูลในตัว รวมถึง **มุมมองสดของเบราว์เซอร์และควบคุมด้วยสัมผัส**, **การจัดการโฮสต์ SSH ระยะไกล**, **การค้นหา Marketplace และการยืนยัน OAuth ของปลั๊กอิน/MCP**, ค้นหาไฟล์และโค้ดใน Workspace, สแนปช็อตอาร์ติแฟกต์, Worktree PR และการตรวจจับเสียงผ่าน `agy CLI` อัตโนมัติ
- **อนุมัติแผนงาน ลิ้นชักแขนง `/btw` หลาย Slash และการจัดเก็บแชท**: กดสั่งทำงานต่อในคลิกเดียวด้วย `ดำเนินการต่อ (Proceed)`, **จัดเก็บแชทเข้าคลัง**, แตกกิ่ง Fork/Worktree, ย้อนโค้ดกลับ และส่ง**คำสั่ง `/slash` หลายคำสั่งเรียงลำดับ**ในข้อความเดียว พร้อม**ลิ้นชักแขนง `/btw` โฉมใหม่แบบโครงสร้างต้นไม้**ที่แทรกเข้าสู่แชทหลักได้ในแตะเดียว และแตะพรีวิว**ชิป `/skill`** ได้ทันที

### 3. เวิร์กโฟลว์หลาย Agent บอร์ด Swarm เทอร์มินัล และงานอัตโนมัติ
- **วงจรชีวิตเวิร์กโฟลว์แบบไดนามิก (`run_workflow`)**: เริ่มงานรวดเร็วจากเทมเพลตเวิร์กโฟลว์ในตัว ดักจับสคริปต์ควบคุม Python ด้วยการ์ดอนุมัติความปลอดภัย แสดงภาพไปป์ไลน์แต่ละระยะและกริด Subagent ที่ทำงานพร้อมกันโดยระบุ**โมเดลจริงที่แต่ละ Agent กำลังรัน**, บันทึกเทอร์มินัล และอาร์ติแฟกต์ JSON ที่มีโครงสร้าง แตะแถบสถานะ Subagent ที่กำลังทำงานเพื่อกระโดดไปดูรายละเอียดได้ทันที
- **บอร์ด Swarm และเทอร์มินัลสด**: บอร์ดทำงานร่วมกัน Swarm (`/swarm`) ระดับเดสก์ท็อปพร้อมการแบ่งหน้า **รายการย่อย Markdown แบบซ้อนเต็มรูปแบบและปุ่มลอยเลื่อนลงล่างสุด** รวมถึง**ดันแชท Swarm ที่กำลังทำงานขึ้นด้านบนสุดพร้อมป้ายผึ้งพิกเซลเคลื่อนไหว**; สตรีมเทอร์มินัล PTY เนทีฟผ่าน WebSocket, สลับเปิด/ปิดเซิร์ฟเวอร์ MCP แบบไดนามิก, จัดการความจำ Agent (CRUD) และควบคุม Browser Subagent
- **งานอัตโนมัติที่ซิงก์กับเดสก์ท็อปและศูนย์รวมงานเบื้องหลัง**: สร้างงานอัตโนมัติได้ทุกแพลตฟอร์มผ่าน **สร้างด้วย Prompt** หรือตัวแก้ไข Cron (กรอบ Prompt ของงานตั้งเวลาพับเก็บเป็นค่าเริ่มต้นและแตะเพื่อขยายดูได้ มีระบบสแกนสำรองในเครื่องแบบออฟไลน์และปุ่ม **รันทันที**) พร้อมติดตามงานเบื้องหลังทั้งหมดด้วยบันทึกเทอร์มินัลแบบสด

### 4. เสียงเรียลไทม์แบบสองทางและการโต้ตอบแบบมัลติโมดอล
- **การโทรด้วยเสียงแบบเรียลไทม์ พิมพ์ตามคำพูด และอ่านออกเสียง**: รองรับโปรโตคอลเสียงสองทางเรียลไทม์ของ Antigravity ครบทุกแพลตฟอร์ม (บน iOS มีระบบตัดเสียงสะท้อนระดับฮาร์ดแวร์ AEC); พิมพ์ด้วยเสียงแบบสตรีม, อ่านคำตอบออกเสียง, คำบรรยายสด, พูดแทรกได้อย่างเป็นธรรมชาติ และปรับความเร็วการเล่นได้หลายระดับ
- **อินพุตมัลติโมดอลและอาร์ติแฟกต์**: รองรับการอ้างอิงบริบทด้วย `@`, ตัวสลับอัลบั้มพร้อม**ลากเลือกหลายรูปและเลื่อนขอบจออัตโนมัติ**, อัปโหลดไฟล์เสียง/วิดีโอ (`≤200MB` รวมถึงไฟล์เสียง `.amr`) และไฟล์ทั่วไป (`≤50MB`) ผ่าน **E2EE `req-bin2` แบบสตรีมพร้อมแถบความคืบหน้าจริงและการลองใหม่แบบ Idempotent**; **แตกไฟล์ ZIP ประวัติแชท WeChat อัจฉริยะ แคชคลังออฟไลน์ และจัดวางตัวอักษรแบบเนทีฟ**; หน้าต่างเลือกข้อความอิสระเหมือนกันทุกแพลตฟอร์ม; สแกนเอกสารบน iOS; สร้างภาพด้วย AI; และแชร์โปสเตอร์ภาพยาวในคลิกเดียวด้วยธีมคัดสรร 7 แบบ (รวมถึง Solarized Light, Nord ฯลฯ)

### 5. สัดส่วนบริบทและแดชบอร์ดโควตา
- **สัดส่วนบริบทเรียลไทม์ สรุปโทเค็น และอัตราความเร็ว**: แถบด้านบนของห้องแชทแสดงวงแหวนการใช้งานบริบทแบบสด, **การวิเคราะห์สัดส่วนบริบทพร้อมแตะกระโดดไปยัง 3 ขั้นตอนที่ใช้มากที่สุด**, สรุปโทเค็นของเซสชัน, คำเตือนเพดานการบีบอัด และอัตรา `TTFT / TPS` พร้อมการ์ดช่วยเหลือ `/compact` ในแตะเดียวเมื่อใกล้เต็มเพดาน
- **รีเฟรชโควตาความเสี่ยงต่ำ โควตารีเซ็ตสะสม ลูกเล่นวรรณกรรมคลาสสิก และกราฟโทเค็นแบบปัดได้**: ติดตามโควตาสดสำหรับ Claude / Gemini (5 ชม. และรายสัปดาห์) และ Argon พร้อม**โควตารีเซ็ตสะสมแบบอ่านอย่างเดียว** บัญชีปัจจุบันอ่านตรงจาก LS ในเครื่อง ส่วนบัญชีสำรองไม่ดึงข้อมูลเบื้องหลังโดยใช้ **Lazy-Refresh เฉพาะเมื่อกดสั่งทุก 10 นาที** ผ่าน WebSocket ในเครื่องของ **Cockpit Tools v1.5+** รองรับ**การสลับบัญชีของคุณเองแบบแมนนวล** (ไม่มีระบบ account pooling อัตโนมัติ), การประมาณราคา/โควตาแบบไดนามิก, **แคร์รูเซลประวัติโทเค็น 3 มุมมองแบบปัดได้**, **ลูกเล่นเปรียบเทียบโทเค็นกับวรรณกรรมคลาสสิกระดับโลก 5 ภาษา** และโปสเตอร์รายงานแบบ WYSIWYG
- **วิดเจ็ตโควตาและแชทที่ใช้งานครบทุกขนาด + กิจกรรมสดบน CarPlay (iOS)**: ชุด WidgetKit เต็มรูปแบบทั้ง `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) และ **`AgentStatusWidget` (แชทที่ใช้งานอยู่ `Small`–`Large`)** บน iPhone, iPad, StandBy, วิดเจ็ต CarPlay บน iOS 26 และเดสก์ท็อป macOS — แสดงยอดคงเหลือ 5 ชม./7 วันแบบสด นับถอยหลังรีเซ็ต รีเฟรชในแตะเดียว และสถานะหลายเซสชัน ส่วนแดชบอร์ด CarPlay และ Apple Watch Smart Stack ยังแสดงขั้นตอนการทำงานสองบรรทัดคมชัดสูงและการแจ้งเตือนคำขออนุมัติ

### 6. วงจรวิศวกรรมซอฟต์แวร์บนมือถือและระบบนิเวศฮาร์ดแวร์
- **การจัดการโค้ดและ Workspace**: ตัวกรองโปรเจกต์/แชทในหน้าหลัก, สร้าง Workspace ในเครื่อง, **โคลนคลัง GitHub โฉมใหม่พร้อมตัวเลือกโฟลเดอร์ในเครื่อง, `mkdir`, ความคืบหน้าแบบอะซิงโครนัส และลงทะเบียนอัตโนมัติ**, ค้นหาข้อความเต็มรูปแบบทันใจทุกแชท (SQLite FTS5), ส่งออก Markdown, ดู Diff ใน `Changes`, แคช `git status` ความเร็วสูง + `Commit & Push` เนทีฟและการจัดการ Branch รายการแชทและกรอบข้อความแสดง**ป้ายสถานะ GitHub PR แบบเรียลไทม์และหน้าต่างรายละเอียด**อัตโนมัติ ควบคู่คำสั่ง `/slash`, คู่มือเคล็ดลับและท่าทางสัมผัส และบอร์ดสถานะ MCP/สกิล
- **เคอร์เซอร์ข้ามอุปกรณ์และอุปกรณ์เสริมฮาร์ดแวร์**: เอ็นจินเคอร์เซอร์ Follow-Me ประสานเซสชันที่ใช้งานอยู่ระหว่างเดสก์ท็อปและมือถืออย่างชาญฉลาด และการเชื่อมต่อฮาร์ดแวร์ผ่าน `integrations/yoooclaw/` ช่วยให้ปุ่ม Push-to-Talk บนอุปกรณ์สวมใส่ส่งเสียงตรงเข้าสู่แชทที่กำลังทำงานได้

### 7. Zero-Knowledge E2EE พูล Relay หลายภูมิภาค และการแจ้งเตือนที่ปลอดภัย
- **ซับโดเมนถาวรส่วนตัว พูล E2EE Relay หลายภูมิภาค และ SSO โดยไม่ต้องจับคู่ใหม่**: เชื่อมต่อพูล Zero-Knowledge E2EE Relay หลาย VPS ได้ทันทีโดยไม่ต้องพึ่ง `cloudflared` (วัดค่า RTT หลายตัวอย่างพร้อมคำนึงถึงแพ็กเกตสูญหาย, ปักหมุดโหนดด้วย Hysteresis, ตรวจสอบเร็วหลังเครื่องตื่น และสลับสำรองอัตโนมัติ) พร้อมเปิด**ซับโดเมนถาวร (`https://<8hex>.multigravity.app`) สำหรับเข้าใช้งาน PC Desktop Workbench (ไม่ใช่ PWA) โดยตรง** ที่มีคลัง SSO ส่วนกลางและกู้คืน HTTP 503 อัตโนมัติเมื่อสลับโหนด อีกทั้งยังรองรับ **[BYO-Relay](docs/self_hosted_relay_guide_en.md)**, **[IPv6 Direct (Dual-Stack / HTTPS เนทีฟ)](docs/ipv6_direct_guide_en.md)**, LAN Wi-Fi และ Tailscale
- **แจ้งเตือน 20 ภาษาแยกตามอุปกรณ์ ความเป็นส่วนตัวกิจกรรมสด 3 โหมด อนุมัติบนหน้าจอล็อก และผู้พิทักษ์โควตา 5 พูล**: รองรับ **iOS APNs, อนุมัติด่วนบนหน้าจอล็อก และกิจกรรมสด** (จำกัดความถี่ APNs ทั่วไปทุก 30 วินาที และ**ความเป็นส่วนตัวสรุปกิจกรรมสด 3 โหมด: แสดงทั้งหมด / ซ่อนเมื่อล็อกหน้าจอ / ซ่อนทั้งหมด**) รวมถึง **Android FCM** โดยปรับภาษาแยก**ตามอุปกรณ์ที่จับคู่แต่ละเครื่อง**ครบ **20 ภาษา (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** (Fallback ภาษาอังกฤษสำหรับภาษาอื่น) รองรับ**การปิดบังข้อความแจ้งเตือน (`MGY_PUSH_REDACT`)**, ตั้งค่าการแจ้งเตือนเอง, เตือนงานค้าง, หัวข้อแจ้งเตือนเฉพาะสำหรับคำสั่งความเสี่ยงสูง, ลบแบนเนอร์ที่จัดการบนเดสก์ท็อปแล้วแบบเงียบ, เฝ้าระวังโควตาครบทั้ง 5 พูล และป้องกันโฮสต์หลับขณะมีงานรัน
- **Zero-Knowledge E2EE v2 และความปลอดภัยแบบ Local-First**: ใช้ **E2EE v2** (ECDH P-256 + HKDF-SHA256 + AES-256-GCM พร้อมป้องกันการเล่นซ้ำและตรวจลำดับ WebSocket), บังคับ Force-E2EE และปฏิเสธข้อความไม่เข้ารหัสอย่างเคร่งครัดบนเส้นทาง Relay (`HTTP 426`) เสริมด้วยการจัดเก็บใน Keychain / EncryptedSharedPreferences, บัญชีดำพาธละเอียดอ่อน และการจำกัดอัตรา WebSocket

---

## 🏛️ ภาพรวมสถาปัตยกรรม

```text
Mobile Clients (iOS / Android / PWA) ──[LAN / Tailscale / Zero-Knowledge E2EE Relay / Cloudflare HTTPS]──▶ mgy Go Gateway ──▶ Antigravity Core (language_server)
```

| ชั้นระบบ | องค์ประกอบหลัก | คำอธิบาย |
| :--- | :--- | :--- |
| **ไคลเอนต์มือถือ** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | อินเทอร์เฟซแชทครบวงจร รับส่ง E2EE อัตโนมัติ โทรด้วยเสียง บอร์ดเวิร์กโฟลว์ และตรวจสอบโควตา/โทเค็น |
| **Gateway ในเครื่อง (`mgy`)** | ไบนารี Go ไฟล์เดียว (`cmd/gateway` / `internal/`) | ค้นหาและกู้คืนอินสแตนซ์อัตโนมัติ สะพานเชื่อมต่อ E2EE Relay / WS / ConnectRPC ค้นหา FTS5 และเอ็นจินโควตา/แจ้งเตือน |
| **รีโมตและฮาร์ดแวร์** | Zero-Knowledge Relay (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | พูล E2EE Relay หลายภูมิภาค สลับ Cloudflare อัตโนมัติ ทดสอบความหน่วงพร้อมกัน และสะพานเสียงฮาร์ดแวร์สวมใส่ |

---

## 🛠️ คำสั่ง CLI และการตั้งค่า

```bash
mgy                  # เปิด Gateway เบื้องหน้าและแสดง QR Code จับคู่ (ภาษาไทย: mgy --lang th)
mgy service install  # ลงทะเบียนเซอร์วิสเบื้องหลังเปิดอัตโนมัติ (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # ตรวจสถานะเซอร์วิสและดูล็อก (รองรับ start / stop / restart / logs -f / uninstall)
mgy update           # ตรวจสอบและอัปเดต mgy Gateway ในตัว (ระบุเวอร์ชันได้ เช่น mgy update v1.3.9)
mgy pair             # สร้าง QR Code จับคู่ชุดใหม่ (รองรับ -copy / -uri / -hub สำหรับรหัส Hub 6 หลัก)
mgy hub              # เปิด Multi-Host Hub (สแกนโฮสต์ mgy ใน LAN อัตโนมัติ รองรับ -headless)
mgy hub pair <name>  # จับคู่โฮสต์ mgy ที่พบใน LAN ด้วยรหัสยืนยัน 6 หลัก
mgy cockpit          # ตั้งค่าบริการรายงาน Cockpit และ Access Token
mgy cloudflare       # ตั้งค่า Cloudflare Tunnel (คำสั่งย่อ: mgy cf)
mgy list             # แสดงรายการอุปกรณ์ที่จับคู่ไว้ทั้งหมด
mgy clear all        # เพิกถอนอุปกรณ์ที่จับคู่ไว้ทั้งหมด (หรือ: mgy clear <dev_id>)
mgy help             # แสดงรายการคำสั่งและตัวเลือกการเปิดใช้งานทั้งหมด
```

- **พาธไฟล์ตั้งค่าเริ่มต้น**: `~/.multigravity/.env` (ย้ายข้อมูลจาก `~/.antigravity-mobile/` รุ่นเก่าให้อัตโนมัติ)
- **ตัวแปรสภาพแวดล้อมหลัก**: `MULTIGRAVITY_PORT` (`58900`), `CF_TUNNEL_ENABLED` (`1`), `APNS_ENABLED` (`1`), `MGY_PREVENT_SLEEP` (`1` ป้องกันเครื่องหลับขณะมีงานรัน), `MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms` ตรวจจับอัตโนมัติ), `MULTIGRAVITY_LOG_LEVEL` (`info`)
- **เอกสารเชิงลึก**: ดูเพิ่มเติมที่ [ศูนย์รวมเอกสาร](docs/README.md) — รวมถึง [คู่มือเชื่อมต่อและแก้ปัญหา Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [คู่มือโฮสต์ Relay เอง (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [คู่มือ IPv6 Direct](docs/ipv6_direct_guide_en.md), [คู่มือ Multi-Host Hub](docs/hub_guide_en.md), [คู่มือการติดตั้งและปฏิบัติการ](docs/installation_and_testing_guide_en.md), [คู่มือบิลด์ iOS](docs/ios_build_guide_en.md) และ [บันทึกการเชื่อมต่อ language_server RPC](docs/ls_rpc_integration_notes.md)

<details>
<summary>🗑️ ถอนการติดตั้ง Gateway และล้างการตั้งค่าทั้งหมด</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(รองรับ `--keep-config` เพื่อเก็บไฟล์ตั้งค่าไว้ หรือ `--keep-cf` เพื่อเก็บส่วนประกอบ Cloudflare ไว้)*
</details>

---

## 💻 คอมไพล์จากซอร์สโค้ด

```bash
make build          # คอมไพล์ไบนารี bin/mgy
make run            # รันอินสแตนซ์ทดสอบในเครื่อง
make install-local  # ติดตั้งไบนารีไปที่ ~/.local/bin/mgy
make test           # รันชุดทดสอบ Unit และ Integration ของ Go
```

---

## ⚖️ เปรียบเทียบ: วิธีใช้งาน Google Antigravity บนมือถือ

| ความสามารถ | Antigravity Mobile และ Web อย่างเป็นทางการ | รีโมตเดสก์ท็อป (RDP / RustDesk / VNC) | ตัวหุ้มหลายเอเจนต์จากภายนอก | **Multigravity (คู่หูเนทีฟโลคัล · MIT)** |
| :--- | :--- | :--- | :--- | :--- |
| **ระบบปฏิบัติการ อุปกรณ์ และภูมิภาค** | บังคับ iOS 26+ / Android 14+ (ไม่รองรับแท็บเล็ต Android Wi-Fi); ไม่รวม EEA, สหราชอาณาจักร, สวิตเซอร์แลนด์ และ Gemini Enterprise | ตัวสตรีมหน้าจอทั่วไป | อินเทอร์เฟซหุ้มแยก (ต่างกันไป) | **iOS 17+ / iPad / iPhone Duo (App Store), Android 8.0+ (มือถือและแท็บเล็ต, Google Play และ APK ลงนาม) และ Web; ใช้ได้ทั่วโลกรวม EEA/UK/Enterprise** |
| **ภาษาและ AI Assist** | อินเทอร์เฟซภาษาอังกฤษเท่านั้น | สะท้อนหน้าจอเดสก์ท็อป | ขึ้นอยู่กับผู้ให้บริการ | **รองรับ 20 ภาษาเนทีฟทั้ง UI และการแจ้งเตือน (รวมภาษาไทย) + แปลภาษาอัจฉริยะและแนะนำพรอมต์ถัดไป** |
| **อนุมัติบนหน้าจอล็อกและ Dynamic Island** | แจ้งเตือนปกติแบบซ่อนรายละเอียด; ไม่มี Dynamic Island, Live Activities หรือวิดเจ็ต | ไม่มี (ต้องเปิดหน้าจอรีโมต) | จำกัด / ขึ้นอยู่กับแพลตฟอร์ม | **อนุมัติ/ปฏิเสธ APNs บนหน้าจอล็อก, Dynamic Island เรียลไทม์, Live Activities, CarPlay และ watchOS อิสระ (`v1.3.9`)** |
| **โควตา 5 ชม./7 วัน แคช และหลายบัญชี** | ไม่มีวิดเจ็ตโควตา 5 ชม./สัปดาห์, ฮีตแมปโทเค็น หรือสลับหลายบัญชี | ดูได้เฉพาะหน้าจอคอมพิวเตอร์ | มักขาดการซิงก์โควตาจริงของ Antigravity | **มาตรวัด 5 พูล 5 ชม./7 วัน, วิดเจ็ตเนทีฟ iOS/Android, ฮีตแมป 20 สัปดาห์, วิเคราะห์บริบท และสลับหลายบัญชี** |
| **เครื่องมือ Workbench ขั้นสูง** | ไม่รองรับ PTY Terminal, Git Commit/Push, Fork/ย้อนกลับ, Live Voice, `/btw` หรืออัปโหลดเสียง/วิดีโอ/ZIP | GUI เดสก์ท็อปเต็มรูปแบบ (ต้องซูม) | แทนที่หรือครอบ harness / MCP / skills | **PTY Terminal, Git Commit & Push, ย้อนกลับ/Fork, โทรเสียงสองทาง, `/btw`, Automations, สื่อ/ZIP 200MB และ `/swarm` Hive** |
| **สถาปัตยกรรม คลาวด์ vs โลคัล และความเป็นส่วนตัว** | โค้ดปิด รีเลย์คลาวด์ Google และ WebRTC; เด่นเรื่อง Cloud Remote Agents ที่รันตอนปิดโน้ตบุ๊ก (Workspace ปิดเริ่มต้น) | ต้องเปิดหน้าจอกราฟิกและพึ่งรีเลย์ภายนอก | พึ่งพา API / แบ็กเอนด์ภายนอก | **ConnectRPC โฮสต์เอง (macOS/Linux/NAS/Windows) + E2EE (`mgy-e2ee-v1`) โดยไม่เปิดเผยโทเคน OAuth ไม่ต้องล็อกอินใหม่เมื่อสลับบัญชีบนพีซี, LAN/Tailscale/IPv6/Docker `mgy-relay` (`v1.3.9`) และ Hub** |
| **สัญญาอนุญาต ค่าใช้จ่าย และทดลองออฟไลน์** | ฟรี (ใช้บัญชี Google); โค้ดปิด | ฟรี / เสียเงิน | ฟรี / สมัครสมาชิก | **ฟรี 100% โอเพนซอร์ส MIT, ไร้การติดตาม, ไร้เพย์วอลล์, มีโหมดเดโมออฟไลน์ 5 วินาทีในตัว** |

## ❓ คำถามที่พบบ่อย (FAQ)

- **Google เปิดตัวแอป Antigravity Mobile อย่างเป็นทางการแล้ว ทำไมจึงควรเลือก Multigravity (หรือใช้ควบคู่กัน)?**  
  Google เปิดตัวแอปเนทีฟ **Antigravity Mobile** ในเดือนธันวาคม 2026 (`iOS 26+` / `Android 14+`) ซึ่งเหมาะมากหากเน้นรัน **Remote Agents** บนคลาวด์ Google ตอนปิดโน้ตบุ๊ก ส่วน **Multigravity** (`GHSaiMo/antigravity-mobile`, [multigravity.app/th.html](https://multigravity.app/th.html)) ทำงานเสริมกันได้อย่างลงตัวในฐานะ **เวิร์กเบนช์มือถือโอเพนซอร์ส MIT ฟรี 100% แบบโลคัลเป็นหลัก** เมื่อคุณต้องการ: ใช้งานใน **EEA / สหราชอาณาจักร / สวิตเซอร์แลนด์**, **Gemini Enterprise** หรือ Workspace ที่ปิดรีโมต; รองรับ **iOS 17–25**, **Android 8–13**, **แท็บเล็ต Android** หรือติดตั้งผ่าน [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) (`v1.3.9`, 177 ประเทศ/ภูมิภาค) หรือไฟล์ APK ลงนาม; **UI เนทีฟ 20 ภาษา (รวมภาษาไทย ญี่ปุ่น และฮีบรู)** และการแปลด้วย AI; **อนุมัติผ่าน Dynamic Island**, Live Activities และ **วิดเจ็ตโควตา 5 ชม./7 วันบน iOS/Android**; **PTY Terminal, Git Commit & Push, ย้อนโค้ด, เสียงสองทาง, `/btw` และอัปโหลดสื่อ/ZIP 200MB** บนมือถือ; หรือ **E2EE แบบ Zero-Knowledge** ผ่าน LAN, Tailscale, IPv6 หรือรีเลย์ที่โฮสต์เอง *(หมายเหตุ: แอปชื่อ "Antigravity" อื่นบนสโตร์เป็นแอปโดรนที่ไม่เกี่ยวข้อง)*
- **Multigravity แตกต่างจาก `multigravity-pro` หรือตัวครอบของบุคคลที่สามอย่าง T3 Code อย่างไร?**  
  Multigravity เป็น**แอปคู่ใจบนมือถือและรีโมต**โดยเฉพาะ (ไบนารี CLI `mgy`, เว็บไซต์ทางการ [multigravity.app/th.html](https://multigravity.app/th.html)) สำหรับ Antigravity IDE/CLI อย่างเป็นทางการบนเครื่องของคุณ — **ไม่ใช่**ตัวเปิดหลายโปรไฟล์บนเดสก์ท็อป (`multigravity-pro`) และ**ไม่ใช่** Coding Harness ของบุคคลที่สาม อินสแตนซ์ Antigravity อย่างเป็นทางการบนเครื่องของคุณเป็นผู้รันทุกการเรียกโมเดล สกิล เซิร์ฟเวอร์ MCP และเวิร์กเกอร์ `/swarm` แบบเนทีฟบนคอมพิวเตอร์ของคุณเองทั้งหมด
- **Multigravity อัปโหลดซอร์สโค้ดหรือข้อมูลบัญชี Google ของฉันขึ้นคลาวด์บุคคลที่สามหรือไม่?**  
  ไม่เลย Multigravity ไม่เคยดึง Google Auth Token และไม่เคยทำหน้าที่เป็น API Proxy ให้ Google API การสนทนา Diff และไฟล์แนบทั้งหมดอยู่ระหว่างมือถือของคุณกับ `mgy` Gateway ในเครื่องคอมพิวเตอร์ของคุณเท่านั้น การเชื่อมต่อผ่าน Relay ระยะไกลบังคับใช้การเข้ารหัสต้นทางถึงปลายทาง (`mgy-e2ee-v1`: ECDH P-256 + HKDF-SHA256 + AES-256-GCM และปฏิเสธข้อความไม่เข้ารหัสด้วย HTTP 426) ส่วนรีเลย์แจ้งเตือน APNs แบบเสริม (`push.multigravity.app`) ทำงานแบบไร้สถานะ ไม่เก็บฐานข้อมูลหรือบันทึกข้อความใดๆ
- **ฉันสามารถลองใช้ Multigravity ก่อนติดตั้งเดสก์ท็อป Gateway ได้ไหม?**  
  ได้แน่นอน ทั้งรุ่นอย่างเป็นทางการบน **[iOS App Store](https://apps.apple.com/app/id6835508934)** และ **[Google Play (`v1.3.9`)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** มาพร้อม**โหมดสาธิตแบบออฟไลน์**ที่ไม่ต้องตั้งค่า ให้คุณสำรวจอินเทอร์เฟซแชท การ์ดอนุมัติ แผนผังรังผึ้ง `/swarm` การตรวจแผน Mermaid รวมถึงแดชบอร์ดโควตาและโทเค็นได้ทันทีก่อนจับคู่

---

<a id="community-ecosystem"></a>
## 🧩 ระบบนิเวศของชุมชน

นอกเหนือจาก `mgy` CLI gateway อย่างเป็นทางการที่มีขนาดเบา นักพัฒนาในชุมชนยังได้สร้างเครื่องมือเสริมแบบโอเพนซอร์สอย่างอิสระบน [ข้อกำหนด CLI v1 `--json`](docs/cli_json_contract.md) อย่างเป็นทางการ:

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (โดย [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [รายละเอียด #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  ไคลเอนต์ GUI และซิสเต็มเทรย์ขนาดเบาสำหรับเกตเวย์ `mgy` ทางการ (Tauri v2 + Rust + React) ใช้งานไบนารี `mgy` ทางการและโฟลเดอร์ข้อมูล `~/.multigravity` ร่วมกันโดยไม่แก้ไขแกนหลักของเกตเวย์ รองรับการทำงานแบบฝังในซิสเต็มเทรย์ (คืนหน่วยความจำ WebView อัตโนมัติเมื่อปิดหน้าต่าง), การควบคุมโปรเซสแบบไม่มีหน้าต่างคอนโซลพร้อมป้องกันโปรเซสค้าง, การรับช่วงควบคุมอินสแตนซ์ภายนอก/เซอร์วิสพื้นหลังในคลิกเดียว, การจับคู่ด้วย QR ความละเอียดสูงพร้อมสถานะเรียลไทม์, การเพิกถอนอุปกรณ์ทั้งออนไลน์/ออฟไลน์, ล็อกแบบเรียลไทม์ที่ปิดบังข้อมูลอ่อนไหว, ตัวแก้ไข `.env` แบบภาพตามรายการที่อนุญาต, ดาวน์โหลด `mgy` ในคลิกเดียว (ตรวจยืนยัน SHA-256), เร่งความเร็วผ่านพร็อกซี/มิเรอร์ และรองรับภาษาครบทั้ง **20 ภาษา** ทั้งหน้าจอและซิสเต็มเทรย์สอดคล้องกับ `mgy` (รวมเลย์เอาต์ RTL สำหรับภาษาอาหรับและฮีบรู) มีแพ็กเกจพร้อมใช้สำหรับ **Windows (x64)** (ตัวติดตั้งและแบบพกพา), **macOS (Apple Silicon)** (`.dmg`) และ **Linux (x64)** (`.deb` และ `.AppImage`)

> ℹ️ โปรเจกต์ข้างต้นดูแลโดยนักพัฒนาในชุมชนอย่างอิสระ และไม่ใช่ไฟล์เผยแพร่อย่างเป็นทางการของรีโพซิทอรีนี้ หากพบปัญหาการใช้งานหรือมีข้อเสนอแนะ โปรดเปิด Issue ที่รีโพซิทอรีของโปรเจกต์นั้นโดยตรง

---

<a id="telegram-group"></a>
## 💬 ชุมชนและข้อเสนอแนะ

### ✈️ กลุ่ม Telegram (ทั่วโลก · EN / TH / JP)

เข้าร่วมกลุ่ม Telegram อย่างเป็นทางการของเราที่ **[t.me/mgyapp](https://t.me/mgyapp)** เพื่อแจ้งบั๊ก เสนอฟีเจอร์ แลกเปลี่ยนการใช้งาน และติดตามข่าวสารอัปเดต!

<a id="wechat-group"></a>
### 💬 กลุ่มผู้ใช้ WeChat

สแกน QR Code หลักด้านล่างด้วย WeChat เพื่อเพิ่มเพื่อน และระบุ **`mgy`** ในข้อความขอเป็นเพื่อน เพื่อรับคำเชิญเข้าสู่ **กลุ่มผู้ใช้ WeChat ของ mgy** หากไม่สามารถเพิ่มบัญชีนี้ได้ ให้เปิด QR Code สำรองด้านล่าง:

<p align="center">
  <img src="images/wechat_group.jpg" alt="QR Code กลุ่มผู้ใช้ WeChat ของ Multigravity (ระบุ mgy เพื่อเข้ากลุ่ม)" width="260" />
</p>

<details>
  <summary>เพิ่มเพื่อนไม่ได้? คลิกเพื่อดู QR Code WeChat สำรอง</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="QR Code WeChat สำรองของ Multigravity (ระบุ mgy เพื่อเข้ากลุ่ม)" width="260" /><br/>
    <sub>หากไม่สามารถเพิ่มบัญชี WeChat ด้านบนได้ ให้สแกน QR Code สำรองนี้และระบุ <b>mgy</b> ในข้อความขอเป็นเพื่อน</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ สนับสนุนโปรเจกต์

**Multigravity** ใช้งานได้ฟรี 100% เป็นโอเพนซอร์ส ไม่มีโฆษณา และไม่มีเพย์วอลล์ในฟีเจอร์หลัก หากช่วยประหยัดเวลาในการทำงานประจำวันของคุณได้ สามารถเลี้ยงกาแฟผู้พัฒนาได้ที่ **Ko-fi** (PayPal / Visa / Mastercard ค่าธรรมเนียมแพลตฟอร์ม 0%) หรือ **Afdian** (WeChat Pay / Alipay) — เงินสนับสนุนทั้งหมดนำไปใช้ดูแลค่าโครงสร้างพื้นฐานโดยตรง:

- 🌐 **พูล Zero-Knowledge Relay หลายภูมิภาคทั่วโลก (`mgy-relay`)** และแบนด์วิดท์ VPS
- 🔔 **รีเลย์แจ้งเตือน APNs / Push**, โครงสร้างพื้นฐาน Cloudflare และค่าโฮสต์โดเมนเว็บไซต์
- 🍎 **ค่าสมาชิก Apple Developer Program รายปี** (สำหรับการเผยแพร่บน iOS App Store และ TestFlight อย่างเป็นทางการ)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="สนับสนุน Multigravity บน Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="สนับสนุน Multigravity บน Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 กิตติกรรมประกาศ

เส้นทางของ Multigravity จากจุดประกายแรกสู่แอปคู่ใจข้ามแพลตฟอร์มอย่างเต็มรูปแบบคงเกิดขึ้นไม่ได้หากปราศจากแรงบันดาลใจ การสนับสนุนจากชุมชน และการมีส่วนร่วมของพาร์ตเนอร์เหล่านี้:

- **[@k7airos](https://github.com/k7airos) (Akang · ผู้ก่อตั้งชุมชน Zaozao Jishi / 早早集市)**: ขอขอบคุณที่สร้างและดูแลชุมชนที่จุดประกายแนวคิด Multigravity เป็นครั้งแรกในเดือนกันยายน 2026 — ตั้งแต่ต้นแบบแรก การเปิดโอเพนซอร์สครั้งแรก ไปจนถึงการทดสอบจริงและแลกเปลี่ยนเรื่องเครือข่ายช่วงเริ่มต้น Akang ยังเป็นผู้ส่ง Pull Request จากชุมชนรายการแรกสุดของคลังโค้ดนี้ ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)) เพื่อแก้ไขการสลับปลายทางจากเครือข่ายมือถือไปยัง Tailscale/VPN บน iOS
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: ผู้สนับสนุนและผู้ทดสอบหลักยุคบุกเบิกที่ร่วมออกแบบแนวคิดหลักด้าน E2EE สำหรับการแจ้งเตือน Push และฮับรวมหลายโหนด (`mgy hub`) รวมถึงการตรวจสอบสถาปัตยกรรมและขอบเขตความปลอดภัยของ Hub เชิงลึก ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54))
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: ผู้สนับสนุนและผู้ร่วมพัฒนาหลักยุคบุกเบิก (มีส่วนร่วมอย่างต่อเนื่องตั้งแต่ PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)) ที่ช่วยวิเคราะห์บั๊กจริงข้ามแพลตฟอร์มอย่างละเอียดหลายรายการ ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) และผลักดันการปรับปรุงเสถียรภาพและฟีเจอร์สำคัญ เช่น การแก้ปัญหาอาการหน่วงเวลาพิมพ์ในแชทยาวบน iOS การพัฒนา Post-Compact Rehydration พร้อมตัวกรองระดับโปรเจกต์ ตัวดูและสลับ Lifecycle Hooks แบบอ่านอย่างเดียว ตลอดจนการซิงก์สิทธิ์แจ้งเตือน iOS และแก้ปัญหาการ์ดซอมบี้ของ Live Activity ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) เป็นต้น)
- **[@iamtmac](https://github.com/iamtmac) (39)**: ผู้สนับสนุนและผู้ทดสอบหลักยุคบุกเบิกที่ร่วมแก้ปัญหาการใช้งานจริงตั้งแต่เดือนพฤศจิกายน 2026 ทั้งการแก้แท็บปลั๊กอินแครชบนมือถือและเพิ่มการรองรับดัชนีบัญชี SQLite ของ Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) ก่อนจะเดินหน้าเสริมความเสถียรแกนหลักฝั่งแบ็กเอนด์ในเรื่อง data race ของ Hub และการย้าย IP โหนด การจัดเรียงการทดสอบ Relay ความสอดคล้องของแคชแผงโควตา การตรวจจับอินสแตนซ์ที่หยุดทำงานใน Inspector และการหมุนเวียนล็อกบน Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229))
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: ผู้ร่วมพัฒนาโอเพนซอร์สหลักที่ปรับปรุงงานครอบคลุมทั้งสแต็ก โดยเฉพาะการขัดเกลา **UX และรายละเอียดการโต้ตอบฝั่ง iOS** — รวมถึงช่องพิมพ์เต็มจอแบบกระจกฝ้าในหน้าเดิม, การอ้างอิง `@` ตามตำแหน่งเคอร์เซอร์, ระบบป้องกันกดหยุดพลาดหลังส่งข้อความ, การแก้ปุ่มเลื่อนลงล่างสุดอย่างแม่นยำ, โหมดสิทธิ์เฉพาะแชท, การแปลขั้นตอนและกระบวนการคิดแบบ Lazy เมื่อกดขยาย, ท่าทางปัด 120Hz ดูเวลาส่งและระยะเวลาตอบของ AI, การลากจัดลำดับแชท, ความเข้ากันได้กับ iOS 18+, การปรับแต่งประสิทธิภาพเรนเดอร์ `@Observable` และการกำหนดพารามิเตอร์สำหรับบิลด์ Self-Sign — ตลอดจนผลงานสำคัญในเอ็นจินฉบับร่างข้ามอุปกรณ์ (Roaming Drafts), การรองรับ Custom API ของ AI Assist, การแปลภาษาฝั่งเดสก์ท็อป/เว็บ และการเสริมความแข็งแกร่งด้าน Concurrency ความปลอดภัย และประสิทธิภาพของ Go Gateway

ขอขอบคุณ **[ผู้ร่วมพัฒนาโอเพนซอร์สทุกท่าน](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** จากใจจริงสำหรับการส่ง Pull Request การรายงานบั๊ก การปรับปรุงเอกสารและคำแปล รวมถึงการแบ่งปันข้อเสนอแนะในชุมชน ทุกการมีส่วนร่วมช่วยให้ Multigravity เติบโตได้อย่างต่อเนื่อง

---

## 📄 สัญญาอนุญาต

โปรเจกต์นี้เผยแพร่ภายใต้ [สัญญาอนุญาต MIT](LICENSE) ยินดีต้อนรับทุก Issue และ Pull Request!
