package proxy

import "bytes"

// Turkish localization layer for the Antigravity Desktop Workbench bundle (main.js).
// Mirrors the O(bundle size) single-pass architecture of l10n.go and l10n_ja.go so
// Turkish browser users receive idiomatic Turkish developer UI chrome while preserving
// pristine English fallback for any uncommon upstream strings (zero Chinese/Japanese leakage).

var l10nExactPatchesTr = []staticReplacement{
	{old: []byte(`one:"less than a second",other:"less than {{count}} seconds"`), new: []byte(`one:"1 saniyeden az",other:"{{count}} saniyeden az"`)},
	{old: []byte(`one:"1 second",other:"{{count}} seconds"`), new: []byte(`one:"1 saniye",other:"{{count}} saniye"`)},
	{old: []byte(`halfAMinute:"half a minute"`), new: []byte(`halfAMinute:"yarım dakika"`)},
	{old: []byte(`one:"less than a minute",other:"less than {{count}} minutes"`), new: []byte(`one:"1 dakikadan az",other:"{{count}} dakikadan az"`)},
	{old: []byte(`one:"1 minute",other:"{{count}} minutes"`), new: []byte(`one:"1 dakika",other:"{{count}} dakika"`)},
	{old: []byte(`one:"about 1 hour",other:"about {{count}} hours"`), new: []byte(`one:"yaklaşık 1 saat",other:"yaklaşık {{count}} saat"`)},
	{old: []byte(`one:"1 hour",other:"{{count}} hours"`), new: []byte(`one:"1 saat",other:"{{count}} saat"`)},
	{old: []byte(`one:"1 day",other:"{{count}} days"`), new: []byte(`one:"1 gün",other:"{{count}} gün"`)},
	{old: []byte(`one:"about 1 week",other:"about {{count}} weeks"`), new: []byte(`one:"yaklaşık 1 hafta",other:"yaklaşık {{count}} hafta"`)},
	{old: []byte(`one:"1 week",other:"{{count}} weeks"`), new: []byte(`one:"1 hafta",other:"{{count}} hafta"`)},
	{old: []byte(`one:"about 1 month",other:"about {{count}} months"`), new: []byte(`one:"yaklaşık 1 ay",other:"yaklaşık {{count}} ay"`)},
	{old: []byte(`one:"1 month",other:"{{count}} months"`), new: []byte(`one:"1 ay",other:"{{count}} ay"`)},
	{old: []byte(`one:"about 1 year",other:"about {{count}} years"`), new: []byte(`one:"yaklaşık 1 yıl",other:"yaklaşık {{count}} yıl"`)},
	{old: []byte(`one:"1 year",other:"{{count}} years"`), new: []byte(`one:"1 yıl",other:"{{count}} yıl"`)},
	{old: []byte(`one:"over 1 year",other:"over {{count}} years"`), new: []byte(`one:"1 yıldan fazla",other:"{{count}} yıldan fazla"`)},
	{old: []byte(`one:"almost 1 year",other:"almost {{count}} years"`), new: []byte(`one:"neredeyse 1 yıl",other:"neredeyse {{count}} yıl"`)},
	{old: []byte(`files:["file","files"],folders:["folder","folders"],edits:["file","files"],searches:["search","searches"],terminal:["command","commands"],tasks:["task","tasks"],web:["page","pages"],browser:["browser","browsers"],images:["image","images"],actions:["action","actions"],artifacts:["artifact","artifacts"]`),
		new: []byte(`files:["dosya","dosya"],folders:["klasör","klasör"],edits:["dosya","dosya"],searches:["arama","arama"],terminal:["komut","komut"],tasks:["görev","görev"],web:["sayfa","sayfa"],browser:["tarayıcı","tarayıcı"],images:["görsel","görsel"],actions:["işlem","işlem"],artifacts:["artifact","artifact"]`)},
	{old: []byte(`===1?"command":"commands"`), new: []byte(`===1?"komut":"komut"`)},
	{old: []byte(`{low:"Low",medium:"Medium",high:"High",max:"Max"}`), new: []byte(`{low:"Düşük",medium:"Orta",high:"Yüksek",max:"Maksimum"}`)},
	{old: []byte(`return"Narrow";case 3:return"Wide";default:return"Default"`), new: []byte(`return"Dar";case 3:return"Geniş";default:return"Varsayılan"`)},
	{old: []byte("`Resets in ${"), new: []byte("`Sıfırlanmaya kalan: ${")},
	{old: []byte(`a.length," projects"`), new: []byte(`a.length," proje"`)},
	{old: []byte("`System default (${"), new: []byte("`Sistem varsayılanı (${")},
}

const l10nSettingsNavTr = `{Account:"Hesap",General:"Genel",Appearance:"Görünüm",Skin:"Tema Stili",Editor:"Editör",Tab:"Tab Tamamlama",Notifications:"Bildirimler",Customizations:"Özelleştirmeler",App:"Uygulama",Shortcuts:"Kısayollar",Models:"Modeller",Developer:"Geliştirici",Browser:"Tarayıcı","Provide Feedback":"Geri Bildirim Gönder","Geri Bildirim Gönder":"Geri Bildirim Gönder"}`

var l10nPatchesTr = []l10nPatch{
	rx(`" ago"`, `"in "\+(\w+):(\w+)\+" ago"`, `${1}+" içinde":${2}+" önce"`),
	rx(`"Running":"running"`, `(\w+)=(\w+)\?(\w+)\?"Running":"running":(\w+)\?"Ran":"ran"`, `${1}=${2}?${3}?"Çalışıyor":"çalışıyor":${4}?"Çalıştırıldı":"çalıştırıldı"`),
	rx(`.label]`, `(\.map\(\w+=>\[\w+\.screen,\w+\.label\]\)(?:\);|,\["Provide Feedback"[^\]]*\]\]\);)function \w+\((\w+)\)\{return )(\w+)\.get\(\w+\)\?\?\w+\}`, `${1}`+l10nSettingsNavTr+`[${2}]??${3}.get(${2})??${2}}`),
	rx(`"file":"files"} changed`, `(\$\{\w+\}) \$\{\w+===1\?"file":"files"\} changed`, `${1} dosya değişti`),
	rx(`"Thinking for "`, `"Thinking for ",(Math\.max\(1,\w+\)),"s"`, `"Düşünülüyor: ",${1}," sn"`),

	tpl("Thought for {}s", "{1} sn düşünüldü"),
	tpl("Worked for {}", "{1} çalışıldı"),
	tpl("See {} more", "{1} tane daha göster"),
	tpl("See all ({})", "Tümünü gör ({1})"),
	tpl("Show finished ({})", "Tamamlananları göster ({1})"),
	tpl("Send all ({})", "Tümünü gönder ({1})"),
	tpl("Send now: {}", "Şimdi gönder: {1}"),
	tpl(`Searched for "{}"`, `"{1}" arandı`),
	tpl("Searched for files: {}", "Dosyalar arandı: {1}"),
	tpl(`Code search: "{}"`, `Kod araması: "{1}"`),
	tpl(`Internal search: "{}"`, `Dahili arama: "{1}"`),
	tpl("Listed directory {}", "Dizin listelendi: {1}"),
	tpl(`Browser task: "{}"`, `Tarayıcı görevi: "{1}"`),
	tpl("Opened browser: {}", "Tarayıcı açıldı: {1}"),
	tpl(`Searched web: "{}"`, `Web araması: "{1}"`),
	tpl("Invoked subagent: {}", "Subagent çağrıldı: {1}"),
	tpl(`Generated image: "{}"`, `Görsel oluşturuldu: "{1}"`),
	tpl("Used tool: {}", "Araç kullanıldı: {1}"),
	tpl("Exit code {}", "Çıkış kodu {1}"),
	tpl("Working directory: {}", "Çalışma dizini: {1}"),
	tpl("Waiting for command completion (up to {} seconds)", "Komutun tamamlanması bekleniyor (en fazla {1} sn)"),
	tpl("Question {} of {}", "Soru {1} / {2}"),
	tpl("Forked from {}", "{1} üzerinden fork'landı"),
	tpl("View Diff for {}", "{1} için Diff'i Görüntüle"),
	tpl("Open conversation {}", "{1} sohbetini aç"),
	tpl("Mark all {} conversations as read", "Tüm {1} sohbeti okundu olarak işaretle"),
	tpl("Load {} earlier steps", "Önceki {1} adımı yükle"),
	tpl("Load {} later steps", "Sonraki {1} adımı yükle"),
	tpl("Model unavailable, retrying in {}s{}", "Model kullanılamıyor, {1} sn içinde yeniden deneniyor{2}"),
	tpl("Model unavailable, retrying{}", "Model kullanılamıyor, yeniden deneniyor{1}"),
	tpl("Deleted workspace {}", "{1} çalışma alanı silindi"),
	tpl("Delete workspace {}", "{1} çalışma alanını sil"),
	tpl("Pushed to {}.", "{1} dalına pushlandı."),
	tpl("Committed to {}.", "{1} dalına commit edildi."),
	tpl("Push {} commit{} to {}", "{1} commit'i {3} dalına pushla"),
	tpl("Pushed {} commit{} to {}.", "{1} commit {3} dalına pushlandı."),
	tpl("Artifacts ({} Files for Conversation)", "Artifact'lar (Sohbet için {1} Dosya)"),
	tpl("Process exited with code {}.", "İşlem {1} çıkış koduyla sonlandı."),
	tpl("Exited with code {}.", "{1} çıkış koduyla sonlandı."),
	tpl("Executing task: {}", "Görev yürütülüyor: {1}"),
	tpl(`Creating workspace "{}"...`, `"{1}" çalışma alanı oluşturuluyor...`),
	tpl("Cost summary: {}", "Maliyet özeti: {1}"),
}

var l10nAnywhereTr = map[string]string{
	"(no file changes detected)":              "(dosya değişikliği algılanmadı)",
	", / for actions":                         ", işlemler için /",
	"Accept Step":                             "Adımı Onayla",
	"Action required":                         "İşlem gerekiyor",
	"Add Context":                             "Bağlam Ekle",
	"Add Folder":                              "Klasör Ekle",
	"Add MCP":                                 "MCP Ekle",
	"Add MCP Servers":                         "MCP Sunucuları Ekle",
	"Add Model":                               "Model Ekle",
	"Add Terminal":                            "Terminal Ekle",
	"Add Workspace":                           "Çalışma Alanı Ekle",
	"Add context":                             "Bağlam ekle",
	"Add to Chat":                             "Sohbete Ekle",
	"Add to Chat/Quote":                       "Sohbete Ekle / Alıntıla",
	"Added (Staged)":                          "Eklendi (Staged)",
	"Advanced Settings":                       "Gelişmiş Ayarlar",
	"Agent Behavior":                          "Ajan Davranışı",
	"Agent Settings":                          "Ajan Ayarları",
	"All Workspaces":                          "Tüm Çalışma Alanları",
	"Allow List Terminal Commands":            "İzin Verilen Terminal Komutları",
	"Allow Once":                              "Bir Kez İzin Ver",
	"Allow once":                              "Bir kez izin ver",
	"Always Allow":                            "Her Zaman İzin Ver",
	"Always Ask":                              "Her Zaman Sor",
	"Always Proceed":                          "Her Zaman Devam Et",
	"Always run":                              "Her zaman çalıştır",
	"Application Settings":                    "Uygulama Ayarları",
	"Approve Command":                         "Komutu Onayla",
	"Approve File Edit":                       "Dosya Düzenlemesini Onayla",
	"Archive / Restore":                       "Arşivle / Geri Yükle",
	"Archive This Conversation":               "Bu Sohbeti Arşivle",
	"Archive Workspace":                       "Çalışma Alanını Arşivle",
	"Archive conversation":                    "Sohbeti arşivle",
	"Archive project":                         "Projeyi arşivle",
	"Archive this conversation":               "Bu sohbeti arşivle",
	"Archive workspace":                       "Çalışma alanını arşivle",
	"Archived Only":                           "Yalnızca Arşivlenenler",
	"Artifact Viewer":                         "Artifact Görüntüleyici",
	"Automation":                              "Otomasyon",
	"Automations":                             "Otomasyonlar",
	"Ask anything, @ to mention":              "Her şeyi sor, bahsetmek için @",
	"Ask anything, @ to mention, / for actions": "Her şeyi sor, bahsetmek için @, işlemler için /",
	"Ask every time":                          "Her seferinde sor",
	"Ask first":                               "Önce sor",
	"Auto (detected)":                         "Otomatik (algılandı)",
	"Auto-Expand Changes Overview":            "Değişiklik Özetini Otomatik Genişlet",
	"Auto-Open Edited Files":                  "Düzenlenen Dosyaları Otomatik Aç",
	"Automatic Check for Updates":             "Güncellemeleri Otomatik Denetle",
	"Autonomous Mode":                         "Otonom Mod",
	"Autonomous mode":                         "Otonom mod",
	"Available AI Credits":                    "Kullanılabilir AI Kredisi",
	"Background Task Output":                  "Arka Plan Görev Çıktısı",
	"Background Tasks":                        "Arka Plan Görevleri",
	"Branch Changes":                          "Branch Değişiklikleri",
	"Browser Settings":                        "Tarayıcı Ayarları",
	"Browser Task":                            "Tarayıcı Görevi",
	"Cancel All Tasks":                        "Tüm Görevleri İptal Et",
	"Cancel Task":                             "Görevi İptal Et",
	"Cancel recording":                        "Kaydı iptal et",
	"Cancel step":                             "Adımı iptal et",
	"Chat Settings":                           "Sohbet Ayarları",
	"Check for Updates":                       "Güncellemeleri Denetle",
	"Claude and GPT Models":                   "Claude ve GPT Modelleri",
	"Claude and GPT models":                   "Claude ve GPT modelleri",
	"Clear Search":                            "Aramayı Temizle",
	"Clear filter":                            "Filtreyi temizle",
	"Clear search":                            "Aramayı temizle",
	"Close Settings":                          "Ayarları Kapat",
	"Close Tab":                               "Sekmeyi Kapat",
	"Close Terminal Tab":                      "Terminal Sekmesini Kapat",
	"Close panel":                             "Paneli kapat",
	"Close sidebar":                           "Kenar çubuğunu kapat",
	"Code Search":                             "Kod Araması",
	"Collapse All":                            "Tümünü Daralt",
	"Collapse All Diffs":                      "Tüm Diff'leri Daralt",
	"Collapse All Folders":                    "Tüm Klasörleri Daralt",
	"Collapse sidebar":                        "Kenar çubuğunu daralt",
	"Command Palette":                         "Komut Paleti",
	"Commit and Push":                         "Commit Et ve Pushla",
	"Commit succeeded":                        "Commit başarılı",
	"Continue Response":                       "Yanıtı Sürdür",
	"Conversation Archived":                   "Sohbet Arşivlendi",
	"Conversation History":                    "Sohbet Geçmişi",
	"Conversation ID":                         "Sohbet Kimliği",
	"Conversation Name":                       "Sohbet Adı",
	"Conversation Width":                      "Sohbet Genişliği",
	"Copy Command":                            "Komutu Kopyala",
	"Copy Content":                            "İçeriği Kopyala",
	"Copy Conversation ID":                    "Sohbet Kimliğini Kopyala",
	"Copy File Name":                          "Dosya Adını Kopyala",
	"Copy File Path":                          "Dosya Yolunu Kopyala",
	"Copy Image":                              "Görseli Kopyala",
	"Copy Link":                               "Bağlantıyı Kopyala",
	"Copy Path":                               "Yolu Kopyala",
	"Copy code":                               "Kodu kopyala",
	"Copy conversation markdown":              "Sohbeti Markdown olarak kopyala",
	"Copy output":                             "Çıktıyı kopyala",
	"Copy thinking":                           "Düşünme sürecini kopyala",
	"Create Folder":                           "Klasör Oluştur",
	"Create New Project":                      "Yeni Proje Oluştur",
	"Create Project":                          "Proje Oluştur",
	"Create a Project":                        "Proje Oluştur",
	"Creating terminal...":                    "Terminal oluşturuluyor...",
	"Current Workspace":                       "Mevcut Çalışma Alanı",
	"Current workspace":                       "Mevcut çalışma alanı",
	"Customizations & Skills":                 "Özelleştirmeler ve Skill'ler",
	"Daily Limit Remaining":                   "Kalan Günlük Limit",
	"Danger Zone":                             "Tehlikeli Bölge",
	"Danger zone":                             "Tehlikeli bölge",
	"Dark Theme":                              "Koyu Tema",
	"Delete Conversation":                     "Sohbeti Sil",
	"Delete MCP Server":                       "MCP Sunucusunu Sil",
	"Delete Permanently":                      "Kalıcı Olarak Sil",
	"Delete Project":                          "Projeyi Sil",
	"Delete Skill":                            "Skill'i Sil",
	"Delete Task":                             "Görevi Sil",
	"Delete Terminal":                         "Terminali Sil",
	"Delete Workspace":                        "Çalışma Alanını Sil",
	"Delete conversation":                     "Sohbeti sil",
	"Delete project":                          "Projeyi sil",
	"Delete workspace":                        "Çalışma alanını sil",
	"Deny List Terminal Commands":             "Engellenen Terminal Komutları",
	"Discard Changes":                         "Değişiklikleri Geri Al",
	"Discard unstaged changes":                "Staged olmayan değişiklikleri geri al",
	"Display Options":                         "Görünüm Seçenekleri",
	"Expand All":                              "Tümünü Genişlet",
	"Expand sidebar":                          "Kenar çubuğunu genişlet",
	"Five Hour Limit Remaining":               "Kalan 5 Saatlik Limit",
	"Gemini Models":                           "Gemini Modelleri",
	"General Settings":                        "Genel Ayarlar",
	"Keyboard Shortcuts":                      "Klavye Kısayolları",
	"Light Theme":                             "Açık Tema",
	"Local Computer":                          "Bu Bilgisayar",
	"Local Machine":                           "Bu Bilgisayar",
	"Main Agent":                              "Ana Ajan",
	"Mark as Read":                            "Okundu Olarak İşaretle",
	"Mark as Unread":                          "Okunmadı Olarak İşaretle",
	"More options":                            "Diğer seçenekler",
	"More Options":                            "Diğer Seçenekler",
	"New Conversation":                        "Yeni Sohbet",
	"New conversation":                        "Yeni sohbet",
	"New Conversation in Project":             "Projede Yeni Sohbet",
	"New conversation in project":             "Projede yeni sohbet",
	"New Conversation in Workspace":           "Çalışma Alanında Yeni Sohbet",
	"New Workspace":                           "Yeni Çalışma Alanı",
	"Loading customizations...":               "Özelleştirmeler yükleniyor...",
	"Refresh customizations":                  "Özelleştirmeleri yenile",
	"Search automations...":                   "Otomasyonlarda ara...",
	"Search customizations...":                "Özelleştirmelerde ara...",
	"Start Automation":                        "Otomasyonu Başlat",
	"This Computer":                           "Bu Bilgisayar",
	"This computer":                           "Bu bilgisayar",
	"No Model Selected":                       "Model Seçilmedi",
	"No Models Available":                     "Kullanılabilir Model Yok",
	"No Project":                              "Proje Yok",
	"No conversations yet":                    "Henüz sohbet yok",
	"Open in Editor":                          "Editörde Aç",
	"Open Terminal":                           "Terminali Aç",
	"Pin Conversation":                        "Sohbeti Sabitle",
	"Pin conversation":                        "Sohbeti sabitle",
	"Pin this conversation":                   "Bu sohbeti sabitle",
	"Project options":                         "Proje seçenekleri",
	"Project Settings":                        "Proje Ayarları",
	"Provide Feedback":                        "Geri Bildirim Gönder",
	"Recent Conversations":                    "Son Sohbetler",
	"Rename Conversation":                     "Sohbeti Yeniden Adlandır",
	"Rename conversation":                     "Sohbeti yeniden adlandır",
	"Search conversations":                    "Sohbetlerde ara",
	"Search Conversations":                    "Sohbetlerde Ara",
	"Search...":                               "Ara...",
	"Select Model":                            "Model Seç",
	"Select Project":                          "Proje Seç",
	"Select Workspace":                        "Çalışma Alanı Seç",
	"Send Message":                            "Mesaj Gönder",
	"Stop All Subagents":                      "Tüm Subagent'ları Durdur",
	"Stop Subagent":                           "Subagent'ı Durdur",
	"Stop Task":                               "Görevi Durdur",
	"Stop execution":                          "Yürütmeyi durdur",
	"Strict Mode":                             "Katı Mod",
	"System Prompt":                           "Sistem İstemi",
	"Terminal Commands":                       "Terminal Komutları",
	"Terms of Service":                        "Hizmet Şartları",
	"Thinking Process":                        "Düşünme Süreci",
	"Thinking...":                             "Düşünüyor...",
	"Toggle Sidebar":                          "Kenar Çubuğunu Aç/Kapat",
	"Toggle Terminal":                         "Terminali Aç/Kapat",
	"Tool Permissions":                        "Araç İzinleri",
	"Turbo Mode":                              "Turbo Modu",
	"Turbo mode":                              "Turbo modu",
	"Undo To Here":                            "Buraya Kadar Geri Al",
	"Unpin This Conversation":                 "Sabitlemeyi Kaldır",
	"Unpin this conversation":                 "Sabitlemeyi kaldır",
	"Untitled Conversation":                   "Adsız Sohbet",
	"Update Available":                        "Güncelleme Mevcut",
	"View Usage":                              "Kullanımı Görüntüle",
	"Weekly Limit Remaining":                  "Kalan Haftalık Limit",
	"Workspace Actions":                       "Çalışma Alanı İşlemleri",
	"Workspace Settings":                      "Çalışma Alanı Ayarları",
	"Write a comment...":                      "Yorum yaz...",
	"You have hit your 5-hour limit.":         "5 saatlik limitinize ulaştınız.",
	"You have hit your weekly limit.":         "Haftalık limitinize ulaştınız.",
	"Your Plan":                               "Planınız",
	"Your Plan:":                              "Planınız:",
	"Your quota for this model is running low.": "Bu model için kotanız azalıyor.",
	"Zoom In":                                 "Yakınlaştır",
	"Zoom Out":                                "Uzaklaştır",
}

var l10nUIPropTr = map[string]string{
	"About":          "Hakkında",
	"Account":        "Hesap",
	"Actions":        "İşlemler",
	"Activity":       "Etkinlik",
	"Agents":         "Ajanlar",
	"All":            "Tümü",
	"Allow":          "İzin Ver",
	"Amend":          "Düzelt (Amend)",
	"Antigravity":    "Multigravity",
	"App":            "Uygulama",
	"Appearance":     "Görünüm",
	"Application":    "Uygulama",
	"Approval":       "Onay",
	"Approve":        "Onayla",
	"Archive":        "Arşivle",
	"Artifacts":      "Artifact'lar",
	"Automations":    "Otomasyonlar",
	"Back":           "Geri",
	"Background":     "Arka Plan",
	"Block":          "Engelle",
	"Browser":        "Tarayıcı",
	"Cancel":         "İptal",
	"Changes":        "Değişiklikler",
	"Clear":          "Temizle",
	"Close":          "Kapat",
	"Cloud":          "Bulut",
	"Commands":       "Komutlar",
	"Commit":         "Commit",
	"Completed":      "Tamamlandı",
	"Confirm":        "Onayla",
	"Conversations":  "Sohbetler",
	"Copied":         "Kopyalandı",
	"Copied!":        "Kopyalandı!",
	"Copy":           "Kopyala",
	"Custom":         "Özel",
	"Customizations": "Özelleştirmeler",
	"Customize":      "Özelleştir",
	"Daily":          "Günlük",
	"Dark":           "Koyu",
	"Default":        "Varsayılan",
	"Delete":         "Sil",
	"Deny":           "Reddet",
	"Description":    "Açıklama",
	"Developer":      "Geliştirici",
	"Disabled":       "Devre Dışı",
	"Discard":        "Geri Al",
	"Display":        "Görünüm",
	"Documents":      "Belgeler",
	"Done":           "Tamamlandı",
	"Edit":           "Düzenle",
	"Editor":         "Editör",
	"Enabled":        "Etkin",
	"Execution":      "Yürütme",
	"Failed":         "Başarısız",
	"Fast":           "Hızlı",
	"Feedback":       "Geri Bildirim",
	"Files":          "Dosyalar",
	"Filter":         "Filtrele",
	"Folders":        "Klasörler",
	"Fork":           "Fork",
	"General":        "Genel",
	"Generating...":  "Oluşturuluyor...",
	"Global":         "Genel",
	"High":           "Yüksek",
	"Hourly":         "Saatlik",
	"Installed":      "Yüklü",
	"Interrupted":    "Kesintiye Uğradı",
	"Knowledge":      "Bilgi Bankası",
	"Light":          "Açık",
	"Local":          "Yerel",
	"Low":            "Düşük",
	"Marketplace":    "Marketplace",
	"Media":          "Medya",
	"Medium":         "Orta",
	"Model":          "Model",
	"Models":         "Modeller",
	"Monthly":        "Aylık",
	"Narrow":         "Dar",
	"None":           "Yok",
	"Normal":         "Normal",
	"Notifications":  "Bildirimler",
	"OK":             "Tamam",
	"Open":           "Aç",
	"Overview":       "Genel Bakış",
	"Pin":            "Sabitle",
	"Plan":           "Plan",
	"Plugins":        "Eklentiler",
	"Proceed":        "Devam Et",
	"Project":        "Proje",
	"Projects":       "Projeler",
	"Push":           "Push",
	"Queue":          "Kuyruk",
	"Refresh":        "Yenile",
	"Refreshing":     "Yenileniyor",
	"Refreshing...":  "Yenileniyor...",
	"Reject":         "Reddet",
	"Reload":         "Yeniden Yükle",
	"Remaining":      "Kalan",
	"Rename":         "Yeniden Adlandır",
	"Restore":        "Geri Yükle",
	"Retry":          "Yeniden Dene",
	"Review":         "İncele",
	"Rules":          "Kurallar",
	"Running":        "Çalışıyor",
	"Save":           "Kaydet",
	"Search":         "Ara",
	"Settings":       "Ayarlar",
	"Share":          "Paylaş",
	"Shortcuts":      "Kısayollar",
	"Simplified":     "Basitleştirilmiş",
	"Skills":         "Skill'ler",
	"Slow":           "Yavaş",
	"Split":          "Böl",
	"Starting":       "Başlatılıyor",
	"Status":         "Durum",
	"Steps":          "Adımlar",
	"Stopped":        "Durduruldu",
	"Subagents":      "Subagent'lar",
	"Submit":         "Gönder",
	"Submitting...":  "Gönderiliyor...",
	"System":         "Sistem",
	"Tab":            "Tab Tamamlama",
	"Telemetry":      "Telemetri",
	"Terminal":       "Terminal",
	"Terminals":      "Terminaller",
	"Theme":          "Tema",
	"Thinking":       "Düşünüyor",
	"Thinking...":    "Düşünüyor...",
	"Turbo":          "Turbo",
	"Unarchive":      "Arşivden Çıkar",
	"Uncommitted":    "Commit Edilmemiş",
	"Undo":           "Geri Al",
	"Unpin":          "Sabitlemeyi Kaldır",
	"Upgrade":        "Yükselt",
	"Uploads":        "Yüklemeler",
	"View":           "Görünüm",
	"Weekly":         "Haftalık",
	"Wide":           "Geniş",
	"Working":        "Çalışıyor",
	"Working..":      "Çalışıyor...",
	"Working...":     "Çalışıyor...",
	"Workspace":      "Çalışma Alanı",
	"Worktree":       "Worktree",
}

var l10nHeaderPropTr = map[string]string{
	"Conversations": "Sohbetler",
	"Workspaces":    "Çalışma Alanları",
}

func applyL10nPatchesTr(data []byte) []byte {
	for _, p := range l10nExactPatchesTr {
		if bytes.Contains(data, p.old) {
			data = bytes.ReplaceAll(data, p.old, p.new)
		}
	}
	for _, p := range l10nPatchesTr {
		data = p.apply(data)
	}
	return data
}

func translateLiteralTr(data []byte, start, end int) (string, bool) {
	content := data[start+1 : end]
	if len(content) < 2 {
		return "", false
	}
	trAny, inAny := l10nAnywhereTr[string(content)]
	trProp, inProp := l10nUIPropTr[string(content)]
	trHdr, inHdr := l10nHeaderPropTr[string(content)]
	if !inAny && !inProp && !inHdr {
		return "", false
	}
	ctx := literalContext(data, start, end)
	if ctx.call {
		return "", false
	}
	if inAny {
		return trAny, true
	}
	if ctx.compare {
		return "", false
	}
	if inProp && (uiPropKeys[ctx.key] || ctx.child || ctx.tern) {
		return trProp, true
	}
	if inHdr && ctx.key == "header" {
		return trHdr, true
	}
	return "", false
}

func translateStringLiteralsTr(data []byte) []byte {
	var out []byte
	last := 0
	i := 0
	for i < len(data) {
		q := bytes.IndexByte(data[i:], '"')
		if q < 0 {
			break
		}
		start := i + q
		end := -1
		limit := start + l10nMaxLiteral
		if limit > len(data) {
			limit = len(data)
		}
		for j := start + 1; j < limit; j++ {
			c := data[j]
			if c == '\\' {
				j++
				continue
			}
			if c == '\n' {
				break
			}
			if c == '"' {
				end = j
				break
			}
		}
		if end > 0 {
			if tr, ok := translateLiteralTr(data, start, end); ok {
				if out == nil {
					out = make([]byte, 0, len(data)+len(data)/32)
				}
				out = append(out, data[last:start+1]...)
				out = append(out, tr...)
				last = end
				i = end + 1
				continue
			}
		}
		i = start + 1
	}
	if out == nil {
		return data
	}
	return append(out, data[last:]...)
}
