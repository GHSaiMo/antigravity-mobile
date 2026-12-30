    // --- 5. Suggested Responses (hides when input focused, drafting, or dismissed) ---
    syncStreamData(data) {
      if (!data) return;
      const isRunning = data.status === "CASCADE_RUN_STATUS_RUNNING";
      const incoming = !isRunning && Array.isArray(data.suggestedResponses) ? data.suggestedResponses : [];
      const incomingSource = incoming.length > 0 ? (data.suggestedResponseSource || "native") : "";
      if (this.dismissedPredictedSuggestion && incoming[0] !== this.dismissedPredictedSuggestion) {
        this.dismissedPredictedSuggestion = null;
      }
      this.suggestedResponses = incoming;
      this.suggestedResponseSource = incomingSource;
      this.renderSuggestedResponses();
    },

    bindSuggestedResponsesVisibility() {
      const inputEl = document.getElementById("chat-input");
      if (inputEl) {
        inputEl.addEventListener("input", () => this.renderSuggestedResponses());
      }
      window.addEventListener("resize", () => {
        if (this._suggestResizeRaf) return;
        if (typeof requestAnimationFrame === "function") {
          this._suggestResizeRaf = requestAnimationFrame(() => {
            this._suggestResizeRaf = 0;
            this.syncSuggestedChipMaxWidth();
          });
        } else {
          this.syncSuggestedChipMaxWidth();
        }
      }, { passive: true });
    },

    syncSuggestedChipMaxWidth() {
      const bar = document.getElementById("suggested-responses-bar");
      const qaBar = document.getElementById("quick-actions-bar");
      const addBtn = document.getElementById("btn-add-image");
      if (!bar || !qaBar || !addBtn) return;
      const barW = qaBar.clientWidth || 0;
      if (barW <= 0) return;
      const cs = window.getComputedStyle(qaBar);
      const padL = parseFloat(cs.paddingLeft) || 0;
      const padR = parseFloat(cs.paddingRight) || 0;
      const addW = addBtn.offsetWidth || 34;
      // 8px gap after +, 6px right clearance for dismiss badge; extends past model pill before wrapping
      const maxW = Math.max(180, Math.floor(barW - padL - padR - addW - 14));
      bar.style.setProperty("--suggest-max-w", `${maxW}px`);
    },

    renderSuggestedResponses() {
      const bar = document.getElementById("suggested-responses-bar");
      if (!bar) return;
      const inputEl = document.getElementById("chat-input");
      const hasDraft = Boolean(inputEl && inputEl.value.trim().length > 0);
      const hasStagedDraft = Boolean(
        (typeof pendingImages !== "undefined" && Array.isArray(pendingImages) && pendingImages.length > 0) ||
        (typeof pendingAttachments !== "undefined" && Array.isArray(pendingAttachments) && pendingAttachments.length > 0) ||
        (typeof getSelectedSlashCommands === "function" && getSelectedSlashCommands().length > 0) ||
        (Array.isArray(this.contextItems) && this.contextItems.length > 0)
      );
      const interactionEl = document.getElementById("interaction-card-container");
      const hasPendingInteraction = Boolean(
        (typeof currentPendingInteraction !== "undefined" && currentPendingInteraction) ||
        (interactionEl && !interactionEl.classList.contains("hidden") && interactionEl.childElementCount > 0)
      );
      const proceedEl = document.getElementById("btn-proceed");
      const continueEl = document.getElementById("btn-continue");
      const hasPrimaryAction = Boolean(
        (typeof currentCanProceed !== "undefined" && currentCanProceed) ||
        (proceedEl && !proceedEl.classList.contains("hidden")) ||
        (continueEl && !continueEl.classList.contains("hidden"))
      );
      const isRunning = typeof isCascadeRunning === "function" && isCascadeRunning(activeCascadeId);
      const isPredicted = this.suggestedResponseSource === "predicted";
      const visible = (!hasDraft && !hasStagedDraft && !hasPendingInteraction && !hasPrimaryAction && !isRunning)
        ? this.suggestedResponses.filter((text) => text && text.trim().length > 0 && text !== this.dismissedPredictedSuggestion)
        : [];
      if (visible.length === 0) {
        if (!bar.classList.contains("hidden")) bar.classList.add("hidden");
        if (bar.innerHTML) bar.innerHTML = "";
        this._lastSuggestRenderSig = "empty";
        return;
      }
      const nextSig = `${isPredicted ? "p" : "n"}|${visible.join("\x1f")}`;
      if (nextSig === this._lastSuggestRenderSig && !bar.classList.contains("hidden")) {
        return;
      }
      this._lastSuggestRenderSig = nextSig;
      this.syncSuggestedChipMaxWidth();
      bar.classList.remove("hidden");
      const sparkleSvg = isPredicted
        ? `<svg class="p3-suggest-sparkle" width="12" height="12" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2l2.2 6.8L21 11l-6.8 2.2L12 20l-2.2-6.8L3 11l6.8-2.2L12 2z"/></svg>`
        : "";
      const dismissAria = typeof t === "function" ? t("关闭建议") : "关闭建议";
      bar.innerHTML = visible.map((text, idx) => `
        <div class="suggest-chip${isPredicted ? " is-predicted" : ""}">
          <div class="suggest-chip-progress-wrap" aria-hidden="true"><div class="suggest-chip-progress-fill"></div></div>
          <button type="button" class="suggest-chip-main" data-i18n-skip="1" data-suggest-idx="${idx}" title="${escapeHtml(text)}">${sparkleSvg}<span>${escapeHtml(text)}</span></button>
          <button type="button" class="suggest-chip-clear" data-suggest-dismiss="${idx}" aria-label="${escapeHtml(dismissAria)}">&times;</button>
        </div>`).join("");

      const HOLD_GRACE_MS = 180;
      const HOLD_FILL_MS = 1020; // 180 + 1020 = 1200ms (1.2s)
      const MOVE_SLOP_PX = 10;

      const fillSuggestion = (text) => {
        if (!text || !inputEl) return;
        this.dismissedPredictedSuggestion = text;
        inputEl.value = text;
        inputEl.dispatchEvent(new Event("input", { bubbles: true }));
        inputEl.focus();
        this.renderSuggestedResponses();
      };

      const sendSuggestionDirectly = (text) => {
        if (!text || !inputEl) return;
        inputEl.value = text;
        this.suggestedResponses = [];
        this.suggestedResponseSource = "";
        this.dismissedPredictedSuggestion = null;
        this.renderSuggestedResponses();
        sendMessage?.();
      };

      bar.querySelectorAll("[data-suggest-idx]").forEach((btn) => {
        const chipEl = btn.closest(".suggest-chip");
        const fillEl = chipEl?.querySelector(".suggest-chip-progress-fill");
        const text = visible[Number(btn.getAttribute("data-suggest-idx"))];
        let activePointerId = null;
        let startX = 0;
        let startY = 0;
        let graceTimer = 0;
        let sendTimer = 0;
        let engaged = false;
        let completed = false;
        let moved = false;

        const resetProgress = (animated) => {
          if (graceTimer) { clearTimeout(graceTimer); graceTimer = 0; }
          if (sendTimer) { clearTimeout(sendTimer); sendTimer = 0; }
          chipEl?.classList.remove("is-holding");
          if (fillEl) {
            fillEl.style.transition = animated ? "transform 160ms ease-out" : "none";
            fillEl.style.transform = "scaleX(0)";
          }
        };

        btn.addEventListener("contextmenu", (e) => e.preventDefault());

        btn.addEventListener("pointerdown", (e) => {
          if (e.pointerType === "mouse" && e.button !== 0) return;
          activePointerId = e.pointerId;
          startX = e.clientX;
          startY = e.clientY;
          engaged = false;
          completed = false;
          moved = false;
          resetProgress(false);

          graceTimer = setTimeout(() => {
            graceTimer = 0;
            if (activePointerId === null || moved || completed) return;
            engaged = true;
            chipEl?.classList.add("is-holding");
            if (fillEl) {
              fillEl.style.transition = "none";
              fillEl.style.transform = "scaleX(0)";
              void fillEl.offsetWidth;
              fillEl.style.transition = `transform ${HOLD_FILL_MS}ms linear`;
              fillEl.style.transform = "scaleX(1)";
            }
            sendTimer = setTimeout(() => {
              sendTimer = 0;
              if (activePointerId === null || moved) return;
              completed = true;
              activePointerId = null;
              chipEl?.classList.remove("is-holding");
              try { navigator.vibrate?.(20); } catch (_) {}
              sendSuggestionDirectly(text);
            }, HOLD_FILL_MS);
          }, HOLD_GRACE_MS);
        });

        btn.addEventListener("pointermove", (e) => {
          if (activePointerId !== e.pointerId) return;
          const dx = e.clientX - startX;
          const dy = e.clientY - startY;
          if (Math.hypot(dx, dy) > MOVE_SLOP_PX) {
            moved = true;
            activePointerId = null;
            resetProgress(true);
          }
        });

        const endPointer = (e, isCancel) => {
          if (activePointerId !== e.pointerId) return;
          activePointerId = null;
          if (completed) return;
          const wasEngaged = engaged;
          const wasMoved = moved;
          resetProgress(wasEngaged);
          if (!isCancel && !wasMoved && !wasEngaged) {
            fillSuggestion(text);
          }
        };

        btn.addEventListener("pointerup", (e) => endPointer(e, false));
        btn.addEventListener("pointercancel", (e) => endPointer(e, true));
        btn.addEventListener("pointerleave", (e) => {
          if (e.pointerType === "mouse") endPointer(e, true);
        });
        btn.addEventListener("keydown", (e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            fillSuggestion(text);
          }
        });
      });
      bar.querySelectorAll("[data-suggest-dismiss]").forEach((btn) => {
        btn.addEventListener("click", (e) => {
          e.stopPropagation();
          const idx = Number(btn.getAttribute("data-suggest-dismiss"));
          const chosen = visible[idx] || visible[0] || null;
          this.dismissedPredictedSuggestion = chosen;
          if (chosen && this.suggestedResponses.length > 1) {
            this.suggestedResponses = this.suggestedResponses.filter((s) => s !== chosen);
          }
          this.renderSuggestedResponses();
        });
      });
    },

    // --- 6. Long-Press Right Voice Button -> Streaming Dictation ---
    bindDictationLongPress() {
      const btn = document.getElementById("btn-send");
      if (btn) {
        let timer = 0;
        let holding = false;
        let startX = 0;
        let startY = 0;

        const canDictate = () => {
          const inputEl = document.getElementById("chat-input");
          const hasText = inputEl && inputEl.value.trim().length > 0;
          const isRunning = typeof isCascadeRunning === "function" && isCascadeRunning(activeCascadeId);
          return !hasText && !isRunning;
        };

        btn.addEventListener("touchstart", (e) => {
          if (!canDictate()) return;
          holding = false;
          const touch = e.touches && e.touches[0];
          startX = touch ? touch.clientX : 0;
          startY = touch ? touch.clientY : 0;
          timer = setTimeout(() => {
            holding = true;
            this.startDictation({ source: "voice_btn", isHold: true });
          }, 450);
        }, { passive: true });
        btn.addEventListener("touchmove", (e) => {
          if (!timer || holding) return;
          const touch = e.touches && e.touches[0];
          if (!touch) return;
          if (Math.hypot(touch.clientX - startX, touch.clientY - startY) > 12) {
            clearTimeout(timer);
            timer = 0;
          }
        }, { passive: true });
        btn.addEventListener("touchend", () => {
          clearTimeout(timer);
          timer = 0;
          if (holding) {
            holding = false;
            this.stopDictation();
          }
        });
        btn.addEventListener("touchcancel", () => {
          clearTimeout(timer);
          timer = 0;
          if (holding) {
            holding = false;
            this.stopDictation();
          }
        });
      }

      this._bindWeChatHoldVoiceUi();
      this.syncHoldVoiceUi();
    },

    _bindWeChatHoldVoiceUi() {
      const overlay = document.getElementById("hold-voice-overlay");
      const chatInput = document.getElementById("chat-input");
      const inlineMic = document.getElementById("btn-inline-mic");
      const expandMic = document.getElementById("btn-expand-mic");
      const doneBtn = document.getElementById("btn-dictation-done");

      if (doneBtn && !doneBtn.dataset.boundDictateDone) {
        doneBtn.dataset.boundDictateDone = "1";
        doneBtn.addEventListener("click", (e) => {
          e.preventDefault();
          e.stopPropagation();
          this.stopDictation();
        });
      }

      if (overlay && chatInput && !overlay.dataset.boundHoldVoice) {
        overlay.dataset.boundHoldVoice = "1";
        let activePointerId = null;
        let startX = 0;
        let startY = 0;
        let holdTimer = 0;
        let triggeredHold = false;
        let movedBeforeTrigger = false;

        const clearHoldTimer = () => {
          if (holdTimer) {
            clearTimeout(holdTimer);
            holdTimer = 0;
          }
        };

        overlay.addEventListener("contextmenu", (e) => e.preventDefault());

        overlay.addEventListener("pointerdown", (e) => {
          if (e.pointerType === "mouse" && e.button !== 0) return;
          if (activePointerId !== null) return;
          activePointerId = e.pointerId;
          startX = e.clientX;
          startY = e.clientY;
          triggeredHold = false;
          movedBeforeTrigger = false;
          clearHoldTimer();
          try { overlay.setPointerCapture?.(e.pointerId); } catch (_) {}
          holdTimer = setTimeout(() => {
            holdTimer = 0;
            if (activePointerId === null || movedBeforeTrigger) return;
            triggeredHold = true;
            this._inputBoxHoldActive = true;
            this.startDictation({ source: "input_box", isHold: true });
          }, 280);
        });

        overlay.addEventListener("pointermove", (e) => {
          if (e.pointerId !== activePointerId) return;
          const dx = e.clientX - startX;
          const dy = e.clientY - startY;
          if (!triggeredHold) {
            if (Math.hypot(dx, dy) > 16) {
              movedBeforeTrigger = true;
              clearHoldTimer();
            }
          } else {
            const shouldCancel = dy < -96;
            if (this._dictateCancelling !== shouldCancel) {
              this._dictateCancelling = shouldCancel;
              triggerHaptic?.("light");
              this.syncDictationVisuals();
            }
          }
        });

        const finishOverlayGesture = (e, cancelledBySystem) => {
          if (e.pointerId !== activePointerId) return;
          activePointerId = null;
          clearHoldTimer();
          try { overlay.releasePointerCapture?.(e.pointerId); } catch (_) {}
          const wasHold = triggeredHold || (this.isDictating && this._dictateSource === "input_box");
          const wasMoved = movedBeforeTrigger;
          const shouldCancel = this._dictateCancelling;
          triggeredHold = false;
          movedBeforeTrigger = false;
          this._inputBoxHoldActive = false;

          if (wasHold) {
            if (shouldCancel) {
              this.cancelDictation();
            } else {
              this.stopDictation();
            }
          } else if (!cancelledBySystem && !wasMoved) {
            overlay.classList.add("hidden");
            chatInput.focus();
            this.syncHoldVoiceUi();
          } else {
            this.syncHoldVoiceUi();
          }
        };

        overlay.addEventListener("pointerup", (e) => finishOverlayGesture(e, false));
        overlay.addEventListener("pointercancel", (e) => finishOverlayGesture(e, true));
      }

      if (inlineMic && !inlineMic.dataset.boundInlineMic) {
        inlineMic.dataset.boundInlineMic = "1";
        let activePointerId = null;
        let startY = 0;
        let holdTimer = 0;
        let triggeredHold = false;
        let wasAlreadyDictating = false;
        let suppressNextClick = false;

        inlineMic.addEventListener("contextmenu", (e) => e.preventDefault());

        inlineMic.addEventListener("pointerdown", (e) => {
          if (e.pointerType === "mouse" && e.button !== 0) return;
          e.preventDefault();
          e.stopPropagation();
          if (activePointerId !== null) return;
          activePointerId = e.pointerId;
          startY = e.clientY;
          triggeredHold = false;
          wasAlreadyDictating = !!this.isDictating;
          if (holdTimer) { clearTimeout(holdTimer); holdTimer = 0; }
          try { inlineMic.setPointerCapture?.(e.pointerId); } catch (_) {}
          if (!wasAlreadyDictating) {
            holdTimer = setTimeout(() => {
              holdTimer = 0;
              if (activePointerId === null) return;
              triggeredHold = true;
              this.startDictation({ source: "inline_mic", isHold: true });
            }, 280);
          }
        });

        inlineMic.addEventListener("pointermove", (e) => {
          if (e.pointerId !== activePointerId || !triggeredHold) return;
          const shouldCancel = (e.clientY - startY) < -96;
          if (this._dictateCancelling !== shouldCancel) {
            this._dictateCancelling = shouldCancel;
            triggerHaptic?.("light");
            this.syncDictationVisuals();
          }
        });

        const finishMicGesture = (e, cancelledBySystem) => {
          if (e.pointerId !== activePointerId) return;
          activePointerId = null;
          if (holdTimer) { clearTimeout(holdTimer); holdTimer = 0; }
          try { inlineMic.releasePointerCapture?.(e.pointerId); } catch (_) {}
          const wasHold = triggeredHold;
          const shouldCancel = this._dictateCancelling;
          triggeredHold = false;
          suppressNextClick = true;
          setTimeout(() => { suppressNextClick = false; }, 320);

          if (wasHold) {
            if (shouldCancel) {
              this.cancelDictation();
            } else {
              this.stopDictation();
            }
          } else if (!cancelledBySystem) {
            if (wasAlreadyDictating || this.isDictating) {
              this.stopDictation();
            } else {
              this.startDictation({ source: "inline_mic", isHold: false });
            }
          }
        };

        inlineMic.addEventListener("pointerup", (e) => finishMicGesture(e, false));
        inlineMic.addEventListener("pointercancel", (e) => finishMicGesture(e, true));
        inlineMic.addEventListener("click", (e) => {
          if (suppressNextClick) {
            e.preventDefault();
            e.stopPropagation();
            return;
          }
          e.preventDefault();
          e.stopPropagation();
          if (this.isDictating) {
            this.stopDictation();
          } else {
            this.startDictation({ source: "inline_mic", isHold: false });
          }
        });
      }

      if (expandMic && !expandMic.dataset.boundExpandMic) {
        expandMic.dataset.boundExpandMic = "1";
        expandMic.addEventListener("click", (e) => {
          e.preventDefault();
          e.stopPropagation();
          if (this.isDictating) {
            this.stopDictation();
          } else {
            this.startDictation({ source: "inline_mic", isHold: false });
          }
        });
      }
    },

    syncDictationVisuals() {
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      const statusBar = document.getElementById("dictation-status-bar");
      const statusText = document.getElementById("dictation-status-text");
      const doneBtn = document.getElementById("btn-dictation-done");
      const wrapper = document.querySelector(".ios-input-bar .textfield-wrapper");
      const inlineMic = document.getElementById("btn-inline-mic");
      const expandMic = document.getElementById("btn-expand-mic");
      const isDict = !!this.isDictating;
      const isCancelling = isDict && !!this._dictateCancelling;
      const isInputHold = (isDict && this._dictateSource === "input_box") || !!this._inputBoxHoldActive;
      const isInlineMicActive = isDict && this._dictateSource === "inline_mic";

      if (statusBar) {
        statusBar.classList.toggle("hidden", !isDict);
        statusBar.classList.toggle("is-cancelling", isCancelling);
      }
      if (statusText && isDict) {
        statusText.textContent = isCancelling
          ? tr("松手取消本次语音")
          : (this._dictateIsHold ? tr("正在转文字，松手完成 · 上滑取消") : tr("按住流式听写中，松开结束..."));
      }
      if (doneBtn) {
        doneBtn.textContent = tr("完成");
      }
      if (wrapper) {
        wrapper.classList.toggle("is-hold-dictating", isInputHold);
        wrapper.classList.toggle("is-hold-cancelling", isInputHold && isCancelling);
      }
      if (inlineMic) {
        inlineMic.classList.toggle("is-dictating", isInlineMicActive);
        inlineMic.classList.toggle("is-cancelling", isInlineMicActive && isCancelling);
        inlineMic.setAttribute("aria-pressed", isInlineMicActive ? "true" : "false");
        const micSvg = inlineMic.querySelector(".icon-mic");
        const cancelSvg = inlineMic.querySelector(".icon-mic-cancel");
        if (micSvg) micSvg.classList.toggle("hidden", isInlineMicActive && isCancelling);
        if (cancelSvg) cancelSvg.classList.toggle("hidden", !(isInlineMicActive && isCancelling));
      }
      if (expandMic) {
        expandMic.classList.toggle("is-dictating", isInlineMicActive);
        expandMic.setAttribute("aria-pressed", isInlineMicActive ? "true" : "false");
      }
    },

    syncHoldVoiceUi() {
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      const chatInput = document.getElementById("chat-input");
      const wrapper = chatInput?.closest?.(".textfield-wrapper");
      const overlay = document.getElementById("hold-voice-overlay");
      const inlineMic = document.getElementById("btn-inline-mic");
      const expandMic = document.getElementById("btn-expand-mic");
      if (!chatInput || !wrapper) return;

      const voiceEnabled = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isVoiceModeEnabled();
      const inVoiceCall = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isInCall;
      const isFocused = document.activeElement === chatInput;
      const isEmpty = !chatInput.value;
      const isInputHold = !!this._inputBoxHoldActive || (this.isDictating && this._dictateSource === "input_box");
      const isHoldReady = voiceEnabled && !inVoiceCall && !isFocused && isEmpty;
      const showOverlay = isHoldReady || isInputHold;
      const showInlineMic = voiceEnabled && !inVoiceCall && !isInputHold && (isFocused || !isEmpty || (this.isDictating && this._dictateSource === "inline_mic"));

      wrapper.classList.toggle("hold-voice-ready", isHoldReady);
      wrapper.classList.toggle("has-inline-mic", showInlineMic);
      if (overlay) {
        overlay.classList.toggle("hidden", !showOverlay);
        overlay.setAttribute("aria-label", tr("可按住 转文字"));
      }
      if (inlineMic) {
        inlineMic.classList.toggle("hidden", !showInlineMic);
        const micLabel = tr("语音输入");
        inlineMic.title = micLabel;
        inlineMic.setAttribute("aria-label", micLabel);
      }
      if (expandMic) {
        expandMic.classList.toggle("hidden", !(voiceEnabled && !inVoiceCall));
        const micLabel = tr("语音输入");
        expandMic.title = micLabel;
        expandMic.setAttribute("aria-label", micLabel);
      }

      const targetPlaceholder = isHoldReady ? tr("可按住 转文字") : tr("发送对 Agent 的指令...");
      if (chatInput.placeholder !== targetPlaceholder) {
        chatInput.placeholder = targetPlaceholder;
      }
      this.syncDictationVisuals();
    },

    _isDictationTrailingPunctuationEnabled() {
      return Boolean(typeof window !== "undefined" && window.AIAssist?.isDictationTrailingPunctuationEnabled?.());
    },

    _stripDictationTrailingPunctuation(text) {
      const trimmed = String(text || "").trim();
      if (!trimmed) return { body: "", stripped: "" };
      // Preserve ASCII ellipsis (".." / "...") at the tail.
      if (trimmed.endsWith("..")) return { body: trimmed, stripped: "" };
      const strippable = new Set(["。", "，", "、", "；", "：", "？", "！", ".", ",", ";", ":", "?", "!"]);
      let end = trimmed.length;
      while (end > 0) {
        const ch = trimmed[end - 1];
        if (!strippable.has(ch)) break;
        if (ch === "." && end >= 2 && trimmed[end - 2] === ".") break;
        end--;
      }
      if (end === trimmed.length) return { body: trimmed, stripped: "" };
      return {
        body: trimmed.slice(0, end).trim(),
        stripped: trimmed.slice(end),
      };
    },

    _joinDictationText(base, append, restoredBasePunctuation = "") {
      const rawBase = String(base || "");
      const rawAppend = String(append || "");
      const b = rawBase.trim();
      const a = rawAppend.trim();
      if (!b) return a;
      if (!a) return b;
      if (/[\s\n]$/.test(rawBase) || /^[\s\n]/.test(rawAppend)) return rawBase + rawAppend;
      if (/^\/[A-Za-z0-9._:-]+$/.test(b)) return b + " " + a;

      const isCjkChar = (ch) => /[\u3000-\u303f\u3040-\u309f\u30a0-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uff00-\uffef]/.test(ch);
      const hasCjk = (s) => /[\u3000-\u303f\u3040-\u309f\u30a0-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uff00-\uffef]/.test(s);
      const leadingSep = new Set(["。", "，", "、", "；", "：", "？", "！", ".", ",", ";", ":", "?", "!", "…"]);
      const asciiPunct = new Set([".", ",", ";", ":", "?", "!"]);
      const openingOrPrefix = new Set(["(", "（", "[", "【", "{", "“", "‘", "「", "『", "《", "<", "/", "\\", "@", "#", ">", "|"]);
      const existingBoundary = new Set([
        "。", "，", "、", "；", "：", "？", "！",
        ".", ",", ";", ":", "?", "!",
        "…", "—", "–", "-", "~", "～",
        ...openingOrPrefix,
      ]);

      const lastB = b[b.length - 1];
      const firstA = a[0];

      if (leadingSep.has(firstA)) return b + a;
      if (existingBoundary.has(lastB)) {
        if (asciiPunct.has(lastB) && !isCjkChar(firstA)) return b + " " + a;
        if (isCjkChar(lastB) || isCjkChar(firstA) || openingOrPrefix.has(lastB)) return b + a;
        return b + " " + a;
      }

      const restored = String(restoredBasePunctuation || "").trim();
      if (restored) {
        const lastRestored = restored[restored.length - 1];
        const needSpace = asciiPunct.has(lastRestored) && !isCjkChar(firstA);
        return needSpace ? (b + restored + " " + a) : (b + restored + a);
      }

      if (hasCjk(b) || hasCjk(a)) return b + "。" + a;
      return b + ". " + a;
    },

    _formatDictationOutput(rawText, keepTrailing, updateCache) {
      if (keepTrailing) {
        if (updateCache) {
          this._dictateLastStrippedDisplay = "";
          this._dictateLastStrippedPunct = "";
        }
        return rawText;
      }
      const { body, stripped } = this._stripDictationTrailingPunctuation(rawText);
      if (updateCache) {
        this._dictateLastStrippedDisplay = body;
        this._dictateLastStrippedPunct = stripped;
      }
      return body;
    },

    _resampleTo16kInt16(f32, srcRate) {
      const targetRate = 16000;
      if (!srcRate || Math.abs(srcRate - targetRate) < 100) {
        const i16 = new Int16Array(f32.length);
        for (let i = 0; i < f32.length; i++) {
          const s = Math.max(-1, Math.min(1, f32[i]));
          i16[i] = s < 0 ? s * 0x8000 : s * 0x7fff;
        }
        return i16;
      }
      const ratio = srcRate / targetRate;
      const outLen = Math.max(1, Math.floor(f32.length / ratio));
      const i16 = new Int16Array(outLen);
      for (let i = 0; i < outLen; i++) {
        const pos = i * ratio;
        const idx = Math.floor(pos);
        const frac = pos - idx;
        const a = f32[idx] || 0;
        const b = f32[Math.min(idx + 1, f32.length - 1)] || a;
        const s = Math.max(-1, Math.min(1, a + (b - a) * frac));
        i16[i] = s < 0 ? s * 0x8000 : s * 0x7fff;
      }
      return i16;
    },

    _currentDictationScopeKey() {
      if (typeof getActiveDraftScopeKey === "function") {
        return String(getActiveDraftScopeKey() || "");
      }
      return typeof activeCascadeId !== "undefined" && activeCascadeId ? `conv:${activeCascadeId}` : "";
    },

    abortDictationOnScopeChange() {
      if (!this.isDictating && !this.dictateWs && !this.dictateStream && !this.dictateCtx && !this._dictateCloseTimer && !this._inputBoxHoldActive) {
        return;
      }
      this._dictateGen = (this._dictateGen || 0) + 1;
      this._dictateScopeKey = "";
      this._dictateLastWrittenValue = null;
      this.stopDictation({ immediate: true, cancelled: true });
    },

    async startDictation({ source = "voice_btn", isHold = false } = {}) {
      if (this.isDictating) return;
      if (this._dictateCloseTimer) {
        clearTimeout(this._dictateCloseTimer);
        this._dictateCloseTimer = 0;
      }
      try { this.dictateWs?.close(); } catch (_) {}
      this.dictateWs = null;

      const inputEl = document.getElementById("chat-input");
      const startScopeKey = this._currentDictationScopeKey();
      this._dictateScopeKey = startScopeKey;
      this._dictateInitialRaw = inputEl ? inputEl.value : "";
      this._dictateLastWrittenValue = this._dictateInitialRaw;
      this._dictateSource = source;
      this._dictateIsHold = !!isHold;
      this._dictateCancelling = false;
      this.isDictating = true;
      const gen = (this._dictateGen = (this._dictateGen || 0) + 1);
      triggerHaptic?.(isHold ? "heavy" : "medium");
      if (source === "voice_btn") {
        const btn = document.getElementById("btn-send");
        btn?.classList.add("dictating");
      }
      this.syncHoldVoiceUi();

      let localStream = null;
      try {
        const stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, sampleRate: 16000 } });
        localStream = stream;
        if (!this.isDictating || gen !== this._dictateGen) {
          stream.getTracks().forEach((t) => t.stop());
          return;
        }
        this.dictateStream = stream;
        const ticketParam = await this.acquireWsTicketQueryParam("&");
        if (!this.isDictating || gen !== this._dictateGen) {
          stream.getTracks().forEach((t) => t.stop());
          if (this.dictateStream === stream) {
            this.dictateStream = null;
          }
          return;
        }
        const proto = location.protocol === "https:" ? "wss:" : "ws:";
        const ws = new WebSocket(`${proto}//${location.host}/gateway/audio/dictate?cascadeId=${encodeURIComponent(activeCascadeId || "")}&mimeType=${encodeURIComponent("audio/pcm;rate=16000")}&supportsReplace=1${ticketParam}`);
        this.dictateWs = ws;

        const initRaw = inputEl ? inputEl.value : "";
        if (this._currentDictationScopeKey() !== startScopeKey) {
          try { ws.close(); } catch (_) {}
          if (this.dictateWs === ws) this.dictateWs = null;
          this.abortDictationOnScopeChange();
          return;
        }
        this._dictateLastWrittenValue = initRaw;
        const initTrimmed = initRaw.trim();
        this._dictateInitialBase = initTrimmed ? initRaw : "";
        this._dictateCommitted = this._dictateInitialBase;
        this._dictateInitialRestoredBasePunct =
          (initTrimmed && initRaw === this._dictateLastStrippedDisplay && this._dictateLastStrippedPunct)
            ? this._dictateLastStrippedPunct
            : "";
        this._dictateRestoredBasePunct = this._dictateInitialRestoredBasePunct;
        this._dictateInterim = "";
        const isTargetStillOwned = () => {
          if (gen !== this._dictateGen) return false;
          if (this._currentDictationScopeKey() !== startScopeKey) return false;
          if (inputEl && this._dictateLastWrittenValue !== null && inputEl.value !== this._dictateLastWrittenValue) {
            return false;
          }
          return true;
        };
        const applyTranscript = (full) => {
          if (!inputEl) return false;
          if (!isTargetStillOwned()) {
            this.abortDictationOnScopeChange();
            return false;
          }
          inputEl.value = full;
          this._dictateLastWrittenValue = full;
          inputEl.dispatchEvent(new Event("input", { bubbles: true }));
          const expandTa = document.getElementById("composer-expand-textarea");
          const expandOverlay = document.getElementById("composer-expand-overlay");
          if (expandTa && expandOverlay && !expandOverlay.classList.contains("hidden") && expandTa.value !== full) {
            expandTa.value = full;
            expandTa.dispatchEvent(new Event("input", { bubbles: true }));
          }
          return true;
        };
        const commitDictationText = (segment) => {
          if (!isTargetStillOwned()) {
            this.abortDictationOnScopeChange();
            return;
          }
          const clean = String(segment || "").trim();
          if (!clean) return;
          const keepTrailing = this._isDictationTrailingPunctuationEnabled();
          if (!keepTrailing && !String(this._dictateCommitted || "").trim() && !this._stripDictationTrailingPunctuation(clean).body) {
            return;
          }
          this._dictateCommitted = this._joinDictationText(this._dictateCommitted, clean, this._dictateRestoredBasePunct);
          this._dictateRestoredBasePunct = "";
          this._dictateInterim = "";
          applyTranscript(this._formatDictationOutput(this._dictateCommitted, keepTrailing, true));
        };

        ws.onmessage = (ev) => {
          if (gen !== this._dictateGen) return;
          if (!isTargetStillOwned()) {
            this.abortDictationOnScopeChange();
            return;
          }
          try {
            const msg = JSON.parse(ev.data);
            if (msg.error) {
              const tr = (s) => (typeof t === "function" ? t(s) : s);
              showToast?.(tr("听写错误: ") + msg.error, 3600);
              this.stopDictation({ immediate: true });
              return;
            }
            const txt = msg.text || msg.transcript || msg.transcription?.text || msg.update?.text || msg.update?.transcript || "";
            const isFinal = Boolean(msg.isFinal || msg.transcription?.isFinal || msg.update?.isFinal);
            const isReplace = Boolean(msg.replace || msg.transcription?.replace);
            if (txt) {
              if (isReplace) {
                const clean = String(txt).trim();
                const keepTrailing = this._isDictationTrailingPunctuationEnabled();
                if (clean && (keepTrailing || String(this._dictateInitialBase || "").trim() || this._stripDictationTrailingPunctuation(clean).body)) {
                  this._dictateCommitted = this._joinDictationText(this._dictateInitialBase || "", clean, this._dictateInitialRestoredBasePunct);
                  this._dictateRestoredBasePunct = "";
                  this._dictateInterim = "";
                  applyTranscript(this._formatDictationOutput(this._dictateCommitted, keepTrailing, true));
                }
              } else if (isFinal) {
                commitDictationText(txt);
              } else {
                const clean = String(txt).trim();
                const keepTrailing = this._isDictationTrailingPunctuationEnabled();
                if (clean && (keepTrailing || String(this._dictateCommitted || "").trim() || this._stripDictationTrailingPunctuation(clean).body)) {
                  this._dictateInterim = clean;
                  const mergedRaw = this._joinDictationText(this._dictateCommitted, this._dictateInterim, this._dictateRestoredBasePunct);
                  applyTranscript(this._formatDictationOutput(mergedRaw, keepTrailing, false));
                }
              }
            }
            if (msg.type === "complete") {
              if (this._dictateInterim) {
                commitDictationText(this._dictateInterim);
              }
              if (this._dictateCloseTimer) {
                clearTimeout(this._dictateCloseTimer);
                this._dictateCloseTimer = 0;
              }
              try { ws.close(); } catch (_) {}
              if (this.dictateWs === ws) this.dictateWs = null;
            }
          } catch (_) {}
        };
        ws.onerror = () => {
          if (gen !== this._dictateGen) return;
          if (this.isDictating) {
            this.stopDictation({ immediate: true });
          }
        };
        ws.onclose = () => {
          if (gen !== this._dictateGen) return;
          if (this._dictateInterim && isTargetStillOwned()) {
            commitDictationText(this._dictateInterim);
          }
          if (this.dictateWs === ws) this.dictateWs = null;
          if (this.isDictating || this.dictateStream || this.dictateCtx) {
            this.stopDictation({ immediate: true });
          }
        };

        const AC = window.AudioContext || window.webkitAudioContext;
        let ac;
        try {
          ac = new AC({ sampleRate: 16000 });
        } catch (_) {
          ac = new AC();
        }
        this.dictateCtx = ac;
        if (ac.state === "suspended" && typeof ac.resume === "function") {
          ac.resume().catch(() => {});
        }
        const src = ac.createMediaStreamSource(stream);
        const proc = ac.createScriptProcessor(4096, 1, 1);
        this._dictateAudioSource = src;
        this._dictateAudioProc = proc;
        proc.onaudioprocess = (e) => {
          if (!this.isDictating || gen !== this._dictateGen || ws.readyState !== 1) return;
          const f32 = e.inputBuffer.getChannelData(0);
          const i16 = this._resampleTo16kInt16(f32, ac.sampleRate);
          try { ws.send(i16.buffer); } catch (_) {}
        };
        src.connect(proc);
        proc.connect(ac.destination);
      } catch (err) {
        if (gen !== this._dictateGen) {
          localStream?.getTracks()?.forEach((t) => t.stop());
          if (localStream && this.dictateStream === localStream) {
            this.dictateStream = null;
          }
          return;
        }
        showToast?.("麦克风或听写初始化失败: " + err.message, 2500);
        this.stopDictation({ immediate: true });
      }
    },

    cancelDictation() {
      const restoreRaw = typeof this._dictateInitialRaw === "string" ? this._dictateInitialRaw : "";
      this._dictateGen = (this._dictateGen || 0) + 1;
      this._dictateInterim = "";
      this._dictateCommitted = restoreRaw.trim() ? restoreRaw : "";
      this._dictateRestoredBasePunct = "";
      this.stopDictation({ immediate: true, cancelled: true });
      const inputEl = document.getElementById("chat-input");
      if (inputEl && inputEl.value !== restoreRaw) {
        inputEl.value = restoreRaw;
        inputEl.dispatchEvent(new Event("input", { bubbles: true }));
      }
      const expandTa = document.getElementById("composer-expand-textarea");
      const expandOverlay = document.getElementById("composer-expand-overlay");
      if (expandTa && expandOverlay && !expandOverlay.classList.contains("hidden") && expandTa.value !== restoreRaw) {
        expandTa.value = restoreRaw;
        expandTa.dispatchEvent(new Event("input", { bubbles: true }));
      }
      this.syncHoldVoiceUi();
    },

    stopDictation({ immediate = false, cancelled = false } = {}) {
      if (!this.isDictating && !this.dictateWs && !this.dictateStream && !this.dictateCtx && !this._inputBoxHoldActive) return;
      const wasDictating = this.isDictating;
      this.isDictating = false;
      this._inputBoxHoldActive = false;
      this._dictateSource = "none";
      this._dictateIsHold = false;
      this._dictateCancelling = false;
      document.getElementById("btn-send")?.classList.remove("dictating");
      this.syncHoldVoiceUi();
      if (wasDictating && !immediate && !cancelled) {
        showToast?.("听写结束，可编辑后发送", 1200);
      }
      if (this._dictateAudioProc) {
        try { this._dictateAudioProc.onaudioprocess = null; } catch (_) {}
        try { this._dictateAudioProc.disconnect(); } catch (_) {}
        this._dictateAudioProc = null;
      }
      if (this._dictateAudioSource) {
        try { this._dictateAudioSource.disconnect(); } catch (_) {}
        this._dictateAudioSource = null;
      }
      try { this.dictateCtx?.close(); } catch (_) {}
      this.dictateCtx = null;
      this.dictateStream?.getTracks()?.forEach((t) => t.stop());
      this.dictateStream = null;

      const closingWs = this.dictateWs;
      if (!closingWs) return;
      if (immediate || closingWs.readyState === 0) {
        if (this._dictateCloseTimer) {
          clearTimeout(this._dictateCloseTimer);
          this._dictateCloseTimer = 0;
        }
        try { closingWs.close(); } catch (_) {}
        if (this.dictateWs === closingWs) this.dictateWs = null;
        return;
      }
      if (closingWs.readyState === 1) {
        try { closingWs.send(JSON.stringify({ type: "end" })); } catch (_) {}
      }
      if (this._dictateCloseTimer) clearTimeout(this._dictateCloseTimer);
      // Allow up to 12s after `end` for custom OpenAI-compatible STT endpoints (e.g., local SenseVoice / Whisper) to flush the final transcript.
      // Native dictation still closes immediately upon receiving `complete` or `error`.
      this._dictateCloseTimer = setTimeout(() => {
        this._dictateCloseTimer = 0;
        try { closingWs.close(); } catch (_) {}
        if (this.dictateWs === closingWs) this.dictateWs = null;
      }, 12000);
    },

    // --- 7. Fork & Narration ---
    async forkAtStep(stepIndex) {
      const targetCascadeId = typeof activeCascadeId === "string" ? activeCascadeId : "";
      if (!targetCascadeId) return;
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      const useWt = await window.MgyDialog.confirm(tr("从该步骤分叉新会话？\n点击「独立 Worktree」将在新 Worktree 创建分叉，点「普通分叉」则在同一工作区分叉。"), { confirmText: tr("独立 Worktree"), cancelText: tr("普通分叉") });
      if (typeof activeCascadeId === "string" && activeCascadeId !== targetCascadeId) return;
      try {
        const res = await fetch("/gateway/cascade/fork", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            cascadeId: targetCascadeId,
            stepIndex: Number(stepIndex) || 0,
            createWorktree: !!useWt,
          }),
        });
        const d = await res.json();
        if (!res.ok || !d.ok || !d.cascadeId) throw new Error(d.error || "分叉失败");
        showToast?.("已分叉新会话");
        if (typeof activeCascadeId !== "string" || activeCascadeId === targetCascadeId) {
          navigateTo?.("#c=" + d.cascadeId);
        }
      } catch (err) {
        showToast?.("分叉失败: " + err.message, 3000);
      }
    },

    async narrateText(text) {
      const cleaned = String(text || "").trim();
      if (!cleaned) return;
      this.stopNarration();
      const seq = (this._narrateSeq = (this._narrateSeq || 0) + 1);
      const bar = document.getElementById("narration-bar");
      const title = document.getElementById("narration-title");
      bar?.classList.remove("hidden");
      if (title) title.textContent = typeof t === "function" ? t("🔊 正在合成语音…") : "🔊 正在合成语音…";

      try {
        const res = await fetch("/gateway/narration", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ text: cleaned }),
        });
        if (!res.ok) throw new Error("HTTP " + res.status);
        const blob = await res.blob();
        if (seq !== this._narrateSeq) return;
        const url = URL.createObjectURL(blob);
        const audio = new Audio(url);
        this.narrationAudio = audio;
        this.narrationBlobUrl = url;
        if (title) title.textContent = typeof t === "function" ? t("🔊 正在语音播报") : "🔊 正在语音播报";
        const toggleBtn = document.getElementById("btn-narr-toggle");
        if (toggleBtn) toggleBtn.textContent = typeof t === "function" ? t("暂停") : "暂停";
        audio.onended = () => {
          this.stopNarration();
        };
        audio.onerror = () => {
          this.stopNarration();
        };
        try {
          await audio.play();
        } catch (playErr) {
          // Clean up failed Audio element without incrementing _narrateSeq so catch
          // can still fall back to browser speechSynthesis for this request.
          if (this.narrationAudio === audio) {
            try { audio.onended = null; } catch (_) {}
            try { audio.onerror = null; } catch (_) {}
            try { audio.pause(); } catch (_) {}
            try { audio.removeAttribute?.("src"); } catch (_) {}
            this.narrationAudio = null;
          }
          if (this.narrationBlobUrl === url) {
            try { URL.revokeObjectURL(url); } catch (_) {}
            this.narrationBlobUrl = "";
          }
          throw playErr;
        }
      } catch (_) {
        if (seq !== this._narrateSeq) return;
        if (this.narrationBlobUrl) {
          try { URL.revokeObjectURL(this.narrationBlobUrl); } catch (_) {}
          this.narrationBlobUrl = "";
        }
        // Browser speechSynthesis fallback
        if (typeof speechSynthesis !== "undefined") {
          const u = new SpeechSynthesisUtterance(cleaned);
          u.lang = window.I18n?.isZhHant?.()
            ? "zh-TW"
            : (window.I18n?.isZhHans?.()
                ? "zh-CN"
                : (window.I18n?.isJa?.()
                    ? "ja-JP"
                    : (window.I18n?.isTr?.()
                        ? "tr-TR"
                        : (window.I18n?.isVi?.()
                            ? "vi-VN"
                            : (window.I18n?.isKo?.()
                                ? "ko-KR"
                                : (window.I18n?.isPtBR?.()
                                    ? "pt-BR"
                                    : (window.I18n?.isRu?.()
                                        ? "ru-RU"
                                        : (window.I18n?.isEs?.()
                                            ? "es-ES"
                                            : (window.I18n?.isDe?.()
                                                ? "de-DE"
                                                : (window.I18n?.isFr?.()
                                                    ? "fr-FR"
                                                    : (window.I18n?.isId?.()
                                                        ? "id-ID"
                                                        : (window.I18n?.isTh?.()
                                                            ? "th-TH"
                                                            : (window.I18n?.isIt?.()
                                                                ? "it-IT"
                                                                : (window.I18n?.isPl?.()
                                                                    ? "pl-PL"
                                                                    : (window.I18n?.isAr?.()
                                                                        ? "ar-SA"
                                                                        : (window.I18n?.isUk?.()
                                                                            ? "uk-UA"
                                                                            : (window.I18n?.isHe?.()
                                                                                ? "he-IL"
                                                                                : (window.I18n?.isMs?.() ? "ms-MY" : "en-US"))))))))))))))))));
          if (title) title.textContent = typeof t === "function" ? t("🔊 系统朗读中") : "🔊 系统朗读中";
          u.onend = () => this.stopNarration();
          speechSynthesis.speak(u);
        } else {
          showToast?.(typeof t === "function" ? t("当前浏览器不支持语音播报") : "当前浏览器不支持语音播报");
          this.stopNarration();
        }
      }
    },

    stopNarration() {
      this._narrateSeq = (this._narrateSeq || 0) + 1;
      if (this.narrationAudio) {
        try { this.narrationAudio.onended = null; } catch (_) {}
        try { this.narrationAudio.onerror = null; } catch (_) {}
        try { this.narrationAudio.pause(); } catch (_) {}
        try { this.narrationAudio.removeAttribute?.("src"); } catch (_) {}
        this.narrationAudio = null;
      }
      if (this.narrationBlobUrl) {
        try { URL.revokeObjectURL(this.narrationBlobUrl); } catch (_) {}
        this.narrationBlobUrl = "";
      }
      if (typeof speechSynthesis !== "undefined") {
        try { speechSynthesis.cancel(); } catch (_) {}
      }
      document.getElementById("narration-bar")?.classList.add("hidden");
    },

