package com.antigravity.mobile

import android.app.Activity
import android.content.Intent
import android.graphics.Color as AndroidColor
import android.net.Uri
import android.os.Bundle
import android.view.KeyEvent
import android.view.View
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.ActivityResultLauncher
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.min
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.lifecycleScope
import com.antigravity.mobile.data.model.PairingInfo
import com.antigravity.mobile.data.service.QrBitmapDecoder
import com.antigravity.mobile.data.service.QrImageDecodeOutcome
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.google.zxing.client.android.Intents
import com.journeyapps.barcodescanner.CaptureManager
import com.journeyapps.barcodescanner.DecoratedBarcodeView
import com.journeyapps.barcodescanner.camera.CenterCropStrategy
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Custom full-screen QR scanner Activity aligned with iOS `QRScannerView`:
 * - Live ZXing camera viewfinder (supports normal + inverted terminal QR codes)
 * - Top-right system Photo Picker (`PickVisualMedia`, zero storage/media permission required)
 * - Bottom fallback button to jump directly into manual/paste pairing
 */
class PairingQrCaptureActivity : ComponentActivity() {

    companion object {
        const val RESULT_OPEN_MANUAL_INPUT = Activity.RESULT_FIRST_USER + 1
    }

    private lateinit var barcodeView: DecoratedBarcodeView
    private lateinit var capture: CaptureManager
    private lateinit var photoPickerLauncher: ActivityResultLauncher<PickVisualMediaRequest>

    private var isDecodingPhoto by mutableStateOf(false)
    private var errorMessage by mutableStateOf<String?>(null)
    private var decodeJob: Job? = null
    private var isFinishingWithResult = false

    override fun onCreate(savedInstanceState: Bundle?) {
        L10n.init(applicationContext)
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(AndroidColor.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.dark(AndroidColor.TRANSPARENT)
        )
        super.onCreate(savedInstanceState)

        barcodeView = DecoratedBarcodeView(this).apply {
            barcodeView.previewScalingStrategy = CenterCropStrategy()
            viewFinder.visibility = View.GONE
            statusView.visibility = View.GONE
        }
        capture = CaptureManager(this, barcodeView).apply {
            initializeFromIntent(intent, savedInstanceState)
            setShowMissingCameraPermissionDialog(false)
            decode()
        }

        photoPickerLauncher = registerForActivityResult(
            ActivityResultContracts.PickVisualMedia()
        ) { uri ->
            if (uri != null) {
                handlePickedImageUri(uri)
            }
        }

        setContent {
            val localeTags = LocalConfiguration.current.locales.toLanguageTags()
            val currentLangPref by L10n.currentLangFlow.collectAsState()
            val appLang = remember(localeTags, currentLangPref) { L10n.currentLang }
            val layoutDirection = if (L10n.isRtl(appLang)) LayoutDirection.Rtl else LayoutDirection.Ltr
            LaunchedEffect(layoutDirection) {
                val targetDir = if (layoutDirection == LayoutDirection.Rtl) {
                    View.LAYOUT_DIRECTION_RTL
                } else {
                    View.LAYOUT_DIRECTION_LTR
                }
                if (window.decorView.layoutDirection != targetDir) {
                    window.decorView.layoutDirection = targetDir
                }
            }
            CompositionLocalProvider(LocalLayoutDirection provides layoutDirection) {
            AntigravityTheme(themeMode = "dark") {
                PairingQrScannerOverlay(
                    barcodeView = barcodeView,
                    isDecodingPhoto = isDecodingPhoto,
                    errorMessage = errorMessage,
                    onCancel = {
                        setResult(Activity.RESULT_CANCELED)
                        finish()
                    },
                    onPickFromPhotos = {
                        if (!isDecodingPhoto) {
                            photoPickerLauncher.launch(
                                PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)
                            )
                        }
                    },
                    onManualInput = {
                        isFinishingWithResult = true
                        setResult(RESULT_OPEN_MANUAL_INPUT)
                        finish()
                    },
                    onDismissError = {
                        errorMessage = null
                        if (!isFinishingWithResult && !isDecodingPhoto) {
                            capture.onResume()
                        }
                    }
                )
            }
            }
        }
    }

    private fun handlePickedImageUri(uri: Uri) {
        decodeJob?.cancel()
        isDecodingPhoto = true
        errorMessage = null
        capture.onPause()

        decodeJob = lifecycleScope.launch {
            val outcome = withContext(Dispatchers.Default) {
                QrBitmapDecoder.decodeUri(applicationContext, uri)
            }
            isDecodingPhoto = false
            when (outcome) {
                QrImageDecodeOutcome.UnreadableImage -> {
                    errorMessage = "无法读取这张图片，请换一张试试".loc
                }
                QrImageDecodeOutcome.NoQrCodeFound -> {
                    errorMessage = "未识别到二维码".loc
                }
                is QrImageDecodeOutcome.Detected -> {
                    val matchedPairing = outcome.payloads.firstOrNull { PairingInfo.parseFromUri(it) != null }
                    if (matchedPairing != null) {
                        isFinishingWithResult = true
                        val data = Intent().apply {
                            putExtra(Intents.Scan.RESULT, matchedPairing)
                        }
                        setResult(Activity.RESULT_OK, data)
                        finish()
                    } else {
                        errorMessage = "无法识别配对链接，请扫描正确的 agy://pair 二维码".loc
                    }
                }
            }
        }
    }

    override fun onResume() {
        super.onResume()
        if (!isFinishingWithResult && !isDecodingPhoto && errorMessage == null) {
            capture.onResume()
        }
    }

    override fun onPause() {
        super.onPause()
        capture.onPause()
    }

    override fun onDestroy() {
        decodeJob?.cancel()
        capture.onDestroy()
        super.onDestroy()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        capture.onSaveInstanceState(outState)
    }

    override fun onKeyDown(keyCode: Int, event: KeyEvent?): Boolean {
        return barcodeView.onKeyDown(keyCode, event) || super.onKeyDown(keyCode, event)
    }
}

@Composable
private fun PairingQrScannerOverlay(
    barcodeView: DecoratedBarcodeView,
    isDecodingPhoto: Boolean,
    errorMessage: String?,
    onCancel: () -> Unit,
    onPickFromPhotos: () -> Unit,
    onManualInput: () -> Unit,
    onDismissError: () -> Unit
) {
    val accentIndigo = Color(0xFF5E5CE6)
    val glassFill = Color.White.copy(alpha = 0.18f)
    val glassBorder = Color.White.copy(alpha = 0.28f)

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black)
    ) {
        AndroidView(
            factory = { barcodeView },
            modifier = Modifier.fillMaxSize()
        )

        // Subtle vignette for text legibility over bright camera frames
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.18f))
        )

        BoxWithConstraints(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
        ) {
            val screenWidth = maxWidth
            val boxSize = min(250.dp, maxOf(160.dp, min(maxWidth - 64.dp, maxHeight - 210.dp)))

            // Top bar: Cancel | Title | Album picker
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 12.dp)
                    .align(Alignment.TopCenter)
            ) {
                Box(
                    modifier = Modifier
                        .align(Alignment.CenterStart)
                        .clip(RoundedCornerShape(999.dp))
                        .background(glassFill)
                        .border(0.75.dp, glassBorder, RoundedCornerShape(999.dp))
                        .clickable(onClick = onCancel)
                        .padding(horizontal = 16.dp, vertical = 8.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "取消".loc,
                        color = Color.White,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1
                    )
                }

                Text(
                    text = "扫码配对".loc,
                    color = Color.White,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .align(Alignment.Center)
                        .widthIn(max = maxOf(120.dp, screenWidth - 160.dp))
                )

                Box(
                    modifier = Modifier
                        .align(Alignment.CenterEnd)
                        .size(40.dp)
                        .clip(CircleShape)
                        .background(glassFill)
                        .border(0.75.dp, glassBorder, CircleShape)
                        .clickable(enabled = !isDecodingPhoto, onClick = onPickFromPhotos),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.PhotoLibrary,
                        contentDescription = "从相册选择".loc,
                        tint = Color.White,
                        modifier = Modifier.size(20.dp)
                    )
                }
            }

            // Center viewfinder + hint
            Column(
                modifier = Modifier.align(Alignment.Center),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                Box(
                    modifier = Modifier
                        .size(boxSize)
                        .border(3.dp, Color.White.copy(alpha = 0.8f), RoundedCornerShape(16.dp))
                        .border(4.dp, accentIndigo, RoundedCornerShape(16.dp))
                )
                Spacer(modifier = Modifier.height(20.dp))
                Text(
                    text = "将镜头对准电脑终端的配对二维码".loc,
                    color = Color.White,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(horizontal = 32.dp)
                )
            }

            // Bottom manual/paste pill
            Row(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = 24.dp, start = 20.dp, end = 20.dp)
                    .clip(RoundedCornerShape(24.dp))
                    .background(glassFill)
                    .border(0.75.dp, glassBorder, RoundedCornerShape(24.dp))
                    .clickable(enabled = !isDecodingPhoto, onClick = onManualInput)
                    .padding(horizontal = 20.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Icon(
                    imageVector = Icons.Default.Edit,
                    contentDescription = null,
                    tint = Color.White,
                    modifier = Modifier.size(16.dp)
                )
                Text(
                    text = "手动输入或粘贴配对链接".loc,
                    color = Color.White,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }

        // Decoding progress HUD
        if (isDecodingPhoto) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = 0.45f)),
                contentAlignment = Alignment.Center
            ) {
                Column(
                    modifier = Modifier
                        .clip(RoundedCornerShape(16.dp))
                        .background(Color.Black.copy(alpha = 0.78f))
                        .border(1.dp, Color.White.copy(alpha = 0.16f), RoundedCornerShape(16.dp))
                        .padding(horizontal = 24.dp, vertical = 18.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    CircularProgressIndicator(
                        color = Color.White,
                        strokeWidth = 2.5.dp,
                        modifier = Modifier.size(28.dp)
                    )
                    Text(
                        text = "正在识别…".loc,
                        color = Color.White,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }
        }

        // Inline decode/validation error dialog (stays on scanner so user can retry immediately)
        errorMessage?.let { msg ->
            AlertDialog(
                onDismissRequest = onDismissError,
                title = {
                    Text(
                        text = "配对错误".loc,
                        fontWeight = FontWeight.Bold,
                        color = AntigravityTheme.colors.textPrimary
                    )
                },
                text = {
                    Text(
                        text = msg,
                        color = AntigravityTheme.colors.textSecondary,
                        fontSize = 14.sp
                    )
                },
                confirmButton = {
                    TextButton(onClick = onDismissError) {
                        Text(
                            text = "确定".loc,
                            color = accentIndigo,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                },
                containerColor = AntigravityTheme.colors.surface,
                shape = RoundedCornerShape(14.dp)
            )
        }
    }
}
