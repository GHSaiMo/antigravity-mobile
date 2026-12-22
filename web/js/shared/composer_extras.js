// web/js/shared/composer_extras.js — Audio Clip Recorder (MediaRecorder) + Chat Drag-and-Drop Upload

(function () {
  "use strict";

  function tr(str) {
    return typeof window.t === "function" ? window.t(str) : str;
  }

  function ensureStyles() {
    if (document.getElementById("mgy-composer-extras-styles")) return;
    const style = document.createElement("style");
    style.id = "mgy-composer-extras-styles";
    style.textContent = `
      .mgy-drop-overlay {
        position: absolute; inset: 10px; z-index: 80;
        border-radius: 18px;
        border: 2px dashed var(--ios-blue, #0a84ff);
        background: rgba(10, 132, 255, 0.14);
        backdrop-filter: blur(10px); -webkit-backdrop-filter: blur(10px);
        display: flex; flex-direction: column; align-items: center; justify-content: center;
        gap: 8px; pointer-events: none; color: var(--ios-label, #fff);
        animation: mgyDropIn 0.14s ease-out;
      }
      @keyframes mgyDropIn { from { opacity: 0; transform: scale(0.98); } to { opacity: 1; transform: scale(1); } }
      .mgy-drop-title { font-size: 16px; font-weight: 600; }
      .mgy-drop-sub { font-size: 12.5px; color: var(--ios-secondary-label); }

      .mgy-audio-rec-bar {
        display: flex; align-items: center; gap: 10px;
        margin: 0 10px 8px; padding: 9px 12px;
        border-radius: 14px;
        background: var(--ios-surface-elevated, rgba(28,28,30,0.92));
        border: 0.5px solid rgba(255, 69, 58, 0.45);
        box-shadow: 0 6px 20px rgba(0,0,0,0.22);
      }
      .mgy-audio-rec-dot {
        width: 9px; height: 9px; border-radius: 50%;
        background: #ff453a; flex-shrink: 0;
        animation: mgyRecPulse 1.1s infinite ease-in-out;
      }
      .mgy-audio-rec-dot.paused { animation: none; opacity: 0.45; }
      @keyframes mgyRecPulse { 0%, 100% { opacity: 1; transform: scale(1); } 50% { opacity: 0.35; transform: scale(0.85); } }
      .mgy-audio-rec-time {
        font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
        font-variant-numeric: tabular-nums; font-size: 13px; font-weight: 600;
        min-width: 44px; color: var(--ios-label);
      }
      .mgy-audio-rec-meter {
        flex: 1; height: 6px; border-radius: 3px;
        background: rgba(128,128,128,0.22); overflow: hidden;
      }
      .mgy-audio-rec-meter-fill {
        height: 100%; width: 6%; border-radius: 3px;
        background: linear-gradient(90deg, #30d158, #ff9f0a, #ff453a);
        transition: width 0.08s linear;
      }
      .mgy-audio-rec-btn {
        border: none; border-radius: 8px; padding: 5px 10px;
        font-size: 12px; font-weight: 600; cursor: pointer;
        background: rgba(128,128,128,0.18); color: var(--ios-label);
      }
      .mgy-audio-rec-btn.danger { color: #ff453a; }
      .mgy-audio-rec-btn.primary { background: var(--ios-blue, #0a84ff); color: #fff; }
    `;
    document.head.appendChild(style);
  }

  // ---------------------------------------------------------------------------
  // 1. Audio Clip Recorder
  // ---------------------------------------------------------------------------
  let mediaRecorder = null;
  let mediaStream = null;
  let audioCtx = null;
  let audioSource = null;
  let analyser = null;
  let levelRaf = 0;
  let timerInterval = 0;
  let recordedChunks = [];
  let elapsedSec = 0;
  let isPaused = false;
  let cancelled = false;
  let isStarting = false;

  function formatDuration(sec) {
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }

  function pickAudioMime() {
    if (typeof MediaRecorder === "undefined" || !MediaRecorder.isTypeSupported) return "";
    const candidates = [
      "audio/mp4",
      "audio/webm;codecs=opus",
      "audio/webm",
      "audio/ogg;codecs=opus",
    ];
    return candidates.find((m) => MediaRecorder.isTypeSupported(m)) || "";
  }

  function cleanupRecorderUI() {
    if (levelRaf) {
      cancelAnimationFrame(levelRaf);
      levelRaf = 0;
    }
    if (timerInterval) {
      clearInterval(timerInterval);
      timerInterval = 0;
    }
    if (audioSource) {
      try { audioSource.disconnect(); } catch (_) {}
      audioSource = null;
    }
    if (audioCtx) {
      try { audioCtx.close(); } catch (_) {}
      audioCtx = null;
      analyser = null;
    }
    if (mediaStream) {
      mediaStream.getTracks().forEach((t) => {
        try { t.stop(); } catch (_) {}
      });
      mediaStream = null;
    }
    mediaRecorder = null;
    isPaused = false;
    document.getElementById("mgy-audio-rec-bar")?.remove();
  }

  async function startAudioClipRecording() {
    if (isStarting) return;
    if (mediaRecorder) {
      stopAudioClipRecording(false);
      return;
    }
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia || typeof MediaRecorder === "undefined") {
      window.showToast?.(tr("当前浏览器不支持录音附件（需要 HTTPS 或 localhost）"), 3000);
      return;
    }
    ensureStyles();
    cancelled = false;
    isStarting = true;
    let stream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch (err) {
      isStarting = false;
      window.showToast?.(tr("无法获取麦克风权限：") + (err?.message || ""), 3000);
      return;
    }
    isStarting = false;
    if (cancelled || mediaRecorder) {
      stream.getTracks().forEach((t) => { try { t.stop(); } catch (_) {} });
      return;
    }
    mediaStream = stream;

    const mimeType = pickAudioMime();
    recordedChunks = [];
    elapsedSec = 0;
    isPaused = false;

    try {
      mediaRecorder = mimeType ? new MediaRecorder(mediaStream, { mimeType }) : new MediaRecorder(mediaStream);
    } catch (err) {
      cleanupRecorderUI();
      window.showToast?.(tr("初始化录音器失败：") + (err?.message || ""), 3000);
      return;
    }

    mediaRecorder.ondataavailable = (ev) => {
      if (ev.data && ev.data.size > 0) recordedChunks.push(ev.data);
    };

    mediaRecorder.onerror = () => {
      cancelled = true;
      stopAudioClipRecording(true);
    };

    mediaRecorder.onstop = () => {
      const wasCancelled = cancelled;
      const chunks = recordedChunks.slice();
      const recMime = mediaRecorder?.mimeType || mimeType || "audio/webm";
      cleanupRecorderUI();
      if (wasCancelled || !chunks.length) return;

      const ext = recMime.includes("mp4") ? "m4a" : recMime.includes("ogg") ? "ogg" : "webm";
      const stamp = new Date().toISOString().replace(/[:.]/g, "-").slice(0, 19);
      const blob = new Blob(chunks, { type: recMime });
      const file = new File([blob], `voice-clip-${stamp}.${ext}`, { type: recMime });
      if (typeof window.handleFilesSelected === "function") {
        window.handleFilesSelected([file]);
        window.showToast?.(tr("语音片段已添加到附件"));
      }
    };

    // Mount inline recorder bar right above input bar
    const inputBar = document.querySelector(".ios-input-bar");
    const bar = document.createElement("div");
    bar.id = "mgy-audio-rec-bar";
    bar.className = "mgy-audio-rec-bar";
    bar.innerHTML = `
      <span class="mgy-audio-rec-dot" id="mgy-rec-dot"></span>
      <span class="mgy-audio-rec-time" id="mgy-rec-time">00:00</span>
      <div class="mgy-audio-rec-meter"><div class="mgy-audio-rec-meter-fill" id="mgy-rec-meter"></div></div>
      <button type="button" class="mgy-audio-rec-btn" id="mgy-rec-pause">${tr("暂停")}</button>
      <button type="button" class="mgy-audio-rec-btn danger" id="mgy-rec-cancel">${tr("取消")}</button>
      <button type="button" class="mgy-audio-rec-btn primary" id="mgy-rec-done">${tr("完成")}</button>
    `;
    if (inputBar && inputBar.parentNode) {
      inputBar.parentNode.insertBefore(bar, inputBar);
    }

    const timeEl = bar.querySelector("#mgy-rec-time");
    const dotEl = bar.querySelector("#mgy-rec-dot");
    const meterEl = bar.querySelector("#mgy-rec-meter");
    const pauseBtn = bar.querySelector("#mgy-rec-pause");

    pauseBtn.onclick = () => {
      if (!mediaRecorder) return;
      if (isPaused) {
        try { mediaRecorder.resume(); } catch (_) {}
        isPaused = false;
        dotEl.classList.remove("paused");
        pauseBtn.textContent = tr("暂停");
      } else {
        try { mediaRecorder.pause(); } catch (_) {}
        isPaused = true;
        dotEl.classList.add("paused");
        pauseBtn.textContent = tr("继续");
      }
    };
    bar.querySelector("#mgy-rec-cancel").onclick = () => stopAudioClipRecording(true);
    bar.querySelector("#mgy-rec-done").onclick = () => stopAudioClipRecording(false);

    // Real-time input level meter
    try {
      const AC = window.AudioContext || window.webkitAudioContext;
      if (AC) {
        audioCtx = new AC();
        if (audioCtx.state === "suspended" && typeof audioCtx.resume === "function") {
          audioCtx.resume().catch(() => {});
        }
        const src = audioCtx.createMediaStreamSource(mediaStream);
        audioSource = src;
        analyser = audioCtx.createAnalyser();
        analyser.fftSize = 256;
        src.connect(analyser);
        const buf = new Uint8Array(analyser.frequencyBinCount);
        const tick = () => {
          if (!analyser || !meterEl) return;
          if (!isPaused) {
            analyser.getByteTimeDomainData(buf);
            let sum = 0;
            for (let i = 0; i < buf.length; i++) {
              const v = (buf[i] - 128) / 128;
              sum += v * v;
            }
            const rms = Math.sqrt(sum / buf.length);
            const pct = Math.min(100, Math.max(6, Math.round(rms * 340)));
            meterEl.style.width = `${pct}%`;
          }
          levelRaf = requestAnimationFrame(tick);
        };
        levelRaf = requestAnimationFrame(tick);
      }
    } catch (_) {}

    timerInterval = setInterval(() => {
      if (isPaused) return;
      elapsedSec += 1;
      if (timeEl) timeEl.textContent = formatDuration(elapsedSec);
    }, 1000);

    try {
      mediaRecorder.start(250);
    } catch (err) {
      cleanupRecorderUI();
      window.showToast?.(tr("启动录音失败：") + (err?.message || ""), 3000);
    }
  }

  function stopAudioClipRecording(cancel) {
    cancelled = Boolean(cancel);
    if (mediaRecorder && mediaRecorder.state !== "inactive") {
      try {
        mediaRecorder.stop();
        return;
      } catch (_) {}
    }
    cleanupRecorderUI();
  }

  function injectAudioClipButton() {
    const addBtn = document.getElementById("btn-add-image");
    if (!addBtn || document.getElementById("btn-record-audio-clip")) return;
    const btn = document.createElement("button");
    btn.id = "btn-record-audio-clip";
    btn.type = "button";
    btn.className = "chip-pill chip-add-image";
    btn.title = tr("录制语音片段附件");
    btn.setAttribute("aria-label", tr("录制语音片段附件"));
    btn.innerHTML = `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3Z"></path><path d="M19 10v2a7 7 0 0 1-14 0v-2"></path><line x1="12" y1="19" x2="12" y2="22"></line></svg>`;
    btn.onclick = () => startAudioClipRecording();
    addBtn.insertAdjacentElement("afterend", btn);
  }

  // ---------------------------------------------------------------------------
  // 2. Drag-and-Drop File Upload on Chat View
  // ---------------------------------------------------------------------------
  function initDragAndDropUpload() {
    const chatView = document.getElementById("view-chat");
    if (!chatView || chatView._mgyDragBound) return;
    chatView._mgyDragBound = true;
    ensureStyles();

    let dragDepth = 0;
    let overlayEl = null;

    const showOverlay = () => {
      if (overlayEl) return;
      overlayEl = document.createElement("div");
      overlayEl.className = "mgy-drop-overlay";
      overlayEl.innerHTML = `
        <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="17 8 12 3 7 8"></polyline><line x1="12" y1="3" x2="12" y2="15"></line></svg>
        <div class="mgy-drop-title">${tr("松开添加附件到当前会话")}</div>
        <div class="mgy-drop-sub">${tr("支持图片、文档、代码文件及音视频（音视频最高 200 MB）")}</div>
      `;
      chatView.appendChild(overlayEl);
    };

    const hideOverlay = () => {
      dragDepth = 0;
      overlayEl?.remove();
      overlayEl = null;
    };

    const hasFiles = (e) => {
      const types = e.dataTransfer?.types;
      return Boolean(types && Array.from(types).includes("Files"));
    };

    chatView.addEventListener("dragenter", (e) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      dragDepth += 1;
      showOverlay();
    });

    chatView.addEventListener("dragover", (e) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "copy";
    });

    chatView.addEventListener("dragleave", (e) => {
      if (!overlayEl) return;
      dragDepth = Math.max(0, dragDepth - 1);
      if (dragDepth === 0) hideOverlay();
    });

    chatView.addEventListener("drop", (e) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      const files = e.dataTransfer?.files;
      hideOverlay();
      if (files && files.length > 0 && typeof window.handleFilesSelected === "function") {
        window.handleFilesSelected(files);
      }
    });
  }

  function init() {
    injectAudioClipButton();
    initDragAndDropUpload();
  }

  if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
    window.addEventListener("pagehide", () => {
      stopAudioClipRecording(true);
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }

  window.MgyComposerExtras = {
    startAudioClipRecording,
    stopAudioClipRecording,
  };
})();
