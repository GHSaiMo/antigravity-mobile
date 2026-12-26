function renderMessages(steps, isRunning = false, options = null) {
  const isFromCache = Boolean(options && options.isFromCache);
  const preserveScrollOnPrepend = Boolean(options && options.preserveScrollOnPrepend);
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl) return;
  initScrollListener();

  const loadingEl = streamEl.querySelector(".loading-state");
  if (loadingEl) {
    loadingEl.remove();
  }

  const voiceItemsForSession = getVoiceChatItemsForCascade(activeCascadeId);
  if ((!steps || steps.length === 0) && voiceItemsForSession.length === 0) {
    streamEl.innerHTML = '<div class="loading-state"><p>暂无消息</p></div>';
    invalidateStreamUserRowsCache(streamEl);
    updateContinueButton(false);
    return;
  }

  const winState = getStepsWindowState(activeCascadeId);
  const baseStepsOffset = winState && winState.loadedOffset > 0 ? winState.loadedOffset : 0;
  const hasEarlierBanner = Boolean(winState && winState.hasMore && winState.loadedOffset > 0);

  if (activeCascadeId && !(options && options.isPreviewFromMessages)) {
    const prevCache = typeof getSessionStepsCache === "function" ? getSessionStepsCache(activeCascadeId) : null;
    const computedTotalSteps = Math.max(
      Number(winState && winState.totalSteps) || 0,
      baseStepsOffset + (Array.isArray(steps) ? steps.length : 0)
    );
    setSessionStepsCache(activeCascadeId, {
      ...(prevCache && typeof prevCache === "object" ? prevCache : {}),
      steps: steps || [],
      isRunning,
      stepsOffset: baseStepsOffset,
      totalSteps: computedTotalSteps,
    });
  }

  const items = mergeVoiceItemsIntoWebRenderItems(groupSteps(steps || [], baseStepsOffset), voiceItemsForSession);
  let promotedFromOptimisticItemId = null;
  if (activeCascadeId && pendingOptimisticSendsByCascade.has(activeCascadeId)) {
    const pending = pendingOptimisticSendsByCascade.get(activeCascadeId);
    const expired = !pending || (Date.now() - (pending.sentAt || 0) > PENDING_OPTIMISTIC_TTL_MS);
    const serverUserCount = Array.isArray(steps)
      ? steps.filter((st) => st && st.type === "CORTEX_STEP_TYPE_USER_INPUT").length
      : items.filter((it) => it && it.type === "user").length;
    if (expired || serverUserCount > (pending.preSendUserCount || 0)) {
      if (!expired) {
        for (let idx = items.length - 1; idx >= 0; idx--) {
          if (items[idx] && items[idx].type === "user") {
            promotedFromOptimisticItemId = items[idx].id;
            const elapsed = pending.deliveredAt ? (Date.now() - pending.deliveredAt) : 0;
            scheduleRecentlyDeliveredUserMessage(activeCascadeId, items[idx].id, 3500 - elapsed);
            break;
          }
        }
      }
      revokeOptimisticEntryBlobUrls(pending);
      pendingOptimisticSendsByCascade.delete(activeCascadeId);
    } else if (!items.some((it) => it && it.id === pending.id)) {
      items.push({
        id: pending.id,
        type: "user",
        text: pending.text || "",
        images: Array.isArray(pending.images) ? pending.images : [],
        slashCommands: Array.isArray(pending.slashes) ? pending.slashes : [],
        quotes: Array.isArray(pending.quotes) ? pending.quotes : [],
        deliveryStatus: pending.deliveryStatus || "sending",
        timestamp: new Date(pending.sentAt || Date.now()).toISOString(),
        isOptimistic: true,
      });
    }
  }
  decorateItemsWithTimestamps(items, isRunning);
  if (activeCascadeId && recentlyDeliveredUserMsgByCascade.has(activeCascadeId)) {
    const recent = recentlyDeliveredUserMsgByCascade.get(activeCascadeId);
    if (recent && recent.expiresAt > Date.now()) {
      const targetItem = items.find((it) => it && it.type === "user" && it.id === recent.itemId);
      if (targetItem) {
        targetItem.deliveryStatus = "delivered";
      }
    } else {
      recentlyDeliveredUserMsgByCascade.delete(activeCascadeId);
    }
  }
  const isLastError = checkLatestMessageIsError(items, isRunning, true);
  updateContinueButton(isLastError);

  const isSessionSwitch = streamEl.__currentCascadeId !== activeCascadeId;
  streamEl.__currentCascadeId = activeCascadeId;

  const lastItem = items[items.length - 1];
  const isAwaiting = isRunning && lastItem?.type !== "tools";
  // Default-expand the LAST step_plan on entry (running or completed) unless explicitly collapsed.
  let activePlanId = null;
  for (let i = items.length - 1; i >= 0; i--) {
    if (items[i].type === "step_plan") {
      activePlanId = items[i].id;
      break;
    }
  }
  if (!streamEl.__stepPlanToggleBound) {
    streamEl.__stepPlanToggleBound = true;
    streamEl.addEventListener("toggle", (e) => {
      const det = e.target;
      if (!det || det.tagName !== "DETAILS") return;
      if (det.open) {
        hydrateLazyMarkdownIn(det);
      }
      if (!det.matches?.("details.step-plan-collapsible")) return;
      if (det.getAttribute("data-is-latest-plan") !== "1") return;
      const key = det.getAttribute("data-step-plan-key");
      if (key) {
        setStepPlanCollapsedByUser(key, !det.open);
      }
    }, true);
  }
  const activeFocusText = (items._activeFocus || "").trim();
  const activeFocusStartedAt = items._activeFocusStartedAt || "";
  const buildThinkingIndicatorHtml = () => {
    return buildActiveFocusRowHtml(activeFocusText || (typeof t === "function" ? t("Working") : "Working"), activeFocusStartedAt, "", "", false);
  };

  const shouldFollowBottom = autoFollowStream && !isUserTouching;

  let hasDOMChanges = false;
  const changedEls = [];
  const changedItems = [];

  if (isSessionSwitch) {
    lazyStepMarkdownStore.clear();
    if (typeof streamEl.__resetTimeSwipe === "function") streamEl.__resetTimeSwipe();
    // P2 / B-5 Fast Path: Session switch! Replace the entire child tree in one single
    // atomic DOM layout operation via DocumentFragment + replaceChildren to eliminate
    // tens of layout reflows and eliminate stuttering.
    const fragment = document.createDocumentFragment();
    if (hasEarlierBanner) {
      const bannerEl = buildLoadEarlierStepsBannerEl(activeCascadeId);
      if (bannerEl) fragment.appendChild(bannerEl);
    }
    const animateInitialDraftUserSend = Boolean(
      activeCascadeId &&
      typeof window.consumeNewlyCreatedCascadeForSendAnim === "function" &&
      items.some((it) => it && it.type === "user") &&
      window.consumeNewlyCreatedCascadeForSendAnim(activeCascadeId)
    );
    let initialDraftUserTargetIdx = -1;
    if (animateInitialDraftUserSend) {
      for (let idx = items.length - 1; idx >= 0; idx--) {
        if (items[idx] && items[idx].type === "user") {
          initialDraftUserTargetIdx = idx;
          break;
        }
      }
    }
    let initialDraftUserEl = null;
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      const isLastItem = (i === items.length - 1);
      const isActivePlan = item.type === "step_plan" && item.id === activePlanId;
      const fp = getItemFingerprint(item, isRunning, isLastItem, isActivePlan);

      let rowClass = "message-row";
      if (item.type === "user") {
        rowClass = "message-row user has-time-stage";
      } else if (item.type === "agent") {
        rowClass = "message-row agent has-time-stage";
      } else if (item.type === "tools") {
        rowClass = (isRunning && isLastItem) ? "message-row focus-indicator-row" : "message-row tool-batch-row";
      } else if (item.type === "error") {
        rowClass = "message-row agent error-row";
      } else if (item.type === "subagent") {
        rowClass = "message-row subagent-row";
      } else if (item.type === "workflow") {
        rowClass = "message-row workflow-row";
      } else if (item.type === "step_plan") {
        rowClass = "message-row step-plan-row";
      } else if (item.type === "ask_question") {
        rowClass = "message-row answered-qa-row";
      }

      const newEl = document.createElement("div");
      newEl.id = item.id;
      newEl.className = i === initialDraftUserTargetIdx ? (rowClass + " message-send-entering") : rowClass;
      newEl.setAttribute("data-fp", fp);
      if (item.index !== undefined) newEl.setAttribute("data-step-index", String(item.index));
      const itemTs = item.type === "tools" ? (item.startedAt || item.timestamp || "") : (item.timestamp || item.startedAt || "");
      if (itemTs) newEl.setAttribute("data-ts", itemTs);
      const itemHtml = generateItemHtml(item, isRunning, isLastItem, isActivePlan);
      newEl.innerHTML = itemHtml;
      if (itemHtml.includes("agent-embed-card")) {
        newEl.classList.add("has-live-embed");
      }
      if (i === initialDraftUserTargetIdx) {
        initialDraftUserEl = newEl;
      }
      fragment.appendChild(newEl);
    }

    if (isAwaiting) {
      const thinkingIndicator = document.createElement("div");
      thinkingIndicator.id = "agent-thinking-indicator";
      thinkingIndicator.className = "message-row focus-indicator-row";
      thinkingIndicator.setAttribute("data-focus-sig", `${activeFocusText}|${activeFocusStartedAt}`);
      thinkingIndicator.innerHTML = buildThinkingIndicatorHtml();
      fragment.appendChild(thinkingIndicator);
    }

    streamEl.replaceChildren(fragment);
    if (initialDraftUserEl && typeof window.armUserSendEntranceElement === "function") {
      window.armUserSendEntranceElement(initialDraftUserEl);
    }
    hasDOMChanges = true;
  } else {
    // Incremental diffing for live streaming updates within the same active session
    const currentChildIds = new Set(items.map(it => it.id));
    currentChildIds.add("agent-thinking-indicator");
    currentChildIds.add("mgy-ci-runs-leading");
    currentChildIds.add("mgy-ci-runs-container");
    currentChildIds.add("mgy-share-anchor-divider");
    if (hasEarlierBanner) currentChildIds.add("load-earlier-steps-banner");

    // Remove nodes that no longer exist
    let removedTempUserRow = false;
    Array.from(streamEl.children).forEach(child => {
      if (!currentChildIds.has(child.id)) {
        if (child.id && child.id.startsWith("temp-user-")) {
          removedTempUserRow = true;
        }
        child.remove();
        hasDOMChanges = true;
      }
    });

    if (hasEarlierBanner) {
      updateLoadEarlierStepsBanner(streamEl, activeCascadeId);
    }
    let childIdxOffset = hasEarlierBanner && streamEl.firstElementChild?.id === "load-earlier-steps-banner" ? 1 : 0;

    for (let i = 0; i < items.length; i++) {
      while (
        streamEl.children[i + childIdxOffset]?.id === "mgy-share-anchor-divider" ||
        streamEl.children[i + childIdxOffset]?.id === "mgy-ci-runs-leading"
      ) {
        childIdxOffset++;
      }
      const item = items[i];
      const isLastItem = (i === items.length - 1);
      const isActivePlan = item.type === "step_plan" && item.id === activePlanId;
      const fp = getItemFingerprint(item, isRunning, isLastItem, isActivePlan);

      let rowClass = "message-row";
      if (item.type === "user") {
        rowClass = "message-row user has-time-stage";
      } else if (item.type === "agent") {
        rowClass = "message-row agent has-time-stage";
      } else if (item.type === "tools") {
        rowClass = (isRunning && isLastItem) ? "message-row focus-indicator-row" : "message-row tool-batch-row";
      } else if (item.type === "error") {
        rowClass = "message-row agent error-row";
      } else if (item.type === "subagent") {
        rowClass = "message-row subagent-row";
      } else if (item.type === "workflow") {
        rowClass = "message-row workflow-row";
      } else if (item.type === "step_plan") {
        rowClass = "message-row step-plan-row";
      } else if (item.type === "ask_question") {
        rowClass = "message-row answered-qa-row";
      }

      let existingEl = document.getElementById(item.id);
      if (existingEl) {
        // Keep DOM child order aligned if step_plan moved above a newer active tools batch
        const expectedAtI = streamEl.children[i + childIdxOffset];
        if (expectedAtI !== existingEl) {
          streamEl.insertBefore(existingEl, expectedAtI || null);
          hasDOMChanges = true;
        }
        if (item.index !== undefined) existingEl.setAttribute("data-step-index", String(item.index));
        const existingItemTs = item.type === "tools" ? (item.startedAt || item.timestamp || "") : (item.timestamp || item.startedAt || "");
        if (existingItemTs) existingEl.setAttribute("data-ts", existingItemTs);
        if (existingEl.getAttribute("data-fp") !== fp) {
          existingEl.setAttribute("data-fp", fp);
          existingEl.className = rowClass;

          // Optimization for agent streaming updates: in-place append-only DOM patch
          const bubble = existingEl.querySelector(".bubble.markdown-body");
          const bodyEl = existingEl.querySelector(".agent-message-body");
          if (item.type === "agent" && bubble && bodyEl) {
            setMessageRawMarkdown(item.id, item.text || "");
            let thoughtDetails = bubble.querySelector(".thought-box");
            if (item.thinking) {
              const thoughtKey = `thought:${item.id}`;
              setLazyStepMarkdown(thoughtKey, item.thinking, item.thinking);
              if (thoughtDetails) {
                const summary = thoughtDetails.querySelector("summary");
                const content = thoughtDetails.querySelector(".thought-content");
                if (summary) summary.textContent = `🧠 Agent 思考过程 (${item.thinking.length} 字符)`;
                if (content) {
                  content.setAttribute("data-lazy-md-key", thoughtKey);
                  if (thoughtDetails.open) {
                    if (content._lastRenderedThink !== item.thinking) {
                      content._lastRenderedThink = item.thinking;
                      content.setAttribute("data-md-hydrated", "1");
                      content.innerHTML = typeof getCachedMarkdown === "function" ? getCachedMarkdown(item.thinking) : renderMarkdown(item.thinking);
                    }
                  } else {
                    content.setAttribute("data-md-hydrated", "0");
                  }
                }
              } else {
                const temp = document.createElement("div");
                temp.innerHTML = `
                  <details class="thought-box">
                    <summary>🧠 Agent 思考过程 (${item.thinking.length} 字符)</summary>
                    <div class="thought-content compact-markdown-body" data-i18n-skip="1" data-lazy-md-key="${escapeHtml(thoughtKey)}" data-md-hydrated="0"></div>
                  </details>
                `;
                bubble.insertBefore(temp.firstElementChild, bodyEl);
              }
            } else if (thoughtDetails) {
              thoughtDetails.remove();
            }

            if (item.text && isRunning && isLastItem && typeof getStreamingMarkdownParts === "function") {
              delete existingEl.dataset.mgyManualTrState;
              const parts = getStreamingMarkdownParts(item.text);
              patchAgentBodyHtml(bodyEl, parts.fullHtml, parts);
              if (parts.fullHtml.includes("agent-embed-card")) {
                existingEl.classList.add("has-live-embed");
              }
            } else {
              let renderedMarkdown = item.text || "";
              if (existingEl.dataset.mgyManualTrState === "translated" && item.text) {
                const trMsgId = existingEl.id || existingEl.getAttribute("data-step-index") || "";
                const cachedTr = window.AIAssist?.getCachedManualAgentReply?.(trMsgId, item.text);
                if (cachedTr) {
                  renderedMarkdown = cachedTr;
                } else {
                  delete existingEl.dataset.mgyManualTrState;
                }
              }
              const bodyHtml = renderedMarkdown ? getCachedMarkdown(renderedMarkdown, { streaming: false }) : '<span style="color:var(--text-muted);">执行中...</span>';
              patchAgentBodyHtml(bodyEl, bodyHtml);
              if (bodyHtml.includes("agent-embed-card")) {
                existingEl.classList.add("has-live-embed");
              }
              if (typeof syncTranslateReplyActionButton === "function") {
                syncTranslateReplyActionButton(existingEl);
              }
            }

            const nextArtSig = buildAgentArtifactsSig(item.artifacts);
            const existingArtifactsEl = bubble.querySelector(".message-artifact-cards");
            if (nextArtSig) {
              if (!existingArtifactsEl || existingArtifactsEl.getAttribute("data-art-sig") !== nextArtSig) {
                const tempArt = document.createElement("div");
                tempArt.innerHTML = buildAgentArtifactsHtml(item.artifacts);
                const nextNode = tempArt.firstElementChild;
                if (nextNode) {
                  if (existingArtifactsEl) existingArtifactsEl.replaceWith(nextNode);
                  else bubble.appendChild(nextNode);
                }
              }
            } else if (existingArtifactsEl) {
              existingArtifactsEl.remove();
            }
            patchMessageTimestampChrome(existingEl, item);
          } else if (item.type === "tools" && patchToolBatchEl(existingEl, item, isRunning, isLastItem)) {
            // Incrementally patched active/completed tool batch rows in place!
          } else {
            const wasOpen = existingEl.querySelector(":scope > details")?.open ?? existingEl.querySelector("details")?.open;
            const wasScheduledExpanded = existingEl.querySelector(".scheduled-task-bubble")?.classList.contains("expanded") === true;
            const wasVoiceExpanded = existingEl.querySelector(".voice-call-bubble")?.classList.contains("expanded") === true;
            const wasLongPromptExpanded = existingEl.querySelector(".long-prompt-bubble")?.classList.contains("expanded") === true;
            const openKeys = new Set();
            const prevStepKeys = new Set();
            existingEl.querySelectorAll("details[data-step-key], [data-step-key]").forEach(d => {
              const sk = d.getAttribute("data-step-key");
              if (sk) prevStepKeys.add(sk);
              if (d.tagName === "DETAILS" && d.open) openKeys.add(sk);
            });
            const nextHtml = generateItemHtml(item, isRunning, isLastItem, isActivePlan);
            existingEl.innerHTML = nextHtml;
            if (nextHtml.includes("agent-embed-card")) {
              existingEl.classList.add("has-live-embed");
            }
            if (item.type === "tools" && isRunning && prevStepKeys.size > 0) {
              existingEl.querySelectorAll("[data-step-key]").forEach(node => {
                const sk = node.getAttribute("data-step-key");
                if (sk && !prevStepKeys.has(sk)) {
                  node.classList.add("is-live-entering");
                }
              });
            }
            if (wasScheduledExpanded) {
              const newSched = existingEl.querySelector(".scheduled-task-bubble");
              if (newSched) {
                newSched.classList.add("expanded");
                newSched.setAttribute("aria-expanded", "true");
              }
            }
            if (wasVoiceExpanded) {
              const newVoice = existingEl.querySelector(".voice-call-bubble");
              if (newVoice) {
                newVoice.classList.add("expanded");
                newVoice.setAttribute("aria-expanded", "true");
                window.AIAssist?.hydrateVoiceCallBubble?.(newVoice);
              }
            }
            if (wasLongPromptExpanded) {
              const newLongPrompt = existingEl.querySelector(".long-prompt-bubble");
              if (newLongPrompt) {
                newLongPrompt.classList.add("expanded");
                newLongPrompt.setAttribute("aria-expanded", "true");
                const toggleBtn = newLongPrompt.querySelector('[data-action="toggle-long-prompt"]');
                if (toggleBtn) {
                  toggleBtn.setAttribute("aria-expanded", "true");
                  toggleBtn.setAttribute("aria-label", typeof t === "function" ? t("折叠提示词") : "折叠提示词");
                }
                const labelEl = newLongPrompt.querySelector(".long-prompt-toggle-label");
                if (labelEl) {
                  labelEl.textContent = typeof t === "function" ? t("收起") : "收起";
                }
              }
            }
            if (wasOpen) {
              const newDetails = existingEl.querySelector(":scope > details") || existingEl.querySelector("details");
              if (newDetails) {
                newDetails.open = true;
                hydrateLazyMarkdownIn(newDetails);
              }
            }
            if (openKeys.size > 0) {
              existingEl.querySelectorAll("details[data-step-key]").forEach(d => {
                if (openKeys.has(d.getAttribute("data-step-key"))) {
                  d.open = true;
                  hydrateLazyMarkdownIn(d);
                }
              });
            }
          }
          hasDOMChanges = true;
          changedEls.push(existingEl);
          changedItems.push(item);
        }
      } else {
        const newEl = document.createElement("div");
        newEl.id = item.id;
        // Smooth entrance only for genuinely incremental live rows (never bulk initial/cache/session-switch renders
        // or server confirmation swaps replacing a just-animated optimistic `temp-user-*` bubble)
        const skipEntranceAnim = preserveScrollOnPrepend || isSessionSwitch || !hasInitiallyAligned || isFromCache;
        const isOptimisticPromotion = (promotedFromOptimisticItemId && item.id === promotedFromOptimisticItemId)
          || (removedTempUserRow && item.type === "user" && isLastItem);
        newEl.className = (skipEntranceAnim || isOptimisticPromotion) ? rowClass : (rowClass + " message-entering");
        newEl.setAttribute("data-fp", fp);
        if (item.index !== undefined) newEl.setAttribute("data-step-index", String(item.index));
        const newItemTs = item.type === "tools" ? (item.startedAt || item.timestamp || "") : (item.timestamp || item.startedAt || "");
        if (newItemTs) newEl.setAttribute("data-ts", newItemTs);
        const newHtml = generateItemHtml(item, isRunning, isLastItem, isActivePlan);
        newEl.innerHTML = newHtml;
        if (newHtml.includes("agent-embed-card")) {
          newEl.classList.add("has-live-embed");
        }

        const expectedAtI = streamEl.children[i + childIdxOffset];
        const ciAnchor = document.getElementById("mgy-ci-runs-container");
        const indicator = document.getElementById("agent-thinking-indicator");
        const refNode = expectedAtI || ciAnchor || indicator || null;
        streamEl.insertBefore(newEl, refNode);
        hasDOMChanges = true;
        changedEls.push(newEl);
        changedItems.push(item);
      }
    }

    let thinkingIndicator = document.getElementById("agent-thinking-indicator");
    const focusSig = `${activeFocusText}|${activeFocusStartedAt}`;
    if (isAwaiting) {
      if (!thinkingIndicator) {
        thinkingIndicator = document.createElement("div");
        thinkingIndicator.id = "agent-thinking-indicator";
        thinkingIndicator.className = "message-row focus-indicator-row";
        thinkingIndicator.setAttribute("data-focus-sig", focusSig);
        thinkingIndicator.innerHTML = buildThinkingIndicatorHtml();
        streamEl.appendChild(thinkingIndicator);
        hasDOMChanges = true;
      } else if (thinkingIndicator.getAttribute("data-focus-sig") !== focusSig) {
        thinkingIndicator.className = "message-row focus-indicator-row";
        thinkingIndicator.setAttribute("data-focus-sig", focusSig);
        thinkingIndicator.innerHTML = buildThinkingIndicatorHtml();
        hasDOMChanges = true;
      }
    } else if (thinkingIndicator) {
      thinkingIndicator.remove();
      hasDOMChanges = true;
    }
  }
  syncFocusElapsedTimers();
  if (window.CIRunsManager?.mountInStream) window.CIRunsManager.mountInStream(streamEl);

  // Hydrate Mermaid, <agent-embed> & PR pills only within changed nodes (not the whole streamEl)
  if (hasDOMChanges || isSessionSwitch) {
    invalidateStreamUserRowsCache(streamEl);
  }
  if (hasDOMChanges) {
    maybeTriggerKatexLazyLoad(isSessionSwitch ? items : changedItems, isSessionSwitch ? streamEl : null, isSessionSwitch ? null : changedEls);
    window.AIAssist?.hydrateOpenStepDetails?.(streamEl, false);
    const hydrateRoots = isSessionSwitch ? [streamEl] : changedEls;
    for (const root of hydrateRoots) {
      renderAllMermaidDiagrams(root);
      if (typeof hydrateAllAgentEmbeds === "function") {
        hydrateAllAgentEmbeds(root);
      }
      window.V233?.hydrateChatPRPills?.(root);
    }
  }
  if (hasDOMChanges || isSessionSwitch) {
    window.V233?.applyBranchDecorations?.(streamEl, activeCascadeId);
  }

  // Skip auto-scroll adjustments when prepending earlier history steps so scrollTop stays anchored
  if (preserveScrollOnPrepend) {
    prevWasRunning = isRunning;
    clearTimeout(renderMessages._stepperTimer);
    renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
    return;
  }

  // 1. First-time render on entering a conversation: running -> bottom; unread -> Agent reply start; bookmark -> saved height; else bottom
  if (!hasInitiallyAligned) {
    hasInitiallyAligned = true;
    prevWasRunning = isRunning;
    const isStaleFallback = isFromCache && Boolean(chatEntryScrollContext && chatEntryScrollContext.cascadeId === activeCascadeId && chatEntryScrollContext.isCacheKnownStale);
    const rawTarget = resolveWebEntryScrollTarget(streamEl, items, isRunning);
    const target = (isStaleFallback && rawTarget.type === "unreadAgentStart")
      ? { type: "bottom" }
      : rawTarget;
    if (chatEntryScrollContext && chatEntryScrollContext.cascadeId === activeCascadeId) {
      const isAnchored = !isStaleFallback && (target.type === "bookmark" || target.type === "unreadAgentStart");
      chatEntryScrollContext.hasAppliedAnchor = isAnchored;
      chatEntryScrollContext.lastAppliedAnchorId = isAnchored ? (target.messageId || null) : null;
      if (!isFromCache) {
        chatEntryScrollContext.appliedServerUpgrade = true;
      }
    }
    applyWebEntryScrollTarget(streamEl, target);
    clearTimeout(renderMessages._stepperTimer);
    renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
    return;
  }

  // 1b. First fresh server snapshot after stale cache:
  //     Upgrade unread Agent reply start if server delivered a newer reply; restore missed bookmark; or pin bottom on real content change.
  if (
    !isFromCache &&
    chatEntryScrollContext &&
    chatEntryScrollContext.cascadeId === activeCascadeId &&
    !chatEntryScrollContext.hasUserManuallyScrolled &&
    !chatEntryScrollContext.appliedServerUpgrade
  ) {
    chatEntryScrollContext.appliedServerUpgrade = true;
    const upgradedTarget = resolveWebEntryScrollTarget(streamEl, items, isRunning);
    if (
      upgradedTarget.type === "unreadAgentStart" &&
      upgradedTarget.messageId !== chatEntryScrollContext.lastAppliedAnchorId
    ) {
      chatEntryScrollContext.hasAppliedAnchor = true;
      chatEntryScrollContext.lastAppliedAnchorId = upgradedTarget.messageId;
      prevWasRunning = isRunning;
      applyWebEntryScrollTarget(streamEl, upgradedTarget);
      clearTimeout(renderMessages._stepperTimer);
      renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
      return;
    }
    if (!chatEntryScrollContext.hasAppliedAnchor) {
      if (upgradedTarget.type === "bookmark") {
        chatEntryScrollContext.hasAppliedAnchor = true;
        chatEntryScrollContext.lastAppliedAnchorId = upgradedTarget.messageId;
        prevWasRunning = isRunning;
        applyWebEntryScrollTarget(streamEl, upgradedTarget);
        clearTimeout(renderMessages._stepperTimer);
        renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
        return;
      }
      if (chatEntryScrollContext.bookmark) {
        // 服务端最新快照中仍无旧书签锚点：清理失效书签
        chatScrollBookmarks.delete(activeCascadeId);
      }
      if (hasDOMChanges && autoFollowStream) {
        prevWasRunning = isRunning;
        applyWebEntryScrollTarget(streamEl, { type: "bottom" });
        clearTimeout(renderMessages._stepperTimer);
        renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
        return;
      }
    }
  }

  // 2. Active task finished: preserve position stably without upward jumping
  const justFinished = (prevWasRunning && !isRunning);
  prevWasRunning = isRunning;

  if (justFinished) {
    LocalQueueManager.onAgentCompleted();
    if (typeof refreshActionAvailability === "function") refreshActionAvailability();
    if (activeCascadeId && !activeCascadeId.startsWith("draft_") && typeof markConversationAsRead === "function") {
      markConversationAsRead(activeCascadeId, { force: true });
    }
    if (shouldFollowBottom) {
      userIsNearBottom = true;
      markProgrammaticStreamScroll(220);
      streamEl.scrollTop = streamEl.scrollHeight;
    }
  }

  // 3. Live streaming while running: pin to bottom ONLY while autoFollowStream is engaged
  if (isRunning && hasDOMChanges && shouldFollowBottom) {
    userIsNearBottom = true;
    markProgrammaticStreamScroll(220);
    streamEl.scrollTop = streamEl.scrollHeight;
  }

  clearTimeout(renderMessages._stepperTimer);
  renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
}

// --- Running Background Tasks Manager (Desktop Antigravity Parity) ---
const RunningTasksManager = {
  cascadeId: null,
  tasks: [],
  isExpanded: true,
  _lastRenderSig: "",

  init(cascadeId) {
    if (!cascadeId) {
      this.cascadeId = null;
      this.tasks = [];
      this.render();
      return;
    }
    if (this.cascadeId !== cascadeId) {
      this.cascadeId = cascadeId;
      this.tasks = [];
    }
    const expandedKey = `running-tasks-card-expanded-${cascadeId}`;
    const storedExpanded = localStorage.getItem(expandedKey);
    const defaultExpanded = !window.CompactModePrefs?.shouldCollapseTasks?.();
    this.isExpanded = (storedExpanded !== null) ? (storedExpanded === "true") : defaultExpanded;
    this.render();
  },

  syncCompactDefault() {
    this.isExpanded = !window.CompactModePrefs?.shouldCollapseTasks?.();
    if (this.cascadeId) {
      localStorage.removeItem(`running-tasks-card-expanded-${this.cascadeId}`);
    }
    this.render();
  },

  syncFromServer(serverTasks) {
    if (!Array.isArray(serverTasks)) {
      this.tasks = [];
    } else {
      this.tasks = serverTasks;
    }
    this.render();
  },

  toggleExpand() {
    this.isExpanded = !this.isExpanded;
    if (activeCascadeId) {
      try {
        localStorage.setItem(`running-tasks-card-expanded-${activeCascadeId}`, String(this.isExpanded));
      } catch (_) {}
    }
    this.render();
  },

  async stopTask(stepIndex, taskId, skipConfirm = false) {
    if (!activeCascadeId) return;
    if (!skipConfirm) {
      const targetTask = (this.tasks || []).find((item) => item.stepIndex === stepIndex || (taskId && item.id === taskId));
      const isDaemon = Boolean(targetTask?.isDaemon);
      let userConfirmEnabled = false;
      if (typeof window.Phase3?.shouldConfirmBeforeStop === "function") {
        userConfirmEnabled = window.Phase3.shouldConfirmBeforeStop();
      } else {
        try { userConfirmEnabled = localStorage.getItem("agy_confirm_before_stop") === "1"; } catch (_) {}
      }
      if (isDaemon || userConfirmEnabled) {
        const title = typeof t === "function"
          ? t(isDaemon ? "停止常驻服务？" : "停止后台任务？")
          : (isDaemon ? "停止常驻服务？" : "停止后台任务？");
        const msg = typeof t === "function"
          ? t(isDaemon ? "此任务为常驻服务，终止后对应本地端口或开发服务将下线。确定要停止吗？" : "确定要终止此后台任务吗？")
          : (isDaemon ? "此任务为常驻服务，终止后对应本地端口或开发服务将下线。确定要停止吗？" : "确定要终止此后台任务吗？");
        const confirmText = typeof t === "function"
          ? t(isDaemon ? "停止服务" : "确认停止")
          : (isDaemon ? "停止服务" : "确认停止");
        if (!(await window.MgyDialog.confirm(msg, { title, confirmText, destructive: true }))) return;
      }
    }

    try {
      const resp = await fetch("/gateway/cascade/task/stop", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId: activeCascadeId,
          stepIndex: stepIndex,
          taskId: taskId || `task-${stepIndex}`
        })
      });
      if (!resp.ok) {
        const data = await resp.json().catch(() => ({}));
        throw new Error(data.error || `HTTP ${resp.status}`);
      }
      // Optimistically remove from local tasks list
      this.tasks = this.tasks.filter(t => t.stepIndex !== stepIndex && t.id !== taskId);
      this.render();
    } catch (err) {
      if (window.ErrorDiagnostics?.showChatErrorBanner) {
        window.ErrorDiagnostics.showChatErrorBanner(err, { action: "stopTask" });
      } else if (window.MgyDialog?.alert) {
        window.MgyDialog.alert(typeof t === "function" ? t("终止任务失败: " + err.message) : "终止任务失败: " + err.message);
      } else {
        alert(typeof t === "function" ? t("终止任务失败: " + err.message) : "终止任务失败: " + err.message);
      }
    }
  },

  render() {
    const cardEl = document.getElementById("running-tasks-card");
    const countEl = document.getElementById("tasks-badge-count");
    const titleEl = document.getElementById("tasks-header-title");
    const wrapperEl = document.getElementById("tasks-content-wrapper");
    const arrowEl = cardEl?.querySelector(".expand-arrow");
    const listEl = document.getElementById("tasks-items-list");
    if (!cardEl || !countEl || !wrapperEl || !listEl) return;

    const quickStopEl = document.getElementById("tasks-header-quick-stop");
    if (this.tasks.length === 0) {
      if (this._lastRenderSig === "empty" && cardEl.classList.contains("hidden")) return;
      cardEl.classList.add("hidden");
      listEl.innerHTML = "";
      if (quickStopEl) quickStopEl.innerHTML = "";
      this._lastRenderSig = "empty";
      return;
    }

    const renderSig = JSON.stringify({
      exp: this.isExpanded,
      tasks: this.tasks.map(t => [
        t.id || "",
        t.stepIndex ?? 0,
        t.toolSummary || "",
        t.toolAction || "",
        t.toolName || "",
        t.commandLine || "",
      ]),
    });
    if (renderSig === this._lastRenderSig && !cardEl.classList.contains("hidden")) {
      return;
    }
    this._lastRenderSig = renderSig;

    cardEl.classList.remove("hidden");
    countEl.textContent = this.tasks.length;
    if (titleEl) {
      titleEl.textContent = `${this.tasks.length} 个任务正在执行`;
    }

    if (this.isExpanded) {
      wrapperEl.classList.remove("collapsed");
      arrowEl?.classList.remove("collapsed");
    } else {
      wrapperEl.classList.add("collapsed");
      arrowEl?.classList.add("collapsed");
    }

    if (quickStopEl) {
      if (!this.isExpanded && this.tasks.length === 1) {
        const t = this.tasks[0];
        const tIdEsc = escapeHtml(t.id || "");
        quickStopEl.innerHTML = `
          <button type="button" class="task-stop-btn" data-action="stop-task" data-step="${Number(t.stepIndex) || 0}" data-id="${tIdEsc}" title="终止任务" aria-label="终止任务">
            <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 -960 960 960" fill="currentColor">
              <path d="M330-330H630V-630H330v300ZM480.07-100q-78.84,0-148.2-29.92T211.18-211.13T129.93-331.76T100-479.93t29.92-148.2t81.21-120.68t120.63-81.25T479.93-860t148.2,29.92t120.68,81.21t81.25,120.63T860-480.07t-29.92,148.2T748.87-211.18T628.24-129.93T480.07-100ZM480-160q134,0 227-93t93-227T707-707T480-800T253-707T160-480t93,227t227,93Zm0-320Z"></path>
            </svg>
          </button>
        `;
      } else {
        quickStopEl.innerHTML = "";
      }
    }

    listEl.innerHTML = this.tasks.map(task => {
      const fallbackDesc = typeof t === "function" ? t("后台任务") : "后台任务";
      const desc = escapeHtml(task.toolSummary || task.toolAction || formatToolName(task.toolName) || fallbackDesc);
      const rawCmd = task.commandLine || (typeof t === "function" ? t("运行中...") : "运行中...");
      const cmd = escapeHtml(rawCmd);
      const idEsc = escapeHtml(task.id || "");
      const stepNum = Number(task.stepIndex) || 0;
      return `
        <div class="task-item-row" data-id="${idEsc}" data-step="${stepNum}">
          <div class="task-item-body">
            <span class="task-item-desc">${desc}</span>
            <span class="task-item-cmd" data-action="copy-task-command" data-cmd="${cmd}" title="点击复制命令: ${cmd}">${cmd}</span>
          </div>
          <div class="p3-btn-group">
            <button type="button" class="p3-mini-btn" data-action="send-task-to-background" data-step="${stepNum}" title="转入后台">转后台</button>
            <button type="button" class="p3-mini-btn" data-action="open-tools-board" data-tab="tasks" title="交互终端">终端</button>
            <button class="task-stop-btn" data-action="stop-task" data-step="${stepNum}" data-id="${idEsc}" title="终止任务" aria-label="终止任务">
              <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 -960 960 960" fill="currentColor">
                <path d="M330-330H630V-630H330v300ZM480.07-100q-78.84,0-148.2-29.92T211.18-211.13T129.93-331.76T100-479.93t29.92-148.2t81.21-120.68t120.63-81.25T479.93-860t148.2,29.92t120.68,81.21t81.25,120.63T860-480.07t-29.92,148.2T748.87-211.18T628.24-129.93T480.07-100ZM480-160q134,0 227-93t93-227T707-707T480-800T253-707T160-480t93,227t227,93Zm0-320Z"></path>
              </svg>
            </button>
          </div>
        </div>
      `;
    }).join("");
  }
};

function copyTaskCommandEl(el) {
  if (!el) return;
  const cmd = el.getAttribute("data-cmd") || el.dataset?.origLabel || el.textContent || "";
  if (!cmd) return;
  const onCopied = () => {
    if (!el.classList.contains("copied") && el.dataset) {
      el.dataset.origLabel = el.textContent || cmd;
    }
    const restoreText = el.dataset?.origLabel || cmd;
    el.classList.add("copied");
    el.textContent = typeof t === "function" ? t("✓ 已复制命令") : "✓ 已复制命令";
    if (el._copyResetTimer) clearTimeout(el._copyResetTimer);
    el._copyResetTimer = setTimeout(() => {
      el._copyResetTimer = 0;
      el.classList.remove("copied");
      el.textContent = restoreText;
    }, 1300);
  };
  if (typeof window !== "undefined" && typeof window.copyTextToClipboard === "function") {
    Promise.resolve(window.copyTextToClipboard(cmd)).then((ok) => {
      if (ok !== false) onCopied();
    }).catch(() => {});
  } else {
    navigator.clipboard?.writeText(cmd).then(onCopied).catch(() => {});
  }
}

