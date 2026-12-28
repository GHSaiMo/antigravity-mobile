package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.*
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.input.TextFieldValue
import com.antigravity.mobile.data.service.ChatKeyboardShortcutPolicy
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInParent
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.ConversationChapter
import com.antigravity.mobile.data.model.ConversationSearchEngine
import com.antigravity.mobile.data.model.ConversationSearchHit
import com.antigravity.mobile.data.model.ConversationSearchRange
import com.antigravity.mobile.data.model.ConversationSearchSource
import com.antigravity.mobile.data.model.ConversationSearchSummary
import com.antigravity.mobile.data.model.ConversationTurn
import com.antigravity.mobile.data.model.IndexedConversationSearch
import com.antigravity.mobile.ui.screen.AntigravityVoiceIcon
import com.antigravity.mobile.ui.theme.AntigravityTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ConversationNavigatorSheet(
    turns: List<ConversationTurn>,
    chapters: List<ConversationChapter>,
    currentTurnIndex: Int?,
    isLoadingChapterTitles: Boolean = false,
    onSelectTurn: (ConversationTurn) -> Unit,
    onSelectMessage: ((ConversationTurn, String?) -> Unit)? = null,
    onJumpToTop: () -> Unit,
    onJumpToBottom: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val colors = AntigravityTheme.colors
    val coroutineScope = rememberCoroutineScope()
    val focusManager = LocalFocusManager.current
    val keyboardController = LocalSoftwareKeyboardController.current
    var collapsedChapterIds by remember { mutableStateOf(setOf<String>()) }
    val allCollapsed = chapters.isNotEmpty() && chapters.all { it.id in collapsedChapterIds }
    var searchQuery by remember { mutableStateOf("") }
    var searchFieldValue by remember { mutableStateOf(TextFieldValue("")) }
    var wasNavSearchComposing by remember { mutableStateOf(false) }
    var lastNavSearchCompEndMs by remember { mutableLongStateOf(0L) }
    var isSearchFocused by remember { mutableStateOf(false) }
    LaunchedEffect(searchQuery) {
        if (searchFieldValue.text != searchQuery) {
            searchFieldValue = TextFieldValue(searchQuery, selection = TextRange(searchQuery.length))
            wasNavSearchComposing = false
        }
    }
    var searchSummary by remember { mutableStateOf<ConversationSearchSummary?>(null) }
    var cachedSearchIndex by remember { mutableStateOf<Pair<List<ConversationTurn>, IndexedConversationSearch>?>(null) }
    val trimmedQuery = remember(searchQuery) { searchQuery.trim() }
    val isSearchActive = trimmedQuery.isNotEmpty()
    val turnsById = remember(turns) { turns.associateBy { it.id } }

    LaunchedEffect(trimmedQuery, turns) {
        if (trimmedQuery.isEmpty()) {
            searchSummary = null
            return@LaunchedEffect
        }
        delay(100L)
        val indexed = cachedSearchIndex?.takeIf { it.first === turns }?.second ?: withContext(Dispatchers.Default) {
            ConversationSearchEngine.index(turns)
        }.also { built ->
            cachedSearchIndex = turns to built
        }
        searchSummary = withContext(Dispatchers.Default) {
            ConversationSearchEngine.searchIndexed(query = trimmedQuery, indexed = indexed)
        }
    }
    var selectedChapterId by remember {
        mutableStateOf(
            chapters.lastOrNull()?.id
                ?: chapters.firstOrNull { ch -> ch.turns.any { it.turnIndex == currentTurnIndex } }?.id
        )
    }
    LaunchedEffect(chapters) {
        if (selectedChapterId == null || chapters.none { it.id == selectedChapterId }) {
            selectedChapterId = chapters.lastOrNull()?.id
        }
    }
    val activeChapterId = selectedChapterId
        ?.takeIf { id -> chapters.any { it.id == id } }
        ?: chapters.lastOrNull()?.id

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = modifier
            .fillMaxWidth()
            .fillMaxHeight()
    ) {
        TallSheetBody(containerColor = colors.background, onDismiss = onDismiss) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .fillMaxHeight()
            ) {
                // Floating grab handle hinting pull-down dismissal (matching iOS Capsule 38x5 / NewConversationSheet)
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 10.dp, bottom = 18.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Box(
                        modifier = Modifier
                            .size(width = 38.dp, height = 5.dp)
                            .clip(CircleShape)
                            .background(colors.textMuted.copy(alpha = 0.35f))
                    )
                }

                // Header title: Centered, no icon, aligned with NewConversationSheet
                Text(
                    text = "对话大纲与步骤导轨".loc,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary,
                    textAlign = TextAlign.Center,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 12.dp)
                )

                HorizontalDivider(thickness = 0.5.dp, color = colors.border)

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .padding(horizontal = 16.dp)
                        .padding(top = 12.dp)
                ) {
            // In-conversation keyword search bar
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(11.dp))
                    .background(colors.surface)
                    .border(
                        width = 1.dp,
                        color = if (isSearchFocused) colors.accentIndigo.copy(alpha = 0.48f) else colors.border.copy(alpha = 0.7f),
                        shape = RoundedCornerShape(11.dp)
                    )
                    .padding(horizontal = 12.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Icon(
                    imageVector = Icons.Default.Search,
                    contentDescription = null,
                    tint = if (isSearchFocused || isSearchActive) colors.accentIndigo else colors.textSecondary,
                    modifier = Modifier.size(18.dp)
                )
                Spacer(modifier = Modifier.width(8.dp))
                Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
                    if (searchQuery.isEmpty()) {
                        Text(
                            text = "搜索当前对话内容...".loc,
                            fontSize = 14.sp,
                            color = colors.textMuted,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    BasicTextField(
                        value = searchFieldValue,
                        onValueChange = { next ->
                            val nowComposing = next.composition != null
                            if (wasNavSearchComposing && !nowComposing) {
                                lastNavSearchCompEndMs = android.os.SystemClock.uptimeMillis()
                            }
                            wasNavSearchComposing = nowComposing
                            searchFieldValue = next
                            if (next.text != searchQuery) {
                                searchQuery = next.text
                            }
                        },
                        singleLine = true,
                        textStyle = TextStyle(
                            color = colors.textPrimary,
                            fontSize = 14.sp
                        ),
                        cursorBrush = SolidColor(colors.accentIndigo),
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                        keyboardActions = KeyboardActions(
                            onSearch = {
                                focusManager.clearFocus()
                                keyboardController?.hide()
                            }
                        ),
                        modifier = Modifier
                            .fillMaxWidth()
                            .onFocusChanged { isSearchFocused = it.isFocused }
                            .onPreviewKeyEvent { keyEvent ->
                                val native = keyEvent.nativeKeyEvent
                                if (native.action == android.view.KeyEvent.ACTION_DOWN &&
                                    native.keyCode == android.view.KeyEvent.KEYCODE_ESCAPE &&
                                    native.repeatCount == 0 &&
                                    !native.isCtrlPressed &&
                                    !native.isMetaPressed &&
                                    !native.isAltPressed &&
                                    !native.isShiftPressed &&
                                    !ChatKeyboardShortcutPolicy.isComposingOrRecentlyEnded(
                                        isComposing = searchFieldValue.composition != null,
                                        nowUptimeMs = native.eventTime,
                                        lastCompositionEndUptimeMs = lastNavSearchCompEndMs
                                    )
                                ) {
                                    if (searchQuery.isNotEmpty()) {
                                        searchQuery = ""
                                        searchSummary = null
                                    } else {
                                        focusManager.clearFocus()
                                        keyboardController?.hide()
                                        onDismiss()
                                    }
                                    true
                                } else {
                                    false
                                }
                            }
                    )
                }
                if (searchQuery.isNotEmpty()) {
                    Spacer(modifier = Modifier.width(6.dp))
                    IconButton(
                        onClick = {
                            searchQuery = ""
                            searchSummary = null
                        },
                        modifier = Modifier.size(22.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "清除搜索".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
            }

            Spacer(modifier = Modifier.height(10.dp))

            if (isSearchActive) {
                val summary = searchSummary
                if (summary != null) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 2.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Text(
                            text = if (summary.hits.isEmpty()) {
                                "未找到匹配内容".loc
                            } else {
                                "共 %1\$d 条匹配 · %2\$d 轮".loc(summary.hits.size, summary.matchedTurnCount)
                            },
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.textSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        if (summary.hasUnloadedTurns) {
                            Text(
                                text = "较早轮次仅搜摘要".loc,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textSecondary,
                                maxLines = 1,
                                softWrap = false,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(colors.surface)
                                    .padding(horizontal = 7.dp, vertical = 2.5.dp)
                            )
                        }
                    }

                    Spacer(modifier = Modifier.height(8.dp))

                    if (summary.hits.isEmpty()) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .weight(1f)
                                .padding(horizontal = 24.dp, vertical = 32.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.Center
                        ) {
                            Icon(
                                imageVector = Icons.Default.Search,
                                contentDescription = null,
                                tint = colors.textMuted.copy(alpha = 0.55f),
                                modifier = Modifier.size(32.dp)
                            )
                            Spacer(modifier = Modifier.height(10.dp))
                            Text(
                                text = "未找到匹配内容".loc,
                                fontSize = 14.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textPrimary
                            )
                            if (summary.hasUnloadedTurns) {
                                Spacer(modifier = Modifier.height(6.dp))
                                Text(
                                    text = "较早未加载的历史轮次仅检索提问摘要，可返回顶部加载更多后再搜".loc,
                                    fontSize = 12.5.sp,
                                    color = colors.textSecondary,
                                    textAlign = TextAlign.Center
                                )
                            }
                        }
                    } else {
                        LazyColumn(
                            modifier = Modifier
                                .fillMaxWidth()
                                .weight(1f),
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                            contentPadding = PaddingValues(bottom = 32.dp)
                        ) {
                            items(
                                items = summary.hits,
                                key = { it.id }
                            ) { hit ->
                                val matchedTurn = turnsById[hit.turnId]
                                if (matchedTurn != null) {
                                    SearchResultCardItem(
                                        hit = hit,
                                        isCurrent = hit.turnIndex == currentTurnIndex,
                                        onClick = {
                                            focusManager.clearFocus()
                                            keyboardController?.hide()
                                            onDismiss()
                                            if (onSelectMessage != null) {
                                                onSelectMessage(matchedTurn, hit.messageId)
                                            } else {
                                                onSelectTurn(matchedTurn)
                                            }
                                        }
                                    )
                                }
                            }
                        }
                    }
                } else {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .weight(1f),
                        contentAlignment = Alignment.Center
                    ) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(22.dp),
                            strokeWidth = 2.dp,
                            color = colors.accentIndigo
                        )
                    }
                }
            } else {

            // Summary banner
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(colors.surface)
                    .padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Box(
                    modifier = Modifier
                        .size(32.dp)
                        .clip(CircleShape)
                        .background(colors.accentIndigo.copy(alpha = 0.12f)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.LinearScale,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(18.dp)
                    )
                }

                Spacer(modifier = Modifier.width(12.dp))

                Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                    val summaryText = if (chapters.size > 1) {
                        "共 %1\$d 个章节 · %2\$d 轮问答".loc(chapters.size, turns.size)
                    } else {
                        "共 %d 轮问答步骤".loc(turns.size)
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            text = summaryText,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary
                        )
                        if (isLoadingChapterTitles) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(12.dp),
                                strokeWidth = 1.6.dp,
                                color = colors.accentIndigo
                            )
                        }
                    }
                    Text(
                        text = "点击任意步骤即可平滑瞬达对应提问与上下文".loc,
                        fontSize = 12.sp,
                        color = colors.textSecondary
                    )
                }

                if (chapters.size > 1) {
                    Surface(
                        onClick = {
                            collapsedChapterIds = if (allCollapsed) emptySet() else chapters.map { it.id }.toSet()
                        },
                        shape = RoundedCornerShape(16.dp),
                        color = colors.accentIndigo.copy(alpha = 0.12f)
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(
                                imageVector = if (allCollapsed) Icons.Default.UnfoldMore else Icons.Default.UnfoldLess,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(12.dp)
                            )
                            Spacer(modifier = Modifier.width(4.dp))
                            Text(
                                text = if (allCollapsed) "展开全部".loc else "折叠全部".loc,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.accentIndigo,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }
            }

            Spacer(modifier = Modifier.height(14.dp))

            val listState = rememberLazyListState()
            val navItems = remember(chapters, turns, collapsedChapterIds) {
                buildList<NavigatorRowItem> {
                    if (chapters.size > 1) {
                        chapters.forEach { chapter ->
                            add(NavigatorRowItem.ChapterHeader(chapter))
                            if (chapter.id !in collapsedChapterIds) {
                                chapter.turns.forEachIndexed { idx, turn ->
                                    add(
                                        NavigatorRowItem.TurnEntry(
                                            key = "${chapter.id}_t_${turn.turnIndex}_$idx",
                                            turn = turn,
                                            isFirst = idx == 0,
                                            isLast = idx == chapter.turns.lastIndex
                                        )
                                    )
                                }
                            }
                        }
                    } else {
                        turns.forEachIndexed { idx, turn ->
                            add(
                                NavigatorRowItem.TurnEntry(
                                    key = "t_${turn.turnIndex}_$idx",
                                    turn = turn,
                                    isFirst = idx == 0,
                                    isLast = idx == turns.lastIndex
                                )
                            )
                        }
                    }
                }
            }
            var hasUserManuallyScrolled by remember { mutableStateOf(false) }

            LaunchedEffect(listState.isScrollInProgress) {
                if (listState.isScrollInProgress) {
                    hasUserManuallyScrolled = true
                }
            }

            // Default opened at bottom (latest turns) and keep anchored at bottom across async chapter loading
            LaunchedEffect(navItems.size, chapters.size) {
                if (!hasUserManuallyScrolled && navItems.isNotEmpty()) {
                    listState.scrollToItem(navItems.lastIndex)
                }
            }

            // Horizontal Chapter TOC Jump Bar (when multiple chapters exist)
            if (chapters.size > 1) {
                val chapterTabScrollState = rememberScrollState()
                var tabViewportWidth by remember { mutableIntStateOf(0) }
                val tabBounds = remember { mutableStateMapOf<String, Pair<Int, Int>>() }

                LaunchedEffect(activeChapterId, tabViewportWidth) {
                    val id = activeChapterId ?: return@LaunchedEffect
                    val (tabX, tabW) = tabBounds[id] ?: return@LaunchedEffect
                    if (tabViewportWidth > 0) {
                        val targetX = (tabX + tabW / 2 - tabViewportWidth / 2).coerceIn(0, chapterTabScrollState.maxValue)
                        chapterTabScrollState.animateScrollTo(targetX)
                    }
                }

                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .onGloballyPositioned { tabViewportWidth = it.size.width }
                        .horizontalScroll(chapterTabScrollState)
                        .padding(bottom = 10.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    chapters.forEachIndexed { idx, chapter ->
                        val isSelected = (chapter.id == activeChapterId)
                        Surface(
                            onClick = {
                                selectedChapterId = chapter.id
                                val nextCollapsed = collapsedChapterIds - chapter.id
                                collapsedChapterIds = nextCollapsed
                                coroutineScope.launch {
                                    // Compute target header index directly against nextCollapsed so jump is exact immediately
                                    var headerIdx = 0
                                    for (ch in chapters) {
                                        if (ch.id == chapter.id) break
                                        headerIdx += 1
                                        if (ch.id !in nextCollapsed) headerIdx += ch.turns.size
                                    }
                                    listState.animateScrollToItem(headerIdx)
                                }
                            },
                            shape = RoundedCornerShape(16.dp),
                            color = if (isSelected) colors.accentIndigo else colors.surface,
                            border = if (isSelected) null else androidx.compose.foundation.BorderStroke(
                                1.dp,
                                colors.accentIndigo.copy(alpha = 0.22f)
                            ),
                            modifier = Modifier.onGloballyPositioned { coords ->
                                if (coords.isAttached) {
                                    tabBounds[chapter.id] = coords.positionInParent().x.toInt() to coords.size.width
                                }
                            }
                        ) {
                            Row(
                                modifier = Modifier
                                    .widthIn(max = 220.dp)
                                    .padding(horizontal = 10.dp, vertical = 6.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp)
                            ) {
                                Icon(
                                    imageVector = if (chapter.isAiTitled) Icons.Default.AutoAwesome else Icons.Default.Bookmark,
                                    contentDescription = null,
                                    tint = if (isSelected) Color.White else colors.accentIndigo,
                                    modifier = Modifier.size(12.dp)
                                )
                                Text(
                                    text = "§${idx + 1} ${chapter.title}",
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = if (isSelected) Color.White else colors.textPrimary,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                    }
                }
            } else {
                val singleAi = chapters.firstOrNull()?.takeIf { it.isAiTitled }
                if (singleAi != null) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(bottom = 10.dp)
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.accentIndigo.copy(alpha = 0.08f))
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.AutoAwesome,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(14.dp)
                        )
                        Text(
                            text = singleAi.title,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textPrimary,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            }

            // Scrollable Lazy Timeline
            LazyColumn(
                state = listState,
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f),
                contentPadding = PaddingValues(bottom = 32.dp)
            ) {
                items(
                    items = navItems,
                    key = { row ->
                        when (row) {
                            is NavigatorRowItem.ChapterHeader -> "ch_${row.chapter.id}"
                            is NavigatorRowItem.TurnEntry -> row.key
                        }
                    }
                ) { row ->
                    when (row) {
                        is NavigatorRowItem.ChapterHeader -> {
                            val chapter = row.chapter
                            val isCollapsed = chapter.id in collapsedChapterIds
                            val containsCurrent = chapter.turns.any { it.turnIndex == currentTurnIndex }
                            val isSelectedChapter = (chapter.id == activeChapterId)
                            val containsError = chapter.turns.any { it.hasError }
                            val containsActive = chapter.turns.any { it.isActive }
                            val chevronRotation by animateFloatAsState(targetValue = if (isCollapsed) -90f else 0f)

                            // 可折叠章节卡片头部
                            Surface(
                                onClick = {
                                    if (isCollapsed) {
                                        selectedChapterId = chapter.id
                                        collapsedChapterIds = collapsedChapterIds - chapter.id
                                    } else {
                                        collapsedChapterIds = collapsedChapterIds + chapter.id
                                    }
                                },
                                shape = RoundedCornerShape(10.dp),
                                color = if (isCollapsed) colors.surfaceVariant.copy(alpha = 0.7f) else colors.surfaceVariant.copy(alpha = 0.4f),
                                border = androidx.compose.foundation.BorderStroke(0.6.dp, colors.border.copy(alpha = 0.4f)),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(top = 10.dp, bottom = 6.dp)
                            ) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 10.dp, vertical = 8.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Icon(
                                        imageVector = when {
                                            chapter.isAiTitled -> Icons.Default.AutoAwesome
                                            chapter.dateText != null -> Icons.Default.CalendarToday
                                            else -> Icons.Default.Bookmark
                                        },
                                        contentDescription = null,
                                        tint = if (chapter.isAiTitled || containsCurrent || isSelectedChapter) colors.accentIndigo else colors.textSecondary,
                                        modifier = Modifier.size(14.dp)
                                    )

                                    Spacer(modifier = Modifier.width(8.dp))

                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = chapter.title,
                                            fontSize = 13.sp,
                                            fontWeight = FontWeight.Bold,
                                            color = if (containsCurrent || isSelectedChapter) colors.textPrimary else colors.textSecondary,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        if (!chapter.subtitle.isNullOrBlank()) {
                                            Text(
                                                text = chapter.subtitle,
                                                fontSize = 10.5.sp,
                                                color = colors.textMuted,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }

                                    if (containsCurrent) {
                                        Text(
                                            text = "当前".loc,
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = Color.White,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(4.dp))
                                                .background(colors.accentIndigo)
                                                .padding(horizontal = 5.dp, vertical = 2.dp)
                                        )
                                        Spacer(modifier = Modifier.width(4.dp))
                                    }

                                    if (containsActive) {
                                        Text(
                                            text = "进行中".loc,
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = colors.accentBlue,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(4.dp))
                                                .background(colors.accentBlue.copy(alpha = 0.12f))
                                                .padding(horizontal = 5.dp, vertical = 2.dp)
                                        )
                                        Spacer(modifier = Modifier.width(4.dp))
                                    }

                                    if (containsError) {
                                        Text(
                                            text = "异常".loc,
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = colors.accentOrange,
                                            maxLines = 1,
                                            softWrap = false,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(4.dp))
                                                .background(colors.accentOrange.copy(alpha = 0.12f))
                                                .padding(horizontal = 5.dp, vertical = 2.dp)
                                        )
                                        Spacer(modifier = Modifier.width(4.dp))
                                    }

                                    Text(
                                        text = "${chapter.turns.size} 轮".loc,
                                        fontSize = 11.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = colors.textSecondary,
                                        maxLines = 1,
                                        softWrap = false,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(12.dp))
                                            .background(colors.surface)
                                            .padding(horizontal = 6.dp, vertical = 2.dp)
                                    )

                                    Spacer(modifier = Modifier.width(4.dp))

                                    Icon(
                                        imageVector = Icons.Default.ExpandMore,
                                        contentDescription = if (isCollapsed) "展开".loc else "折叠".loc,
                                        tint = colors.textSecondary,
                                        modifier = Modifier
                                            .size(18.dp)
                                            .rotate(chevronRotation)
                                    )
                                }
                            }
                        }

                        is NavigatorRowItem.TurnEntry -> {
                            val isCurrent = (row.turn.turnIndex == currentTurnIndex)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 2.dp),
                                verticalAlignment = Alignment.Top
                            ) {
                                TimelineTrackNode(
                                    turn = row.turn,
                                    isCurrent = isCurrent,
                                    isFirst = row.isFirst,
                                    isLast = row.isLast
                                )

                                Spacer(modifier = Modifier.width(10.dp))

                                TurnCardItem(
                                    turn = row.turn,
                                    isCurrent = isCurrent,
                                    onClick = {
                                        onDismiss()
                                        onSelectTurn(row.turn)
                                    }
                                )
                            }
                        }
                    }
                }
            }
            }
        }
    }
}
}
}

@Composable
private fun SearchResultCardItem(
    hit: ConversationSearchHit,
    isCurrent: Boolean,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val tealAccent = Color(0xFF0D9488)
    val sourceTint = when (hit.source) {
        ConversationSearchSource.USER,
        ConversationSearchSource.SUBAGENT,
        ConversationSearchSource.ANSWERED_QUESTION,
        ConversationSearchSource.VOICE -> colors.accentIndigo
        ConversationSearchSource.AGENT,
        ConversationSearchSource.WORKFLOW -> colors.accentBlue
        ConversationSearchSource.THINKING,
        ConversationSearchSource.ARTIFACT,
        ConversationSearchSource.STEP_PLAN -> tealAccent
        ConversationSearchSource.TOOL -> colors.accentGreen
        ConversationSearchSource.ERROR -> colors.accentOrange
        ConversationSearchSource.OUTLINE -> colors.textSecondary
    }
    val sourceLabel = when (hit.source) {
        ConversationSearchSource.USER -> "提问".loc
        ConversationSearchSource.AGENT -> "回复".loc
        ConversationSearchSource.THINKING -> "思考".loc
        ConversationSearchSource.TOOL -> "工具".loc
        ConversationSearchSource.ERROR -> "报错".loc
        ConversationSearchSource.ARTIFACT -> "产物".loc
        ConversationSearchSource.SUBAGENT -> "子代理".loc
        ConversationSearchSource.WORKFLOW -> "工作流".loc
        ConversationSearchSource.STEP_PLAN -> "步骤".loc
        ConversationSearchSource.ANSWERED_QUESTION -> "问答".loc
        ConversationSearchSource.VOICE -> "语音".loc
        ConversationSearchSource.OUTLINE -> "大纲".loc
    }
    val highlightedText = remember(hit.snippet, hit.highlights, colors.accentIndigo) {
        buildHighlightedSnippet(
            snippet = hit.snippet,
            ranges = hit.highlights,
            highlightColor = colors.accentIndigo
        )
    }

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(
                width = if (isCurrent) 1.2.dp else 0.5.dp,
                color = if (isCurrent) colors.accentIndigo.copy(alpha = 0.5f) else colors.border,
                shape = RoundedCornerShape(12.dp)
            )
            .clickable(onClick = onClick)
            .padding(12.dp)
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .background(if (isCurrent) colors.accentIndigo else colors.accentIndigo.copy(alpha = 0.12f))
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = "第 ${hit.turnIndex} 轮".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = if (isCurrent) Color.White else colors.accentIndigo,
                        maxLines = 1,
                        softWrap = false
                    )
                }

                Spacer(modifier = Modifier.width(6.dp))

                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .background(sourceTint.copy(alpha = 0.12f))
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = sourceLabel,
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = sourceTint,
                        maxLines = 1,
                        softWrap = false
                    )
                }

                if (hit.hitCount > 1) {
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(
                        text = "${hit.hitCount} 处".loc,
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.textSecondary,
                        maxLines = 1,
                        softWrap = false
                    )
                }

                Spacer(modifier = Modifier.weight(1f))

                val timeLabel = remember(hit.timestamp) {
                    com.antigravity.mobile.data.model.MessageTimestampFormatter.outlineLabel(hit.timestamp)
                }
                if (!timeLabel.isNullOrBlank()) {
                    Text(
                        text = timeLabel,
                        fontSize = 11.sp,
                        color = colors.textSecondary.copy(alpha = 0.85f),
                        maxLines = 1,
                        softWrap = false,
                        style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum")
                    )
                    Spacer(modifier = Modifier.width(4.dp))
                }

                Icon(
                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                    contentDescription = null,
                    tint = colors.textSecondary.copy(alpha = 0.5f),
                    modifier = Modifier.size(16.dp)
                )
            }

            Spacer(modifier = Modifier.height(7.dp))

            Text(
                text = highlightedText,
                fontSize = 13.5.sp,
                lineHeight = 19.sp,
                color = colors.textPrimary,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

private fun buildHighlightedSnippet(
    snippet: String,
    ranges: List<ConversationSearchRange>,
    highlightColor: Color
) = buildAnnotatedString {
    append(snippet)
    val len = snippet.length
    for (range in ranges) {
        val s = range.start.coerceIn(0, len)
        val e = range.end.coerceIn(0, len)
        if (e > s) {
            addStyle(
                style = SpanStyle(
                    color = highlightColor,
                    background = highlightColor.copy(alpha = 0.16f),
                    fontWeight = FontWeight.SemiBold
                ),
                start = s,
                end = e
            )
        }
    }
}

private sealed interface NavigatorRowItem {
    data class ChapterHeader(val chapter: ConversationChapter) : NavigatorRowItem
    data class TurnEntry(
        val key: String,
        val turn: ConversationTurn,
        val isFirst: Boolean,
        val isLast: Boolean
    ) : NavigatorRowItem
}

@Composable
private fun TimelineTrackNode(
    turn: ConversationTurn,
    isCurrent: Boolean,
    isFirst: Boolean,
    isLast: Boolean
) {
    val colors = AntigravityTheme.colors
    val nodeColor = when {
        turn.hasError -> colors.accentOrange
        turn.isActive -> colors.accentBlue
        isCurrent -> colors.accentIndigo
        else -> colors.textSecondary.copy(alpha = 0.5f)
    }

    Column(
        modifier = Modifier.width(22.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        // Top line
        Box(
            modifier = Modifier
                .width(2.dp)
                .height(14.dp)
                .background(if (isFirst) Color.Transparent else colors.border)
        )

        // Circle Node
        Box(
            modifier = Modifier
                .size(if (isCurrent) 18.dp else 12.dp)
                .clip(CircleShape)
                .background(if (isCurrent) nodeColor.copy(alpha = 0.2f) else Color.Transparent)
                .padding(if (isCurrent) 3.dp else 0.dp),
            contentAlignment = Alignment.Center
        ) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .clip(CircleShape)
                    .background(nodeColor)
            )
        }

        // Bottom line
        Box(
            modifier = Modifier
                .width(2.dp)
                .height(48.dp)
                .background(if (isLast) Color.Transparent else colors.border)
        )
    }
}

@Composable
private fun TurnCardItem(
    turn: ConversationTurn,
    isCurrent: Boolean,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(
                width = if (isCurrent) 1.5.dp else 0.5.dp,
                color = if (isCurrent) colors.accentIndigo else colors.border,
                shape = RoundedCornerShape(12.dp)
            )
            .clickable(onClick = onClick)
            .padding(12.dp)
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            // Header row
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .background(if (isCurrent) colors.accentIndigo else colors.accentIndigo.copy(alpha = 0.12f))
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                ) {
                    Text(
                        text = "第 ${turn.turnIndex} 轮".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = if (isCurrent) Color.White else colors.accentIndigo,
                        maxLines = 1,
                        softWrap = false
                    )
                }

                Box(modifier = Modifier.weight(1f).padding(horizontal = 8.dp)) {
                    if (!turn.modelName.isNullOrBlank()) {
                        Text(
                            text = turn.modelName,
                            fontSize = 11.sp,
                            color = colors.textSecondary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }

                val turnTimeLabel = remember(turn.timestamp) {
                    com.antigravity.mobile.data.model.MessageTimestampFormatter.outlineLabel(turn.timestamp)
                }
                if (!turnTimeLabel.isNullOrBlank()) {
                    Text(
                        text = turnTimeLabel,
                        fontSize = 11.sp,
                        color = colors.textSecondary.copy(alpha = 0.85f),
                        maxLines = 1,
                        softWrap = false,
                        style = LocalTextStyle.current.copy(fontFeatureSettings = "tnum")
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                }

                if (turn.isActive) {
                    Text(
                        text = "处理中".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.accentBlue,
                        maxLines = 1,
                        softWrap = false
                    )
                } else if (turn.hasError) {
                    Text(
                        text = "异常".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                        color = colors.accentOrange,
                        maxLines = 1,
                        softWrap = false
                    )
                }

                Spacer(modifier = Modifier.width(4.dp))
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                    contentDescription = null,
                    tint = colors.textSecondary.copy(alpha = 0.5f),
                    modifier = Modifier.size(16.dp)
                )
            }

            Spacer(modifier = Modifier.height(6.dp))

            // Prompt summary or voice interaction bubble
            if (turn.isVoiceTurn) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentIndigo)
                            .padding(horizontal = 7.5.dp, vertical = 3.5.dp)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            AntigravityVoiceIcon(
                                modifier = Modifier.size(13.dp),
                                tint = Color.White
                            )
                            Text(
                                text = "语音交互".loc,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = Color.White
                            )
                        }
                    }

                    if (turn.promptSummary.isNotBlank()) {
                        Text(
                            text = turn.promptSummary,
                            fontSize = 13.5.sp,
                            fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Medium,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            } else if (turn.isScheduledTask) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentIndigo)
                            .padding(horizontal = 7.5.dp, vertical = 3.5.dp)
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(5.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Alarm,
                                contentDescription = null,
                                modifier = Modifier.size(13.dp),
                                tint = Color.White
                            )
                            Text(
                                text = "定时任务".loc,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = Color.White
                            )
                        }
                    }

                    if (turn.promptSummary.isNotBlank()) {
                        Text(
                            text = turn.promptSummary,
                            fontSize = 13.5.sp,
                            fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Medium,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                }
            } else {
                Text(
                    text = turn.promptSummary,
                    fontSize = 14.sp,
                    fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Medium,
                    color = colors.textPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
            }

            // Chips
            if (turn.artifacts.isNotEmpty() || turn.totalTools > 0) {
                Spacer(modifier = Modifier.height(8.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (turn.artifacts.isNotEmpty()) {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .background(colors.accentGreen.copy(alpha = 0.1f))
                                .padding(horizontal = 6.dp, vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(
                                imageVector = Icons.Default.Description,
                                contentDescription = null,
                                tint = colors.accentGreen,
                                modifier = Modifier.size(12.dp)
                            )
                            Spacer(modifier = Modifier.width(3.dp))
                            Text(
                                text = "${turn.artifacts.size} 个产物".loc,
                                fontSize = 10.sp,
                                color = colors.accentGreen,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }

                    if (turn.totalTools > 0) {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .background(colors.accentGreen.copy(alpha = 0.12f))
                                .padding(horizontal = 6.dp, vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(
                                imageVector = Icons.Default.Build,
                                contentDescription = null,
                                tint = colors.accentGreen,
                                modifier = Modifier.size(12.dp)
                            )
                            Spacer(modifier = Modifier.width(3.dp))
                            Text(
                                text = "${turn.totalTools} 次工具调用".loc,
                                fontSize = 10.sp,
                                color = colors.accentGreen,
                                fontWeight = FontWeight.Medium
                            )
                        }
                    }
                }
            }
        }
    }
}
