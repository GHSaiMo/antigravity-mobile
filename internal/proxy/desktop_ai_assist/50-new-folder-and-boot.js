  // ---- New Project: Create New Folder Enhancement (backed by /gateway/fs/dirs & /gateway/fs/mkdir) ----

  const NF = IS_EN ? {
    btn: "New Folder",
    pickerBtn: "+ New folder here",
    parentLabel: "Parent folder",
    nameLabel: "New folder name",
    namePh: "e.g. my-new-project",
    createAndAdd: "Create & Add",
    createAndSelect: "Create & Select",
    creating: "Creating...",
    cancel: "Cancel",
    emptyErr: "Please enter a folder name.",
    failed: "Failed to create folder."
  } : IS_TR ? {
    btn: "Yeni Klasör",
    pickerBtn: "+ Burada yeni klasör oluştur",
    parentLabel: "Üst klasör",
    nameLabel: "Yeni klasör adı",
    namePh: "örn. my-new-project",
    createAndAdd: "Oluştur ve Ekle",
    createAndSelect: "Oluştur ve Seç",
    creating: "Oluşturuluyor...",
    cancel: "İptal",
    emptyErr: "Lütfen bir klasör adı girin.",
    failed: "Klasör oluşturulamadı."
  } : IS_VI ? {
    btn: "Thư mục mới",
    pickerBtn: "+ Thư mục mới tại đây",
    parentLabel: "Thư mục cha",
    nameLabel: "Tên thư mục mới",
    namePh: "vd: my-new-project",
    createAndAdd: "Tạo & Thêm",
    createAndSelect: "Tạo & Chọn",
    creating: "Đang tạo...",
    cancel: "Hủy",
    emptyErr: "Vui lòng nhập tên thư mục.",
    failed: "Không thể tạo thư mục."
  } : IS_KO ? {
    btn: "새 폴더",
    pickerBtn: "+ 여기에 새 폴더 만들기",
    parentLabel: "상위 폴더",
    nameLabel: "새 폴더 이름",
    namePh: "예: my-new-project",
    createAndAdd: "생성 및 추가",
    createAndSelect: "생성 및 선택",
    creating: "생성 중...",
    cancel: "취소",
    emptyErr: "폴더 이름을 입력하세요.",
    failed: "폴더 생성에 실패했습니다."
  } : IS_PT_BR ? {
    btn: "Nova pasta",
    pickerBtn: "+ Nova pasta aqui",
    parentLabel: "Pasta pai",
    nameLabel: "Nome da nova pasta",
    namePh: "ex.: my-new-project",
    createAndAdd: "Criar e adicionar",
    createAndSelect: "Criar e selecionar",
    creating: "Criando...",
    cancel: "Cancelar",
    emptyErr: "Digite um nome para a pasta.",
    failed: "Falha ao criar a pasta."
  } : IS_RU ? {
    btn: "Новая папка",
    pickerBtn: "+ Новая папка здесь",
    parentLabel: "Родительская папка",
    nameLabel: "Название новой папки",
    namePh: "напр., my-new-project",
    createAndAdd: "Создать и добавить",
    createAndSelect: "Создать и выбрать",
    creating: "Создание...",
    cancel: "Отмена",
    emptyErr: "Введите название папки.",
    failed: "Не удалось создать папку."
  } : IS_ES ? {
    btn: "Nueva carpeta",
    pickerBtn: "+ Nueva carpeta aquí",
    parentLabel: "Carpeta superior",
    nameLabel: "Nombre de la nueva carpeta",
    namePh: "p. ej., my-new-project",
    createAndAdd: "Crear y agregar",
    createAndSelect: "Crear y seleccionar",
    creating: "Creando...",
    cancel: "Cancelar",
    emptyErr: "Ingresa un nombre para la carpeta.",
    failed: "No se pudo crear la carpeta."
  } : IS_DE ? {
    btn: "Neuer Ordner",
    pickerBtn: "+ Neuer Ordner hier",
    parentLabel: "Übergeordneter Ordner",
    nameLabel: "Name des neuen Ordners",
    namePh: "z. B. my-new-project",
    createAndAdd: "Erstellen & hinzufügen",
    createAndSelect: "Erstellen & auswählen",
    creating: "Wird erstellt...",
    cancel: "Abbrechen",
    emptyErr: "Bitte gib einen Ordnernamen ein.",
    failed: "Ordner konnte nicht erstellt werden."
  } : IS_FR ? {
    btn: "Nouveau dossier",
    pickerBtn: "+ Nouveau dossier ici",
    parentLabel: "Dossier parent",
    nameLabel: "Nom du nouveau dossier",
    namePh: "ex. mon-nouveau-projet",
    createAndAdd: "Créer et ajouter",
    createAndSelect: "Créer et sélectionner",
    creating: "Création...",
    cancel: "Annuler",
    emptyErr: "Veuillez saisir un nom de dossier.",
    failed: "Échec de la création du dossier."
  } : IS_ID ? {
    btn: "Folder Baru",
    pickerBtn: "+ Folder baru di sini",
    parentLabel: "Folder induk",
    nameLabel: "Nama folder baru",
    namePh: "mis. my-new-project",
    createAndAdd: "Buat & Tambahkan",
    createAndSelect: "Buat & Pilih",
    creating: "Membuat...",
    cancel: "Batal",
    emptyErr: "Masukkan nama folder.",
    failed: "Gagal membuat folder."
  } : IS_TH ? {
    btn: "โฟลเดอร์ใหม่",
    pickerBtn: "+ สร้างโฟลเดอร์ใหม่ที่นี่",
    parentLabel: "โฟลเดอร์หลัก",
    nameLabel: "ชื่อโฟลเดอร์ใหม่",
    namePh: "เช่น my-new-project",
    createAndAdd: "สร้างและเพิ่ม",
    createAndSelect: "สร้างและเลือก",
    creating: "กำลังสร้าง...",
    cancel: "ยกเลิก",
    emptyErr: "กรุณากรอกชื่อโฟลเดอร์",
    failed: "สร้างโฟลเดอร์ไม่สำเร็จ"
  } : IS_IT ? {
    btn: "Nuova cartella",
    pickerBtn: "+ Nuova cartella qui",
    parentLabel: "Cartella superiore",
    nameLabel: "Nome nuova cartella",
    namePh: "es. my-new-project",
    createAndAdd: "Crea e aggiungi",
    createAndSelect: "Crea e seleziona",
    creating: "Creazione...",
    cancel: "Annulla",
    emptyErr: "Inserisci un nome per la cartella.",
    failed: "Impossibile creare la cartella."
  } : IS_PL ? {
    btn: "Nowy folder",
    pickerBtn: "+ Nowy folder tutaj",
    parentLabel: "Folder nadrzędny",
    nameLabel: "Nazwa nowego folderu",
    namePh: "np. my-new-project",
    createAndAdd: "Utwórz i dodaj",
    createAndSelect: "Utwórz i wybierz",
    creating: "Tworzenie...",
    cancel: "Anuluj",
    emptyErr: "Wpisz nazwę folderu.",
    failed: "Nie udało się utworzyć folderu."
  } : IS_AR ? {
    btn: "مجلد جديد",
    pickerBtn: "+ مجلد جديد هنا",
    parentLabel: "المجلد الأب",
    nameLabel: "اسم المجلد الجديد",
    namePh: "مثل my-new-project",
    createAndAdd: "إنشاء وإضافة",
    createAndSelect: "إنشاء واختيار",
    creating: "جارٍ الإنشاء...",
    cancel: "إلغاء",
    emptyErr: "يرجى إدخال اسم المجلد.",
    failed: "فشل إنشاء المجلد."
  } : IS_UK ? {
    btn: "Нова тека",
    pickerBtn: "+ Нова тека тут",
    parentLabel: "Батьківська тека",
    nameLabel: "Назва нової теки",
    namePh: "напр., my-new-project",
    createAndAdd: "Створити й додати",
    createAndSelect: "Створити й обрати",
    creating: "Створення...",
    cancel: "Скасувати",
    emptyErr: "Введіть назву теки.",
    failed: "Не вдалося створити теку."
  } : IS_HE ? {
    btn: "תיקייה חדשה",
    pickerBtn: "+ תיקייה חדשה כאן",
    parentLabel: "תיקיית אב",
    nameLabel: "שם התיקייה החדשה",
    namePh: "לדוגמה: my-new-project",
    createAndAdd: "צור והוסף",
    createAndSelect: "צור ובחר",
    creating: "יוצר...",
    cancel: "ביטול",
    emptyErr: "יש להזין שם תיקייה.",
    failed: "יצירת התיקייה נכשלה."
  } : IS_MS ? {
    btn: "Folder Baharu",
    pickerBtn: "+ Folder baharu di sini",
    parentLabel: "Folder induk",
    nameLabel: "Nama folder baharu",
    namePh: "cth. my-new-project",
    createAndAdd: "Cipta & Tambah",
    createAndSelect: "Cipta & Pilih",
    creating: "Mencipta...",
    cancel: "Batal",
    emptyErr: "Sila masukkan nama folder.",
    failed: "Gagal mencipta folder."
  } : IS_JA ? {
    btn: "新規フォルダ",
    pickerBtn: "+ この場所に新規フォルダを作成",
    parentLabel: "親ディレクトリ",
    nameLabel: "フォルダ名",
    namePh: "例: my-new-project",
    createAndAdd: "作成して追加",
    createAndSelect: "作成して選択",
    creating: "作成中...",
    cancel: "キャンセル",
    emptyErr: "フォルダ名を入力してください。",
    failed: "フォルダの作成に失敗しました。"
  } : IS_ZH_HANT ? {
    btn: "新建資料夾",
    pickerBtn: "+ 在目前目錄新建資料夾",
    parentLabel: "上級目錄",
    nameLabel: "新資料夾名稱",
    namePh: "例如：my-new-project",
    createAndAdd: "建立並新增",
    createAndSelect: "建立並選擇",
    creating: "建立中...",
    cancel: "取消",
    emptyErr: "請輸入資料夾名稱。",
    failed: "建立資料夾失敗。"
  } : {
    btn: "新建文件夹",
    pickerBtn: "+ 在当前目录新建文件夹",
    parentLabel: "上级目录",
    nameLabel: "新文件夹名称",
    namePh: "例如：my-new-project",
    createAndAdd: "创建并添加",
    createAndSelect: "创建并选择",
    creating: "创建中...",
    cancel: "取消",
    emptyErr: "请输入文件夹名称。",
    failed: "创建文件夹失败。"
  };

  let cachedFsDirs = null;
  let autoSelectingFolder = false;

  async function fetchRecommendedDirs() {
    if (cachedFsDirs && Date.now() - cachedFsDirs.ts < 30000) return cachedFsDirs.data;
    const res = await fetch("/gateway/fs/dirs", { credentials: "same-origin" });
    if (!res.ok) throw new Error("HTTP " + res.status);
    const data = await res.json();
    cachedFsDirs = { ts: Date.now(), data: data };
    return data;
  }

  async function createLocalFolder(parentPath, name) {
    const res = await fetch("/gateway/fs/mkdir", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ parentPath: parentPath, name: name })
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok || data.error) {
      throw new Error(data.error || ("HTTP " + res.status));
    }
    return data.path || (parentPath.replace(/\/+$/, "") + "/" + name);
  }

  function setNativeInputValue(inputEl, val) {
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set;
    setter.call(inputEl, val);
    inputEl.dispatchEvent(new Event("input", { bubbles: true }));
    inputEl.dispatchEvent(new Event("change", { bubbles: true }));
  }

  function findFolderPickerOverlay() {
    const overlays = document.querySelectorAll('div[class*="z-[5100]"]');
    for (let i = overlays.length - 1; i >= 0; i--) {
      const el = overlays[i];
      const inp = el.querySelector("input");
      if (inp && !inp.closest('[data-mgy-ai-ui="1"]')) {
        return { overlay: el, input: inp };
      }
    }
    return null;
  }

  const PICKER_CONFIRM_LABELS = new Set([
    "OK", "ОК", "确定", "確定", "決定", "موافق", "Aceptar", "אישור", "확인", "ตกลง", "Tamam",
    "Confirm", "确认", "確認", "تأكيد", "Confirmar", "Bestätigen", "Confirmer", "Konfirmasi",
    "Conferma", "Sahkan", "Potwierdź", "Подтвердить", "Підтвердити", "ยืนยัน", "Onayla", "Xác nhận"
  ]);

  function findPickerConfirmButton(overlay) {
    if (!overlay) return null;
    const btns = overlay.querySelectorAll("button");
    for (let i = 0; i < btns.length; i++) {
      const b = btns[i];
      if (b.closest('[data-mgy-ai-ui="1"]')) continue;
      const t = (b.textContent || "").trim();
      if (PICKER_CONFIRM_LABELS.has(t)) return b;
    }
    return null;
  }

  function selectCreatedFolderViaPicker(addBtn, createdPath) {
    return new Promise((resolve) => {
      autoSelectingFolder = true;
      addBtn.click();
      const startedAt = Date.now();
      const poll = () => {
        const found = findFolderPickerOverlay();
        if (found) {
          const confirmBtn = findPickerConfirmButton(found.overlay);
          if (confirmBtn) {
            found.overlay.style.opacity = "0";
            found.overlay.style.pointerEvents = "none";
            setNativeInputValue(found.input, createdPath);
            setTimeout(() => {
              confirmBtn.click();
              setTimeout(() => {
                autoSelectingFolder = false;
                resolve(true);
              }, 120);
            }, 60);
            return;
          }
        }
        if (Date.now() - startedAt > 2600) {
          autoSelectingFolder = false;
          resolve(false);
          return;
        }
        requestAnimationFrame(poll);
      };
      requestAnimationFrame(poll);
    });
  }

  function mountNewFolderInProjectStep() {
    const stepEl = document.querySelector('[data-testid="project-folder-selection-step"]');
    if (!stepEl) return;
    const addBtn = stepEl.querySelector('[data-testid="project-add-folder-button"]');
    if (!addBtn || !addBtn.parentElement) return;
    const btnRow = addBtn.parentElement;
    const outerCol = btnRow.parentElement;
    if (!outerCol) return;

    const isCloud = /Add Resource|添加资源|新增資源|リソースを追加|Kaynak Ekle|Thêm tài nguyên|리소스 추가|Adicionar recurso|Добавить ресурс|Añadir recurso|Agregar recurso|Ressource hinzufügen|Ajouter une ressource|Tambah Sumber Daya|เพิ่มทรัพยากร|Aggiungi risorsa|Dodaj zasób|إضافة مورد|Додати ресурс|הוסף משאב|Tambah Sumber/i.test(addBtn.textContent || "");
    const existingBtn = btnRow.querySelector('[data-mgy-new-folder-btn="1"]');
    const existingPanel = outerCol.querySelector('[data-mgy-new-folder-panel="1"]');
    if (isCloud) {
      if (existingBtn) existingBtn.style.display = "none";
      if (existingPanel) existingPanel.style.display = "none";
      return;
    }
    if (existingBtn) {
      existingBtn.style.display = "inline-flex";
      return;
    }

    const nfBtn = document.createElement("button");
    nfBtn.type = "button";
    nfBtn.setAttribute("data-mgy-new-folder-btn", "1");
    nfBtn.setAttribute("data-mgy-ai-ui", "1");
    nfBtn.className = addBtn.className;
    nfBtn.style.cssText = "border-inline-start:1px solid rgba(148,163,184,0.22);display:inline-flex;align-items:center;justify-content:center;gap:6px;";
    nfBtn.innerHTML = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="flex:0 0 auto;"><path d="M12 10v6"/><path d="M9 13h6"/><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg><span>${escHtml(NF.btn)}</span>`;

    const panel = document.createElement("div");
    panel.setAttribute("data-mgy-new-folder-panel", "1");
    panel.setAttribute("data-mgy-ai-ui", "1");
    if (IS_RTL) panel.setAttribute("dir", "rtl");
    panel.style.cssText = "display:none;flex-direction:column;gap:8px;padding:10px 12px;border-top:1px solid rgba(148,163,184,0.2);background:rgba(148,163,184,0.06);font-size:12px;";
    panel.innerHTML = `
      <div style="display:flex;flex-direction:column;gap:4px;">
        <div style="opacity:0.72;font-size:11px;">${escHtml(NF.parentLabel)}</div>
        <div data-nf-chips style="display:flex;flex-wrap:wrap;gap:5px;"></div>
        <input data-nf-parent type="text" dir="ltr" style="width:100%;box-sizing:border-box;padding:5px 8px;border-radius:6px;border:1px solid rgba(148,163,184,0.3);background:transparent;color:inherit;font-size:12px;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;outline:none;" />
      </div>
      <div style="display:flex;flex-direction:column;gap:4px;">
        <div style="opacity:0.72;font-size:11px;">${escHtml(NF.nameLabel)}</div>
        <input data-nf-name type="text" placeholder="${escHtml(NF.namePh)}" style="width:100%;box-sizing:border-box;padding:6px 8px;border-radius:6px;border:1px solid rgba(148,163,184,0.34);background:transparent;color:inherit;font-size:12.5px;outline:none;" />
      </div>
      <div data-nf-err style="display:none;color:#f87171;font-size:11.5px;"></div>
      <div style="display:flex;justify-content:flex-end;gap:6px;">
        <button data-nf-cancel type="button" style="padding:5px 10px;border-radius:6px;border:1px solid rgba(148,163,184,0.28);background:transparent;color:inherit;font-size:12px;cursor:pointer;">${escHtml(NF.cancel)}</button>
        <button data-nf-submit type="button" style="padding:5px 12px;border-radius:6px;border:none;background:#2563eb;color:#ffffff;font-size:12px;font-weight:500;cursor:pointer;">${escHtml(NF.createAndAdd)}</button>
      </div>
    `;

    const chipsEl = panel.querySelector("[data-nf-chips]");
    const parentInp = panel.querySelector("[data-nf-parent]");
    const nameInp = panel.querySelector("[data-nf-name]");
    const errEl = panel.querySelector("[data-nf-err]");
    const cancelBtn = panel.querySelector("[data-nf-cancel]");
    const submitBtn = panel.querySelector("[data-nf-submit]");
    let dirsLoaded = false;

    const loadDirsIntoPanel = async () => {
      if (dirsLoaded && parentInp.value.trim()) return;
      try {
        const d = await fetchRecommendedDirs();
        dirsLoaded = true;
        if (!parentInp.value.trim()) {
          parentInp.value = d.defaultDir || d.currentPath || d.homePath || "";
        }
        chipsEl.textContent = "";
        const recs = Array.isArray(d.recommendedDirs) ? d.recommendedDirs.slice(0, 4) : [];
        recs.forEach((r) => {
          const chip = document.createElement("button");
          chip.type = "button";
          chip.style.cssText = "padding:2px 7px;border-radius:999px;border:1px solid rgba(148,163,184,0.28);background:rgba(148,163,184,0.08);color:inherit;font-size:11px;cursor:pointer;max-width:180px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;";
          chip.textContent = r.displayPath || r.name || r.path;
          chip.title = r.path;
          chip.addEventListener("click", (ev) => {
            ev.preventDefault();
            ev.stopPropagation();
            parentInp.value = r.path;
            nameInp.focus();
          });
          chipsEl.appendChild(chip);
        });
      } catch (_) {}
    };

    const doSubmit = async () => {
      const name = (nameInp.value || "").trim();
      const parentPath = (parentInp.value || "").trim();
      errEl.style.display = "none";
      if (!name) {
        errEl.textContent = NF.emptyErr;
        errEl.style.display = "block";
        nameInp.focus();
        return;
      }
      submitBtn.disabled = true;
      submitBtn.textContent = NF.creating;
      try {
        const createdPath = await createLocalFolder(parentPath, name);
        panel.style.display = "none";
        nameInp.value = "";
        await selectCreatedFolderViaPicker(addBtn, createdPath);
      } catch (err) {
        errEl.textContent = (err && err.message) || NF.failed;
        errEl.style.display = "block";
      } finally {
        submitBtn.disabled = false;
        submitBtn.textContent = NF.createAndAdd;
      }
    };

    nfBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      const open = panel.style.display === "flex";
      panel.style.display = open ? "none" : "flex";
      errEl.style.display = "none";
      if (!open) {
        loadDirsIntoPanel();
        setTimeout(() => nameInp.focus(), 40);
      }
    });
    cancelBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      panel.style.display = "none";
      errEl.style.display = "none";
    });
    submitBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      doSubmit();
    });
    nameInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        doSubmit();
      } else if (ev.key === "Escape") {
        ev.preventDefault();
        panel.style.display = "none";
      }
    });
    parentInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        nameInp.focus();
      }
    });

    btnRow.appendChild(nfBtn);
    outerCol.appendChild(panel);
  }

  function mountNewFolderInInteractivePicker() {
    if (autoSelectingFolder) return;
    const found = findFolderPickerOverlay();
    if (!found) return;
    const { overlay, input } = found;
    if (overlay.querySelector('[data-mgy-picker-nf="1"]')) return;
    const headerRow = input.closest("div.flex") || input.parentElement;
    if (!headerRow || !headerRow.parentElement) return;

    const strip = document.createElement("div");
    strip.setAttribute("data-mgy-picker-nf", "1");
    strip.setAttribute("data-mgy-ai-ui", "1");
    strip.style.cssText = "display:flex;align-items:center;gap:6px;padding:6px 12px;border-bottom:1px solid rgba(148,163,184,0.18);background:rgba(148,163,184,0.05);font-size:12px;";

    const openBtn = document.createElement("button");
    openBtn.type = "button";
    openBtn.style.cssText = "background:transparent;border:none;color:#60a5fa;cursor:pointer;font-size:12px;padding:2px 4px;display:inline-flex;align-items:center;gap:4px;";
    openBtn.textContent = NF.pickerBtn;

    const formWrap = document.createElement("div");
    formWrap.style.cssText = "display:none;align-items:center;gap:6px;width:100%;";
    const nameInp = document.createElement("input");
    nameInp.type = "text";
    nameInp.placeholder = NF.namePh;
    nameInp.style.cssText = "flex:1 1 auto;min-width:0;padding:4px 8px;border-radius:6px;border:1px solid rgba(148,163,184,0.32);background:transparent;color:inherit;font-size:12px;outline:none;";
    const okBtn = document.createElement("button");
    okBtn.type = "button";
    okBtn.style.cssText = "flex:0 0 auto;padding:4px 10px;border-radius:6px;border:none;background:#2563eb;color:#fff;font-size:11.5px;font-weight:500;cursor:pointer;";
    okBtn.textContent = NF.createAndSelect;
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.style.cssText = "flex:0 0 auto;padding:4px 8px;border-radius:6px;border:1px solid rgba(148,163,184,0.28);background:transparent;color:inherit;font-size:11.5px;cursor:pointer;";
    cancelBtn.textContent = NF.cancel;
    const errSpan = document.createElement("span");
    errSpan.style.cssText = "display:none;color:#f87171;font-size:11px;white-space:nowrap;";

    formWrap.appendChild(nameInp);
    formWrap.appendChild(okBtn);
    formWrap.appendChild(cancelBtn);
    formWrap.appendChild(errSpan);

    const doPickerCreate = async () => {
      const name = (nameInp.value || "").trim();
      errSpan.style.display = "none";
      if (!name) {
        errSpan.textContent = NF.emptyErr;
        errSpan.style.display = "inline";
        nameInp.focus();
        return;
      }
      const rawCur = (input.value || "").trim();
      let parentPath = rawCur;
      okBtn.disabled = true;
      okBtn.textContent = NF.creating;
      try {
        let createdPath;
        try {
          createdPath = await createLocalFolder(parentPath, name);
        } catch (firstErr) {
          const lastSlash = Math.max(parentPath.lastIndexOf("/"), parentPath.lastIndexOf("\\"));
          if (lastSlash > 0 && !parentPath.endsWith("/") && !parentPath.endsWith("\\")) {
            createdPath = await createLocalFolder(parentPath.slice(0, lastSlash), name);
          } else {
            throw firstErr;
          }
        }
        setNativeInputValue(input, createdPath);
        const confirmBtn = findPickerConfirmButton(overlay);
        if (confirmBtn) {
          setTimeout(() => confirmBtn.click(), 60);
        }
      } catch (err) {
        errSpan.textContent = (err && err.message) || NF.failed;
        errSpan.style.display = "inline";
      } finally {
        okBtn.disabled = false;
        okBtn.textContent = NF.createAndSelect;
      }
    };

    openBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      openBtn.style.display = "none";
      formWrap.style.display = "flex";
      setTimeout(() => nameInp.focus(), 20);
    });
    cancelBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      formWrap.style.display = "none";
      openBtn.style.display = "inline-flex";
      errSpan.style.display = "none";
    });
    okBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      doPickerCreate();
    });
    nameInp.addEventListener("keydown", (ev) => {
      ev.stopPropagation();
      if (ev.key === "Enter") {
        ev.preventDefault();
        doPickerCreate();
      } else if (ev.key === "Escape") {
        ev.preventDefault();
        formWrap.style.display = "none";
        openBtn.style.display = "inline-flex";
      }
    });

    strip.appendChild(openBtn);
    strip.appendChild(formWrap);
    headerRow.parentElement.insertBefore(strip, headerRow.nextSibling);
  }

  function mountNewFolderEnhancements() {
    mountNewFolderInProjectStep();
    mountNewFolderInInteractivePicker();
  }

  // ---- Boot & Observers ----

  function start() {
    loadPrefs();
    const mountedInitially = mountFooterButton();
    mountNewFolderEnhancements();
    checkCascadeNavigationForTitleSync();

    let uiMountRaf = false;
    const scheduleUiMountCheck = () => {
      if (uiMountRaf) return;
      uiMountRaf = true;
      requestAnimationFrame(() => {
        uiMountRaf = false;
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          mountFooterButton();
        }
        mountNewFolderEnhancements();
        checkCascadeNavigationForTitleSync();
      });
    };

    // OPT-07: One-shot bootstrap observer (childList only, NO characterData) that disconnects
    // immediately once #mgy-desktop-sidebar-extras mounts into the sidebar footer.
    let bootMountObs = null;
    const ensureBootMountObserver = () => {
      if (document.getElementById("mgy-desktop-sidebar-extras")) {
        if (bootMountObs) { bootMountObs.disconnect(); bootMountObs = null; }
        return;
      }
      if (bootMountObs) return;
      bootMountObs = new MutationObserver(() => {
        if (mountFooterButton()) {
          if (bootMountObs) { bootMountObs.disconnect(); bootMountObs = null; }
        }
      });
      bootMountObs.observe(document.documentElement, { childList: true, subtree: true });
    };
    if (!mountedInitially) {
      ensureBootMountObserver();
    }

    // OPT-07: Heavy root translation observer (childList + characterData + aria-expanded) is ONLY
    // connected when at least one DOM translation feature toggle is enabled and targetLang != en.
    let translationObsActive = false;
    const translationObs = new MutationObserver((mutations) => {
      if (!isDomTranslationActive()) {
        syncTranslationObserver();
        return;
      }
      let sawExternal = false;
      let sawChildList = false;
      for (let i = 0; i < mutations.length; i++) {
        const mut = mutations[i];
        const t = mut.target;
        if (t && t.nodeType === 3) {
          const rec = state.textOrigMap.get(t);
          if (rec && t.nodeValue === rec.tr) continue;
        }
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-ai-ui="1"]')) {
          continue;
        }
        sawExternal = true;
        if (mut.type === "childList") sawChildList = true;
        if (sawExternal && sawChildList) break;
      }
      if (!sawExternal) return;
      if (sawChildList) scheduleUiMountCheck();
      scheduleDomScan();
    });

    syncTranslationObserver = () => {
      const shouldObserve = isDomTranslationActive();
      if (shouldObserve && !translationObsActive) {
        translationObs.observe(document.documentElement, {
          childList: true,
          subtree: true,
          characterData: true,
          attributes: true,
          attributeFilter: ["aria-expanded"]
        });
        translationObsActive = true;
      } else if (!shouldObserve && translationObsActive) {
        translationObs.disconnect();
        translationObsActive = false;
      }
    };
    syncTranslationObserver();

    // Lightweight user-driven triggers for New Folder modal & sidebar re-mount when translation observer is OFF
    let clickMountTimer = null;
    document.addEventListener("click", () => {
      scheduleUiMountCheck();
      if (clickMountTimer) clearTimeout(clickMountTimer);
      clickMountTimer = setTimeout(() => {
        clickMountTimer = null;
        scheduleUiMountCheck();
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          ensureBootMountObserver();
        }
      }, 150);
    }, { capture: true, passive: true });
    window.addEventListener("popstate", () => {
      scheduleUiMountCheck();
    }, { passive: true });

    // Track explicit user clicks on thinking triggers & general tab activity so idle/background
    // autonomous runs never spam LLM endpoints with hundreds of unviewed thinking blocks.
    let scrollScanTimer = null;
    const markActivity = () => {
      state.lastUserActivityAt = Date.now();
    };
    document.addEventListener("pointerdown", (ev) => {
      markActivity();
      const trig = ev.target && ev.target.closest
        ? (ev.target.closest('[data-testid="thinking-collapsible-trigger"]') || ev.target.closest('[data-testid="side-question-answer"] button[aria-expanded]'))
        : null;
      if (trig) {
        // Clicking a collapsed trigger marks it as explicitly user-expanded
        if (trig.getAttribute("aria-expanded") !== "true") {
          state.userExpandedTriggers.add(trig);
        } else {
          state.userExpandedTriggers.delete(trig);
        }
      }
    }, { capture: true, passive: true });
    document.addEventListener("keydown", markActivity, { passive: true });
    document.addEventListener("wheel", () => {
      markActivity();
      if (isDomTranslationActive() && !scrollScanTimer) {
        scrollScanTimer = setTimeout(() => { scrollScanTimer = null; scheduleDomScan(); }, 280);
      }
    }, { passive: true });
    document.addEventListener("scroll", () => {
      markActivity();
      if (isDomTranslationActive() && !scrollScanTimer) {
        scrollScanTimer = setTimeout(() => { scrollScanTimer = null; scheduleDomScan(); }, 280);
      }
    }, { capture: true, passive: true });
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "visible") {
        markActivity();
        if (!document.getElementById("mgy-desktop-sidebar-extras")) {
          ensureBootMountObserver();
        }
        if (isDomTranslationActive()) {
          scheduleDomScan();
        }
        if (Date.now() - quotaState.lastFetchedAt > 120000) {
          fetchQuotaSummary(false);
        }
      }
    });

    // Periodically refresh quota bar countdowns when visible (avoid redundant full trajectory dumps)
    setInterval(() => {
      pruneDetachedDomTracking();
      if (document.visibilityState === "visible") {
        checkCascadeNavigationForTitleSync();
        if (Date.now() - quotaState.lastFetchedAt > 180000) {
          fetchQuotaSummary(false);
        } else if (!quotaState.collapsed && quotaState.groups.length) {
          renderQuotaCard();
        }
      }
    }, 30000);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();
