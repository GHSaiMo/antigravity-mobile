package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.util.loc
import android.content.Intent
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowCircleDown
import androidx.compose.material.icons.filled.ContentPaste
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Keyboard
import androidx.compose.material.icons.filled.OpenInNew
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material.icons.filled.QrCodeScanner
import androidx.compose.material.icons.filled.Security
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import com.antigravity.mobile.R
import com.antigravity.mobile.data.model.PairingInfo
import com.antigravity.mobile.data.service.CloudflareAccessAuth
import com.antigravity.mobile.data.service.QrBitmapDecoder
import com.antigravity.mobile.data.service.QrImageDecodeOutcome
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import com.antigravity.mobile.ui.components.EasterEggDialog
import com.antigravity.mobile.ui.components.OnboardingGuideView
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.rememberHaptic
import com.antigravity.mobile.ui.viewmodel.PairingUiState
import com.antigravity.mobile.ui.viewmodel.PairingViewModel

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PairingScreen(
    viewModel: PairingViewModel,
    onLaunchScanner: () -> Unit,
    onPairedSuccess: () -> Unit,
    onDemoTapped: (() -> Unit)? = null,
    openManualInputSignal: Int = 0,
    modifier: Modifier = Modifier
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()

    var showManualInput by remember { mutableStateOf(false) }

    var easterEggTapCount by remember { mutableIntStateOf(0) }
    var lastEasterEggTapTime by remember { mutableLongStateOf(0L) }
    var showEasterEgg by remember { mutableStateOf(false) }

    val handleEasterEggTap: () -> Unit = {
        if (!showEasterEgg) {
            val now = System.currentTimeMillis()
            if (now - lastEasterEggTapTime > 2000L) {
                easterEggTapCount = 1
            } else {
                easterEggTapCount++
            }
            lastEasterEggTapTime = now
            haptic.light()

            if (easterEggTapCount >= 10) {
                easterEggTapCount = 0
                haptic.success()
                showEasterEgg = true
            }
        }
    }

    LaunchedEffect(uiState) {
        if (uiState is PairingUiState.Success) {
            onPairedSuccess()
        }
    }

    LaunchedEffect(openManualInputSignal) {
        if (openManualInputSignal > 0) {
            showManualInput = true
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(colors.background)
    ) {
        OnboardingGuideView(
            onScanTapped = onLaunchScanner,
            onManualInputTapped = { showManualInput = true },
            onDemoTapped = onDemoTapped,
            onEasterEggTap = handleEasterEggTap,
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
        )

        if (showEasterEgg) {
            EasterEggDialog(
                onDismiss = { showEasterEgg = false }
            )
        }

        // Manual Input Bottom Sheet
        if (showManualInput) {
            ManualPairingBottomSheet(
                isPairing = uiState is PairingUiState.Pairing,
                onDismiss = { showManualInput = false },
                onPairInfo = { info ->
                    showManualInput = false
                    viewModel.pairWithInfo(info)
                },
                onPairHostAndCode = { h, p, c, s ->
                    showManualInput = false
                    viewModel.pairWithHostAndCode(h, p, c, s)
                }
            )
        }

        // Pairing Loading Overlay (matching iOS ultraThinMaterial progress overlay)
        if (uiState is PairingUiState.Pairing) {
            Dialog(onDismissRequest = {}) {
                Box(
                    modifier = Modifier
                        .size(160.dp)
                        .clip(RoundedCornerShape(16.dp))
                        .background(Color.Black.copy(alpha = 0.8f)),
                    contentAlignment = Alignment.Center
                ) {
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(14.dp)
                    ) {
                        CircularProgressIndicator(
                            color = Color.White,
                            strokeWidth = 3.dp,
                            modifier = Modifier.size(36.dp)
                        )
                        Text(
                            text = "正在与电脑网关配对...".loc,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium,
                            color = Color.White,
                            textAlign = TextAlign.Center,
                            modifier = Modifier.padding(horizontal = 12.dp)
                        )
                    }
                }
            }
        }

        // Pairing Error Dialog (matching iOS alert)
        if (uiState is PairingUiState.Error) {
            val errMsg = (uiState as PairingUiState.Error).message
            AlertDialog(
                onDismissRequest = { viewModel.resetState() },
                title = { Text("配对失败".loc, fontWeight = FontWeight.Bold, color = colors.textPrimary) },
                text = { Text(errMsg, color = colors.textSecondary, fontSize = 14.sp) },
                confirmButton = {
                    TextButton(onClick = { viewModel.resetState() }) {
                        Text("确定".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                    }
                },
                containerColor = colors.surface,
                shape = RoundedCornerShape(14.dp)
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ManualPairingBottomSheet(
    onDismiss: () -> Unit,
    onPairInfo: (PairingInfo) -> Unit,
    onPairHostAndCode: (host: String, port: Int, code: String, ssl: Boolean) -> Unit,
    isPairing: Boolean = false
) {
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val clipboardManager = LocalClipboardManager.current
    val coroutineScope = rememberCoroutineScope()
    val haptic = rememberHaptic()
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    var host by remember { mutableStateOf("") }
    var port by remember { mutableStateOf("58900") }
    var code by remember { mutableStateOf("") }
    var ssl by remember { mutableStateOf(false) }
    var pasteError by remember { mutableStateOf<String?>(null) }
    var isDecodingQrPhoto by remember { mutableStateOf(false) }

    val qrPhotoPickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.PickVisualMedia()
    ) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        isDecodingQrPhoto = true
        pasteError = null
        coroutineScope.launch {
            val outcome = withContext(Dispatchers.Default) {
                QrBitmapDecoder.decodeUri(context.applicationContext, uri)
            }
            isDecodingQrPhoto = false
            when (outcome) {
                QrImageDecodeOutcome.UnreadableImage -> {
                    haptic.light()
                    pasteError = "无法读取这张图片，请换一张试试".loc
                }
                QrImageDecodeOutcome.NoQrCodeFound -> {
                    haptic.light()
                    pasteError = "未识别到二维码".loc
                }
                is QrImageDecodeOutcome.Detected -> {
                    val parsed = outcome.payloads.firstNotNullOfOrNull { PairingInfo.parseFromUri(it) }
                    if (parsed != null) {
                        haptic.medium()
                        pasteError = null
                        onPairInfo(parsed)
                    } else {
                        haptic.light()
                        pasteError = "无法识别配对链接，请扫描正确的 agy://pair 二维码".loc
                    }
                }
            }
        }
    }

    // Preserve full parsed PairingInfo (including E2EE `pk` and LAN/relay endpoints) when populated from a URI.
    var parsedInfo by remember { mutableStateOf<PairingInfo?>(null) }
    var parsedHostSnapshot by remember { mutableStateOf("") }
    var parsedPortSnapshot by remember { mutableStateOf("") }
    var parsedCodeSnapshot by remember { mutableStateOf("") }
    var parsedSslSnapshot by remember { mutableStateOf(false) }
    var cfAccessExpanded by remember { mutableStateOf(false) }
    var cfAccessClientId by remember { mutableStateOf("") }
    var cfAccessClientSecret by remember { mutableStateOf("") }
    var cfAccessSecretVisible by remember { mutableStateOf(false) }

    fun tryPopulateFromUri(raw: String): Boolean {
        if (PairingInfo.extractPairingUri(raw) == null) return false
        val info = PairingInfo.parseFromUri(raw) ?: return false
        haptic.light()
        val portStr = info.port.toString()
        parsedInfo = info
        parsedHostSnapshot = info.host
        parsedPortSnapshot = portStr
        parsedCodeSnapshot = info.code
        parsedSslSnapshot = info.ssl
        host = info.host
        port = portStr
        code = info.code
        ssl = info.ssl
        pasteError = null
        return true
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = colors.surface,
        dragHandle = null,
        shape = RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp),
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) }
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(bottom = 24.dp)
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 10.dp, bottom = 16.dp),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(width = 38.dp, height = 5.dp)
                        .clip(CircleShape)
                        .background(colors.textMuted.copy(alpha = 0.35f))
                )
            }

            Text(
                text = "手动输入配对信息".loc,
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
                    .padding(horizontal = 20.dp, vertical = 16.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp)
            ) {
                // Always-available quick paste row (reads clipboard on demand when tapped)
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.accentIndigo.copy(alpha = 0.08f))
                            .border(
                                width = 1.dp,
                                color = colors.accentIndigo.copy(alpha = 0.28f),
                                shape = RoundedCornerShape(12.dp)
                            )
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.ContentPaste,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(18.dp)
                        )
                        Column(
                            modifier = Modifier.weight(1f),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = "粘贴配对链接".loc,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textPrimary
                            )
                            Text(
                                text = "一键导入终端输出的 agy://pair 链接".loc,
                                fontSize = 11.5.sp,
                                color = colors.textSecondary,
                                lineHeight = 15.sp
                            )
                        }
                        Button(
                            onClick = {
                                val raw = clipboardManager.getText()?.text.orEmpty()
                                val parsed = PairingInfo.parseFromUri(raw)
                                if (parsed != null) {
                                    haptic.medium()
                                    pasteError = null
                                    onPairInfo(parsed)
                                } else {
                                    haptic.light()
                                    pasteError = "剪贴板中未找到有效的配对链接（需包含 agy://pair）".loc
                                }
                            },
                            enabled = !isPairing,
                            shape = RoundedCornerShape(999.dp),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
                            colors = ButtonDefaults.buttonColors(
                                containerColor = colors.accentIndigo,
                                contentColor = Color.White
                            ),
                            modifier = Modifier.heightIn(min = 34.dp)
                        ) {
                            Text(
                                text = "粘贴".loc,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                        }
                    }

                    // Album QR fallback row (critical when camera permission is denied or device has no camera)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.surfaceVariant)
                            .border(
                                width = 1.dp,
                                color = colors.border,
                                shape = RoundedCornerShape(12.dp)
                            )
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.PhotoLibrary,
                            contentDescription = null,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(18.dp)
                        )
                        Column(
                            modifier = Modifier.weight(1f),
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            Text(
                                text = "从相册识别二维码".loc,
                                fontSize = 13.5.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textPrimary
                            )
                            Text(
                                text = "选择包含配对二维码的截图或图片".loc,
                                fontSize = 11.5.sp,
                                color = colors.textSecondary,
                                lineHeight = 15.sp
                            )
                        }
                        Button(
                            onClick = {
                                qrPhotoPickerLauncher.launch(
                                    PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)
                                )
                            },
                            enabled = !isPairing && !isDecodingQrPhoto,
                            shape = RoundedCornerShape(999.dp),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
                            colors = ButtonDefaults.buttonColors(
                                containerColor = colors.accentIndigo,
                                contentColor = Color.White
                            ),
                            modifier = Modifier.heightIn(min = 34.dp)
                        ) {
                            if (isDecodingQrPhoto) {
                                CircularProgressIndicator(
                                    color = Color.White,
                                    strokeWidth = 2.dp,
                                    modifier = Modifier.size(14.dp)
                                )
                            } else {
                                Text(
                                    text = "相册".loc,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                            }
                        }
                    }

                    pasteError?.let { err ->
                        Text(
                            text = err,
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.error,
                            modifier = Modifier.padding(horizontal = 4.dp)
                        )
                    }
                }

                CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                    OutlinedTextField(
                        value = host,
                        onValueChange = { newVal ->
                            if (!tryPopulateFromUri(newVal)) {
                                host = newVal
                            }
                        },
                        label = { Text("网关 IP 或域名 (Host)".loc, color = colors.textSecondary) },
                        placeholder = { Text("例如 192.168.1.100 或 [2408:...]".loc, color = colors.textMuted) },
                        singleLine = true,
                        shape = RoundedCornerShape(12.dp),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedContainerColor = colors.surfaceVariant,
                            unfocusedContainerColor = colors.surfaceVariant,
                            focusedBorderColor = colors.accentIndigo,
                            unfocusedBorderColor = colors.border,
                            focusedTextColor = colors.textPrimary,
                            unfocusedTextColor = colors.textPrimary
                        ),
                        modifier = Modifier.fillMaxWidth()
                    )
                }

                CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                    OutlinedTextField(
                        value = port,
                        onValueChange = { port = it },
                        label = { Text("端口号 (Port)".loc, color = colors.textSecondary) },
                        singleLine = true,
                        shape = RoundedCornerShape(12.dp),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedContainerColor = colors.surfaceVariant,
                            unfocusedContainerColor = colors.surfaceVariant,
                            focusedBorderColor = colors.accentIndigo,
                            unfocusedBorderColor = colors.border,
                            focusedTextColor = colors.textPrimary,
                            unfocusedTextColor = colors.textPrimary
                        ),
                        modifier = Modifier.fillMaxWidth()
                    )
                }

                CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                    OutlinedTextField(
                        value = code,
                        onValueChange = { newVal ->
                            if (!tryPopulateFromUri(newVal)) {
                                code = newVal
                            }
                        },
                        label = { Text("配对码 (Code)".loc, color = colors.textSecondary) },
                        placeholder = { Text("终端输出的配对码 (5分钟有效)".loc, color = colors.textMuted) },
                        singleLine = true,
                        shape = RoundedCornerShape(12.dp),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedContainerColor = colors.surfaceVariant,
                            unfocusedContainerColor = colors.surfaceVariant,
                            focusedBorderColor = colors.accentIndigo,
                            unfocusedBorderColor = colors.border,
                            focusedTextColor = colors.textPrimary,
                            unfocusedTextColor = colors.textPrimary
                        ),
                        modifier = Modifier.fillMaxWidth()
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        "开启 HTTPS / SSL".loc,
                        color = colors.textPrimary,
                        fontSize = 14.sp,
                        modifier = Modifier.weight(1f).padding(end = 8.dp)
                    )
                    Switch(
                        checked = ssl,
                        onCheckedChange = { ssl = it }
                    )
                }

                val effectiveManualCfOrigin = remember(host, port, ssl) {
                    val trimmedHost = host.trim()
                    if (trimmedHost.isEmpty()) {
                        null
                    } else {
                        val parsedPort = port.trim().toIntOrNull() ?: 58900
                        val preview = PairingInfo.fromManualInput(
                            rawHost = trimmedHost,
                            rawPort = parsedPort,
                            rawCode = "0",
                            ssl = ssl
                        )
                        CloudflareAccessAuth.displayOrigin(preview.serverBaseUrl)
                    }
                }
                val hasFilledCfAccess =
                    CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId) != null &&
                        CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret) != null

                if (effectiveManualCfOrigin != null) {
                    val cfTeal = Color(0xFF14B8A6)
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(colors.surfaceVariant)
                            .border(
                                width = 1.dp,
                                color = if (hasFilledCfAccess) cfTeal.copy(alpha = 0.4f) else colors.border,
                                shape = RoundedCornerShape(12.dp)
                            )
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { cfAccessExpanded = !cfAccessExpanded },
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Security,
                                contentDescription = null,
                                tint = if (hasFilledCfAccess) cfTeal else colors.textSecondary,
                                modifier = Modifier.size(16.dp)
                            )
                            Text(
                                text = "Cloudflare Access",
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.textPrimary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            Box(
                                modifier = Modifier
                                    .clip(RoundedCornerShape(999.dp))
                                    .background(if (hasFilledCfAccess) cfTeal.copy(alpha = 0.14f) else colors.textSecondary.copy(alpha = 0.12f))
                                    .padding(horizontal = 8.dp, vertical = 2.dp)
                            ) {
                                Text(
                                    text = if (hasFilledCfAccess) "已填写".loc else "可选".loc,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = if (hasFilledCfAccess) cfTeal else colors.textSecondary
                                )
                            }
                            Icon(
                                imageVector = if (cfAccessExpanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                        }

                        if (cfAccessExpanded) {
                            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                                CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                                    OutlinedTextField(
                                        value = cfAccessClientId,
                                        onValueChange = {
                                            cfAccessClientId = it
                                            pasteError = null
                                        },
                                        label = { Text("CF-Access-Client-Id", color = colors.textSecondary) },
                                        placeholder = { Text("xxxxxxxx.access", color = colors.textMuted) },
                                        singleLine = true,
                                        textStyle = LocalTextStyle.current.copy(fontFamily = FontFamily.Monospace, fontSize = 13.sp),
                                        shape = RoundedCornerShape(10.dp),
                                        colors = OutlinedTextFieldDefaults.colors(
                                            focusedContainerColor = colors.surface,
                                            unfocusedContainerColor = colors.surface,
                                            focusedBorderColor = cfTeal,
                                            unfocusedBorderColor = colors.border,
                                            focusedTextColor = colors.textPrimary,
                                            unfocusedTextColor = colors.textPrimary
                                        ),
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }

                                CompositionLocalProvider(androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr) {
                                    OutlinedTextField(
                                        value = cfAccessClientSecret,
                                        onValueChange = {
                                            cfAccessClientSecret = it
                                            pasteError = null
                                        },
                                        label = { Text("CF-Access-Client-Secret", color = colors.textSecondary) },
                                        placeholder = { Text("••••••••••••••••", color = colors.textMuted) },
                                        singleLine = true,
                                        visualTransformation = if (cfAccessSecretVisible) VisualTransformation.None else PasswordVisualTransformation(),
                                        trailingIcon = {
                                            IconButton(onClick = { cfAccessSecretVisible = !cfAccessSecretVisible }) {
                                                Icon(
                                                    imageVector = if (cfAccessSecretVisible) Icons.Default.VisibilityOff else Icons.Default.Visibility,
                                                    contentDescription = null,
                                                    tint = colors.textSecondary
                                                )
                                            }
                                        },
                                        textStyle = LocalTextStyle.current.copy(fontFamily = FontFamily.Monospace, fontSize = 13.sp),
                                        shape = RoundedCornerShape(10.dp),
                                        colors = OutlinedTextFieldDefaults.colors(
                                            focusedContainerColor = colors.surface,
                                            unfocusedContainerColor = colors.surface,
                                            focusedBorderColor = cfTeal,
                                            unfocusedBorderColor = colors.border,
                                            focusedTextColor = colors.textPrimary,
                                            unfocusedTextColor = colors.textPrimary
                                        ),
                                        modifier = Modifier.fillMaxWidth()
                                    )
                                }

                                Text(
                                    text = "仅向 %s 携带 · 加密存储".loc(effectiveManualCfOrigin),
                                    fontSize = 11.5.sp,
                                    color = colors.textSecondary,
                                    lineHeight = 16.sp
                                )
                            }
                        }
                    }
                }

                Button(
                    onClick = {
                        val trimmedHost = host.trim()
                        val trimmedCode = code.trim()
                        val parsedPort = port.trim().toIntOrNull() ?: 58900
                        val cleanCfId = if (effectiveManualCfOrigin != null) {
                            CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId)
                        } else null
                        val cleanCfSecret = if (effectiveManualCfOrigin != null) {
                            CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret)
                        } else null
                        if ((cleanCfId == null) != (cleanCfSecret == null)) {
                            haptic.light()
                            pasteError = "请同时填写 CF-Access-Client-Id 和 CF-Access-Client-Secret，或全部留空".loc
                            return@Button
                        }
                        val fullInfo = parsedInfo
                        if (fullInfo != null &&
                            trimmedHost == parsedHostSnapshot &&
                            parsedPort.toString() == parsedPortSnapshot &&
                            trimmedCode == parsedCodeSnapshot &&
                            ssl == parsedSslSnapshot
                        ) {
                            val finalInfo = if (cleanCfId != null && cleanCfSecret != null) {
                                fullInfo.withCloudflareAccessCredentials(cleanCfId, cleanCfSecret)
                            } else {
                                fullInfo
                            }
                            onPairInfo(finalInfo)
                        } else if (cleanCfId != null && cleanCfSecret != null) {
                            onPairInfo(
                                PairingInfo.fromManualInput(
                                    rawHost = trimmedHost,
                                    rawPort = parsedPort,
                                    rawCode = trimmedCode,
                                    ssl = ssl,
                                    cfAccessClientId = cleanCfId,
                                    cfAccessClientSecret = cleanCfSecret
                                )
                            )
                        } else {
                            onPairHostAndCode(trimmedHost, parsedPort, trimmedCode, ssl)
                        }
                    },
                    enabled = host.isNotBlank() && code.isNotBlank() && !isPairing,
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 48.dp),
                    shape = RoundedCornerShape(12.dp),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = colors.accentIndigo,
                        contentColor = Color.White
                    )
                ) {
                    Text("连接并配对".loc, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                }
            }
        }
    }
}
