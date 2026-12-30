// ============================================================================
// Scheduled Prompts Manager (定时发送 — Web PWA)
// Mirrors LocalQueueManager with upward-expanding bottom-header card,
// full-screen / sheet Schedule modal, detail preview modal, and `+` menu.
// ============================================================================
const ScheduledQueueManager = {
  cascadeId: "",
  items: [],
  graceWindowSec: 1200,
  serverClockOffsetMs: 0,
  isExpanded: true,
  _storedExpanded: true,
  _userExpandedWhileQueued: false,
  _autoCollapsedByQueue: false,
  _syncedCascadeId: "",
  _lastErrorSig: "",
  _lastRenderSig: "",
  _lastListSig: "",
  _inFlightIds: new Set(),
  _cachedQuotas: null,
  _lastQuotaFetchAt: 0,
  _countdownTimer: null,
  _modalBound: false,
  _detailBound: false,
  _attachMenuEl: null,
  _attachMenuOpen: false,
  _attachMenuCleanup: null,
  _modalState: null,

  _tr(s) {
    return typeof t === "function" ? t(s) : s;
  },

  _fmt(templateKey, vars) {
    let out = this._tr(templateKey);
    if (vars && typeof vars === "object") {
      for (const [k, v] of Object.entries(vars)) {
        out = out.split(`{${k}}`).join(String(v ?? ""));
      }
    }
    return out;
  },

  _esc(raw) {
    if (typeof escapeHtml === "function") return escapeHtml(String(raw == null ? "" : raw));
    return String(raw == null ? "" : raw)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  },

  _isErrorStatus(status) {
    return status === "missed" || status === "failed";
  },

  _sortItems(list) {
    if (!Array.isArray(list)) return [];
    return list
      .filter((it) => it && typeof it === "object" && it.id)
      .slice()
      .sort((a, b) => {
        const errA = this._isErrorStatus(a.status);
        const errB = this._isErrorStatus(b.status);
        if (errA !== errB) return errA ? -1 : 1;
        const da = Number(a.deliverAtMs || 0);
        const db = Number(b.deliverAtMs || 0);
        if (da !== db) return da - db;
        return Number(a.createdAtMs || 0) - Number(b.createdAtMs || 0);
      });
  },

  _hasActiveQueue() {
    return (
      typeof LocalQueueManager !== "undefined" &&
      Array.isArray(LocalQueueManager.queue) &&
      LocalQueueManager.queue.length > 0
    );
  },

  _safeInlineImageSrc(raw) {
    if (typeof sanitizeRasterDataImageUrl === "function") return sanitizeRasterDataImageUrl(raw, "image/jpeg");
    const s = String(raw || "").trim();
    if (!s || /[\u0000-\u001F\u007F]/.test(s)) return "";
    if (/^data:/i.test(s)) {
      return /^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(s) ? s : "";
    }
    return /^[A-Za-z0-9+/=\s]+$/.test(s) ? `data:image/jpeg;base64,${s}` : "";
  },

  _filterImageUrls(urls) {
    if (!Array.isArray(urls)) return [];
    const videoRe = /\.(mp4|mov|m4v|webm|mkv|avi|3gp|ts|flv|wmv)(\?|#|$)/i;
    const imgRe = /\.(png|jpe?g|gif|webp|heic|heif|bmp|svg|avif)(\?|#|$)/i;
    return urls.filter((raw) => {
      const s = String(raw || "").trim();
      if (!s || /[\u0000-\u001F\u007F]/.test(s)) return false;
      if (videoRe.test(s)) return false;
      if (/^data:/i.test(s)) {
        return typeof isSafeRasterDataImageUrl === "function"
          ? isSafeRasterDataImageUrl(s)
          : /^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(s);
      }
      if (/^(?:javascript|vbscript):/i.test(s)) return false;
      if (!/^[a-zA-Z]:[/\\]/.test(s) && /^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(s) && !/^(?:https?|file|blob|MEDIA):/i.test(s)) return false;
      if (imgRe.test(s)) return true;
      return !/\.[a-z0-9]{2,5}(\?|#|$)/i.test(s);
    });
  },

  hasSyncedCascade(cascadeId) {
    return Boolean(cascadeId && this._syncedCascadeId === cascadeId);
  },

  init(cascadeId) {
    const nextCid = String(cascadeId || "").trim();
    if (nextCid && this.cascadeId === nextCid) {
      this.render();
      return;
    }
    this._fetchSeq = (this._fetchSeq || 0) + 1;
    this.closeAttachMenu();
    this.cascadeId = nextCid;
    this.items = [];
    this._syncedCascadeId = "";
    this._lastErrorSig = "";
    this._userExpandedWhileQueued = false;
    this._autoCollapsedByQueue = false;
    this._lastRenderSig = "";
    this._lastListSig = "";

    if (!nextCid) {
      this.isExpanded = true;
      this._storedExpanded = true;
      this.render();
      return;
    }

    let storedExpanded = null;
    try {
      storedExpanded = localStorage.getItem(`scheduled-messages-card-expanded-${nextCid}`);
    } catch (_) {}
    this._storedExpanded = storedExpanded !== null ? storedExpanded === "true" : true;
    this.isExpanded = this._storedExpanded;
    this.render();
  },

  syncFromServer(cascadeId, serverItems) {
    const cid = String(cascadeId || "").trim();
    const activeCid = typeof activeCascadeId === "string" ? activeCascadeId : "";
    if (!cid || (activeCid && cid !== activeCid)) return;

    if (this.cascadeId !== cid) {
      this.init(cid);
    }
    this._syncedCascadeId = cid;
    this.items = this._sortItems(Array.isArray(serverItems) ? serverItems : []);

    this._reconcileExpandState();
    this.render();
    this._syncAttachMenuBadge();
  },

  async fetchFromServer(cascadeId) {
    const cid = String(cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : "") || "").trim();
    if (!cid) return;
    const reqSeq = (this._fetchSeq = (this._fetchSeq || 0) + 1);
    try {
      const resp = await fetch(`/gateway/scheduled-prompts?cascadeId=${encodeURIComponent(cid)}`, {
        credentials: "same-origin",
      });
      if (reqSeq !== this._fetchSeq) return;
      if (!resp.ok) return;
      const data = await resp.json().catch(() => null);
      if (reqSeq !== this._fetchSeq) return;
      if (!data || typeof data !== "object") return;
      if (typeof data.graceWindowSec === "number" && data.graceWindowSec > 0) {
        this.graceWindowSec = data.graceWindowSec;
      }
      if (typeof data.serverNowMs === "number" && data.serverNowMs > 0) {
        this.serverClockOffsetMs = data.serverNowMs - Date.now();
      }
      if (typeof activeCascadeId === "string" && activeCascadeId !== cid) return;
      this.syncFromServer(cid, Array.isArray(data.items) ? data.items : []);
    } catch (_) {}
  },

  onQueueVisibilityChanged() {
    if (!this.cascadeId || this.items.length === 0) return;
    const prev = this.isExpanded;
    this._reconcileExpandState();
    if (this.isExpanded !== prev) {
      this.render();
    }
  },

  _reconcileExpandState() {
    const errIds = this.items
      .filter((it) => this._isErrorStatus(it.status))
      .map((it) => `${it.id}:${it.status}`)
      .join(",");
    const hasErrors = errIds.length > 0;
    const hasQueue = this._hasActiveQueue();

    if (hasErrors) {
      this._autoCollapsedByQueue = false;
      if (errIds !== this._lastErrorSig) {
        this.isExpanded = true;
      }
    } else {
      if (hasQueue) {
        if (!this._userExpandedWhileQueued) {
          this.isExpanded = false;
          this._autoCollapsedByQueue = true;
        }
      } else {
        this._userExpandedWhileQueued = false;
        if (this._autoCollapsedByQueue) {
          this.isExpanded = this._storedExpanded;
          this._autoCollapsedByQueue = false;
        }
      }
    }
    this._lastErrorSig = errIds;
  },

  toggleExpand() {
    this.isExpanded = !this.isExpanded;
    const hasQueue = this._hasActiveQueue();
    const hasErrors = this.items.some((it) => this._isErrorStatus(it.status));
    if (hasQueue && !hasErrors) {
      this._userExpandedWhileQueued = this.isExpanded;
      this._autoCollapsedByQueue = !this.isExpanded;
    } else {
      this._storedExpanded = this.isExpanded;
      if (this.cascadeId) {
        try {
          localStorage.setItem(`scheduled-messages-card-expanded-${this.cascadeId}`, String(this.isExpanded));
        } catch (_) {}
      }
    }
    const streamEl = document.getElementById("messages-stream");
    const shouldPin = Boolean(
      streamEl &&
      ((typeof autoFollowStream !== "undefined" && autoFollowStream) ||
        (typeof userIsNearBottom !== "undefined" && userIsNearBottom))
    );
    this.render();
    if (shouldPin && streamEl) {
      const pinToken = (this._pinToken = (this._pinToken || 0) + 1);
      const startedAt = performance.now();
      const pinFrame = () => {
        if (this._pinToken !== pinToken || !streamEl.isConnected) return;
        if (typeof markProgrammaticStreamScroll === "function") {
          markProgrammaticStreamScroll(220);
        } else if (typeof isProgrammaticScroll !== "undefined") {
          isProgrammaticScroll = true;
        }
        streamEl.scrollTop = Math.max(0, streamEl.scrollHeight - streamEl.clientHeight);
        if (performance.now() - startedAt < 340) {
          requestAnimationFrame(pinFrame);
        } else if (typeof markProgrammaticStreamScroll !== "function") {
          requestAnimationFrame(() => {
            if (this._pinToken === pinToken && typeof isProgrammaticScroll !== "undefined") {
              isProgrammaticScroll = false;
            }
          });
        }
      };
      requestAnimationFrame(pinFrame);
    }
  },

  _pad2(n) {
    return String(n).padStart(2, "0");
  },

  _formatHHMM(ms) {
    if (!ms || !Number.isFinite(ms)) return "--:--";
    const d = new Date(ms);
    if (isNaN(d.getTime())) return "--:--";
    return `${this._pad2(d.getHours())}:${this._pad2(d.getMinutes())}`;
  },

  _formatLocalDateValue(ms) {
    const d = new Date(ms);
    return `${d.getFullYear()}-${this._pad2(d.getMonth() + 1)}-${this._pad2(d.getDate())}`;
  },

  _formatLocalTimeValue(ms) {
    const d = new Date(ms);
    return `${this._pad2(d.getHours())}:${this._pad2(d.getMinutes())}`;
  },

  _parseLocalDateTimeMs(dateStr, timeStr) {
    const dm = String(dateStr || "").trim().match(/^(\d{4})-(\d{2})-(\d{2})$/);
    const tm = String(timeStr || "").trim().match(/^(\d{2}):(\d{2})$/);
    if (!dm || !tm) return NaN;
    const d = new Date(
      Number(dm[1]),
      Number(dm[2]) - 1,
      Number(dm[3]),
      Number(tm[1]),
      Number(tm[2]),
      0,
      0
    );
    return d.getTime();
  },

  _isSameLocalDay(a, b) {
    return (
      a.getFullYear() === b.getFullYear() &&
      a.getMonth() === b.getMonth() &&
      a.getDate() === b.getDate()
    );
  },

  formatTargetClock(ms) {
    if (!ms || !Number.isFinite(ms)) return "--:--";
    const d = new Date(ms);
    if (isNaN(d.getTime())) return "--:--";
    const now = new Date();
    const hhmm = this._formatHHMM(ms);
    if (this._isSameLocalDay(d, now)) {
      return this._fmt("今天 {time}", { time: hhmm });
    }
    const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
    if (this._isSameLocalDay(d, tomorrow)) {
      return this._fmt("明天 {time}", { time: hhmm });
    }
    return `${this._pad2(d.getMonth() + 1)}/${this._pad2(d.getDate())} ${hhmm}`;
  },

  _formatShortClock(ms) {
    if (!ms || !Number.isFinite(ms)) return "--:--";
    const d = new Date(ms);
    if (isNaN(d.getTime())) return "--:--";
    const now = new Date();
    const hhmm = this._formatHHMM(ms);
    if (this._isSameLocalDay(d, now)) return hhmm;
    return `${this._pad2(d.getMonth() + 1)}/${this._pad2(d.getDate())} ${hhmm}`;
  },

  _formatRowTimeBadge(item) {
    const status = String(item?.status || "scheduled");
    if (status === "missed") {
      return {
        cls: "is-missed",
        text: this._fmt("已错过 · 原定 {time}", { time: this._formatShortClock(item.deliverAtMs) }),
      };
    }
    if (status === "failed") {
      return {
        cls: "is-failed",
        text: this._tr("发送失败"),
      };
    }
    if (status === "dispatching") {
      return {
        cls: "is-dispatching",
        text: this._tr("正在派发"),
      };
    }
    return {
      cls: "is-scheduled",
      text: this.formatTargetClock(item.deliverAtMs),
    };
  },

  _formatTriggerTag(kind) {
    switch (String(kind || "").toLowerCase()) {
      case "quota_reset_5h":
        return this._tr("5h 重置");
      case "tomorrow_morning":
        return this._tr("明早");
      default:
        return "";
    }
  },

  _formatTriggerFullLabel(kind) {
    switch (String(kind || "").toLowerCase()) {
      case "preset_15m":
        return this._tr("15 分钟后");
      case "preset_1h":
        return this._tr("1 小时后");
      case "preset_3h":
        return this._tr("3 小时后");
      case "quota_reset_5h":
        return this._tr("下次 5h 重置 +1m");
      case "tomorrow_morning":
        return this._tr("明早 09:00");
      default:
        return this._tr("自定义");
    }
  },

  _formatStatusLabel(status) {
    switch (String(status || "").toLowerCase()) {
      case "missed":
        return this._tr("已错过");
      case "failed":
        return this._tr("发送失败");
      case "dispatching":
        return this._tr("正在派发");
      default:
        return this._tr("等待触发");
    }
  },

  formatCountdown(targetMs) {
    if (!Number.isFinite(targetMs)) {
      return { valid: false, text: this._tr("请至少选择 30 秒后的时间") };
    }
    const diffMs = targetMs - Date.now();
    if (diffMs < 30 * 1000) {
      return { valid: false, text: this._tr("请至少选择 30 秒后的时间") };
    }
    if (diffMs > 30 * 24 * 3600 * 1000) {
      return { valid: false, text: this._tr("最多支持预约 30 天内") };
    }
    const totalMin = Math.floor(diffMs / 60000);
    if (totalMin < 1) {
      return { valid: true, text: this._tr("不到 1 分钟后触发") };
    }
    if (totalMin < 60) {
      return { valid: true, text: this._fmt("约 {m} 分钟后触发", { m: totalMin }) };
    }
    const totalHours = Math.floor(totalMin / 60);
    const remMin = totalMin % 60;
    if (totalHours < 24) {
      if (remMin > 0) {
        return { valid: true, text: this._fmt("约 {h} 小时 {m} 分钟后触发", { h: totalHours, m: remMin }) };
      }
      return { valid: true, text: this._fmt("约 {h} 小时后触发", { h: totalHours }) };
    }
    const days = Math.floor(totalHours / 24);
    const remHours = totalHours % 24;
    return { valid: true, text: this._fmt("约 {d} 天 {h} 小时后触发", { d: days, h: remHours }) };
  },

  // --- Card Rendering ---
  render() {
    const cardEl = document.getElementById("scheduled-messages-card");
    const countEl = document.getElementById("scheduled-badge-count");
    const errPillEl = document.getElementById("scheduled-error-pill");
    const nextPillEl = document.getElementById("scheduled-next-pill");
    const expandLabelEl = document.getElementById("scheduled-expand-label");
    const wrapperEl = document.getElementById("scheduled-content-wrapper");
    const topStatusEl = document.getElementById("scheduled-top-status");
    const listEl = document.getElementById("scheduled-items-list");
    const arrowEl = cardEl?.querySelector(".expand-arrow");
    if (!cardEl || !countEl || !wrapperEl || !listEl) return;

    if (!this.items || this.items.length === 0) {
      if (this._lastRenderSig === "empty" && cardEl.classList.contains("hidden")) return;
      cardEl.classList.add("hidden");
      cardEl.classList.remove("has-errors");
      listEl.innerHTML = "";
      this._lastRenderSig = "empty";
      this._lastListSig = "";
      return;
    }

    const missedCount = this.items.filter((it) => it.status === "missed").length;
    const failedCount = this.items.filter((it) => it.status === "failed").length;
    const errorCount = missedCount + failedCount;
    const nextUpcoming = this.items.find((it) => it.status === "scheduled" || it.status === "dispatching") || null;
    const nextClock = nextUpcoming ? this._formatHHMM(nextUpcoming.deliverAtMs) : "";
    const lang = window.I18n?.getLanguage?.() || "";

    const listSig = JSON.stringify(
      this.items.map((it) => [
        String(it.id || ""),
        String(it.status || ""),
        Number(it.deliverAtMs || 0),
        String(it.text || ""),
        String(it.triggerKind || ""),
        String(it.targetModelName || it.targetModel || ""),
        String(it.lastError || ""),
        Number(it.attachmentCount || 0),
        Array.isArray(it.imageUrls) && it.imageUrls.length > 0 ? it.imageUrls[0] : "",
        this._inFlightIds.has(it.id) ? 1 : 0,
      ])
    );
    const fullSig = `${lang}|${this.isExpanded ? 1 : 0}|${this.items.length}|${missedCount}|${failedCount}|${nextClock}|${listSig}`;
    if (fullSig === this._lastRenderSig && !cardEl.classList.contains("hidden")) {
      return;
    }
    this._lastRenderSig = fullSig;

    cardEl.classList.remove("hidden");
    cardEl.classList.toggle("has-errors", errorCount > 0);
    countEl.textContent = String(this.items.length);

    if (errPillEl) {
      if (errorCount > 0) {
        errPillEl.textContent =
          missedCount > 0 && failedCount === 0
            ? this._fmt("{n} 已错过", { n: missedCount })
            : this._fmt("{n} 异常", { n: errorCount });
        errPillEl.classList.remove("hidden");
      } else {
        errPillEl.textContent = "";
        errPillEl.classList.add("hidden");
      }
    }

    if (nextPillEl) {
      if (nextClock) {
        nextPillEl.textContent = this._fmt("下次 {time}", { time: nextClock });
        nextPillEl.classList.remove("hidden");
      } else {
        nextPillEl.textContent = "";
        nextPillEl.classList.add("hidden");
      }
    }

    if (expandLabelEl) {
      expandLabelEl.textContent = this._tr(this.isExpanded ? "收起" : "展开");
    }

    if (topStatusEl) {
      if (errorCount > 0) {
        topStatusEl.classList.remove("hidden");
        topStatusEl.innerHTML = `<span class="scheduled-alert-dot" aria-hidden="true"></span><span>${this._esc(
          this._fmt("有 {n} 条定时发送未成功送达，可立即发送或编辑改期", { n: errorCount })
        )}</span>`;
      } else {
        topStatusEl.innerHTML = "";
        topStatusEl.classList.add("hidden");
      }
    }

    if (this.isExpanded) {
      wrapperEl.classList.remove("collapsed");
      arrowEl?.classList.remove("collapsed");
    } else {
      wrapperEl.classList.add("collapsed");
      arrowEl?.classList.add("collapsed");
    }

    const renderKey = `${lang}|${listSig}`;
    if (renderKey === this._lastListSig && listEl.children.length === this.items.length) {
      return;
    }
    this._lastListSig = renderKey;

    let scheduledOrdinal = 0;
    listEl.innerHTML = this.items
      .map((item) => {
        const isErr = this._isErrorStatus(item.status);
        const isDispatching = item.status === "dispatching" || this._inFlightIds.has(item.id);
        if (!isErr) scheduledOrdinal += 1;

        const ordinalBadgeHtml = isErr
          ? `<span class="sched-ordinal-badge is-error" aria-hidden="true">!</span>`
          : isDispatching
            ? `<span class="sched-ordinal-badge is-dispatching" aria-hidden="true"></span>`
            : `<span class="sched-ordinal-badge">${scheduledOrdinal}</span>`;

        let thumbHtml = "";
        const cleanImgUrls = this._filterImageUrls(item.imageUrls);
        if (Array.isArray(item.media) && item.media.length > 0) {
          const src = this._safeInlineImageSrc(item.media[0]);
          if (src) {
            thumbHtml = `<img class="queued-item-thumb sched-item-thumb" src="${this._esc(src)}" data-action="open-image" data-original-url="${this._esc(src)}" data-thumb-url="${this._esc(src)}" data-title="${this._esc(this._tr("图片"))}" alt="attachment" />`;
          }
        } else if (cleanImgUrls.length > 0) {
          const rawSrc =
            typeof resolveMediaRawUrl === "function"
              ? resolveMediaRawUrl(cleanImgUrls[0])
              : cleanImgUrls[0];
          if (rawSrc) {
            const origSrc =
              typeof resolveImageOriginalUrl === "function"
                ? resolveImageOriginalUrl(rawSrc)
                : rawSrc;
            const thumbSrc =
              typeof resolveThumbnailRawUrl === "function"
                ? resolveThumbnailRawUrl(cleanImgUrls[0])
                : rawSrc;
            const safeThumb = thumbSrc || origSrc || rawSrc;
            const safeOrig = origSrc || safeThumb;
            if (safeThumb) {
              thumbHtml = `<img class="queued-item-thumb sched-item-thumb" src="${this._esc(safeThumb)}" data-action="open-image" data-original-url="${this._esc(safeOrig)}" data-thumb-url="${this._esc(safeThumb)}" data-title="${this._esc(this._tr("图片"))}" alt="attachment" />`;
            }
          }
        }

        const safeId = this._esc(item.id);
        const timeBadge = this._formatRowTimeBadge(item);
        const triggerTag = this._formatTriggerTag(item.triggerKind);
        const attCount = Number(item.attachmentCount || 0);
        const previewText =
          (item.text || "").trim() ||
          (thumbHtml ? this._tr("图片") : attCount > 0 ? this._fmt("{n} 个附件已锁定", { n: attCount }) : "");

        const triggerHtml = triggerTag
          ? `<span class="sched-trigger-tag">${this._esc(triggerTag)}</span>`
          : "";
        const attHtml =
          attCount > 0
            ? `<span class="sched-att-pill" aria-label="${this._esc(this._fmt("{n} 个附件已锁定", { n: attCount }))}">📎 ${attCount}</span>`
            : "";
        const errHintHtml =
          isErr && item.lastError
            ? `<div class="sched-item-err-hint" data-i18n-skip="1">${this._esc(item.lastError)}</div>`
            : "";

        const disAttr = isDispatching ? " disabled" : "";
        return `
        <div class="scheduled-item-row${isErr ? " is-error" : ""}${isDispatching ? " is-dispatching" : ""}" data-id="${safeId}">
          ${ordinalBadgeHtml}
          ${thumbHtml}
          <div class="scheduled-item-main" data-action="sched-preview" data-id="${safeId}">
            <div class="scheduled-item-text" data-i18n-skip="1">${this._esc(previewText)}</div>
            <div class="scheduled-item-meta">
              <span class="sched-time-badge ${timeBadge.cls}">${this._esc(timeBadge.text)}</span>
              ${triggerHtml}
              ${attHtml}
            </div>
            ${errHintHtml}
          </div>
          <div class="queued-actions scheduled-actions">
            <button type="button" class="queued-icon-btn btn-send-now" data-action="sched-send-now" data-id="${safeId}" title="${this._esc(this._tr("立即发送"))}" aria-label="${this._esc(this._tr("立即发送"))}"${disAttr}>
              <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor" aria-hidden="true">
                <path d="M665.08-450H180v-60H665.08L437.23-737.85L480-780L780-480L480-180l-42.77-42.15L665.08-450Z"></path>
              </svg>
            </button>
            <button type="button" class="queued-icon-btn btn-edit" data-action="sched-edit" data-id="${safeId}" title="${this._esc(this._tr("编辑改期"))}" aria-label="${this._esc(this._tr("编辑改期"))}"${disAttr}>
              <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor" aria-hidden="true">
                <path d="M200-200h50.46L659.92-609.46l-50.46-50.46L200-250.46V-200Zm-60,60V-275.38L667.62-802.77q9.07-8.24 20.04-12.74T710.65-820t23.31,4.27t19.97,13.58l48.85,49.46q9.31,8.69 13.27,20T820-710.07q0,12.07-4.12,23.03T802.77-667L275.38-140H140ZM760.38-710.15l-50.23-50.23l50.23,50.23Zm-126.13,75.9l-24.79-25.67l50.46,50.46l-25.67-24.79Z"></path>
              </svg>
            </button>
            <button type="button" class="queued-icon-btn btn-delete" data-action="sched-delete" data-id="${safeId}" title="${this._esc(this._tr("取消定时"))}" aria-label="${this._esc(this._tr("取消定时"))}"${disAttr}>
              <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor" aria-hidden="true">
                <path d="M292.31-140q-29.92,0-51.11-21.19T220-212.31V-720H180v-60H360v-35.38H600V-780H780v60H740v507.69Q740-182 719-161t-51.31,21H292.31ZM680-720H280v507.69q0,5.39 3.46,8.85t8.85,3.46H667.69q4.62,0 8.46-3.85t3.85-8.46V-720ZM376.16-280h60V-640h-60v360Zm147.69,0h60V-640h-60v360ZM280-720v507.69q0,5.39 0,8.85t0,3.46q0,0 0-3.46t0-8.85V-720Z"></path>
              </svg>
            </button>
          </div>
        </div>
      `;
      })
      .join("");
  },

  // --- API Actions: Send Now & Delete ---
  async sendNow(id) {
    const item = this.items.find((it) => String(it.id) === String(id));
    const targetCascadeId = item?.cascadeId || this.cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : "");
    if (!item || !targetCascadeId) return;
    if (this._inFlightIds.has(item.id)) return;
    this._inFlightIds.add(item.id);
    this.render();

    try {
      const resp = await fetch(
        `/gateway/scheduled-prompts/${encodeURIComponent(item.id)}/send-now?cascadeId=${encodeURIComponent(targetCascadeId)}`,
        {
          method: "POST",
          credentials: "same-origin",
        }
      );
      const data = await resp.json().catch(() => null);
      if (!resp.ok || (data && data.ok === false)) {
        throw new Error((data && data.error) || `HTTP ${resp.status}`);
      }
      const resolvedCascadeId = String(data?.cascadeId || targetCascadeId).trim() || targetCascadeId;
      const stillOnTarget =
        this.cascadeId === targetCascadeId &&
        (typeof activeCascadeId !== "string" || !activeCascadeId || activeCascadeId === targetCascadeId);
      if (this.cascadeId === targetCascadeId) {
        this.items = this.items.filter((it) => it.id !== item.id);
        this._reconcileExpandState();
        this.render();
        this._syncAttachMenuBadge();
      }
      if (typeof showToast === "function") showToast(this._tr("已立即发送"));
      if (resolvedCascadeId !== targetCascadeId) {
        if (stillOnTarget && typeof navigateTo === "function") navigateTo("#c=" + resolvedCascadeId);
        if (typeof loadConversations === "function") loadConversations();
      } else {
        if (typeof currentTrajectories !== "undefined" && currentTrajectories[targetCascadeId]) {
          currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
        }
        if (stillOnTarget && typeof updateChatControls === "function") updateChatControls(true, null, false);
        if (
          stillOnTarget &&
          (typeof activeWs === "undefined" || !activeWs || activeWs.readyState !== WebSocket.OPEN) &&
          typeof connectStreamWs === "function"
        ) {
          connectStreamWs(targetCascadeId);
        }
      }
    } catch (err) {
      if (this.cascadeId === targetCascadeId) {
        this.fetchFromServer(targetCascadeId);
      }
      const msg = err?.message ? `${this._tr("定时发送操作失败")}: ${err.message}` : this._tr("定时发送操作失败");
      if (typeof showToast === "function") showToast(msg, 3200);
    } finally {
      this._inFlightIds.delete(item.id);
      if (this.cascadeId === targetCascadeId) {
        this.render();
      }
    }
  },

  async remove(id) {
    const item = this.items.find((it) => String(it.id) === String(id));
    const targetCascadeId = item?.cascadeId || this.cascadeId || (typeof activeCascadeId === "string" ? activeCascadeId : "");
    if (!item || !targetCascadeId) return;
    if (this._inFlightIds.has(item.id)) return;
    this._inFlightIds.add(item.id);

    const prevItems = this.items.slice();
    this.items = this.items.filter((it) => it.id !== item.id);
    this._reconcileExpandState();
    this.render();
    this._syncAttachMenuBadge();

    try {
      const resp = await fetch(
        `/gateway/scheduled-prompts/${encodeURIComponent(item.id)}?cascadeId=${encodeURIComponent(targetCascadeId)}`,
        {
          method: "DELETE",
          credentials: "same-origin",
        }
      );
      if (!resp.ok && resp.status !== 404) {
        const data = await resp.json().catch(() => null);
        throw new Error((data && data.error) || `HTTP ${resp.status}`);
      }
      if (typeof showToast === "function") showToast(this._tr("已取消定时发送"));
    } catch (err) {
      if (this.cascadeId === targetCascadeId) {
        this.items = prevItems;
        this._reconcileExpandState();
        this.render();
        this._syncAttachMenuBadge();
      }
      const msg = err?.message ? `${this._tr("定时发送操作失败")}: ${err.message}` : this._tr("定时发送操作失败");
      if (typeof showToast === "function") showToast(msg, 3200);
    } finally {
      this._inFlightIds.delete(item.id);
      this.render();
    }
  },

  // --- Live Quota 5h Reset Helper ---
  _getQuotaSnapshot() {
    if (typeof currentCockpitQuotas !== "undefined" && currentCockpitQuotas) {
      return currentCockpitQuotas;
    }
    return this._cachedQuotas;
  },

  _refreshQuotasIfNeeded() {
    const existing = this._getQuotaSnapshot();
    const now = Date.now();
    if (existing && now - this._lastQuotaFetchAt < 45000) return;
    this._lastQuotaFetchAt = now;
    fetch("/api/v1/cockpit/quotas", { credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        if (!data || typeof data !== "object") return;
        this._cachedQuotas = data;
        if (this._modalState) {
          this._renderModalPresets();
        }
      })
      .catch(() => {});
  },

  resolveModel5hResetMs(modelId) {
    const data = this._getQuotaSnapshot();
    const acc = data && (data.current_account || (Array.isArray(data.accounts) ? data.accounts[0] : null));
    if (!acc) return null;

    const id = String(modelId || "").trim();
    const lower = id.toLowerCase();
    const list = typeof modelCatalog !== "undefined" && Array.isArray(modelCatalog?.models) ? modelCatalog.models : [];
    const matched = list.find(
      (m) => String(m?.id || "").toLowerCase() === lower || String(m?.enum || "").toLowerCase() === lower
    );
    const provider =
      matched?.provider && matched.provider !== "other"
        ? String(matched.provider).toLowerCase()
        : typeof modelProviderKind === "function"
          ? modelProviderKind(id)
          : lower.includes("claude")
            ? "claude"
            : "gemini";

    let usesClaude = provider === "claude";
    if (provider === "orchestrator") {
      const explicitPool = String(matched?.quotaPool || "").trim().toLowerCase();
      if (explicitPool === "claude") usesClaude = true;
      else if (explicitPool === "gemini") usesClaude = false;
      else usesClaude = /claude|opus|sonnet|haiku/i.test(`${id} ${matched?.name || ""}`);
    }

    let bucket = null;
    if (usesClaude) {
      bucket = acc.claude_5h || null;
    } else if (lower.includes("argon") && acc.gemini_4_argon) {
      bucket = acc.gemini_4_argon;
    } else {
      bucket = acc.gemini_5h || null;
    }

    if (!bucket || !bucket.reset_time) return null;
    const rawMs = Date.parse(bucket.reset_time);
    if (!Number.isFinite(rawMs)) return null;
    const targetMs = rawMs + 60 * 1000; // +1m safety buffer after reset
    const now = Date.now();
    if (targetMs <= now + 45 * 1000 || targetMs > now + 30 * 24 * 3600 * 1000) {
      return null;
    }
    return targetMs;
  },

  _computePresetMs(kind, modelId) {
    const now = Date.now();
    switch (kind) {
      case "preset_15m":
        return now + 15 * 60 * 1000;
      case "preset_1h":
        return now + 60 * 60 * 1000;
      case "preset_3h":
        return now + 3 * 60 * 60 * 1000;
      case "quota_reset_5h": {
        const resetMs = this.resolveModel5hResetMs(modelId);
        return resetMs || now + 3 * 60 * 60 * 1000;
      }
      case "tomorrow_morning": {
        const d = new Date(now);
        d.setDate(d.getDate() + 1);
        d.setHours(9, 0, 0, 0);
        return d.getTime();
      }
      default:
        return now + 60 * 60 * 1000;
    }
  },

  // --- Full-Screen Schedule Modal (#schedule-prompt-modal) ---
  _populateModelSelect(selectedModelId) {
    const select = document.getElementById("sched-model-select");
    if (!select) return;
    const current = String(selectedModelId || (typeof activeModel !== "undefined" ? activeModel : "") || "").trim();
    const options = typeof allSortedModelOptions === "function" ? allSortedModelOptions() : [];
    const displayFn = (id, name) => {
      if (name) return typeof normalizeDisplayName === "function" ? normalizeDisplayName(name) : name;
      return typeof modelDisplayName === "function" ? modelDisplayName(id) : id;
    };
    const groupDefs = [
      { key: "gemini", title: "Gemini" },
      { key: "claude", title: "Claude" },
      { key: "orchestrator", title: "Orchestrator" },
      { key: "other", title: this._tr("其他模型") },
    ];
    const parts = [];
    const hasCurrent = current && options.some((m) => m.id === current);
    if (current && !hasCurrent) {
      parts.push(`<option value="${this._esc(current)}">${this._esc(displayFn(current, ""))}</option>`);
    }
    for (const grp of groupDefs) {
      const items = options.filter((m) => {
        const k = typeof modelProviderKind === "function" ? modelProviderKind(m.id) : "gemini";
        const resolved = k === "orchestrator" || !m.provider ? k : String(m.provider).toLowerCase();
        return grp.key === "other"
          ? !["gemini", "claude", "orchestrator"].includes(resolved)
          : resolved === grp.key;
      });
      if (!items.length) continue;
      const optsHtml = items
        .map((m) => {
          const label =
            typeof formatPickerLabel === "function"
              ? formatPickerLabel(m.name || displayFn(m.id, ""), m.tag)
              : displayFn(m.id, m.name);
          return `<option value="${this._esc(m.id)}">${this._esc(label)}</option>`;
        })
        .join("");
      parts.push(`<optgroup label="${this._esc(grp.title)}">${optsHtml}</optgroup>`);
    }
    if (parts.length === 0 && current) {
      parts.push(`<option value="${this._esc(current)}">${this._esc(current)}</option>`);
    }
    select.innerHTML = parts.join("");
    if (current) select.value = current;
  },

  _bindScheduleModalEvents() {
    if (this._modalBound) return;
    const dialog = document.getElementById("schedule-prompt-modal");
    if (!dialog) return;
    this._modalBound = true;

    const cancelBtn = document.getElementById("btn-sched-cancel");
    const submitBtn = document.getElementById("btn-sched-submit");
    const textarea = document.getElementById("sched-prompt-textarea");
    const modelSelect = document.getElementById("sched-model-select");
    const presetGrid = document.getElementById("sched-preset-grid");
    const dateInput = document.getElementById("sched-date-input");
    const timeInput = document.getElementById("sched-time-input");

    cancelBtn?.addEventListener("click", () => {
      dialog.close("cancel");
    });

    submitBtn?.addEventListener("click", () => {
      this._submitScheduleModal();
    });

    textarea?.addEventListener("input", () => {
      this._updateModalCharCountAndSubmitState();
    });

    modelSelect?.addEventListener("change", () => {
      if (!this._modalState) return;
      this._modalState.model = modelSelect.value;
      this._renderModalPresets();
      if (this._modalState.triggerKind === "quota_reset_5h") {
        const nextMs = this.resolveModel5hResetMs(this._modalState.model);
        if (nextMs) {
          this._setModalDeliverAt(nextMs, "quota_reset_5h");
        } else {
          this._setModalDeliverAt(this._computePresetMs("preset_3h", this._modalState.model), "preset_3h");
        }
      }
    });

    presetGrid?.addEventListener("click", (e) => {
      const btn = e.target.closest("[data-sched-preset]");
      if (!btn || !this._modalState) return;
      const kind = btn.getAttribute("data-sched-preset");
      if (!kind) return;
      const ms = this._computePresetMs(kind, this._modalState.model);
      this._setModalDeliverAt(ms, kind);
      if (typeof triggerHaptic === "function") triggerHaptic("selection");
    });

    const onCustomTimeChange = () => {
      if (!this._modalState || !dateInput || !timeInput) return;
      const ms = this._parseLocalDateTimeMs(dateInput.value, timeInput.value);
      this._modalState.deliverAtMs = ms;
      this._modalState.triggerKind = "custom";
      this._highlightActivePreset();
      this._updateModalCountdown();
    };
    dateInput?.addEventListener("input", onCustomTimeChange);
    dateInput?.addEventListener("change", onCustomTimeChange);
    timeInput?.addEventListener("input", onCustomTimeChange);
    timeInput?.addEventListener("change", onCustomTimeChange);

    dialog.addEventListener("close", () => {
      dialog.returnValue = "";
      this._stopModalCountdownTimer();
      this._modalState = null;
    });
  },

  _startModalCountdownTimer() {
    this._stopModalCountdownTimer();
    this._countdownTimer = setInterval(() => {
      if (!this._modalState) {
        this._stopModalCountdownTimer();
        return;
      }
      this._updateModalCountdown();
    }, 15000);
  },

  _stopModalCountdownTimer() {
    if (this._countdownTimer) {
      clearInterval(this._countdownTimer);
      this._countdownTimer = null;
    }
  },

  _setModalDeliverAt(ms, triggerKind) {
    if (!this._modalState) return;
    this._modalState.deliverAtMs = ms;
    this._modalState.triggerKind = triggerKind || "custom";
    const dateInput = document.getElementById("sched-date-input");
    const timeInput = document.getElementById("sched-time-input");
    if (Number.isFinite(ms)) {
      if (dateInput) dateInput.value = this._formatLocalDateValue(ms);
      if (timeInput) timeInput.value = this._formatLocalTimeValue(ms);
    }
    this._highlightActivePreset();
    this._updateModalCountdown();
  },

  _renderModalPresets() {
    const grid = document.getElementById("sched-preset-grid");
    if (!grid || !this._modalState) return;
    const modelId = this._modalState.model;
    const resetMs = this.resolveModel5hResetMs(modelId);
    const now = Date.now();
    const presets = [
      {
        kind: "preset_15m",
        label: this._tr("15 分钟后"),
        sub: this._formatHHMM(now + 15 * 60 * 1000),
      },
      {
        kind: "preset_1h",
        label: this._tr("1 小时后"),
        sub: this._formatHHMM(now + 60 * 60 * 1000),
      },
      resetMs
        ? {
            kind: "quota_reset_5h",
            label: this._tr("下次 5h 重置 +1m"),
            sub: this._formatShortClock(resetMs),
            accent: true,
          }
        : {
            kind: "preset_3h",
            label: this._tr("3 小时后"),
            sub: this._formatHHMM(now + 3 * 60 * 60 * 1000),
          },
      {
        kind: "tomorrow_morning",
        label: this._tr("明早 09:00"),
        sub: "09:00",
      },
    ];

    grid.innerHTML = presets
      .map((p) => {
        const active = this._modalState.triggerKind === p.kind;
        const cls = [
          "sched-preset-card",
          active ? "is-active" : "",
          p.accent ? "is-quota-accent" : "",
        ]
          .filter(Boolean)
          .join(" ");
        return `
          <button type="button" class="${cls}" data-sched-preset="${this._esc(p.kind)}" aria-pressed="${active ? "true" : "false"}">
            <span class="sched-preset-label">${this._esc(p.label)}</span>
            <span class="sched-preset-sub" data-i18n-skip="1">${this._esc(p.sub)}</span>
          </button>
        `;
      })
      .join("");
  },

  _highlightActivePreset() {
    const grid = document.getElementById("sched-preset-grid");
    if (!grid || !this._modalState) return;
    grid.querySelectorAll("[data-sched-preset]").forEach((btn) => {
      const match = btn.getAttribute("data-sched-preset") === this._modalState.triggerKind;
      btn.classList.toggle("is-active", match);
      btn.setAttribute("aria-pressed", match ? "true" : "false");
    });
  },

  _updateModalCountdown() {
    const pill = document.getElementById("sched-countdown-pill");
    if (!this._modalState) return;
    const res = this.formatCountdown(this._modalState.deliverAtMs);
    this._modalState.timeValid = res.valid;
    if (pill) {
      pill.textContent = res.text;
      pill.classList.toggle("is-invalid", !res.valid);
    }
    this._updateModalCharCountAndSubmitState();
  },

  _updateModalCharCountAndSubmitState() {
    const textarea = document.getElementById("sched-prompt-textarea");
    const countEl = document.getElementById("sched-char-count");
    const submitBtn = document.getElementById("btn-sched-submit");
    if (!this._modalState) return;
    const text = textarea ? textarea.value : "";
    if (countEl) {
      countEl.textContent = this._fmt("{n} 字", { n: text.length });
    }
    const hasPayload =
      text.trim().length > 0 ||
      this._modalState.attachmentsLockedCount > 0 ||
      Boolean(this._modalState.draftSnapshot?.slashes?.length) ||
      Boolean(this._modalState.draftSnapshot?.contextItems?.length);
    if (submitBtn) {
      submitBtn.disabled = Boolean(this._modalState.submitting || !this._modalState.timeValid || !hasPayload);
    }
  },

  _setModalError(msg) {
    const errEl = document.getElementById("sched-modal-error");
    if (!errEl) return;
    if (msg) {
      errEl.textContent = msg;
      errEl.classList.remove("hidden");
    } else {
      errEl.textContent = "";
      errEl.classList.add("hidden");
    }
  },

  _renderExistingSchedulesHint(editingId) {
    const hintEl = document.getElementById("sched-existing-hint");
    if (!hintEl) return;
    const others = this.items.filter((it) => it.id !== editingId);
    if (others.length === 0) {
      hintEl.textContent = "";
      hintEl.classList.add("hidden");
      return;
    }
    const nextUpcoming = others.find((it) => it.status === "scheduled");
    if (nextUpcoming) {
      hintEl.textContent = this._fmt("当前对话已有 {n} 条定时发送，最近一条：{time}", {
        n: others.length,
        time: this._formatShortClock(nextUpcoming.deliverAtMs),
      });
    } else {
      hintEl.textContent = this._fmt("当前对话已有 {n} 条定时发送", { n: others.length });
    }
    hintEl.classList.remove("hidden");
  },

  openCreateModal() {
    this.closeAttachMenu();
    const targetCascadeId = typeof activeCascadeId === "string" ? activeCascadeId : "";
    const currentDraftSession =
      !targetCascadeId && typeof activeDraftSession !== "undefined" && activeDraftSession
        ? { ...activeDraftSession }
        : null;
    if (!targetCascadeId && !currentDraftSession) {
      if (typeof showToast === "function") showToast(this._tr("请先发送首条消息后再使用定时发送"));
      return;
    }

    const hasUploading =
      (typeof pendingImages !== "undefined" && Array.isArray(pendingImages) && pendingImages.some((i) => i.uploading)) ||
      (typeof pendingAttachments !== "undefined" && Array.isArray(pendingAttachments) && pendingAttachments.some((a) => a.uploading));
    if (hasUploading) {
      if (typeof showToast === "function") showToast(this._tr("附件正在上传，请稍候…"));
      return;
    }

    if (typeof isComposerDraftBtw === "function" && isComposerDraftBtw()) {
      if (typeof showToast === "function") showToast(this._tr("旁路提问 /btw 不支持定时发送"));
      return;
    }

    // If fullscreen composer is open, sync its text back to #chat-input and close it cleanly.
    if (window.Phase3?.isComposerExpanded) {
      window.Phase3.closeExpandedComposer();
    }

    const dialog = document.getElementById("schedule-prompt-modal");
    if (!dialog) return;
    this._bindScheduleModalEvents();

    const inputEl = document.getElementById("chat-input");
    const text = inputEl ? inputEl.value : "";
    const images = typeof pendingImages !== "undefined" && Array.isArray(pendingImages) ? [...pendingImages] : [];
    const attachments =
      typeof pendingAttachments !== "undefined" && Array.isArray(pendingAttachments) ? [...pendingAttachments] : [];
    const slashes =
      typeof getSelectedSlashCommands === "function" ? [...getSelectedSlashCommands()] : [];
    const contextItems = Array.isArray(window.Phase3?.contextItems) ? [...window.Phase3.contextItems] : [];
    const attCount = images.length + attachments.length;
    const defaultModel = typeof activeModel === "string" ? activeModel : "";
    const draftPermMode = !targetCascadeId ? (window.Phase3?.localDraftPermissionMode || null) : null;

    this._modalState = {
      mode: "create",
      editingId: null,
      cascadeId: targetCascadeId,
      isNewChat: !targetCascadeId,
      draftSession: currentDraftSession,
      draftPermMode,
      model: defaultModel,
      triggerKind: "preset_1h",
      deliverAtMs: this._computePresetMs("preset_1h", defaultModel),
      timeValid: true,
      attachmentsLockedCount: attCount,
      submitting: false,
      draftSnapshot: {
        images,
        attachments,
        slashes,
        contextItems,
      },
    };

    const titleEl = document.getElementById("sched-modal-title");
    const submitBtn = document.getElementById("btn-sched-submit");
    const textarea = document.getElementById("sched-prompt-textarea");
    const attPill = document.getElementById("sched-att-pill");
    const graceEl = document.getElementById("sched-grace-text");
    const dateInput = document.getElementById("sched-date-input");

    if (titleEl) titleEl.textContent = this._tr("定时发送");
    if (submitBtn) submitBtn.textContent = this._tr("预约");
    if (textarea) {
      textarea.value = text;
      textarea.placeholder = this._tr("输入要定时发送给 Agent 的指令...");
    }
    if (attPill) {
      if (attCount > 0) {
        attPill.textContent = `📎 ${this._fmt("{n} 个附件已锁定", { n: attCount })}`;
        attPill.classList.remove("hidden");
      } else {
        attPill.classList.add("hidden");
      }
    }
    if (graceEl) {
      const graceMins = Math.max(1, Math.round((this.graceWindowSec || 1200) / 60));
      graceEl.textContent = this._fmt(
        "电脑休眠或离线若在 {m} 分钟宽限内恢复，网关会自动补发；超时则标记为「已错过」并在异常列表中提醒你手动处理。",
        { m: graceMins }
      );
    }
    if (dateInput) {
      dateInput.min = this._formatLocalDateValue(Date.now());
      dateInput.max = this._formatLocalDateValue(Date.now() + 30 * 24 * 3600 * 1000);
    }

    this._setModalError("");
    this._populateModelSelect(defaultModel);
    this._renderModalPresets();
    this._setModalDeliverAt(this._modalState.deliverAtMs, "preset_1h");
    this._renderExistingSchedulesHint(null);
    this._refreshQuotasIfNeeded();

    if (!dialog.open) {
      dialog.showModal();
    }
    this._startModalCountdownTimer();
    setTimeout(() => {
      if (textarea && !textarea.value.trim()) {
        try {
          textarea.focus();
        } catch (_) {}
      }
    }, 30);
  },

  openEditModal(id) {
    this.closeAttachMenu();
    const item = this.items.find((it) => String(it.id) === String(id));
    if (!item) return;
    const dialog = document.getElementById("schedule-prompt-modal");
    if (!dialog) return;
    this._bindScheduleModalEvents();

    const isErr = this._isErrorStatus(item.status);
    const defaultModel = item.targetModel || (typeof activeModel === "string" ? activeModel : "");
    const useExistingTime = !isErr && Number(item.deliverAtMs || 0) > Date.now() + 45 * 1000;
    const initKind = useExistingTime ? item.triggerKind || "custom" : "preset_15m";
    const initMs = useExistingTime ? Number(item.deliverAtMs) : this._computePresetMs("preset_15m", defaultModel);
    const attCount = Number(item.attachmentCount || 0);

    this._modalState = {
      mode: "edit",
      editingId: item.id,
      cascadeId: item.cascadeId || this.cascadeId,
      model: defaultModel,
      triggerKind: initKind,
      deliverAtMs: initMs,
      timeValid: true,
      attachmentsLockedCount: attCount,
      submitting: false,
      draftSnapshot: null,
    };

    const titleEl = document.getElementById("sched-modal-title");
    const submitBtn = document.getElementById("btn-sched-submit");
    const textarea = document.getElementById("sched-prompt-textarea");
    const attPill = document.getElementById("sched-att-pill");
    const graceEl = document.getElementById("sched-grace-text");
    const dateInput = document.getElementById("sched-date-input");

    if (titleEl) titleEl.textContent = this._tr("编辑定时发送");
    if (submitBtn) submitBtn.textContent = this._tr("保存");
    if (textarea) {
      textarea.value = item.text || "";
      textarea.placeholder = this._tr("输入要定时发送给 Agent 的指令...");
    }
    if (attPill) {
      if (attCount > 0) {
        attPill.textContent = `📎 ${this._fmt("{n} 个附件已锁定", { n: attCount })}`;
        attPill.classList.remove("hidden");
      } else {
        attPill.classList.add("hidden");
      }
    }
    if (graceEl) {
      const graceMins = Math.max(1, Math.round((this.graceWindowSec || 1200) / 60));
      graceEl.textContent = this._fmt(
        "电脑休眠或离线若在 {m} 分钟宽限内恢复，网关会自动补发；超时则标记为「已错过」并在异常列表中提醒你手动处理。",
        { m: graceMins }
      );
    }
    if (dateInput) {
      dateInput.min = this._formatLocalDateValue(Date.now());
      dateInput.max = this._formatLocalDateValue(Date.now() + 30 * 24 * 3600 * 1000);
    }

    if (isErr) {
      const reason = item.lastError || this._formatRowTimeBadge(item).text;
      this._setModalError(this._fmt("上次未送达：{reason}，选择新时间即可重新预约", { reason }));
    } else {
      this._setModalError("");
    }

    this._populateModelSelect(defaultModel);
    this._renderModalPresets();
    this._setModalDeliverAt(initMs, initKind);
    this._renderExistingSchedulesHint(item.id);
    this._refreshQuotasIfNeeded();

    if (!dialog.open) {
      dialog.showModal();
    }
    this._startModalCountdownTimer();
  },

  async _submitScheduleModal() {
    const st = this._modalState;
    if (!st || st.submitting) return;
    const dialog = document.getElementById("schedule-prompt-modal");
    const textarea = document.getElementById("sched-prompt-textarea");
    const submitBtn = document.getElementById("btn-sched-submit");
    const modelSelect = document.getElementById("sched-model-select");

    const editedText = textarea ? textarea.value.trim() : "";
    const selectedModel = modelSelect ? modelSelect.value : st.model;
    const selectedModelName =
      typeof modelDisplayName === "function" && selectedModel ? modelDisplayName(selectedModel) : selectedModel;

    const countdown = this.formatCountdown(st.deliverAtMs);
    if (!countdown.valid) {
      this._setModalError(countdown.text);
      return;
    }

    const hasAttachments =
      st.attachmentsLockedCount > 0 ||
      Boolean(st.draftSnapshot?.slashes?.length) ||
      Boolean(st.draftSnapshot?.contextItems?.length);
    if (!editedText && !hasAttachments) {
      this._setModalError(this._tr("请输入指令或添加附件"));
      return;
    }

    st.submitting = true;
    this._setModalError("");
    if (submitBtn) {
      submitBtn.disabled = true;
      submitBtn.textContent = this._tr(st.mode === "edit" ? "保存中…" : "预约中…");
    }

    try {
      if (st.mode === "edit" && st.editingId) {
        const resp = await fetch(
          `/gateway/scheduled-prompts/${encodeURIComponent(st.editingId)}?cascadeId=${encodeURIComponent(st.cascadeId)}`,
          {
            method: "PUT",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              text: editedText,
              deliverAtMs: Math.round(st.deliverAtMs),
              triggerKind: st.triggerKind || "custom",
              model: selectedModel,
              targetModelName: selectedModelName,
            }),
          }
        );
        const data = await resp.json().catch(() => null);
        if (!resp.ok || !data || data.ok === false) {
          throw new Error((data && data.error) || `HTTP ${resp.status}`);
        }
        const stillOnEditCascade =
          (typeof activeCascadeId === "string" && activeCascadeId)
            ? activeCascadeId === st.cascadeId
            : (!this.cascadeId || this.cascadeId === st.cascadeId);
        if (data.item && stillOnEditCascade) {
          if (!this.cascadeId) this.cascadeId = st.cascadeId;
          const rest = this.items.filter((it) => it.id !== data.item.id);
          this.items = this._sortItems([...rest, data.item]);
          this._reconcileExpandState();
          this.render();
          this._syncAttachMenuBadge();
        }
        dialog?.close("saved");
        if (typeof showToast === "function") showToast(this._tr("已更新定时发送"));
      } else {
        const snap = st.draftSnapshot || { images: [], attachments: [], slashes: [], contextItems: [] };
        const imagesToSend = Array.isArray(snap.images) ? snap.images : [];
        const attachmentsToSend = Array.isArray(snap.attachments) ? snap.attachments : [];
        const sentSlashes = Array.isArray(snap.slashes) ? snap.slashes : [];
        const ctxItems = Array.isArray(snap.contextItems) ? snap.contextItems : [];
        const isNewChat = Boolean(st.isNewChat && !st.cascadeId);
        const sessionToCreate = isNewChat
          ? (st.draftSession || { isPure: true, uri: "", rawId: "outside-of-project", name: this._tr("新对话") })
          : null;
        const targetCascadeId = st.cascadeId;
        const targetDraftScope = isNewChat
          ? String(sessionToCreate?.draftScopeKey || (typeof getActiveDraftScopeKey === "function" ? getActiveDraftScopeKey() : "") || "").trim()
          : (window.MgyDraftsSync
              ? window.MgyDraftsSync.scopeForConversation(targetCascadeId)
              : `conv:${targetCascadeId}`);

        const effectiveText =
          editedText || (attachmentsToSend.length > 0 && !imagesToSend.length ? this._tr("请查收附件") : "");
        const items =
          typeof buildSendItems === "function"
            ? buildSendItems(effectiveText, sentSlashes)
            : effectiveText
              ? [{ text: effectiveText }]
              : [];
        const partitioned =
          typeof partitionMediaAndAttachmentsForSend === "function"
            ? partitionMediaAndAttachmentsForSend(imagesToSend, attachmentsToSend)
            : { mediaPayload: [], mediaAttachmentIds: [], attachmentRefs: [] };

        const payload = {
          deliverAtMs: Math.round(st.deliverAtMs),
          triggerKind: st.triggerKind || "custom",
          text: editedText,
          items,
          model: selectedModel,
          targetModelName: selectedModelName,
        };
        if (isNewChat) {
          const isPure = Boolean(sessionToCreate.isPure);
          payload.createNew = true;
          payload.workspaceUri = isPure ? "" : (sessionToCreate.uri || "");
          payload.projectId = isPure ? "outside-of-project" : (sessionToCreate.rawId || undefined);
          if (sessionToCreate.isCloud) {
            payload.cloud = true;
            if (sessionToCreate.backend) payload.backend = sessionToCreate.backend;
          }
        } else {
          payload.cascadeId = targetCascadeId;
        }
        if (targetDraftScope) payload.draftScopeKey = targetDraftScope;
        if (ctxItems.length > 0) payload.contextItems = ctxItems;
        if (partitioned.mediaPayload.length > 0) payload.media = partitioned.mediaPayload;
        if (partitioned.mediaAttachmentIds.length > 0) payload.mediaAttachmentIds = partitioned.mediaAttachmentIds;
        if (partitioned.attachmentRefs.length > 0) payload.attachments = partitioned.attachmentRefs;

        const resp = await fetch("/gateway/scheduled-prompts", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        const data = await resp.json().catch(() => null);
        if (!resp.ok || !data || data.ok === false) {
          throw new Error((data && data.error) || `HTTP ${resp.status}`);
        }
        if (typeof data.graceWindowSec === "number" && data.graceWindowSec > 0) {
          this.graceWindowSec = data.graceWindowSec;
        }

        const materializedCascadeId = String(data.cascadeId || data.item?.cascadeId || targetCascadeId || "").trim();
        if (isNewChat && materializedCascadeId && st.draftPermMode && window.Phase3?.applyDraftPermissionToCascade) {
          try {
            await window.Phase3.applyDraftPermissionToCascade(materializedCascadeId, st.draftPermMode);
            window.Phase3.localDraftPermissionMode = null;
          } catch (_) {}
        }

        // Clear main composer & synced draft cleanly after scheduling succeeds
        const isStillSameComposer = isNewChat
          ? (!activeCascadeId && (!targetDraftScope || (typeof activeDraftSession !== "undefined" && activeDraftSession?.draftScopeKey === targetDraftScope)))
          : (typeof activeCascadeId === "string" && activeCascadeId === targetCascadeId);
        if (isStillSameComposer) {
          const chatInput = document.getElementById("chat-input");
          if (chatInput) {
            chatInput.value = "";
            chatInput.style.height = "auto";
          }
          if (typeof draftDebounceTimer !== "undefined") clearTimeout(draftDebounceTimer);
          const submittedAttIds = [
            ...partitioned.mediaAttachmentIds,
            ...partitioned.attachmentRefs.map((ref) => (typeof ref === "string" ? ref : ref?.id)).filter(Boolean),
          ];
          if (window.MgyDraftsSync && targetDraftScope) {
            window.MgyDraftsSync.markSentLocal(targetDraftScope, {
              text: effectiveText,
              attachmentIds: submittedAttIds,
            });
          } else if (typeof DraftManager !== "undefined" && targetCascadeId) {
            DraftManager.clear(targetCascadeId);
          }
          if (typeof pendingImages !== "undefined") pendingImages = [];
          if (typeof pendingAttachments !== "undefined") pendingAttachments = [];
          if (typeof renderImagePreviews === "function") renderImagePreviews();
          if (typeof renderDraftConflictBanner === "function") renderDraftConflictBanner("");
          if (typeof clearSelectedSlash === "function") clearSelectedSlash();
          window.Phase3?.consumeContextItems?.();
          if (typeof revokeMediaBlobUrl === "function") {
            for (const img of imagesToSend) if (img?.previewUrl) revokeMediaBlobUrl(img.previewUrl);
            for (const att of attachmentsToSend) if (att?.previewUrl) revokeMediaBlobUrl(att.previewUrl);
          }
          if (!isNewChat && typeof updateChatControls === "function" && typeof isCascadeRunning === "function") {
            updateChatControls(isCascadeRunning(targetCascadeId), null, false);
          }
          window.Phase3?.syncExpandInputButton?.();
          window.Phase3?.syncHoldVoiceUi?.();
        }

        if (isNewChat && materializedCascadeId) {
          const isPure = Boolean(sessionToCreate?.isPure);
          const isCloud = Boolean(sessionToCreate?.isCloud);
          const previewTitle = editedText
            ? (editedText.length > 48 ? `${editedText.slice(0, 45)}...` : editedText)
            : (isPure ? (isCloud ? this._tr("云端对话") : this._tr("新对话")) : (sessionToCreate?.name || this._tr("新对话")));
          if (typeof currentTrajectories !== "undefined" && currentTrajectories) {
            currentTrajectories[materializedCascadeId] = {
              id: materializedCascadeId,
              summary: previewTitle,
              annotations: {},
              status: "CASCADE_RUN_STATUS_IDLE",
              stepCount: 0,
              scheduledCount: 1,
              scheduledNextAtMs: data.item?.deliverAtMs || Math.round(st.deliverAtMs),
              workspaceUris: isPure ? [] : (sessionToCreate?.uri ? [sessionToCreate.uri] : []),
              workspaceName: isPure ? "Chat" : (sessionToCreate?.name || "Chat"),
              cloud: isCloud || undefined,
              lastModifiedTime: new Date().toISOString(),
            };
          }
          try {
            localStorage.setItem(`ag_last_view_${materializedCascadeId}`, Date.now().toString());
          } catch (_) {}
          if (typeof activeDraftSession !== "undefined") {
            activeDraftSession = null;
          }
          dialog?.close("scheduled");
          if (typeof navigateTo === "function") {
            navigateTo("#c=" + materializedCascadeId);
          }
          if (data.item) {
            this.syncFromServer(materializedCascadeId, [data.item]);
          }
          if (typeof loadConversations === "function") {
            loadConversations();
          }
        } else {
          const stillOnCreateCascade =
            (typeof activeCascadeId === "string" && activeCascadeId)
              ? activeCascadeId === targetCascadeId
              : (!this.cascadeId || this.cascadeId === targetCascadeId);
          if (data.item && stillOnCreateCascade) {
            if (!this.cascadeId) this.cascadeId = targetCascadeId;
            const rest = this.items.filter((it) => it.id !== data.item.id);
            this.items = this._sortItems([...rest, data.item]);
            this._reconcileExpandState();
            this.render();
            this._syncAttachMenuBadge();
          }
          dialog?.close("scheduled");
        }
        if (typeof showToast === "function") {
          showToast(this._fmt("已预约定时发送 · {time}", { time: this._formatShortClock(st.deliverAtMs) }));
        }
      }
    } catch (err) {
      this._setModalError(err?.message || this._tr("定时发送操作失败"));
    } finally {
      if (this._modalState) {
        this._modalState.submitting = false;
      }
      if (submitBtn) {
        submitBtn.textContent = this._tr(st.mode === "edit" ? "保存" : "预约");
      }
      this._updateModalCharCountAndSubmitState();
    }
  },

  // --- Detail Preview Modal (#sched-detail-modal) ---
  _bindDetailModalEvents() {
    if (this._detailBound) return;
    const dialog = document.getElementById("sched-detail-modal");
    if (!dialog) return;
    this._detailBound = true;

    // Fallback for Safari (lacking native <dialog closedby="any">):
    // Require BOTH pointerdown and pointerup outside the dialog bounding rect.
    if (!("closedBy" in HTMLDialogElement.prototype)) {
      const outside = (e) => {
        const r = dialog.getBoundingClientRect();
        return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
      };
      let pressedOutside = false;
      dialog.addEventListener("pointerdown", (e) => {
        pressedOutside = outside(e);
      });
      dialog.addEventListener("pointerup", (e) => {
        if (pressedOutside && outside(e)) {
          dialog.close("backdrop");
        }
        pressedOutside = false;
      });
    }

    dialog.addEventListener("click", (e) => {
      if (e.target.closest("[data-sched-detail-close]")) {
        dialog.close("close");
        return;
      }
      const img = e.target.closest("img[data-sched-img-src]");
      if (img) {
        e.stopPropagation();
        const origSrc = img.getAttribute("data-sched-img-src") || img.currentSrc || img.getAttribute("src") || "";
        const thumbSrc = img.getAttribute("data-thumb-url") || img.currentSrc || img.getAttribute("src") || origSrc;
        if (origSrc && typeof ImageViewerManager !== "undefined" && typeof ImageViewerManager.open === "function") {
          ImageViewerManager.open(origSrc, this._tr("图片"), thumbSrc);
        }
        return;
      }
      const actBtn = e.target.closest("[data-sched-detail-act]");
      if (!actBtn) return;
      const act = actBtn.getAttribute("data-sched-detail-act");
      const targetId = actBtn.getAttribute("data-id");
      dialog.close(act || "");
      if (!targetId) return;
      if (act === "send-now") this.sendNow(targetId);
      else if (act === "edit") this.openEditModal(targetId);
      else if (act === "delete") this.remove(targetId);
    });

    dialog.addEventListener("close", () => {
      dialog.returnValue = "";
    });
  },

  openDetailModal(id) {
    const item = this.items.find((it) => String(it.id) === String(id));
    if (!item) return;
    const dialog = document.getElementById("sched-detail-modal");
    const bodyEl = document.getElementById("sched-detail-body");
    const footEl = document.getElementById("sched-detail-foot");
    const titleEl = document.getElementById("sched-detail-title");
    if (!dialog || !bodyEl || !footEl) return;

    this._bindDetailModalEvents();
    if (titleEl) titleEl.textContent = this._tr("定时发送详情");

    const isErr = this._isErrorStatus(item.status);
    const statusCls = item.status === "missed" ? "is-missed" : item.status === "failed" ? "is-failed" : "is-scheduled";
    const statusLabel = this._formatStatusLabel(item.status);
    const timeStr = this.formatTargetClock(item.deliverAtMs);
    const triggerLabel = this._formatTriggerFullLabel(item.triggerKind);
    const modelLabel =
      item.targetModelName ||
      (item.targetModel && typeof modelDisplayName === "function" ? modelDisplayName(item.targetModel) : item.targetModel) ||
      "";
    const attCount = Number(item.attachmentCount || 0);

    const mediaImgs = [];
    if (Array.isArray(item.media) && item.media.length > 0) {
      for (const raw of item.media) {
        const dataSrc = this._safeInlineImageSrc(raw);
        if (!dataSrc) continue;
        mediaImgs.push({ thumb: dataSrc, orig: dataSrc });
      }
    } else {
      for (const u of this._filterImageUrls(item.imageUrls)) {
        const raw = typeof resolveMediaRawUrl === "function" ? resolveMediaRawUrl(u) : u;
        if (!raw) continue;
        const orig = typeof resolveImageOriginalUrl === "function" ? resolveImageOriginalUrl(raw) : raw;
        const thumb = typeof withImagePreviewUrl === "function" ? withImagePreviewUrl(raw, "thumb") : raw;
        if (thumb || orig) mediaImgs.push({ thumb: thumb || orig, orig: orig || thumb });
      }
    }
    const mediaHtml =
      mediaImgs.length > 0
        ? `<div class="sched-detail-media">${mediaImgs
            .map(({ thumb, orig }) => `<img src="${this._esc(thumb)}" data-sched-img-src="${this._esc(orig)}" data-thumb-url="${this._esc(thumb)}" alt="attachment" />`)
            .join("")}</div>`
        : "";

    const errorBlockHtml =
      isErr && item.lastError
        ? `<div class="sched-detail-error">
            <div class="sched-detail-error-label">${this._esc(this._tr("错误信息"))}</div>
            <div class="sched-detail-error-msg" data-i18n-skip="1">${this._esc(item.lastError)}</div>
          </div>`
        : "";

    bodyEl.innerHTML = `
      <div class="sched-detail-meta-grid">
        <div class="sched-detail-meta-row">
          <span class="sched-detail-meta-k">${this._esc(this._tr("状态"))}</span>
          <span class="sched-time-badge ${statusCls}">${this._esc(statusLabel)}</span>
        </div>
        <div class="sched-detail-meta-row">
          <span class="sched-detail-meta-k">${this._esc(this._tr("目标时间"))}</span>
          <span class="sched-detail-meta-v" data-i18n-skip="1">${this._esc(timeStr)}</span>
        </div>
        <div class="sched-detail-meta-row">
          <span class="sched-detail-meta-k">${this._esc(this._tr("触发方式"))}</span>
          <span class="sched-detail-meta-v">${this._esc(triggerLabel)}</span>
        </div>
        ${
          modelLabel
            ? `<div class="sched-detail-meta-row">
                <span class="sched-detail-meta-k">${this._esc(this._tr("模型"))}</span>
                <span class="sched-detail-meta-v" data-i18n-skip="1">${this._esc(modelLabel)}</span>
              </div>`
            : ""
        }
        ${
          attCount > 0
            ? `<div class="sched-detail-meta-row">
                <span class="sched-detail-meta-k">📎</span>
                <span class="sched-detail-meta-v">${this._esc(this._fmt("{n} 个附件已锁定", { n: attCount }))}</span>
              </div>`
            : ""
        }
      </div>
      ${errorBlockHtml}
      ${mediaHtml}
      <div class="sched-detail-prompt" data-i18n-skip="1">${this._esc(item.text || "")}</div>
    `;

    const safeId = this._esc(item.id);
    footEl.innerHTML = `
      <button type="button" class="sched-detail-btn is-danger" data-sched-detail-act="delete" data-id="${safeId}">${this._esc(this._tr("取消定时"))}</button>
      <div class="sched-detail-foot-right">
        <button type="button" class="sched-detail-btn" data-sched-detail-act="edit" data-id="${safeId}">${this._esc(this._tr("编辑改期"))}</button>
        <button type="button" class="sched-detail-btn is-primary" data-sched-detail-act="send-now" data-id="${safeId}">${this._esc(this._tr("立即发送"))}</button>
      </div>
    `;

    if (!dialog.open) {
      dialog.showModal();
    }
  },

  // --- `+` Attachment Menu (#composer-attach-menu) ---
  _syncAttachMenuBadge() {
    if (!this._attachMenuEl || !this._attachMenuOpen) return;
    const badge = this._attachMenuEl.querySelector(".mgy-attach-sched-badge");
    if (!badge) return;
    const cnt = this.items.length;
    if (cnt > 0) {
      badge.textContent = String(cnt);
      badge.classList.remove("hidden");
    } else {
      badge.textContent = "";
      badge.classList.add("hidden");
    }
  },

  closeAttachMenu() {
    this._attachMenuOpen = false;
    if (this._attachMenuCleanup) {
      this._attachMenuCleanup();
      this._attachMenuCleanup = null;
    }
    if (this._attachMenuEl) {
      this._attachMenuEl.classList.add("hidden");
    }
    const btn = document.getElementById("btn-add-image");
    btn?.setAttribute("aria-expanded", "false");
  },

  toggleAttachMenu(anchorEl) {
    if (this._attachMenuOpen) {
      this.closeAttachMenu();
      return;
    }
    const anchor = anchorEl || document.getElementById("btn-add-image");
    if (!anchor) return;

    let menu = document.getElementById("composer-attach-menu");
    if (!menu) {
      menu = document.createElement("div");
      menu.id = "composer-attach-menu";
      menu.className = "mgy-attach-menu hidden";
      menu.setAttribute("role", "menu");
      document.body.appendChild(menu);
    }
    this._attachMenuEl = menu;

    const hasCascade = Boolean(typeof activeCascadeId === "string" && activeCascadeId);
    const hasDraftSession = Boolean(!hasCascade && typeof activeDraftSession !== "undefined" && activeDraftSession);
    const canSchedule = hasCascade || hasDraftSession;
    const schedCount = hasCascade ? this.items.length : 0;
    const schedSub = canSchedule ? this._tr("当前对话单次定时") : this._tr("发送首条消息后可用");

    menu.innerHTML = `
      <button type="button" class="mgy-attach-menu-item" role="menuitem" data-attach-act="files">
        <span class="mgy-attach-menu-icon is-neutral" aria-hidden="true">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"></path>
          </svg>
        </span>
        <span class="mgy-attach-menu-text">
          <span class="mgy-attach-menu-title">${this._esc(this._tr("图片与附件"))}</span>
          <span class="mgy-attach-menu-sub">${this._esc(this._tr("照片、文档或音视频"))}</span>
        </span>
      </button>
      <button type="button" class="mgy-attach-menu-item" role="menuitem" data-attach-act="mention">
        <span class="mgy-attach-menu-icon is-teal" aria-hidden="true">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="4"></circle>
            <path d="M16 8v5a3 3 0 0 0 6 0v-1a10 10 0 1 0-3.92 7.94"></path>
          </svg>
        </span>
        <span class="mgy-attach-menu-text">
          <span class="mgy-attach-menu-title">${this._esc(this._tr("@ 引用上下文"))}</span>
          <span class="mgy-attach-menu-sub">${this._esc(this._tr("文件、目录或历史会话"))}</span>
        </span>
      </button>
      <div class="mgy-attach-menu-divider" role="separator"></div>
      <button type="button" class="mgy-attach-menu-item${canSchedule ? "" : " is-disabled"}" role="menuitem" data-attach-act="schedule"${canSchedule ? "" : " disabled aria-disabled=\"true\""}>
        <span class="mgy-attach-menu-icon is-indigo" aria-hidden="true">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="9"></circle>
            <polyline points="12 7 12 12 15.5 14"></polyline>
          </svg>
        </span>
        <span class="mgy-attach-menu-text">
          <span class="mgy-attach-menu-title-row">
            <span class="mgy-attach-menu-title">${this._esc(this._tr("定时发送"))}</span>
            <span class="mgy-attach-sched-badge${schedCount > 0 ? "" : " hidden"}">${schedCount > 0 ? schedCount : ""}</span>
          </span>
          <span class="mgy-attach-menu-sub">${this._esc(schedSub)}</span>
        </span>
      </button>
    `;

    menu.classList.remove("hidden");
    const rect = anchor.getBoundingClientRect();
    const menuW = Math.min(260, window.innerWidth - 24);
    menu.style.width = `${menuW}px`;
    const isRtl = document.documentElement.dir === "rtl";
    const rawLeft = isRtl ? rect.right - menuW : rect.left;
    const left = Math.max(12, Math.min(rawLeft, window.innerWidth - menuW - 12));
    const bottom = Math.max(16, window.innerHeight - rect.top + 8);
    menu.style.left = `${left}px`;
    menu.style.bottom = `${bottom}px`;

    this._attachMenuOpen = true;
    anchor.setAttribute("aria-expanded", "true");

    const onMenuClick = (e) => {
      const itemBtn = e.target.closest("[data-attach-act]");
      if (!itemBtn || itemBtn.disabled) return;
      e.stopPropagation();
      const act = itemBtn.getAttribute("data-attach-act");
      this.closeAttachMenu();
      if (act === "files") {
        document.getElementById("image-file-input")?.click();
      } else if (act === "mention") {
        window.Phase3?.openMentionPicker?.("", { manual: true });
      } else if (act === "schedule") {
        this.openCreateModal();
      }
    };
    const onDocPointerDown = (e) => {
      if (!this._attachMenuOpen) return;
      if (menu.contains(e.target) || anchor.contains(e.target)) return;
      this.closeAttachMenu();
    };
    const onKeyDown = (e) => {
      if (e.key === "Escape" && this._attachMenuOpen) {
        e.stopPropagation();
        this.closeAttachMenu();
      }
    };
    const onResize = () => {
      if (this._attachMenuOpen) this.closeAttachMenu();
    };

    menu.addEventListener("click", onMenuClick);
    document.addEventListener("pointerdown", onDocPointerDown, true);
    document.addEventListener("keydown", onKeyDown, true);
    window.addEventListener("resize", onResize);

    this._attachMenuCleanup = () => {
      menu.removeEventListener("click", onMenuClick);
      document.removeEventListener("pointerdown", onDocPointerDown, true);
      document.removeEventListener("keydown", onKeyDown, true);
      window.removeEventListener("resize", onResize);
    };
  },
};

if (typeof window !== "undefined") {
  window.ScheduledQueueManager = ScheduledQueueManager;
  if (typeof window.addEventListener === "function") {
    window.addEventListener("mgy:languagechange", () => {
      ScheduledQueueManager._lastRenderSig = "";
      ScheduledQueueManager._lastListSig = "";
      ScheduledQueueManager.render();
    });
  }
}
