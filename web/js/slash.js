// 斜杠命令：输入框里键入 "/" 弹出命令列表（系统命令 + 技能，与桌面端 "/" 菜单同源）；
// 选中后命令变成输入框上方的标签，发送时作为 items 里的 slashCommand 条目随消息一起发出。
// 网关用权威定义替换条目内容，客户端只传名字（见 internal/proxy/slash_commands.go）。

const slashState = {
  commands: [],
  loading: false,
  loaded: false,
  scopeKey: "",
  inFlightScope: "",
  cacheByScope: new Map(),
  selected: [], // [{ name, title, kind, icon, definitionPath }]
  cascadeId: "", // 选中该命令列表时所在的会话标识
  dismissedSlashIdx: -1,
  isComposing: false,
  highlightedIndex: -1,
  lastQueryKey: null,
  visibleCommands: [],
  lastCompositionEndAt: 0,
  suppressNavKeyup: false,
};

// Pure keyboard shortcut & picker navigation policy (parity with Android ChatKeyboardShortcutPolicy.kt)
const MgyComposerShortcuts = (() => {
  const COMPOSITION_GRACE_WINDOW_MS = 80;

  function nowTimestamp() {
    if (typeof performance !== "undefined" && typeof performance.now === "function") {
      return performance.now();
    }
    return Date.now();
  }

  function isWithinCompositionGraceWindow(nowMs, lastCompositionEndMs) {
    if (!lastCompositionEndMs || lastCompositionEndMs <= 0) return false;
    const elapsed = nowMs - lastCompositionEndMs;
    return elapsed >= 0 && elapsed < COMPOSITION_GRACE_WINDOW_MS;
  }

  function movePrevious(current, itemCount) {
    if (!Number.isFinite(itemCount) || itemCount <= 0) return -1;
    if (!Number.isInteger(current) || current < 0 || current >= itemCount) return itemCount - 1;
    return current <= 0 ? itemCount - 1 : current - 1;
  }

  function moveNext(current, itemCount) {
    if (!Number.isFinite(itemCount) || itemCount <= 0) return -1;
    if (!Number.isInteger(current) || current < 0 || current >= itemCount) return 0;
    return (current + 1) % itemCount;
  }

  function resolvedConfirmIndex(current, itemCount) {
    if (!Number.isFinite(itemCount) || itemCount <= 0) return -1;
    return Number.isInteger(current) && current >= 0 && current < itemCount ? current : 0;
  }

  function clampAfterListChange(current, itemCount, defaultFirst = true) {
    if (!Number.isFinite(itemCount) || itemCount <= 0) return -1;
    if (!Number.isInteger(current) || current < 0) return defaultFirst ? 0 : -1;
    return Math.min(current, itemCount - 1);
  }

  function resolveComposerKey(params) {
    const {
      key,
      keyCode = 0,
      repeat = false,
      ctrlKey = false,
      metaKey = false,
      altKey = false,
      shiftKey = false,
      isComposing = false,
      nowMs = 0,
      lastCompositionEndMs = 0,
      isExpanded = false,
      isPickerOpen = false,
      pickerItemCount = 0,
      pickerLoading = false,
      canAlternateSend = false,
    } = params || {};

    if (isComposing || keyCode === 229) return null;

    const hasCtrlOrMeta = Boolean(ctrlKey || metaKey);
    const withinGrace = isWithinCompositionGraceWindow(nowMs, lastCompositionEndMs);

    // Ctrl/Meta + Enter (and Shift variant for alternate delivery strategy)
    if (key === "Enter" && hasCtrlOrMeta && !altKey) {
      if (repeat) return "consume_noop";
      return shiftKey && canAlternateSend ? "send_alternate" : "send_default";
    }

    // Floating `/` or `@` picker navigation while composer holds focus
    if (isPickerOpen && !hasCtrlOrMeta && !altKey && !shiftKey) {
      if (key === "ArrowUp") {
        if (pickerItemCount > 0) return "picker_move_prev";
        return pickerLoading ? "consume_noop" : null;
      }
      if (key === "ArrowDown") {
        if (pickerItemCount > 0) return "picker_move_next";
        return pickerLoading ? "consume_noop" : null;
      }
      if (key === "Tab") {
        if (repeat || withinGrace) return "consume_noop";
        return pickerItemCount > 0 ? "picker_confirm" : "consume_noop";
      }
      if (key === "Enter") {
        if (pickerItemCount > 0) {
          return repeat || withinGrace ? "consume_noop" : "picker_confirm";
        }
        if (pickerLoading) return "consume_noop";
        // No matching command/mention & not loading: fall through so regular box can still send literal text
      }
      if (key === "Escape") {
        return repeat || withinGrace ? "consume_noop" : "picker_dismiss";
      }
    }

    // Single-layer Escape in expanded composer (only after any active picker is dismissed)
    if (key === "Escape" && isExpanded && !hasCtrlOrMeta && !altKey && !shiftKey) {
      return repeat || withinGrace ? "consume_noop" : "collapse_expanded";
    }

    // Bare Enter in compact composer sends message (Shift+Enter inserts newline)
    if (!isExpanded && key === "Enter" && !shiftKey && !altKey && !hasCtrlOrMeta) {
      return repeat || withinGrace ? "consume_noop" : "send_default";
    }

    return null;
  }

  function handleComposerKeydown(e, opts = {}) {
    if (!e) return false;
    const inputEl = opts.inputEl || e.currentTarget || null;
    const isExpanded = Boolean(opts.isExpanded);
    const mentionOpen = Boolean(window.Phase3?.mentionOpen);
    const slashOpen = !mentionOpen && isSlashPickerVisible();
    const isPickerOpen = mentionOpen || slashOpen;
    const pickerItemCount = mentionOpen
      ? (Array.isArray(window.Phase3?.mentionItems) ? window.Phase3.mentionItems.length : 0)
      : (slashOpen ? (Array.isArray(slashState.visibleCommands) ? slashState.visibleCommands.length : 0) : 0);
    const pickerLoading = mentionOpen
      ? Boolean(window.Phase3?._mentionLoading)
      : (slashOpen ? Boolean(slashState.loading) : false);
    const lastCompEnd = Math.max(
      Number(inputEl?._mgyLastCompositionEndAt || 0),
      Number(slashState.lastCompositionEndAt || 0)
    );
    const canAlt = typeof window.canAlternateSendMessage === "function" && Boolean(window.canAlternateSendMessage());

    const action = resolveComposerKey({
      key: e.key,
      keyCode: e.keyCode || 0,
      repeat: Boolean(e.repeat),
      ctrlKey: Boolean(e.ctrlKey),
      metaKey: Boolean(e.metaKey),
      altKey: Boolean(e.altKey),
      shiftKey: Boolean(e.shiftKey),
      isComposing: Boolean(e.isComposing),
      nowMs: nowTimestamp(),
      lastCompositionEndMs: lastCompEnd,
      isExpanded,
      isPickerOpen,
      pickerItemCount,
      pickerLoading,
      canAlternateSend: canAlt,
    });

    if (!action) return false;

    e.preventDefault?.();
    e.stopImmediatePropagation?.();

    switch (action) {
      case "consume_noop":
        return true;
      case "send_default":
        if (typeof sendMessage === "function") sendMessage();
        return true;
      case "send_alternate":
        if (typeof window.sendMessageAlternate === "function") {
          window.sendMessageAlternate();
        } else if (typeof sendMessage === "function") {
          sendMessage();
        }
        return true;
      case "picker_move_prev":
        if (mentionOpen) {
          if (window.Phase3) window.Phase3._mentionSuppressNavKeyup = true;
          window.Phase3?.moveMentionHighlight?.(-1);
        } else {
          slashState.suppressNavKeyup = true;
          moveSlashHighlight(-1);
        }
        return true;
      case "picker_move_next":
        if (mentionOpen) {
          if (window.Phase3) window.Phase3._mentionSuppressNavKeyup = true;
          window.Phase3?.moveMentionHighlight?.(1);
        } else {
          slashState.suppressNavKeyup = true;
          moveSlashHighlight(1);
        }
        return true;
      case "picker_confirm":
        if (mentionOpen) {
          window.Phase3?.confirmMentionHighlight?.();
        } else {
          confirmSlashHighlight();
        }
        return true;
      case "picker_dismiss":
        if (mentionOpen) {
          window.Phase3?.closeMentionPicker?.({ userDismissed: true });
        } else {
          dismissSlashPicker();
        }
        return true;
      case "collapse_expanded":
        window.Phase3?.closeExpandedComposer?.();
        return true;
      default:
        return false;
    }
  }

  return {
    COMPOSITION_GRACE_WINDOW_MS,
    nowTimestamp,
    isWithinCompositionGraceWindow,
    movePrevious,
    moveNext,
    resolvedConfirmIndex,
    clampAfterListChange,
    resolveComposerKey,
    handleComposerKeydown,
  };
})();

if (typeof window !== "undefined") {
  window.MgyComposerShortcuts = MgyComposerShortcuts;
}

// 桌面端（Antigravity Desktop）斜杠命令与技能 SVG 路径（统一归一化到 viewBox="0 0 960 960"）
const SLASH_ICON_PATHS = {
  forum:
    "M852.31 826.15 L710.77 684.61 L320 684.61 Q290.81 684.61 270.02 663.82 Q249.23 643.03 249.23 613.84 L249.23 589.23 L684.62 589.23 Q714.45 589.23 735.69 567.99 Q756.93 546.75 756.93 516.92 L756.93 240 L781.54 240 Q810.73 240 831.52 260.79 Q852.31 281.58 852.31 310.77 L852.31 826.15 Z M167.69 505.85 L224.31 449.23 L604.62 449.23 Q610.01 449.23 613.47 445.77 Q616.93 442.31 616.93 436.92 L616.93 172.31 Q616.93 166.92 613.47 163.46 Q610.01 160 604.62 160 L180 160 Q174.61 160 171.15 163.46 Q167.69 166.92 167.69 172.31 L167.69 505.85 Z M107.69 650.77 L107.69 172.31 Q107.69 142.48 128.93 121.24 Q150.17 100 180 100 L604.62 100 Q634.45 100 655.69 121.24 Q676.93 142.48 676.93 172.31 L676.93 436.92 Q676.93 466.75 655.69 487.99 Q634.45 509.23 604.62 509.23 L249.23 509.23 L107.69 650.77 Z",
  code_blocks:
    "M384 610.15 L426.15 567.38 L338.77 480 L425.77 393 L383.62 350.23 L253.85 480 L384 610.15 Z M576 610.15 L706.15 480 L576 349.85 L533.85 392.62 L621.23 480 L533.85 567.38 L576 610.15 Z M212.31 820 Q182 820 161 799 Q140 778 140 747.69 L140 212.31 Q140 182 161 161 Q182 140 212.31 140 L747.69 140 Q778 140 799 161 Q820 182 820 212.31 L820 747.69 Q820 778 799 799 Q778 820 747.69 820 L212.31 820 Z M212.31 760 L747.69 760 Q752.31 760 756.15 756.15 Q759.99 752.3 760 747.69 L760 212.31 Q760 207.69 756.15 203.85 Q752.3 200.01 747.69 200 L212.31 200 Q207.69 200 203.85 203.85 Q200.01 207.7 200 212.31 L200 747.69 Q200 752.31 203.85 756.15 Q207.7 759.99 212.31 760 Z",
  ballot:
    "M480 400 L672.31 400 L672.31 340 L480 340 L480 400 Z M480 620 L672.31 620 L672.31 560 L480 560 L480 620 Z M405.73 415.73 Q424.61 396.85 424.61 370 Q424.61 343.15 405.73 324.27 Q386.85 305.39 360 305.39 Q333.15 305.39 314.27 324.27 Q295.39 343.15 295.39 370 Q295.39 396.85 314.27 415.73 Q333.15 434.61 360 434.61 Q386.85 434.61 405.73 415.73 Z M405.73 635.73 Q424.61 616.85 424.61 590 Q424.61 563.15 405.73 544.27 Q386.85 525.39 360 525.39 Q333.15 525.39 314.27 544.27 Q295.39 563.15 295.39 590 Q295.39 616.85 314.27 635.73 Q333.15 654.61 360 654.61 Q386.85 654.61 405.73 635.73 Z M212.31 820 Q182 820 161 799 Q140 778 140 747.69 L140 212.31 Q140 182 161 161 Q182 140 212.31 140 L747.69 140 Q778 140 799 161 Q820 182 820 212.31 L820 747.69 Q820 778 799 799 Q778 820 747.69 820 L212.31 820 Z M212.31 760 L747.69 760 Q752.31 760 756.15 756.15 Q759.99 752.3 760 747.69 L760 212.31 Q760 207.69 756.15 203.85 Q752.3 200.01 747.69 200 L212.31 200 Q207.69 200 203.85 203.85 Q200.01 207.7 200 212.31 L200 747.69 Q200 752.31 203.85 756.15 Q207.7 759.99 212.31 760 Z",
  timer:
    "M367.69 110 L367.69 50 L592.31 50 L592.31 110 L367.69 110 Z M450 552.31 L510 552.31 L510 327.69 L450 327.69 L450 552.3 Z M348 833.23 Q286.15 806.46 239.85 760.15 Q193.55 713.84 166.77 652 Q139.99 590.16 140 520 Q140.01 449.84 166.77 388 Q193.53 326.16 239.85 279.85 Q286.17 233.54 348 206.77 Q409.83 180 480 180 Q540.08 180 595.73 200.38 Q651.38 220.76 699.08 258.76 L748.93 208.91 L791.08 251.06 L741.23 300.91 Q779.23 348.6 799.61 404.26 Q819.99 459.92 820 520 Q820 590.15 793.23 652 Q766.46 713.85 720.15 760.15 Q673.84 806.45 612 833.23 Q550.16 860.01 480 860 Q409.84 859.99 348 833.23 Z M678 718 Q760 636 760 520 Q760 404 678 322 Q596 240 480 240 Q364 240 282 322 Q200 404 200 520 Q200 636 282 718 Q364 800 480 800 Q596 800 678 718 Z",
  collapse_all:
    "M296 866.15 L253.85 824 L480 597.85 L706.15 824 L664 866.15 L480 682.15 L296 866.15 Z M480 362.15 L253.85 136 L296 93.85 L480 277.85 L664 93.85 L706.15 136 L480 362.15 Z",
  schedule:
    "M618.92 661.08 L661.07 618.93 L510 467.84 L510 280 L450 280 L450 492.15 L618.92 661.08 Z M480.07 860 Q401.23 860 331.87 830.08 Q262.51 800.16 211.18 748.87 Q159.85 697.58 129.93 628.24 Q100.01 558.9 100 480.07 Q99.99 401.24 129.92 331.87 Q159.85 262.5 211.13 211.19 Q262.41 159.88 331.76 129.94 Q401.11 100 479.93 100 Q558.75 100 628.13 129.92 Q697.51 159.84 748.81 211.13 Q800.11 262.42 830.06 331.76 Q860.01 401.1 860 479.93 Q859.99 558.76 830.08 628.13 Q800.17 697.5 748.87 748.82 Q697.57 800.14 628.24 830.07 Q558.91 860 480.07 860 Z M480 800 Q613 800 706.5 706.5 Q800 613 800 480 Q800 347 706.5 253.5 Q613 160 480 160 Q347 160 253.5 253.5 Q160 347 160 480 Q160 613 253.5 706.5 Q347 800 480 800 Z",
  language:
    "M332.5 830.04 Q263.15 800.08 211.54 748.46 Q159.93 696.84 129.96 627.5 Q99.99 558.16 100 479.69 Q100.01 401.22 129.96 332.19 Q159.91 263.16 211.54 211.54 Q263.17 159.92 332.5 129.96 Q401.83 100 480.31 100 Q558.79 100 627.81 129.96 Q696.83 159.92 748.46 211.54 Q800.09 263.16 830.04 332.19 Q859.99 401.22 860 479.69 Q860.01 558.16 830.04 627.5 Q800.07 696.84 748.46 748.46 Q696.85 800.08 627.81 830.04 Q558.77 860 480.31 860 Q401.85 860 332.5 830.04 Z M480 799.15 Q510.62 758.53 531.54 717.23 Q552.46 675.93 565.62 626.92 L394.38 626.92 Q408.3 677.46 428.84 718.77 Q449.38 760.08 480 799.15 Z M402.54 788.15 Q379.54 755.15 361.23 713.11 Q342.92 671.07 332.77 626.92 L197.08 626.92 Q228.77 689.23 282.08 731.61 Q335.39 773.99 402.54 788.15 Z M557.46 788.15 Q624.61 774 677.92 731.62 Q731.23 689.24 762.92 626.93 L627.23 626.93 Q615.15 671.47 596.84 713.51 Q578.53 755.55 557.45 788.16 Z M171.92 566.92 L320.62 566.92 Q316.85 544.61 315.16 523.19 Q313.47 501.77 313.46 480 Q313.45 458.23 315.15 436.81 Q316.85 415.39 320.61 393.08 L171.92 393.08 Q166.15 413.46 163.07 435.46 Q159.99 457.46 160 480 Q160.01 502.54 163.08 524.54 Q166.15 546.54 171.93 566.92 Z M380.61 566.92 L579.39 566.92 Q583.16 544.61 584.85 523.57 Q586.54 502.53 586.54 480 Q586.54 457.47 584.85 436.42 Q583.16 415.37 579.39 393.07 L380.61 393.07 Q376.84 415.38 375.15 436.42 Q373.46 457.46 373.46 480 Q373.46 502.54 375.15 523.58 Q376.84 544.62 380.61 566.93 Z M639.38 566.92 L788.08 566.92 Q793.85 546.54 796.93 524.54 Q800.01 502.54 800 480 Q799.99 457.46 796.92 435.46 Q793.85 413.46 788.07 393.08 L639.38 393.08 Q643.15 415.39 644.84 436.81 Q646.53 458.23 646.54 480 Q646.55 501.77 644.85 523.19 Q643.15 544.61 639.39 566.92 Z M627.23 333.08 L762.92 333.08 Q730.85 270 678.5 228.38 Q626.15 186.76 557.46 171.46 Q580.46 206.38 598.38 247.85 Q616.3 289.32 627.23 333.08 Z M394.38 333.08 L565.62 333.08 Q551.7 282.93 530.58 240.66 Q509.46 198.39 480 160.85 Q450.54 198.39 429.42 240.66 Q408.3 282.93 394.38 333.08 Z M197.07 333.08 L332.77 333.08 Q343.69 289.31 361.62 247.85 Q379.55 206.39 402.54 171.46 Q333.46 186.77 281.31 228.58 Q229.16 270.39 197.08 333.08 Z",
  graph_2:
    "M206.97 860 Q162.4 860 131.2 828.7 Q100 797.4 100 752.69 Q100 716.38 121.92 687.88 Q143.84 659.38 177.3 650.07 L177.3 557.68 Q177.3 513.07 208.84 481.53 Q240.38 449.99 285 450 L450 450 L450 309.92 Q416.54 300.61 394.62 272.11 Q372.7 243.61 372.7 207.3 Q372.7 162.59 403.9 131.29 Q435.1 99.99 479.66 100 Q524.22 100.01 555.77 131.3 Q587.32 162.59 587.31 207.31 Q587.31 243.62 565.39 272.12 Q543.47 300.62 510 309.92 L510 450 L675 450 Q719.61 450 751.15 481.54 Q782.69 513.08 782.69 557.69 L782.69 650.08 Q816.15 659.39 838.07 687.89 Q859.99 716.39 860 752.69 Q860 797.4 828.46 828.7 Q796.92 860 752.35 860 Q707.78 860 676.58 828.7 Q645.38 797.4 645.38 752.69 Q645.38 716.38 667.3 687.88 Q689.22 659.38 722.68 650.07 L722.68 557.68 Q722.68 537.41 708.97 523.7 Q695.26 509.99 675 510 L510 510 L510 650.08 Q543.46 659.39 565.38 687.89 Q587.3 716.39 587.3 752.7 Q587.3 797.41 555.76 828.71 Q524.22 860.01 479.66 860 Q435.1 859.99 403.89 828.7 Q372.68 797.41 372.69 752.69 Q372.69 716.38 394.61 687.88 Q416.53 659.38 450 650.08 L450 510 L285 510 Q264.73 510 251.02 523.71 Q237.31 537.42 237.31 557.69 L237.31 650.08 Q270.77 659.39 292.69 687.89 Q314.61 716.39 314.61 752.7 Q314.61 797.41 283.07 828.71 Q251.53 860.01 206.97 860 Z M207.12 800 Q227 800 240.81 786.4 Q254.62 772.8 254.62 752.71 Q254.62 732.62 240.9 719 Q227.18 705.38 206.92 705.38 Q187.23 705.38 173.61 719.19 Q159.99 733 160 752.69 Q160.01 772.38 173.62 786.19 Q187.23 800 207.12 800 Z M479.81 800 Q499.69 800 513.5 786.4 Q527.31 772.8 527.31 752.71 Q527.31 732.62 513.6 719 Q499.89 705.38 479.62 705.38 Q459.93 705.38 446.31 719.19 Q432.69 733 432.69 752.69 Q432.69 772.38 446.31 786.19 Q459.93 800 479.81 800 Z M752.5 800 Q772.38 800 786.19 786.4 Q800 772.8 800 752.71 Q800 732.62 786.29 719 Q772.58 705.38 752.31 705.38 Q732.62 705.38 719 719.19 Q705.38 733 705.38 752.69 Q705.38 772.38 719 786.19 Q732.62 800 752.5 800 Z M479.81 254.62 Q499.69 254.62 513.5 241.02 Q527.31 227.42 527.31 207.33 Q527.31 187.24 513.6 173.62 Q499.89 160 479.62 160 Q459.93 160 446.31 173.81 Q432.69 187.62 432.69 207.31 Q432.69 227 446.31 240.81 Q459.93 254.62 479.81 254.62 Z",
  lightbulb_2:
    "M407.31 712.31 Q377.39 712.31 356.2 691.12 Q335.01 669.93 335 640 L335 576.15 Q280.69 539.84 250.35 482.69 Q220.01 425.54 220 360.38 Q220 251.84 295.73 175.92 Q371.46 100 480 100 Q588.54 100 664.27 175.73 Q740 251.46 740 360 Q740 425.54 709.65 482.38 Q679.3 539.22 625 576.15 L625 640 Q625 669.92 603.81 691.11 Q582.62 712.3 552.7 712.3 L407.31 712.3 Z M407.31 652.31 L552.69 652.31 Q558.08 652.31 561.54 648.85 Q565 645.39 565 640 L565 544.54 L594 524 Q634.62 495.62 657.31 452.31 Q680 409 680 360 Q680 277 621.5 218.5 Q563 160 480 160 Q397 160 338.5 218.5 Q280 277 280 360 Q280 409 302.69 452.31 Q325.38 495.62 366 524 L395 544.54 L395 640 Q395 645.39 398.46 648.85 Q401.92 652.31 407.31 652.31 Z M403.46 860 Q390.69 860 382.08 851.38 Q373.47 842.76 373.46 830 L373.46 800 L586.54 800 L586.54 830 Q586.54 842.77 577.92 851.38 Q569.3 859.99 556.54 860 L403.46 860 Z",
  bolt:
    "M422 728 L629 480 L469 480 L498 253 L313 520 L452 520 L422 728 Z M343.08 857.69 L383.08 580 L198.08 580 L527.69 104.23 L576.92 104.23 L537.31 420 L757.31 420 L392.31 857.69 L343.08 857.69 Z",
  code:
    "M320 706.15 L93.85 480 L320 253.85 L362.77 296.62 L178.77 480.62 L362.15 664 L320 706.15 Z M640 706.15 L597.23 663.38 L781.23 479.38 L597.85 296 L640 253.85 L866.15 480 L640 706.15 Z",
  chat_add_on:
    "M130 775.77 L130 202.31 Q130 172.48 151.24 151.24 Q172.48 130 202.31 130 L677.69 130 Q707.52 130 728.76 151.24 Q750 172.48 750 202.31 L750 401.85 Q742.5 400.62 735 400.31 Q727.5 400 720 400 Q712.5 400 705 400.31 Q697.5 400.62 690 401.85 L690 202.31 Q690 196.92 686.54 193.46 Q683.08 190 677.69 190 L202.31 190 Q196.92 190 193.46 193.46 Q190 196.92 190 202.31 L190 610 L481.85 610 Q480.62 617.5 480.31 625 Q480 632.5 480 640 Q480 647.5 480.31 655 Q480.62 662.5 481.85 670 L235.77 670 L130 775.77 Z M282.31 350 L597.69 350 L597.69 290 L282.31 290 L282.31 350 Z M282.31 510 L477.69 510 L477.69 450 L282.31 450 L282.31 510 Z M690 790 L690 670 L570 670 L570 610 L690 610 L690 490 L750 490 L750 610 L870 610 L870 670 L750 670 L750 790 L690 790 Z",
};

const DEFAULT_SYSTEM_SLASH_ICONS = {
  "grill-me": "forum",
  plan: "ballot",
  goal: "timer",
  compact: "collapse_all",
  workflow: "graph_2",
  run_workflow: "graph_2",
  schedule: "schedule",
  automation: "schedule",
  browser: "language",
  teamwork: "graph_2",
  swarm: "swarm_bee",
  learn: "lightbulb_2",
  boost: "bolt",
  btw: "chat_add_on",
};

function resolveSlashCommandIcon(name, icon, kind) {
  const cleanName = String(name || "").trim();
  const trimmed = String(icon || "").trim();
  if (
    cleanName.toLowerCase() === "swarm" ||
    trimmed.toLowerCase() === "swarm_bee" ||
    trimmed.toLowerCase() === "hub"
  ) {
    return "swarm_bee";
  }
  if (trimmed && SLASH_ICON_PATHS[trimmed]) return trimmed;
  const sys = DEFAULT_SYSTEM_SLASH_ICONS[cleanName] || DEFAULT_SYSTEM_SLASH_ICONS[cleanName.toLowerCase()];
  if (sys) return sys;
  if (kind === "skill") return "code_blocks";
  return "code";
}

function renderSlashCommandIconSvg(name, icon, kind, size = 16, className = "") {
  const iconKey = resolveSlashCommandIcon(name, icon, kind);
  if (iconKey === "swarm_bee") {
    const w = Math.max(12, Math.round(size * 1.22));
    const beeUrl =
      typeof SwarmUI !== "undefined" && typeof SwarmUI.getQueenBeeSpriteURL === "function"
        ? SwarmUI.getQueenBeeSpriteURL(false)
        : "";
    const cls = ["slash-swarm-bee-icon", className].filter(Boolean).join(" ");
    if (beeUrl) {
      return `<span class="${cls}" data-slash-icon="swarm_bee" style="width:${w}px;height:${size}px;background-image:url('${beeUrl}');background-size:100% 100%;" aria-hidden="true"></span>`;
    }
    return `<svg class="${cls}" data-slash-icon="swarm_bee" width="${w}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M 12 3 L 16.2 5.4 L 16.2 10.2 L 12 12.6 L 7.8 10.2 L 7.8 5.4 Z M 7.8 10.2 L 12 12.6 L 12 17.4 L 7.8 19.8 L 3.6 17.4 L 3.6 12.6 Z M 16.2 10.2 L 20.4 12.6 L 20.4 17.4 L 16.2 19.8 L 12 17.4 L 12 12.6 Z"></path></svg>`;
  }
  const path = SLASH_ICON_PATHS[iconKey] || SLASH_ICON_PATHS.code_blocks;
  const cls = className ? ` class="${className}"` : "";
  return `<svg${cls} data-slash-icon="${iconKey}" width="${size}" height="${size}" viewBox="0 0 960 960" fill="currentColor" aria-hidden="true"><path d="${path}"></path></svg>`;
}

// 从 trajectory 的 userInput 对象提取展示文字与斜杠命令条目
function extractUserInputTextAndSlashCommands(userInput) {
  const slashCommands = [];
  const quotes = [];
  const itemParts = [];
  const items = Array.isArray(userInput?.items) ? userInput.items : [];
  for (const it of items) {
    const scInfo = it?.item?.slashCommand?.info;
    if (scInfo && scInfo.name) {
      const name = String(scInfo.name).trim();
      const rawType = String(scInfo.type || "");
      const kind = rawType.includes("SKILL")
        ? "skill"
        : DEFAULT_SYSTEM_SLASH_ICONS[name]
          ? "system"
          : "skill";
      const icon = resolveSlashCommandIcon(name, scInfo.icon, kind);
      const definitionPath = String(scInfo.definitionPath || "").trim();
      slashCommands.push(definitionPath ? { name, icon, kind, definitionPath } : { name, icon, kind });
      itemParts.push("/" + name);
    } else if (it?.item?.textBlock && typeof it.item.textBlock.content === "string" && it.item.textBlock.content.trim()) {
      const tb = it.item.textBlock;
      const content = tb.content.trim();
      const label = typeof tb.label === "string" && tb.label.trim() ? tb.label.trim() : "Quote";
      const displayLabel = typeof tb.displayLabel === "string" && tb.displayLabel.trim() ? tb.displayLabel.trim() : "";
      quotes.push(displayLabel ? { content, label, displayLabel } : { content, label });
    } else if (typeof it?.text === "string" && it.text) {
      itemParts.push(it.text);
    } else if (typeof it?.item?.chunk?.text === "string" && it.item.chunk.text) {
      itemParts.push(it.item.chunk.text);
    }
  }
  const text = String(userInput?.userResponse || itemParts.join("") || "").trim();
  return { text, slashCommands, quotes };
}

function buildUserQuotesHtml(quotes) {
  if (!Array.isArray(quotes) || quotes.length === 0) return "";
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const quoteSvg = '<svg class="user-bubble-quote-icon" width="11" height="11" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M6 17h3l2-4V7H5v6h3zm8 0h3l2-4V7h-6v6h3z"></path></svg>';
  const cards = quotes
    .filter((q) => q && typeof q.content === "string" && q.content.trim())
    .map((q) => {
      const content = q.content.trim();
      const label = (typeof q.displayLabel === "string" && q.displayLabel.trim())
        ? q.displayLabel.trim()
        : tr("引用回复");
      const isLong = content.length > 120 || content.includes("\n");
      return `
        <div class="user-bubble-quote-card${isLong ? " is-expandable" : ""}"${isLong ? ' data-quote-expandable="1" role="button" tabindex="0"' : ""}>
          <span class="user-bubble-quote-bar" aria-hidden="true"></span>
          <div class="user-bubble-quote-body">
            <div class="user-bubble-quote-head">${quoteSvg}<span>${escapeHtml(label)}</span></div>
            <div class="user-bubble-quote-text" data-i18n-skip="1">${escapeHtml(content)}</div>
          </div>
        </div>`;
    })
    .join("");
  return cards ? `<div class="user-bubble-quotes">${cards}</div>` : "";
}
if (typeof window !== "undefined") {
  window.buildUserQuotesHtml = buildUserQuotesHtml;
}

// 将用户消息中的 /<command> 渲染为桌面端同款 [图标] command 内联样式（不误伤 /Users/... 等路径）
function linkifyUserPlainText(str) {
  if (!str || !/https?:\/\//i.test(str)) {
    return escapeHtml(str);
  }
  const stopChars = new Set([
    "<", ">", "\"", "'", "`",
    "（", "）", "【", "】", "「", "」", "『", "』", "《", "》",
    "，", "。", "；", "：", "、", "！", "？", "“", "”", "‘", "’"
  ]);
  const trailingPunct = new Set([
    ".", ",", ";", ":", "!", "?", "'", "\"", "*", "~",
    "。", "，", "；", "：", "、", "！", "？", "”", "’",
    "）", "】", "」", "』", "》"
  ]);
  let out = "";
  let plainStart = 0;
  let i = 0;
  while (i < str.length) {
    let schemeLen = 0;
    if (!(i > 0 && /[A-Za-z0-9_]/.test(str[i - 1]))) {
      const prefix = str.slice(i, i + 8).toLowerCase();
      if (prefix.startsWith("https://")) schemeLen = 8;
      else if (prefix.startsWith("http://")) schemeLen = 7;
    }
    if (schemeLen > 0) {
      let j = i + schemeLen;
      let parenDepth = 0;
      let bracketDepth = 0;
      while (j < str.length) {
        const c = str[j];
        if (/\s/.test(c) || stopChars.has(c)) break;
        if (c === "(") parenDepth++;
        else if (c === ")") {
          if (parenDepth === 0) break;
          parenDepth--;
        } else if (c === "[") bracketDepth++;
        else if (c === "]") {
          if (bracketDepth === 0) break;
          bracketDepth--;
        }
        j++;
      }
      if (j > i + schemeLen) {
        let end = j;
        while (end > i + schemeLen) {
          const ch = str[end - 1];
          if (trailingPunct.has(ch) || stopChars.has(ch)) {
            end--;
            continue;
          }
          if (ch === ")") {
            const sub = str.slice(i, end);
            if ((sub.match(/\)/g) || []).length > (sub.match(/\(/g) || []).length) {
              end--;
              continue;
            }
          }
          if (ch === "]") {
            const sub = str.slice(i, end);
            if ((sub.match(/\]/g) || []).length > (sub.match(/\[/g) || []).length) {
              end--;
              continue;
            }
          }
          break;
        }
        const urlPart = str.slice(i, end);
        if (urlPart.length > schemeLen) {
          if (i > plainStart) out += escapeHtml(str.slice(plainStart, i));
          const hrefPart = (schemeLen === 8 ? "https://" : "http://") + urlPart.slice(schemeLen);
          const escHref = escapeHtml(hrefPart);
          const escDisplay = escapeHtml(urlPart);
          out += `<a href="${escHref}" class="user-inline-link" target="_blank" rel="noopener noreferrer">${escDisplay}</a>`;
          plainStart = end;
          i = end;
          continue;
        }
      }
    }
    i++;
  }
  if (plainStart < str.length) out += escapeHtml(str.slice(plainStart));
  return out;
}

function renderUserTextWithSlashPills(text, slashCommands) {
  const raw = String(text || "");
  if (!raw) return "";

  const lookup = new Map();
  for (const [sysName, sysIcon] of Object.entries(DEFAULT_SYSTEM_SLASH_ICONS)) {
    lookup.set(sysName, { name: sysName, icon: sysIcon, kind: "system" });
  }
  for (const cmd of slashState.commands || []) {
    if (cmd && cmd.name) {
      lookup.set(cmd.name, {
        name: cmd.name,
        icon: resolveSlashCommandIcon(cmd.name, cmd.icon, cmd.kind),
        kind: cmd.kind || "skill",
        definitionPath: String(cmd.definitionPath || "").trim(),
      });
    }
  }
  if (Array.isArray(slashCommands)) {
    for (const sc of slashCommands) {
      if (sc && sc.name) {
        const existing = lookup.get(sc.name);
        lookup.set(sc.name, {
          name: sc.name,
          icon: resolveSlashCommandIcon(sc.name, sc.icon, sc.kind),
          kind: sc.kind || "skill",
          definitionPath: String(sc.definitionPath || existing?.definitionPath || "").trim(),
        });
      }
    }
  }

  // 匹配位于字符串开头或空白字符之后、且紧跟空白字符或字符串结尾的 /<name>
  const tokenRegex = /(^|[\s])\/([A-Za-z0-9_-]+)(?=$|[\s])/g;
  let out = "";
  let lastIdx = 0;
  let match;
  while ((match = tokenRegex.exec(raw)) !== null) {
    const leadingWs = match[1] || "";
    const cmdName = match[2];
    const info = lookup.get(cmdName);
    if (!info) continue;

    const matchStart = match.index;
    const slashStart = matchStart + leadingWs.length;
    let tokenEnd = slashStart + 1 + cmdName.length;
    // 若 /cmd 后紧跟水平空白 + 换行（如 "/grill-me \n/Users/..."），吞掉换行前的多余空格
    const afterSlice = raw.slice(tokenEnd);
    const trailingSpaceBeforeNewline = afterSlice.match(/^[ \t]+(?=\r?\n)/);
    if (trailingSpaceBeforeNewline) {
      tokenEnd += trailingSpaceBeforeNewline[0].length;
    }

    out += linkifyUserPlainText(raw.slice(lastIdx, slashStart));
    const svg = renderSlashCommandIconSvg(info.name, info.icon, info.kind, 16, "user-slash-pill-icon");
    const defAttr = info.definitionPath
      ? ` data-skill-def="${escapeHtml(info.definitionPath)}" data-skill-name="${escapeHtml(info.name)}" role="button" tabindex="0"`
      : "";
    out += `<span class="user-slash-pill"${defAttr}>${svg}<span class="user-slash-pill-name">${escapeHtml(info.name)}</span></span>`;
    lastIdx = tokenEnd;
  }
  out += linkifyUserPlainText(raw.slice(lastIdx));
  return out;
}

if (typeof document !== "undefined" && !window.__mgySkillPillBound) {
  window.__mgySkillPillBound = true;
  const openSkillPill = (pill) => {
    const defPath = pill?.getAttribute("data-skill-def");
    if (!defPath) return;
    const skillName = pill.getAttribute("data-skill-name") || "SKILL.md";
    window.openMarkdownViewer?.(defPath, `${skillName} · SKILL.md`);
  };
  document.addEventListener("click", (e) => {
    const pill = e.target?.closest?.(".user-slash-pill[data-skill-def]");
    if (!pill) return;
    e.stopPropagation();
    openSkillPill(pill);
  });
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    const pill = e.target?.closest?.(".user-slash-pill[data-skill-def]");
    if (!pill) return;
    e.preventDefault();
    openSkillPill(pill);
  });
}

// 检测光标处（默认末尾）是否正在输入 "/xxx" 斜杠命令；若命中则返回 { slashIndex, endIndex, query }，否则返回 null。
// 支持空框、句尾，以及已有正文时把光标移到句首或中间补打 "/"（如 "/帮我..."、"/go帮我..."、"hello /pl world"）。
function looksLikeUnixPathContinuation(input, cursorOffset) {
  if (typeof input !== "string" || cursorOffset >= input.length) return false;
  for (let i = cursorOffset; i < input.length; i++) {
    const ch = input[i];
    if (/\s/.test(ch)) return false;
    if (ch === "/") return true;
  }
  return false;
}

function matchSlashAtCursor(input, cursorOffset) {
  if (typeof input !== "string") return null;
  const cursor = typeof cursorOffset === "number"
    ? Math.max(0, Math.min(cursorOffset, input.length))
    : input.length;
  const prefix = input.slice(0, cursor);
  const slashIdx = prefix.lastIndexOf("/");
  if (slashIdx < 0) return null;
  const query = prefix.slice(slashIdx + 1);
  if (/\s/.test(query)) return null;
  if (slashIdx > 0) {
    const prev = prefix[slashIdx - 1];
    if (/[A-Za-z0-9/:.~_-]/.test(prev)) return null;
  }
  if (looksLikeUnixPathContinuation(input, cursor)) return null;
  return { slashIndex: slashIdx, endIndex: cursor, query };
}

function slashQueryOf(input, cursorOffset) {
  const m = matchSlashAtCursor(input, cursorOffset);
  return m ? m.query : null;
}

function stripSlashAtCursor(input, cursorOffset) {
  if (typeof input !== "string") return { text: "", cursor: 0 };
  const cursor = typeof cursorOffset === "number"
    ? Math.max(0, Math.min(cursorOffset, input.length))
    : input.length;
  const m = matchSlashAtCursor(input, cursor);
  if (!m) return { text: input, cursor };
  const before = input.slice(0, m.slashIndex);
  const after = input.slice(m.endIndex);

  if (!after || after.startsWith("\n")) {
    const trimmedBefore = before.replace(/[ \t]+$/, "");
    return { text: trimmedBefore + after, cursor: trimmedBefore.length };
  }
  if (!before || before.endsWith("\n")) {
    const trimmedAfter = after.replace(/^[ \t]+/, "");
    return { text: before + trimmedAfter, cursor: before.length };
  }
  if (/[ \t]$/.test(before) && /^[ \t]/.test(after)) {
    const trimmedAfter = after.replace(/^[ \t]+/, "");
    return { text: before + trimmedAfter, cursor: before.length };
  }
  return { text: before + after, cursor: before.length };
}

function stripTrailingSlashQuery(input, cursorOffset) {
  return stripSlashAtCursor(input, cursorOffset).text;
}

// 名称前缀命中优先，其次名称 / 标题 / 描述包含；保持原有顺序。
function filterSlashCommands(all, query) {
  const q = String(query || "").trim().toLowerCase();
  if (!q) return all;
  const prefix = all.filter((c) => c.name.toLowerCase().startsWith(q));
  const rest = all.filter(
    (c) =>
      !prefix.includes(c) &&
      (c.name.toLowerCase().includes(q) || (c.title || "").toLowerCase().includes(q) || (c.description || "").toLowerCase().includes(q)),
  );
  return prefix.concat(rest);
}

function currentSlashSessionKey() {
  if (typeof activeCascadeId !== "undefined" && activeCascadeId) return activeCascadeId;
  if (typeof activeDraftSession !== "undefined" && activeDraftSession) return "__draft__";
  return "";
}

function getSelectedSlashCommands() {
  const sessionKey = currentSlashSessionKey();
  // 标签只属于选中它们的那个会话：切换会话后自动失效
  if (slashState.selected.length > 0 && slashState.cascadeId !== sessionKey) {
    slashState.selected = [];
    renderSlashChip();
  }
  return slashState.selected;
}

function getSelectedSlashCommand() {
  const list = getSelectedSlashCommands();
  return list.length > 0 ? list[0] : null;
}

// 发出去的 items：有序命令条目在前（相邻命令之间补空格项防止粘连成 /cmd1/cmd2），用户文字（前面补一个空格）在后
function buildSendItems(text, commandsOverride) {
  const items = [];
  const cmds = Array.isArray(commandsOverride) ? commandsOverride : getSelectedSlashCommands();
  const cleanNames = cmds
    .map((c) => (typeof c === "string" ? c : c?.name || "").trim())
    .filter(Boolean);
  if (cleanNames.length > 0) {
    cleanNames.forEach((name, idx) => {
      if (idx > 0) items.push({ text: " " });
      items.push({ item: { slashCommand: { info: { name } } } });
    });
    if (text) items.push({ text: " " + text });
    return items;
  }
  if (text) items.push({ text });
  return items;
}

// 乐观气泡 / 队列里显示的文字
function slashDisplayText(text, commandsOverride) {
  const cmds = Array.isArray(commandsOverride) ? commandsOverride : getSelectedSlashCommands();
  const prefix = cmds
    .map((c) => (typeof c === "string" ? c : c?.name || "").trim())
    .filter(Boolean)
    .map((name) => "/" + name)
    .join(" ");
  if (!prefix) return text;
  return text ? `${prefix} ${text}` : prefix;
}

// 把 "/teamwork /goal 请按计划执行" 循环拆成 { commands: [...], rest }（供队列编辑/立即发送还原）
function splitLeadingSlashCommands(rawText) {
  const text = String(rawText || "");
  let remaining = text;
  const matched = [];
  const seen = new Set();

  const findCommand = (token) => {
    const fromMenu = (slashState.commands || []).find((c) => c.name === token);
    if (fromMenu) {
      return {
        name: fromMenu.name,
        title: fromMenu.title || fromMenu.name,
        kind: fromMenu.kind || "system",
        icon: resolveSlashCommandIcon(fromMenu.name, fromMenu.icon, fromMenu.kind),
        definitionPath: fromMenu.definitionPath || "",
      };
    }
    if (DEFAULT_SYSTEM_SLASH_ICONS[token]) {
      return {
        name: token,
        title: token,
        kind: "system",
        icon: DEFAULT_SYSTEM_SLASH_ICONS[token],
        definitionPath: "",
      };
    }
    return null;
  };

  while (remaining.startsWith("/")) {
    const m = remaining.match(/^\/([A-Za-z0-9_-]+)(?:$|\s+)/);
    if (!m) break;
    const token = m[1];
    const cmd = findCommand(token);
    if (!cmd) break;
    if (!seen.has(cmd.name)) {
      seen.add(cmd.name);
      matched.push(cmd);
    }
    remaining = remaining.slice(m[0].length);
  }
  return { commands: matched, rest: matched.length > 0 ? remaining : text };
}

function removeSelectedSlash(name) {
  const target = String(name || "").trim();
  if (!target) return;
  slashState.selected = slashState.selected.filter((c) => c.name !== target);
  renderSlashPicker();
  renderSlashChip();
}

function clearSelectedSlash() {
  slashState.selected = [];
  renderSlashPicker();
  renderSlashChip();
}

function restoreSelectedSlashes(commands) {
  const sessionKey = currentSlashSessionKey();
  slashState.selected = Array.isArray(commands) ? commands.map((c) => ({ ...c })) : [];
  slashState.cascadeId = sessionKey;
  renderSlashPicker();
  renderSlashChip();
}

function mountSlashCommandsFromWorkflow(commands) {
  if (!Array.isArray(commands) || commands.length === 0) return;
  const sessionKey = currentSlashSessionKey();
  if (slashState.cascadeId !== sessionKey) {
    slashState.selected = [];
  }
  for (const raw of commands) {
    const cleanName = String(raw?.name || "").trim();
    if (!cleanName) continue;
    const lower = cleanName.toLowerCase();
    const entry = {
      name: cleanName,
      title: raw?.title || cleanName,
      kind: raw?.kind || "system",
      icon: resolveSlashCommandIcon(cleanName, raw?.icon, raw?.kind || "system"),
      definitionPath: raw?.definitionPath || "",
    };
    if (lower === "btw") {
      slashState.selected = [entry];
      break;
    }
    slashState.selected = slashState.selected.filter((c) => String(c.name || "").toLowerCase() !== "btw");
    if (!slashState.selected.some((c) => String(c.name || "").toLowerCase() === lower)) {
      slashState.selected.push(entry);
      window.recordLocalSlashUsage?.(cleanName);
    }
  }
  slashState.cascadeId = sessionKey;
  renderSlashPicker();
  renderSlashChip();
}

function currentSlashFetchScope() {
  if (typeof activeCascadeId !== "undefined" && activeCascadeId) {
    return {
      key: "c:" + activeCascadeId,
      query: "cascadeId=" + encodeURIComponent(activeCascadeId),
    };
  }
  if (typeof activeDraftSession !== "undefined" && activeDraftSession && !activeDraftSession.isPure) {
    const params = [];
    if (activeDraftSession.rawId) params.push("projectId=" + encodeURIComponent(activeDraftSession.rawId));
    if (activeDraftSession.uri) params.push("workspaceUri=" + encodeURIComponent(activeDraftSession.uri));
    if (params.length > 0) {
      return {
        key: "d:" + (activeDraftSession.rawId || activeDraftSession.uri),
        query: params.join("&"),
      };
    }
  }
  return { key: "global", query: "" };
}

// 首次键入 "/" 或切换不同节点会话时懒加载；按会话/工作区作用域缓存，避免多机 Hub 菜单错位。
async function ensureSlashCommands(force = false) {
  const scope = currentSlashFetchScope();
  if (!force && slashState.cacheByScope.has(scope.key)) {
    const cached = slashState.cacheByScope.get(scope.key);
    if (slashState.scopeKey !== scope.key || !slashState.loaded) {
      slashState.commands = cached;
      slashState.scopeKey = scope.key;
      slashState.loaded = true;
      renderSlashPicker();
    }
    return;
  }
  if (slashState.scopeKey !== scope.key) {
    slashState.commands = [];
    slashState.scopeKey = scope.key;
    slashState.loaded = false;
  }
  if (slashState.loading && slashState.inFlightScope === scope.key) return;
  slashState.loading = true;
  slashState.inFlightScope = scope.key;
  renderSlashPicker();
  try {
    const url = scope.query ? `/gateway/slash-commands?${scope.query}` : "/gateway/slash-commands";
    const resp = await fetch(url);
    if (resp.ok) {
      const data = await resp.json();
      const commands = Array.isArray(data.commands) ? data.commands : [];
      if (!commands.some((c) => String(c.name || "").toLowerCase() === "btw")) {
        commands.unshift({
          name: "btw",
          title: "旁问 (/btw)",
          kind: "system",
          icon: "chat_add_on",
          description: "不打断主线任务地独立旁问",
        });
      }
      slashState.cacheByScope.set(scope.key, commands);
      if (slashState.cacheByScope.size > 32) {
        const oldestKey = slashState.cacheByScope.keys().next().value;
        if (oldestKey !== undefined) slashState.cacheByScope.delete(oldestKey);
      }
      if (currentSlashFetchScope().key === scope.key) {
        slashState.commands = commands;
        slashState.scopeKey = scope.key;
        slashState.loaded = true;
        window.refreshNewChatLaunchpad?.();
      }
    }
  } catch (_) {
    // 保持未加载，下次键入 "/" 重试
  } finally {
    if (slashState.inFlightScope === scope.key) {
      slashState.loading = false;
      slashState.inFlightScope = "";
    }
    renderSlashPicker();
  }
}

function getSlashActiveInput() {
  if (window.Phase3?.isComposerExpanded) {
    const exp = document.getElementById("composer-expand-textarea");
    if (exp) return exp;
  }
  return document.getElementById("chat-input");
}

function slashPickerMatch() {
  if (!currentSlashSessionKey()) return null;
  if (!isFeatureAvailable(GATEWAY_FEATURE.SLASH)) return null;
  if (slashState.isComposing) return null;
  const input = getSlashActiveInput();
  if (!input) return null;
  const val = input.value || "";
  const start = typeof input.selectionStart === "number" ? input.selectionStart : val.length;
  const end = typeof input.selectionEnd === "number" ? input.selectionEnd : start;
  if (start !== end) return null;
  const m = matchSlashAtCursor(val, start);
  if (!m) {
    slashState.dismissedSlashIdx = -1;
    return null;
  }
  if (slashState.dismissedSlashIdx === m.slashIndex) return null;
  return m;
}

function slashPickerQuery() {
  const m = slashPickerMatch();
  return m ? m.query : null;
}

function isSlashPickerVisible() {
  const box = document.getElementById("slash-picker");
  if (!box || box.classList.contains("hidden")) return false;
  return slashPickerMatch() !== null;
}

function updateSlashHighlightDom() {
  const box = document.getElementById("slash-picker");
  if (!box) return;
  const items = box.querySelectorAll(".slash-item");
  let activeEl = null;
  items.forEach((el, idx) => {
    const isHit = idx === slashState.highlightedIndex;
    el.classList.toggle("is-highlighted", isHit);
    el.setAttribute("aria-selected", isHit ? "true" : "false");
    if (isHit) activeEl = el;
  });
  if (activeEl && typeof activeEl.scrollIntoView === "function") {
    try {
      activeEl.scrollIntoView({ block: "nearest" });
    } catch (_) {}
  }
}

function moveSlashHighlight(delta) {
  const count = Array.isArray(slashState.visibleCommands) ? slashState.visibleCommands.length : 0;
  if (count <= 0) {
    slashState.highlightedIndex = -1;
    return -1;
  }
  slashState.highlightedIndex = delta < 0
    ? MgyComposerShortcuts.movePrevious(slashState.highlightedIndex, count)
    : MgyComposerShortcuts.moveNext(slashState.highlightedIndex, count);
  updateSlashHighlightDom();
  return slashState.highlightedIndex;
}

function confirmSlashHighlight() {
  const list = Array.isArray(slashState.visibleCommands) ? slashState.visibleCommands : [];
  const idx = MgyComposerShortcuts.resolvedConfirmIndex(slashState.highlightedIndex, list.length);
  if (idx < 0 || !list[idx]) return false;
  selectSlashCommand(list[idx].name, list[idx]);
  return true;
}

function dismissSlashPicker() {
  const m = slashPickerMatch();
  if (!m) return false;
  slashState.dismissedSlashIdx = m.slashIndex;
  slashState.highlightedIndex = -1;
  slashState.lastQueryKey = null;
  slashState.visibleCommands = [];
  renderSlashPicker();
  return true;
}

function renderSlashPicker() {
  const box = document.getElementById("slash-picker");
  if (!box) return;
  const match = slashPickerMatch();
  if (!match) {
    box.classList.add("hidden");
    box.innerHTML = "";
    slashState.highlightedIndex = -1;
    slashState.lastQueryKey = null;
    slashState.visibleCommands = [];
    return;
  }
  const wasHidden = box.classList.contains("hidden");
  const query = match.query;
  const queryKey = `${match.slashIndex}:${query}`;
  const list = filterSlashCommands(slashState.commands, query);
  slashState.visibleCommands = list;
  const selectedNames = new Set(getSelectedSlashCommands().map((c) => c.name));
  box.classList.remove("hidden");
  if (list.length === 0) {
    slashState.highlightedIndex = -1;
    slashState.lastQueryKey = queryKey;
    box.innerHTML = `<div class="slash-empty">${
      slashState.loading ? '<div class="ios-spinner slash-spinner"></div><span>正在读取命令…</span>' : "<span>没有匹配的命令</span>"
    }</div>`;
    return;
  }
  if (wasHidden || slashState.lastQueryKey !== queryKey) {
    slashState.highlightedIndex = 0;
  } else {
    slashState.highlightedIndex = MgyComposerShortcuts.clampAfterListChange(slashState.highlightedIndex, list.length, true);
  }
  slashState.lastQueryKey = queryKey;
  const checkSvg = `<svg class="slash-item-check" width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-2 15-5-5 1.41-1.41L10 14.17l7.59-7.59L19 8l-9 9z"/></svg>`;
  box.innerHTML = list
    .map((c, idx) => {
      const kind = c.kind === "skill" ? "技能" : "系统";
      const iconSvg = renderSlashCommandIconSvg(c.name, c.icon, c.kind, 16, "slash-item-icon");
      const desc = c.description ? `<span class="slash-item-desc">${escapeHtml(c.description)}</span>` : "";
      const checked = selectedNames.has(c.name) ? checkSvg : "";
      const isHighlighted = idx === slashState.highlightedIndex;
      return `<button type="button" class="slash-item${isHighlighted ? " is-highlighted" : ""}" data-name="${escapeHtml(c.name)}" data-slash-idx="${idx}" aria-selected="${isHighlighted ? "true" : "false"}">
        <span class="slash-item-main">${iconSvg}<span class="slash-item-name">/${escapeHtml(c.name)}</span><span class="slash-item-kind">${kind}</span>${checked}</span>${desc}
      </button>`;
    })
    .join("");
}

function renderSlashChip() {
  const container = document.getElementById("slash-chip");
  if (!container) return;
  if (!slashState.selected || slashState.selected.length === 0) {
    container.classList.add("hidden");
    container.innerHTML = "";
  } else {
    container.classList.remove("hidden");
    container.innerHTML = slashState.selected
      .map((cmd) => {
        const iconSvg = renderSlashCommandIconSvg(cmd.name, cmd.icon, cmd.kind, 15, "slash-chip-icon");
        return `<div class="slash-chip" data-name="${escapeHtml(cmd.name)}" role="button" tabindex="0" aria-label="移除命令 ${escapeHtml(cmd.name)}">${iconSvg}<span class="slash-chip-name">${escapeHtml(cmd.name)}</span><button type="button" class="slash-chip-clear" aria-label="移除命令">×</button></div>`;
      })
      .join("");
  }
  const isRunning = typeof currentTrajectories !== "undefined" && currentTrajectories[activeCascadeId]?.status === "CASCADE_RUN_STATUS_RUNNING";
  if (typeof updateChatControls === "function") updateChatControls(isRunning, null, false);
  window.Phase3?.renderSuggestedResponses?.();
}

function selectSlashCommand(name, fallbackCmd) {
  const cmd = slashState.commands.find((c) => c.name === name) || fallbackCmd;
  if (!cmd) return;
  if (typeof triggerHaptic === "function") triggerHaptic("light");
  const input = getSlashActiveInput();
  if (input) {
    const val = input.value || "";
    const cursor = typeof input.selectionStart === "number" ? input.selectionStart : val.length;
    const stripped = stripSlashAtCursor(val, cursor);
    input.value = stripped.text;
    slashState.dismissedSlashIdx = -1;
    const mainInput = document.getElementById("chat-input");
    if (mainInput && mainInput !== input) {
      mainInput.value = stripped.text;
      mainInput.style.height = "auto";
      if (mainInput.value) {
        mainInput.style.height = Math.min(mainInput.scrollHeight, 120) + "px";
      }
    } else if (mainInput) {
      mainInput.style.height = "auto";
      if (mainInput.value) {
        mainInput.style.height = Math.min(mainInput.scrollHeight, 120) + "px";
      }
    }
    input.focus();
    if (typeof input.setSelectionRange === "function") {
      try {
        input.setSelectionRange(stripped.cursor, stripped.cursor);
      } catch (_) {}
    }
    window.Phase3?.syncExpandInputButton?.();
  }
  const lowerName = String(cmd.name || "").toLowerCase();
  if (lowerName === "btw") {
    renderSlashPicker();
    renderSlashChip();
    const sel = window.getSelection?.()?.toString()?.trim() || "";
    window.V233?.openBtwModal?.({ parentCascadeId: activeCascadeId, quote: sel });
    return;
  }
  if (lowerName === "workflow" && !cmd.definitionPath) {
    renderSlashPicker();
    renderSlashChip();
    if (typeof openWorkflowSheet === "function") {
      openWorkflowSheet(false);
    } else if (typeof window.ensureLazyFeature === "function") {
      window.ensureLazyFeature("workflows").then((ok) => {
        if (ok && typeof openWorkflowSheet === "function") openWorkflowSheet(false);
      });
    }
    return;
  }
  const sessionKey = currentSlashSessionKey();
  if (slashState.cascadeId !== sessionKey) {
    slashState.selected = [];
  }
  slashState.selected = slashState.selected.filter((c) => String(c.name || "").toLowerCase() !== "btw");
  const existingIdx = slashState.selected.findIndex((c) => c.name === cmd.name);
  if (existingIdx >= 0) {
    slashState.selected.splice(existingIdx, 1);
  } else {
    slashState.selected.push({
      name: cmd.name,
      title: cmd.title || cmd.name,
      kind: cmd.kind || "system",
      icon: resolveSlashCommandIcon(cmd.name, cmd.icon, cmd.kind),
      definitionPath: cmd.definitionPath || "",
    });
    window.recordLocalSlashUsage?.(cmd.name);
  }
  slashState.cascadeId = sessionKey;
  renderSlashPicker();
  renderSlashChip();
}

function initSlashCommands() {
  const inputs = [
    document.getElementById("chat-input"),
    document.getElementById("composer-expand-textarea"),
  ].filter(Boolean);
  const refreshFromInput = () => {
    if (slashPickerQuery() !== null) ensureSlashCommands();
    renderSlashPicker();
  };
  inputs.forEach((input) => {
    input.addEventListener("compositionstart", () => {
      slashState.isComposing = true;
      renderSlashPicker();
    });
    input.addEventListener("compositionend", () => {
      slashState.isComposing = false;
      const now = MgyComposerShortcuts.nowTimestamp();
      slashState.lastCompositionEndAt = now;
      input._mgyLastCompositionEndAt = now;
      refreshFromInput();
    });
    input.addEventListener("input", () => {
      const val = input.value || "";
      const cursor = typeof input.selectionStart === "number" ? input.selectionStart : val.length;
      if (cursor > 0 && val[cursor - 1] === "/") {
        slashState.dismissedSlashIdx = -1;
      }
      refreshFromInput();
    });
    input.addEventListener("click", refreshFromInput);
    input.addEventListener("keyup", (e) => {
      if (e.key === "ArrowUp" || e.key === "ArrowDown") {
        if (slashState.suppressNavKeyup) {
          slashState.suppressNavKeyup = false;
          return;
        }
        if (isSlashPickerVisible()) {
          return;
        }
      } else if (slashState.suppressNavKeyup) {
        slashState.suppressNavKeyup = false;
      }
      if (e.key === "Escape") {
        return;
      }
      if (e.key === "ArrowLeft" || e.key === "ArrowRight" || e.key === "ArrowUp" || e.key === "ArrowDown" || e.key === "Home" || e.key === "End") {
        refreshFromInput();
      }
    });
  });
  const slashPickerEl = document.getElementById("slash-picker");
  slashPickerEl?.addEventListener("mousedown", (e) => {
    if (e.target.closest(".slash-item")) {
      e.preventDefault();
    }
  });
  slashPickerEl?.addEventListener("click", (e) => {
    const item = e.target.closest(".slash-item");
    if (item) selectSlashCommand(item.getAttribute("data-name"));
  });
  document.getElementById("slash-chip")?.addEventListener("click", (e) => {
    const chip = e.target.closest(".slash-chip");
    if (chip) {
      if (typeof triggerHaptic === "function") triggerHaptic("light");
      removeSelectedSlash(chip.getAttribute("data-name"));
    }
  });
}
