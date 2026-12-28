package com.antigravity.mobile.ui.components

import android.graphics.Rect as AndroidRect
import android.view.ActionMode
import android.view.Menu
import android.view.MenuItem
import android.view.View
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.ClipEntry
import androidx.compose.ui.platform.ClipboardManager
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.TextToolbar
import androidx.compose.ui.platform.TextToolbarStatus
import androidx.compose.ui.text.AnnotatedString
import com.antigravity.mobile.ui.util.loc
import java.lang.ref.WeakReference

/**
 * Wraps [ClipboardManager] around a [androidx.compose.foundation.text.selection.SelectionContainer]
 * so toolbar actions (Copy / Quote / Side Question) can synchronously intercept the exact text
 * extracted by Compose's `SelectionManager.toolbarCopy()` without polluting the system clipboard
 * or triggering Android 13+ clipboard toasts on non-copy actions.
 */
internal class SelectionClipboardInterceptor(
    private val delegate: ClipboardManager
) : ClipboardManager by delegate {
    private var captureCallback: ((AnnotatedString) -> Unit)? = null

    /**
     * Runs [triggerSelectionCopy] while intercepting the next synchronous clipboard write in memory.
     * Always clears the interceptor in `finally`, and delegates transparently at all other times.
     */
    fun captureSelection(triggerSelectionCopy: () -> Unit): AnnotatedString? {
        var captured: AnnotatedString? = null
        captureCallback = { captured = it }
        try {
            triggerSelectionCopy()
        } finally {
            captureCallback = null
        }
        return captured
    }

    override fun setText(annotatedString: AnnotatedString) {
        val cb = captureCallback
        if (cb != null) {
            captureCallback = null
            cb(annotatedString)
            return
        }
        delegate.setText(annotatedString)
    }

    override fun setClip(clipEntry: ClipEntry?) {
        val cb = captureCallback
        if (cb != null) {
            captureCallback = null
            val text = clipEntry?.clipData
                ?.takeIf { it.itemCount > 0 }
                ?.getItemAt(0)
                ?.text
                ?.toString()
            if (text != null) {
                cb(AnnotatedString(text))
                return
            }
        }
        delegate.setClip(clipEntry)
    }
}

/**
 * Formats raw text extracted from a Compose `SelectionContainer`:
 * - Strips inline file-icon thin-space placeholders (`\u2009`).
 * - When [rawMarkdown] is provided, restores natural paragraph breaks and list markers via
 *   [MarkdownPlainText.restoreFormattedSelection].
 * - For non-copy actions ([trimForAction] = true), trims leading/trailing whitespace cleanly.
 */
internal fun formatSelectionActionText(
    raw: String,
    rawMarkdown: String?,
    trimForAction: Boolean
): String {
    val cleaned = raw.replace(" \u2009", "").replace("\u2009", "")
    val formatted = if (!rawMarkdown.isNullOrBlank()) {
        val fullPlainText = MarkdownPlainText.convert(rawMarkdown)
        MarkdownPlainText.restoreFormattedSelection(cleaned, fullPlainText)
    } else if (trimForAction) {
        cleaned.trim()
    } else {
        cleaned.trimEnd('\r', '\n')
    }
    return if (trimForAction) formatted.trim() else formatted
}

internal fun formatSelectionActionText(
    captured: AnnotatedString,
    rawMarkdown: String?,
    trimForAction: Boolean
): String {
    val resolved = resolveAnnotatedSelectionText(captured)
    val cleaned = resolved.text
    val formatted = if (!rawMarkdown.isNullOrBlank()) {
        val fullPlainText = MarkdownPlainText.convert(rawMarkdown, preserveLatex = resolved.hasInlineMath)
        MarkdownPlainText.restoreFormattedSelection(cleaned, fullPlainText)
    } else if (trimForAction) {
        cleaned.trim()
    } else {
        cleaned.trimEnd('\r', '\n')
    }
    return if (trimForAction) formatted.trim() else formatted
}

internal enum class SelectionMenuActionId(val itemId: Int, val order: Int) {
    COPY(itemId = 1, order = 0),
    QUOTE(itemId = 2, order = 1),
    SIDE_QUESTION(itemId = 3, order = 2),
    PASTE(itemId = 4, order = 3),
    CUT(itemId = 5, order = 4),
    SELECT_ALL(itemId = 6, order = 5);

    companion object {
        fun fromItemId(itemId: Int): SelectionMenuActionId? = entries.firstOrNull { it.itemId == itemId }
    }
}

internal data class SelectionMenuVisibility(
    val showCopy: Boolean,
    val showQuote: Boolean,
    val showSideQuestion: Boolean,
    val showPaste: Boolean,
    val showCut: Boolean,
    val showSelectAll: Boolean
) {
    val hasAnyItem: Boolean
        get() = showCopy || showQuote || showSideQuestion || showPaste || showCut || showSelectAll

    fun orderedVisibleActions(): List<SelectionMenuActionId> = buildList {
        if (showCopy) add(SelectionMenuActionId.COPY)
        if (showQuote) add(SelectionMenuActionId.QUOTE)
        if (showSideQuestion) add(SelectionMenuActionId.SIDE_QUESTION)
        if (showPaste) add(SelectionMenuActionId.PASTE)
        if (showCut) add(SelectionMenuActionId.CUT)
        if (showSelectAll) add(SelectionMenuActionId.SELECT_ALL)
    }
}

internal fun resolveSelectionMenuVisibility(
    hasCopyAction: Boolean,
    hasPasteAction: Boolean,
    hasCutAction: Boolean,
    hasSelectAllAction: Boolean,
    hasQuoteHandler: Boolean,
    hasSideQuestionHandler: Boolean
): SelectionMenuVisibility = SelectionMenuVisibility(
    showCopy = hasCopyAction,
    showQuote = hasCopyAction && hasQuoteHandler,
    showSideQuestion = hasCopyAction && hasSideQuestionHandler,
    showPaste = hasPasteAction,
    showCut = hasCutAction,
    showSelectAll = hasSelectAllAction
)

/**
 * Tracks active custom floating [ActionMode] toolbars per [View] on the main thread so outer
 * callers (`ChatScreen`, `BlankLongPressHost`, lifecycle pauses, etc.) invoking
 * `LocalTextToolbar.current.hide()` always dismiss custom toolbars cleanly with zero ghost menus.
 */
internal object SelectionActionModeRegistry {
    private val active = LinkedHashSet<WeakReference<CustomSelectionTextToolbar>>()

    fun register(toolbar: CustomSelectionTextToolbar) {
        hideAll(forView = toolbar.view, except = toolbar)
        if (active.none { it.get() === toolbar }) {
            active.add(WeakReference(toolbar))
        }
    }

    fun unregister(toolbar: CustomSelectionTextToolbar) {
        active.removeAll { it.get() == null || it.get() === toolbar }
    }

    fun isAnyShown(forView: View? = null): Boolean {
        val it = active.iterator()
        var shown = false
        while (it.hasNext()) {
            val tb = it.next().get()
            if (tb == null) {
                it.remove()
            } else if ((forView == null || tb.view === forView) && tb.status == TextToolbarStatus.Shown) {
                shown = true
            }
        }
        return shown
    }

    fun hideAll(forView: View? = null, except: CustomSelectionTextToolbar? = null) {
        val targets = ArrayList<CustomSelectionTextToolbar>()
        val it = active.iterator()
        while (it.hasNext()) {
            val tb = it.next().get()
            if (tb == null) {
                it.remove()
            } else if ((forView == null || tb.view === forView) && tb !== except) {
                targets.add(tb)
                it.remove()
            }
        }
        targets.forEach { it.hide() }
    }
}

/**
 * Root-level [TextToolbar] delegate installed by `AntigravityTheme` to coordinate standard Compose
 * `AndroidTextToolbar` (e.g. input box copy/paste) with our custom floating [ActionMode] toolbars.
 */
internal class CoordinatedTextToolbar(
    private val base: TextToolbar,
    private val view: View
) : TextToolbar {
    override val status: TextToolbarStatus
        get() = if (SelectionActionModeRegistry.isAnyShown(view)) {
            TextToolbarStatus.Shown
        } else {
            base.status
        }

    override fun showMenu(
        rect: Rect,
        onCopyRequested: (() -> Unit)?,
        onPasteRequested: (() -> Unit)?,
        onCutRequested: (() -> Unit)?,
        onSelectAllRequested: (() -> Unit)?
    ) {
        SelectionActionModeRegistry.hideAll(forView = view)
        base.showMenu(rect, onCopyRequested, onPasteRequested, onCutRequested, onSelectAllRequested)
    }

    override fun hide() {
        SelectionActionModeRegistry.hideAll(forView = view)
        base.hide()
    }

    fun hideBaseOnly() {
        base.hide()
    }
}

/**
 * Native Android floating [ActionMode.TYPE_FLOATING] implementation of Compose [TextToolbar]
 * adding "引用" (Quote) and "旁路提问" (Side Question) items right alongside native Copy / Select All.
 */
internal class CustomSelectionTextToolbar(
    val view: View,
    private val baseToolbar: TextToolbar,
    private val baseClipboard: ClipboardManager,
    private val clipboardInterceptor: SelectionClipboardInterceptor,
    private val haptic: HapticFeedback,
    private val rawMarkdownProvider: () -> String?,
    private val onQuoteProvider: () -> ((String) -> Unit)?,
    private val onSideQuestionProvider: () -> ((String) -> Unit)?
) : TextToolbar {
    override var status: TextToolbarStatus = TextToolbarStatus.Hidden
        private set

    private var actionMode: ActionMode? = null
    private var contentRect: Rect = Rect.Zero
    private var onCopyRequested: (() -> Unit)? = null
    private var onPasteRequested: (() -> Unit)? = null
    private var onCutRequested: (() -> Unit)? = null
    private var onSelectAllRequested: (() -> Unit)? = null

    private val floatingCallback = object : ActionMode.Callback2() {
        override fun onCreateActionMode(mode: ActionMode?, menu: Menu?): Boolean {
            if (mode == null || menu == null) return false
            val vis = currentVisibility()
            if (!vis.hasAnyItem) return false
            syncMenuItems(menu, vis)
            return true
        }

        override fun onPrepareActionMode(mode: ActionMode?, menu: Menu?): Boolean {
            if (mode == null || menu == null) return false
            val vis = currentVisibility()
            syncMenuItems(menu, vis)
            return true
        }

        override fun onActionItemClicked(mode: ActionMode?, item: MenuItem?): Boolean {
            val action = item?.itemId?.let { SelectionMenuActionId.fromItemId(it) } ?: return false
            val copyFn = onCopyRequested
            val pasteFn = onPasteRequested
            val cutFn = onCutRequested
            val selectAllFn = onSelectAllRequested

            when (action) {
                SelectionMenuActionId.COPY -> {
                    if (copyFn != null) {
                        val captured = clipboardInterceptor.captureSelection(copyFn)
                        if (captured != null) {
                            val formatted = formatSelectionActionText(
                                captured = captured,
                                rawMarkdown = rawMarkdownProvider(),
                                trimForAction = false
                            )
                            if (formatted.isNotEmpty()) {
                                baseClipboard.setText(AnnotatedString(formatted))
                            }
                        }
                    }
                }
                SelectionMenuActionId.QUOTE -> {
                    val quoteHandler = onQuoteProvider()
                    if (copyFn != null && quoteHandler != null) {
                        val captured = clipboardInterceptor.captureSelection(copyFn)
                        if (captured != null) {
                            val formatted = formatSelectionActionText(
                                captured = captured,
                                rawMarkdown = rawMarkdownProvider(),
                                trimForAction = true
                            )
                            if (formatted.isNotBlank()) {
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                quoteHandler(formatted)
                            }
                        }
                    }
                }
                SelectionMenuActionId.SIDE_QUESTION -> {
                    val sideQuestionHandler = onSideQuestionProvider()
                    if (copyFn != null && sideQuestionHandler != null) {
                        val captured = clipboardInterceptor.captureSelection(copyFn)
                        if (captured != null) {
                            val formatted = formatSelectionActionText(
                                captured = captured,
                                rawMarkdown = rawMarkdownProvider(),
                                trimForAction = true
                            )
                            if (formatted.isNotBlank()) {
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                sideQuestionHandler(formatted)
                            }
                        }
                    }
                }
                SelectionMenuActionId.PASTE -> pasteFn?.invoke()
                SelectionMenuActionId.CUT -> cutFn?.invoke()
                SelectionMenuActionId.SELECT_ALL -> selectAllFn?.invoke()
            }
            mode?.finish()
            return true
        }

        override fun onDestroyActionMode(mode: ActionMode?) {
            if (actionMode === mode || mode == null) {
                actionMode = null
                status = TextToolbarStatus.Hidden
                SelectionActionModeRegistry.unregister(this@CustomSelectionTextToolbar)
            }
        }

        override fun onGetContentRect(mode: ActionMode?, view: View?, outRect: AndroidRect?) {
            outRect?.set(
                contentRect.left.toInt(),
                contentRect.top.toInt(),
                contentRect.right.toInt(),
                contentRect.bottom.toInt()
            )
        }
    }

    override fun showMenu(
        rect: Rect,
        onCopyRequested: (() -> Unit)?,
        onPasteRequested: (() -> Unit)?,
        onCutRequested: (() -> Unit)?,
        onSelectAllRequested: (() -> Unit)?
    ) {
        this.contentRect = rect
        this.onCopyRequested = onCopyRequested
        this.onPasteRequested = onPasteRequested
        this.onCutRequested = onCutRequested
        this.onSelectAllRequested = onSelectAllRequested

        if (!currentVisibility().hasAnyItem) {
            hide()
            return
        }

        val currentMode = actionMode
        if (currentMode == null) {
            if (baseToolbar is CoordinatedTextToolbar) {
                baseToolbar.hideBaseOnly()
            } else {
                baseToolbar.hide()
            }
            SelectionActionModeRegistry.register(this)
            val started = runCatching {
                view.startActionMode(floatingCallback, ActionMode.TYPE_FLOATING)
            }.getOrNull()
            if (started != null) {
                actionMode = started
                status = TextToolbarStatus.Shown
            } else {
                actionMode = null
                status = TextToolbarStatus.Hidden
                SelectionActionModeRegistry.unregister(this)
            }
        } else {
            status = TextToolbarStatus.Shown
            currentMode.invalidate()
        }
    }

    override fun hide() {
        val currentMode = actionMode
        actionMode = null
        status = TextToolbarStatus.Hidden
        SelectionActionModeRegistry.unregister(this)
        currentMode?.finish()
    }

    private fun currentVisibility(): SelectionMenuVisibility = resolveSelectionMenuVisibility(
        hasCopyAction = onCopyRequested != null,
        hasPasteAction = onPasteRequested != null,
        hasCutAction = onCutRequested != null,
        hasSelectAllAction = onSelectAllRequested != null,
        hasQuoteHandler = onQuoteProvider() != null,
        hasSideQuestionHandler = onSideQuestionProvider() != null
    )

    private fun syncMenuItems(menu: Menu, vis: SelectionMenuVisibility) {
        syncResourceItem(menu, SelectionMenuActionId.COPY, android.R.string.copy, vis.showCopy)
        syncTextItem(menu, SelectionMenuActionId.QUOTE, "引用回复".loc, vis.showQuote)
        syncTextItem(menu, SelectionMenuActionId.SIDE_QUESTION, "旁路提问".loc, vis.showSideQuestion)
        syncResourceItem(menu, SelectionMenuActionId.PASTE, android.R.string.paste, vis.showPaste)
        syncResourceItem(menu, SelectionMenuActionId.CUT, android.R.string.cut, vis.showCut)
        syncResourceItem(menu, SelectionMenuActionId.SELECT_ALL, android.R.string.selectAll, vis.showSelectAll)
    }

    private fun syncResourceItem(menu: Menu, action: SelectionMenuActionId, titleRes: Int, visible: Boolean) {
        val existing = menu.findItem(action.itemId)
        if (visible) {
            if (existing == null) {
                menu.add(Menu.NONE, action.itemId, action.order, titleRes)
                    .setShowAsAction(MenuItem.SHOW_AS_ACTION_IF_ROOM)
            }
        } else if (existing != null) {
            menu.removeItem(action.itemId)
        }
    }

    private fun syncTextItem(menu: Menu, action: SelectionMenuActionId, title: String, visible: Boolean) {
        val existing = menu.findItem(action.itemId)
        if (visible) {
            if (existing == null) {
                menu.add(Menu.NONE, action.itemId, action.order, title)
                    .setShowAsAction(MenuItem.SHOW_AS_ACTION_IF_ROOM)
            } else if (existing.title?.toString() != title) {
                existing.title = title
            }
        } else if (existing != null) {
            menu.removeItem(action.itemId)
        }
    }
}

/**
 * Wraps the selection toolbar and clipboard around a `SelectionContainer`:
 * - Cleans inline file-icon placeholders and restores Markdown line breaks / bullets on copy.
 * - When [onQuote] or [onSideQuestion] is provided, renders a native Android floating
 *   `ActionMode` menu containing `复制`, `引用`, `旁路提问`, and `全选` without writing to the
 *   system clipboard on Quote / Side Question.
 */
@Composable
internal fun WithSelectionActionToolbar(
    rawMarkdown: String? = null,
    onQuote: ((String) -> Unit)? = null,
    onSideQuestion: ((String) -> Unit)? = null,
    content: @Composable () -> Unit
) {
    val baseToolbar = LocalTextToolbar.current
    val baseClipboard = LocalClipboardManager.current
    val view = LocalView.current
    val haptic = LocalHapticFeedback.current

    val latestRawMarkdown by rememberUpdatedState(rawMarkdown)
    val latestOnQuote by rememberUpdatedState(onQuote)
    val latestOnSideQuestion by rememberUpdatedState(onSideQuestion)
    val hasCustomActions = onQuote != null || onSideQuestion != null

    val clipboardInterceptor = remember(baseClipboard) {
        SelectionClipboardInterceptor(baseClipboard)
    }

    val toolbar = remember(view, baseToolbar, baseClipboard, clipboardInterceptor, haptic, hasCustomActions) {
        if (hasCustomActions) {
            CustomSelectionTextToolbar(
                view = view,
                baseToolbar = baseToolbar,
                baseClipboard = baseClipboard,
                clipboardInterceptor = clipboardInterceptor,
                haptic = haptic,
                rawMarkdownProvider = { latestRawMarkdown },
                onQuoteProvider = { latestOnQuote },
                onSideQuestionProvider = { latestOnSideQuestion }
            )
        } else {
            object : TextToolbar by baseToolbar {
                override fun showMenu(
                    rect: Rect,
                    onCopyRequested: (() -> Unit)?,
                    onPasteRequested: (() -> Unit)?,
                    onCutRequested: (() -> Unit)?,
                    onSelectAllRequested: (() -> Unit)?
                ) {
                    baseToolbar.showMenu(
                        rect,
                        onCopyRequested?.let { copy ->
                            {
                                val captured = clipboardInterceptor.captureSelection(copy)
                                if (captured != null) {
                                    val formatted = formatSelectionActionText(
                                        captured = captured,
                                        rawMarkdown = latestRawMarkdown,
                                        trimForAction = false
                                    )
                                    if (formatted.isNotEmpty()) {
                                        baseClipboard.setText(AnnotatedString(formatted))
                                    }
                                }
                            }
                        },
                        onPasteRequested,
                        onCutRequested,
                        onSelectAllRequested
                    )
                }
            }
        }
    }

    if (toolbar is CustomSelectionTextToolbar) {
        DisposableEffect(toolbar) {
            onDispose { toolbar.hide() }
        }
    }

    CompositionLocalProvider(
        LocalClipboardManager provides clipboardInterceptor,
        LocalTextToolbar provides toolbar
    ) {
        content()
    }
}
