# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <b>ไทย</b> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**ทำงานกับ Antigravity ต่อได้แม้อยู่ห่างจากโต๊ะทำงาน**

Multigravity เป็นแอปเสริมอิสระแบบโอเพนซอร์สสำหรับ Google Antigravity ภายใต้สัญญาอนุญาต MIT ตรวจการแก้ไขโค้ดบนมือถือ อนุมัติคำสั่งจากหน้าจอล็อกหรือ Apple Watch และดูโควตา 5 ชั่วโมงกับรายสัปดาห์ผ่านวิดเจ็ต

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / รุ่นเสถียร v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/th.html) · [ชุดสื่อ](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> ยังไม่มีโฮสต์ใช่ไหม ลองโหมดสาธิตออฟไลน์ในแอปมือถือได้เลย

<p align="center">
  <img src="images/th/hero.jpg" alt="Multigravity — แอปคู่ใจบนมือถือแบบเนทีฟสำหรับ Google Antigravity" width="760" />
</p>

## ⚡ เริ่มต้นใช้งานอย่างรวดเร็ว

**1.** ให้คอมพิวเตอร์หรือเซิร์ฟเวอร์ออนไลน์อยู่เสมอ เปิดแอป Antigravity บนเดสก์ท็อปและลงชื่อเข้าใช้ บนเครื่องที่ไม่มีหน้าจอให้เริ่มเซิร์ฟเวอร์ CLI การเปิดเฉพาะหน้าต่างโต้ตอบ `agy` ยังไม่เพียงพอ [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** เลือกวิธีติดตั้งหนึ่งวิธี แล้วเปิด `mgy` ทิ้งไว้ในเบื้องหน้า ถ้าบริการกำลังทำงานอยู่ให้ไปขั้นตอนจับคู่

- **ให้ AI บนคอมติดตั้งให้ (แนะนำ)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
โปรดอ่าน https://multigravity.app/install.md ติดตั้งและตั้งค่า Multigravity (mgy) เป็นบริการเบื้องหลังบนเครื่องนี้ จากนั้นแสดงรหัส QR หรือลิงก์จับคู่ให้ฉันเชื่อมต่อมือถือ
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

- ตัวเลือกเสริม · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- ตัวเลือกเสริม · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** สแกน QR ในแอปหรือเปิดที่อยู่ที่เกตเวย์แสดงในเบราว์เซอร์ การเปิดครั้งแรกในเบื้องหน้าจะแสดงรหัสหากยังไม่มีอุปกรณ์ที่จับคู่ หากรหัสหมดอายุ ไม่ปรากฏ หรือใช้บริการเบื้องหลัง ให้ตรวจ `mgy service status` แล้วเรียก `mgy pair` บนโฮสต์

ลองเปิดแชตบนโฮสต์ที่ต้องการ หากรายการว่าง ให้ตรวจพื้นที่ทำงาน บัญชี และการเชื่อมต่อ ตามค่าเริ่มต้นรหัสใช้ได้ครั้งเดียวใน 5 นาที อย่าแชร์ QR หรือลิงก์จับคู่

> การจับคู่ไม่ต้องกรอกรหัสผ่าน Google บนมือถือ เซสชันผ่านรีเลย์เข้ารหัสแบบต้นทางถึงปลายทางระหว่างอุปกรณ์และเกตเวย์ของคุณ [ความปลอดภัย](SECURITY.md) · [ความเป็นส่วนตัว](PRIVACY.md)

## ✨ ฟีเจอร์หลัก

Multigravity เชื่อมต่อพื้นที่ทำงานผ่าน LAN, Tailscale, IPv6 หรือรีเลย์ที่คุณดูแลเองได้ ใช้เทอร์มินัล PTY, Git Commit / Push, เสียงสองทางพร้อมกัน และ Dynamic Island ส่วนติดต่อและการแจ้งเตือนรองรับ 20 ภาษา

https://github.com/user-attachments/assets/b366e0d5-849e-482a-81ab-3e261c254f50

<details>
<summary>ภาพหน้าจอ</summary>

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

> ภาพหน้าจอ · Demo Mode · Antigravity 2.36.0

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

</details>

<details>
<summary>คุณสมบัติอื่น</summary>

- **หน้าเริ่มแชทสองสถานะและซิงก์โมเดลแยกตามบัญชี**: สลับอย่างลื่นไหลระหว่างโหมดโฟกัสกะทัดรัดและโหมดสำรวจแบบขยาย พร้อมคำสั่ง Slash ที่ปักหมุดไว้ เทมเพลต Prompt ตัวเปิด Workflow และทางลัดที่ซิงก์ข้ามอุปกรณ์ รวมถึงซิงก์**โมเดลหลักและโมเดลรองแยกตามบัญชี**ทุกเครื่อง
- **การ์ดแผนขั้นตอนระดับเดสก์ท็อป, KaTeX ออฟไลน์ และหน้าต่างพิมพ์เต็มจอตามต้องการ**: **การ์ดแผนขั้นตอน**แบบเนทีฟ, แถวความคืบหน้า `Working` ที่กดขยายได้, **หน้าต่างพิมพ์เต็มจอแบบไม่รบกวนเนื้อหาเดิม**, **โหมดจัดเรียงแชท**, **หยุดเลื่อนอัตโนมัติชั่วคราวเมื่อผู้ใช้เลื่อนเอง**, **สารบัญรอบสนทนาทั้งเซสชัน, แคชดิสก์ช่วงท้ายแชท** และถอดรหัสสตรีมขนาดใหญ่เกิน 64 MiB; ไฮไลต์ซินแทกซ์กว่า 180 ภาษา, โค้ดอินไลน์โหมดสว่างคมชัดสูง (`#D97706`), Code Diff ระดับคำ, **เรนเดอร์คณิตศาสตร์ KaTeX ออฟไลน์ (พร้อม `mhchem` และฟอนต์ในตัว)**, ซ่อมแซม Mermaid อัตโนมัติ, **พรีวิวรูปภาพ HD สองระดับ**, **การ์ดพรีวิวอาร์ติแฟกต์ HTML แบบโต้ตอบ**, **MCP Apps (`ui://`) / Generative UI** ที่ปรับตามธีม และพรีวิว PDF แบบโหลดตามต้องการ
- **การ์ดตัดสินใจโต้ตอบ โหมดสิทธิ์เฉพาะแชท และพรีวิว Diff ความเสี่ยงสูง**: รองรับ **`ask_question` ทั้งแบบเลือกข้อเดียวและเลือกหลายข้อ**, การ์ดอนุมัติคำสั่งความเสี่ยงสูงพร้อมหัวข้อสรุปและพรีวิว Diff แบบพับได้, **ปักหมุดคำขออนุมัติใน Agent Inbox**, การอนุมัติเขียนไฟล์ตามขอบเขต, **กำหนดโหมดสิทธิ์แยกเฉพาะแชท** (`Review` / `Auto` / `Turbo` โดยแตะเพื่อวนเปลี่ยนหรือเปิดแถบเลือกจากด้านล่าง), เพิกถอนสิทธิ์ปลั๊กอิน และอนุญาต Workspace ที่ยังไม่เชื่อถือในคลิกเดียว
- **อนุมัติแผนงาน ลิ้นชักแขนง `/btw` หลาย Slash และการจัดเก็บแชท**: กดสั่งทำงานต่อในคลิกเดียวด้วย `ดำเนินการต่อ (Proceed)`, **จัดเก็บแชทเข้าคลัง**, แตกกิ่ง Fork/Worktree, ย้อนโค้ดกลับ และส่ง**คำสั่ง `/slash` หลายคำสั่งเรียงลำดับ**ในข้อความเดียว พร้อม**ลิ้นชักแขนง `/btw` โฉมใหม่แบบโครงสร้างต้นไม้**ที่แทรกเข้าสู่แชทหลักได้ในแตะเดียว และแตะพรีวิว**ชิป `/skill`** ได้ทันที
- **วงจรชีวิตเวิร์กโฟลว์แบบไดนามิก (`run_workflow`)**: เริ่มงานรวดเร็วจากเทมเพลตเวิร์กโฟลว์ในตัว ดักจับสคริปต์ควบคุม Python ด้วยการ์ดอนุมัติความปลอดภัย แสดงภาพไปป์ไลน์แต่ละระยะและกริด Subagent ที่ทำงานพร้อมกันโดยระบุ**โมเดลจริงที่แต่ละ Agent กำลังรัน**, บันทึกเทอร์มินัล และอาร์ติแฟกต์ JSON ที่มีโครงสร้าง แตะแถบสถานะ Subagent ที่กำลังทำงานเพื่อกระโดดไปดูรายละเอียดได้ทันที
- **บอร์ด Swarm และเทอร์มินัลสด**: บอร์ดทำงานร่วมกัน Swarm (`/swarm`) ระดับเดสก์ท็อปพร้อมการแบ่งหน้า **รายการย่อย Markdown แบบซ้อนเต็มรูปแบบและปุ่มลอยเลื่อนลงล่างสุด** รวมถึง**ดันแชท Swarm ที่กำลังทำงานขึ้นด้านบนสุดพร้อมป้ายผึ้งพิกเซลเคลื่อนไหว**; สตรีมเทอร์มินัล PTY เนทีฟผ่าน WebSocket, สลับเปิด/ปิดเซิร์ฟเวอร์ MCP แบบไดนามิก, จัดการความจำ Agent (CRUD) และควบคุม Browser Subagent
- **งานอัตโนมัติที่ซิงก์กับเดสก์ท็อปและศูนย์รวมงานเบื้องหลัง**: สร้างงานอัตโนมัติได้ทุกแพลตฟอร์มผ่าน **สร้างด้วย Prompt** หรือตัวแก้ไข Cron (กรอบ Prompt ของงานตั้งเวลาพับเก็บเป็นค่าเริ่มต้นและแตะเพื่อขยายดูได้ มีระบบสแกนสำรองในเครื่องแบบออฟไลน์และปุ่ม **รันทันที**) พร้อมติดตามงานเบื้องหลังทั้งหมดด้วยบันทึกเทอร์มินัลแบบสด
- **การโทรด้วยเสียงแบบเรียลไทม์ พิมพ์ตามคำพูด และอ่านออกเสียง**: รองรับโปรโตคอลเสียงสองทางเรียลไทม์ของ Antigravity ครบทุกแพลตฟอร์ม (บน iOS มีระบบตัดเสียงสะท้อนระดับฮาร์ดแวร์ AEC); พิมพ์ด้วยเสียงแบบสตรีม, อ่านคำตอบออกเสียง, คำบรรยายสด, พูดแทรกได้อย่างเป็นธรรมชาติ และปรับความเร็วการเล่นได้หลายระดับ
- **สัดส่วนบริบทเรียลไทม์ สรุปโทเค็น และอัตราความเร็ว**: แถบด้านบนของห้องแชทแสดงวงแหวนการใช้งานบริบทแบบสด, **การวิเคราะห์สัดส่วนบริบทพร้อมแตะกระโดดไปยัง 3 ขั้นตอนที่ใช้มากที่สุด**, สรุปโทเค็นของเซสชัน, คำเตือนเพดานการบีบอัด และอัตรา `TTFT / TPS` พร้อมการ์ดช่วยเหลือ `/compact` ในแตะเดียวเมื่อใกล้เต็มเพดาน
- **วิดเจ็ตโควตาและแชทที่ใช้งานครบทุกขนาด + กิจกรรมสดบน CarPlay (iOS)**: ชุด WidgetKit เต็มรูปแบบทั้ง `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) และ **`AgentStatusWidget` (แชทที่ใช้งานอยู่ `Small`–`Large`)** บน iPhone, iPad, StandBy, วิดเจ็ต CarPlay บน iOS 26 และเดสก์ท็อป macOS — แสดงยอดคงเหลือ 5 ชม./7 วันแบบสด นับถอยหลังรีเซ็ต รีเฟรชในแตะเดียว และสถานะหลายเซสชัน ส่วนแดชบอร์ด CarPlay และ Apple Watch Smart Stack ยังแสดงขั้นตอนการทำงานสองบรรทัดคมชัดสูงและการแจ้งเตือนคำขออนุมัติ
- **การจัดการโค้ดและ Workspace**: ตัวกรองโปรเจกต์/แชทในหน้าหลัก, สร้าง Workspace ในเครื่อง, **โคลนคลัง GitHub โฉมใหม่พร้อมตัวเลือกโฟลเดอร์ในเครื่อง, `mkdir`, ความคืบหน้าแบบอะซิงโครนัส และลงทะเบียนอัตโนมัติ**, ค้นหาข้อความเต็มรูปแบบทันใจทุกแชท (SQLite FTS5), ส่งออก Markdown, ดู Diff ใน `Changes`, แคช `git status` ความเร็วสูง + `Commit & Push` เนทีฟและการจัดการ Branch รายการแชทและกรอบข้อความแสดง**ป้ายสถานะ GitHub PR แบบเรียลไทม์และหน้าต่างรายละเอียด**อัตโนมัติ ควบคู่คำสั่ง `/slash`, คู่มือเคล็ดลับและท่าทางสัมผัส และบอร์ดสถานะ MCP/สกิล
- **เคอร์เซอร์ข้ามอุปกรณ์และอุปกรณ์เสริมฮาร์ดแวร์**: เอ็นจินเคอร์เซอร์ Follow-Me ประสานเซสชันที่ใช้งานอยู่ระหว่างเดสก์ท็อปและมือถืออย่างชาญฉลาด และการเชื่อมต่อฮาร์ดแวร์ผ่าน `integrations/yoooclaw/` ช่วยให้ปุ่ม Push-to-Talk บนอุปกรณ์สวมใส่ส่งเสียงตรงเข้าสู่แชทที่กำลังทำงานได้

</details>

## 📊 Multigravity: วิดเจ็ตติดตามโควตา Google Antigravity บน iOS และ Android (5 ชั่วโมงและรายสัปดาห์)

Multigravity มาพร้อม**วิดเจ็ตหน้าจอโฮมและหน้าจอล็อกแบบเนทีฟ**สำหรับทั้ง **iOS** (`WidgetKit`: หน้าจอล็อก, หน้าจอโฮม, StandBy, iPad, CarPlay และ Apple Watch) และ **Android**:

- **ติดตามโควตา 5 ชั่วโมงและรายสัปดาห์แบบเรียลไทม์:** ดูเปอร์เซ็นต์คงเหลือของ Gemini และ Claude พร้อมเวลานับถอยหลังรีเซ็ตและเข็มอัตราการใช้งานได้ทันทีโดยไม่ต้องเปิดแอป
- **แจ้งเตือนล่วงหน้าอัตโนมัติ:** รับพุชแจ้งเตือนเมื่อโควตาใกล้หมด (`≤20%` / `≤5%`) และแจ้งเตือนการรีเซ็ตก่อนกำหนดเป็นภาษาไทย
- **เชื่อมต่อตรงแบบ Local-First:** ในการใช้งานปกติ เกตเวย์ `mgy` จะเชื่อมต่อโดยตรงกับ Antigravity บนเครื่องของคุณผ่าน LAN, Tailscale, IPv6 หรือรีเลย์เข้ารหัสต้นทางถึงปลายทาง (`mgy-e2ee-v1`) โดยไม่ต้องลงชื่อเข้าใช้ Google บนมือถือ [คู่มือวิดเจ็ตโควตา](https://multigravity.app/th-quota-widget.html) · [ความปลอดภัยและ E2EE](https://multigravity.app/th-security.html)

## 🔔 Multigravity: อนุมัติคำสั่งจากหน้าจอล็อกและ Dynamic Island + ติดตาม Google Antigravity `/swarm`

ติดตามงานหลายเอเจนต์ `/swarm` ของ Google Antigravity และอนุมัติคำสั่งเทอร์มินัลได้จาก **iPhone, iPad, Apple Watch และ Android** โดยไม่ต้องเปิด Remote Desktop (VNC/RDP) หรือ SSH/tmux บนมือถือ:

- **อนุมัติในแตะเดียวจากหน้าจอล็อก, Dynamic Island และ Apple Watch:** รับพุช APNs/FCM ทันทีแม้อยู่เบื้องหลัง ตรวจดูคำสั่งและ Diff แล้วกดอนุญาตหรือปฏิเสธได้ต่อเนื่องไม่หลุดการเชื่อมต่อ
- **หน้าจอผึ้ง `/swarm` แบบเนทีฟ (รองรับสองหน้าต่างบน iPad):** ดูสถานะตัวประสานงาน เวิร์กเกอร์คู่ขนานทั้งหมด และป้ายชื่อโมเดลจริง พร้อมแตะเข้าไปดูบทสนทนาของแต่ละเอเจนต์ได้ทันที
- **ทำงานต่อเนื่องไม่สะดุด:** Host Sleep Guard ป้องกันเครื่องโฮสต์เข้าสู่โหมดสลีประหว่างรันงาน และรีเลย์ `mgy-e2ee-v1` คงการเชื่อมต่อเมื่อสลับ Wi-Fi กับ 5G [คู่มือ `/swarm` และการอนุมัติ](https://multigravity.app/th-swarm-mobile.html) · [เทียบแอปทางการ vs Multigravity](https://multigravity.app/th-mobile-guide.html)

## ❓ คำถามที่พบบ่อย (FAQ)

**ปิดคอมพิวเตอร์ได้ไหม**

ต้องเปิดโฮสต์ออนไลน์เพื่อใช้พื้นที่ทำงานในเครื่อง Google Remote Agents ทำงานต่อบนคลาวด์ได้เมื่อปิดคอมพิวเตอร์ ส่วน Google Remote Control เชื่อมต่อโฮสต์ที่ออนไลน์ผ่าน WebRTC ที่เข้ารหัสทั้งแบบตรงและผ่านรีเลย์ [Remote Control](https://antigravity.google/docs/remote-control/)

**ต้องลงชื่อเข้าใช้ Google บนมือถือหรือไม่**

จับคู่กับเกตเวย์ของคุณได้เลย ฟังก์ชันสลับบัญชีที่เลือกใช้ได้อาจอ่านข้อมูลยืนยันตัวตน OAuth ในเครื่อง ติดต่อ Google เพื่อรีเฟรชและรีสตาร์ต Antigravity ผู้ให้บริการโมเดลที่เลือกอาจประมวลผลคำขอ

เมื่อเปิดการแจ้งเตือน รีเลย์จะประมวลผลเนื้อหาชั่วคราวก่อนที่ Apple หรือ Google จะส่ง การปกปิดแบบเข้มงวดปิดไว้โดยค่าเริ่มต้น ตั้ง `MGY_PUSH_REDACT=1` หรือปิดการแจ้งเตือน บริการ AI ภายนอกและเว็บฮุกรับข้อมูลตามที่ตั้งค่า [ความปลอดภัย](SECURITY.md) · [ความเป็นส่วนตัว](PRIVACY.md)

**ทำไมจึงอัปโหลดไฟล์ 100 MiB นอกบ้านไม่ได้**

เชื่อมต่อตรงได้ไฟล์ละ 200 MiB ตามค่าเริ่มต้นและปรับได้ เมื่อผ่านรีเลย์จะจำกัดที่ 64 MiB หรือค่าที่ตั้งไว้หากต่ำกว่า แอป ประเภทไฟล์ และบริการปลายทางอาจมีข้อจำกัดเพิ่ม

**ควรใช้รุ่นใด**

ใช้รุ่นเสถียรในชีวิตประจำวัน ตรวจไฟล์ทดสอบที่หน้า Beta สำหรับ iOS แนะนำ TestFlight รุ่นที่ใช้ได้ขึ้นอยู่กับกลุ่มทดสอบ [รุ่นเสถียร](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · ลงนามเองได้เฉพาะเมื่อมี `*-unsigned.ipa` ใน Assets ของหน้า Beta รุ่นที่ลงนามเองไม่รองรับการแจ้งเตือน APNs อย่างเป็นทางการและการอัปเดต Live Activity จากระยะไกล
- **Android** · รุ่น Google Play อัปเดตผ่านร้านค้า ใช้ตัวเลือกรูปภาพของระบบและการแจ้งเตือน FCM มาตรฐาน รุ่น Direct รองรับการอัปเดตและเลือกรูปในแอป รวมถึงบริการเบื้องหน้า dataSync ไฟล์ Beta APK เป็นรุ่น Direct แพ็กเกจแยกกัน การติดตั้งทับต้องเป็นช่องทางเดียวกัน ลายเซ็นตรงกันและรหัสรุ่นรองรับ Direct v1.2.6 และเก่ากว่าใช้ลายเซ็นต่างกัน ให้สำรองข้อมูลก่อนถอนการติดตั้งแล้วติดตั้งใหม่หนึ่งครั้ง
- **Beta** · การอุ่นโควตา 5 ชั่วโมงปิดไว้โดยค่าเริ่มต้น เมื่อเปิดจะส่งคำขอที่อาจใช้โควตา

## Google Antigravity Mobile และ Remote Control ทางการ vs Multigravity

เปรียบเทียบแอปเนทีฟ การเข้าถึงขึ้นอยู่กับเครือข่าย ภูมิภาคของร้านค้า และนโยบายองค์กรด้วย · 2026-12-26

| หัวข้อเปรียบเทียบ | Google Antigravity Mobile (ทางการ) | Multigravity (ฟรี · MIT เนทีฟ) |
| :--- | :--- | :--- |
| **แพลตฟอร์มและ OS** | iOS / iPadOS 26+ · Android 14+ (โทรศัพท์ จอพับ แท็บเล็ต ใช้ภาษาอุปกรณ์) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 ภาษา) |
| **การควบคุมระยะไกลและอนุมัติ** | อนุมัติ ตอบจากการแจ้งเตือน Android ดู diff ดูตัวอย่าง localhost ป้อนด้วยเสียงและ Swarm; Remote Agents บนคลาวด์ทำงานแม้ปิดคอม | อนุมัติแตะเดียวจากหน้าจอล็อกและ Dynamic Island (APNs / FCM), Apple Watch, diff, localhost และ `/swarm` Hive |
| **โควตาและเครื่องมือในเครื่อง** | [ภาพรวม Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | วิดเจ็ตโควตา 5 ชม./รายสัปดาห์ (อ่านบัญชีปัจจุบันในเครื่อง รีเฟรชบัญชีสำรองเมื่อขอ สลับอัตโนมัติปิดเป็นค่าเริ่มต้น), ตั้งเวลาส่ง, PTY, Git Commit / Push และ Live Voice |
| **การเชื่อมต่อและภูมิภาค** | Google Cloud / WebRTC เข้ารหัส; มีข้อจำกัดใน EEA สหราชอาณาจักรและสวิตเซอร์แลนด์; ยังไม่รองรับ Gemini Enterprise | เกตเวย์ในเครื่อง `mgy` ผ่าน LAN, Tailscale, IPv6 หรือรีเลย์ `mgy-e2ee-v1` / โฮสต์เอง; ใช้ได้ใน EEA สหราชอาณาจักร สวิตเซอร์แลนด์ และ Enterprise ([เปรียบเทียบฉบับเต็ม](https://multigravity.app/th-mobile-guide.html)) |

แอปเนทีฟของ Google มีข้อจำกัดใน EEA สหราชอาณาจักรและสวิตเซอร์แลนด์ ยังไม่รองรับ Gemini Enterprise บัญชี Gemini Team และ Workspace ที่คิดตามการใช้งานซึ่งเข้าเกณฑ์อาจต้องให้ผู้ดูแลอนุมัติ เว็บมีเงื่อนไขแยกต่างหาก [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ คำสั่ง CLI และการตั้งค่า

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[รุ่นเสถียร · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [ติดตั้งและแก้ปัญหา](docs/installation_and_testing_guide_th.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

หากติดตั้งแยก ใช้ `mgy update` เพื่อรับรุ่นเสถียรที่ใหม่กว่า หรือ `mgy update --beta` เพื่อรับรุ่นทดสอบ Beta ที่ใหม่กว่าจะไม่ลดรุ่นเอง รอรุ่นเสถียรถัดไปหรือสำรองและตรวจสอบความเข้ากันได้ก่อนย้อนรุ่นด้วยตนเอง หากใช้ Homebrew ให้ใช้ `brew upgrade mgy` หรือหากใช้ WinGet ให้ใช้ `winget upgrade GHSaiMo.Multigravity`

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
<summary>🏛️ ภาพรวมสถาปัตยกรรม</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

รีเลย์เริ่มต้นไม่ต้องตั้งค่า cloudflared ด้วยตนเอง ตัวติดตั้งอาจดาวน์โหลดไว้สำรอง

```bash
mgy service install  # ลงทะเบียนเซอร์วิสเบื้องหลังเปิดอัตโนมัติ (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # ตรวจสถานะเซอร์วิสและดูล็อก (รองรับ start / stop / restart / logs -f / uninstall)
mgy pair             # สร้าง QR Code จับคู่ชุดใหม่ (รองรับ -copy / -uri / -hub สำหรับรหัส Hub 6 หลัก)
mgy hub              # เปิด Multi-Host Hub (สแกนโฮสต์ mgy ใน LAN อัตโนมัติ รองรับ -headless)
mgy hub pair <name>  # จับคู่โฮสต์ mgy ที่พบใน LAN ด้วยรหัสยืนยัน 6 หลัก
mgy cockpit          # ตั้งค่าบริการรายงาน Cockpit และ Access Token
mgy cloudflare       # ตั้งค่า Cloudflare Tunnel (คำสั่งย่อ: mgy cf)
mgy list             # แสดงรายการอุปกรณ์ที่จับคู่ไว้ทั้งหมด
mgy help             # แสดงรายการคำสั่งและตัวเลือกการเปิดใช้งานทั้งหมด
```

- **พาธไฟล์ตั้งค่าเริ่มต้น**: `~/.multigravity/.env` (ย้ายข้อมูลจาก `~/.antigravity-mobile/` รุ่นเก่าให้อัตโนมัติ)
- **เอกสารเชิงลึก**: ดูเพิ่มเติมที่ [ศูนย์รวมเอกสาร](docs/README.md) — รวมถึง [คู่มือเชื่อมต่อและแก้ปัญหา Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [คู่มือโฮสต์ Relay เอง (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [คู่มือ IPv6 Direct](docs/ipv6_direct_guide_en.md), [คู่มือ Multi-Host Hub](docs/hub_guide_en.md), [คู่มือการติดตั้งและปฏิบัติการ](docs/installation_and_testing_guide_th.md), [คู่มือบิลด์ iOS](docs/ios_build_guide_en.md) และ [บันทึกการเชื่อมต่อ language_server RPC](docs/ls_rpc_integration_notes.md)

</details>

<details>
<summary>ถอนการติดตั้ง</summary>

> **ถอนการติดตั้ง** · ใช้ `mgy service uninstall` หากต้องการลบเฉพาะบริการเริ่มอัตโนมัติ ให้หยุดโปรเซสเบื้องหน้าแยกต่างหาก ตามค่าเริ่มต้นสคริปต์จะลบการตั้งค่าและข้อมูลจับคู่ และอาจหยุดอุโมงค์ cloudflared อื่น ดาวน์โหลดและตรวจสคริปต์ก่อน ตัวอย่างนี้เก็บทั้งการตั้งค่าและ cloudflared หากใช้ Homebrew ให้ใช้ `brew uninstall mgy` หรือหากใช้ WinGet ให้ใช้ `winget uninstall GHSaiMo.Multigravity`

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

## สร้างจากซอร์สและร่วมพัฒนา

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [ความปลอดภัย](SECURITY.md) · [ความเป็นส่วนตัว](PRIVACY.md)

ใช้ชุดเครื่องมือ Go รุ่นที่ตรงกันหรือเปิดการเลือกอัตโนมัติ `make test` ทดสอบ cmd และ internal ส่วน `go test ./...` รวม web ด้วย

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [ชุดสื่อ](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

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

### ✈️ กลุ่ม Telegram (ทั่วโลก)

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
