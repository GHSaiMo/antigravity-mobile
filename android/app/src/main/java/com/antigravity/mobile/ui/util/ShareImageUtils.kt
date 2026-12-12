package com.antigravity.mobile.ui.util

import com.antigravity.mobile.ui.util.loc
import android.content.ClipData
import android.content.ClipboardManager
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.widget.Toast
import androidx.core.content.FileProvider
import coil.imageLoader
import coil.request.ImageRequest
import coil.request.SuccessResult
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.ui.components.ImageViewerItem
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.OutputStream

/**
 * 图片「保存到相册 / 系统分享 / 拷贝」的统一实现，供全屏预览器、聊天流长按菜单与长图卡片共用。
 */
object ShareImageUtils {

    /** 把预览项解析为可操作的 Bitmap（优先内存位图，其次清晰预览 URL `preview=1`，最后回退缩略图字节）。 */
    suspend fun resolveBitmap(context: Context, item: ImageViewerItem): Bitmap? {
        if (item.bitmap != null) return item.bitmap
        val rawUrl = item.url?.takeIf { it.isNotBlank() }
        if (rawUrl != null) {
            val fullUrl = ApiClient.withImagePreview(rawUrl, ApiClient.IMAGE_PREVIEW_FULL)
            val fullKey = ApiClient.mediaCacheKey(fullUrl)
            val remoteBitmap = withContext(Dispatchers.IO) {
                try {
                    val request = ImageRequest.Builder(context)
                        .data(fullUrl)
                        .diskCacheKey(fullKey)
                        .memoryCacheKey(fullKey)
                        .allowHardware(false)
                        .build()
                    val result = context.imageLoader.execute(request)
                    if (result is SuccessResult) {
                        (result.drawable as? android.graphics.drawable.BitmapDrawable)?.bitmap
                    } else null
                } catch (ce: CancellationException) {
                    throw ce
                } catch (_: Exception) {
                    null
                }
            }
            if (remoteBitmap != null) return remoteBitmap
        }
        val fallbackBytes = item.bytes ?: return null
        return withContext(Dispatchers.IO) {
            try {
                val request = ImageRequest.Builder(context)
                    .data(fallbackBytes)
                    .allowHardware(false)
                    .build()
                val result = context.imageLoader.execute(request)
                if (result is SuccessResult) {
                    (result.drawable as? android.graphics.drawable.BitmapDrawable)?.bitmap
                } else null
            } catch (ce: CancellationException) {
                throw ce
            } catch (_: Exception) {
                null
            }
        }
    }

    /** 写入系统相册（Android 10+ 走 MediaStore 分区存储，免权限）。 */
    suspend fun saveBitmapToGallery(context: Context, bitmap: Bitmap?) {
        if (bitmap == null) {
            toast(context, "图片未就绪，无法保存".loc)
            return
        }
        withContext(Dispatchers.IO) {
            var insertedUri: Uri? = null
            try {
                val filename = "Antigravity_${System.currentTimeMillis()}.png"
                val fos: OutputStream
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    val resolver = context.contentResolver
                    val values = ContentValues().apply {
                        put(MediaStore.MediaColumns.DISPLAY_NAME, filename)
                        put(MediaStore.MediaColumns.MIME_TYPE, "image/png")
                        put(MediaStore.MediaColumns.RELATIVE_PATH, Environment.DIRECTORY_PICTURES + "/Antigravity")
                        put(MediaStore.MediaColumns.IS_PENDING, 1)
                    }
                    val uri = resolver.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values)
                        ?: throw IOException("Failed to create gallery entry")
                    insertedUri = uri
                    fos = resolver.openOutputStream(uri)
                        ?: throw IOException("Failed to open gallery output stream")
                } else {
                    val dir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_PICTURES).apply { mkdirs() }
                    fos = FileOutputStream(File(dir, filename))
                }
                val compressed = fos.use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
                if (!compressed) {
                    throw IOException("Failed to encode PNG image")
                }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && insertedUri != null) {
                    val doneValues = ContentValues().apply {
                        put(MediaStore.MediaColumns.IS_PENDING, 0)
                    }
                    context.contentResolver.update(insertedUri!!, doneValues, null, null)
                    insertedUri = null
                }
                toast(context, "已保存到相册".loc)
            } catch (ce: CancellationException) {
                insertedUri?.let { uri -> runCatching { context.contentResolver.delete(uri, null, null) } }
                throw ce
            } catch (e: Exception) {
                insertedUri?.let { uri -> runCatching { context.contentResolver.delete(uri, null, null) } }
                toast(context, "保存失败: %s".loc(e.localizedMessage ?: e.message.orEmpty()))
            }
        }
    }

    private const val MAX_CACHED_SHARE_IMAGES = 10

    /** 写入 cache 并通过 FileProvider 生成可授权的 content Uri。 */
    private suspend fun writeToCache(context: Context, bitmap: Bitmap, dirName: String): Uri =
        withContext(Dispatchers.IO) {
            val dir = File(context.cacheDir, dirName).apply { mkdirs() }
            val file = File(dir, "share_${System.currentTimeMillis()}.png")
            FileOutputStream(file).use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
            // Keep only the most recent shared temp images so cacheDir/images stays bounded.
            val existing = dir.listFiles { f -> f.isFile && f.name.startsWith("share_") && f.name.endsWith(".png") }
            if (existing != null && existing.size > MAX_CACHED_SHARE_IMAGES) {
                existing.sortedByDescending { it.lastModified() }
                    .drop(MAX_CACHED_SHARE_IMAGES)
                    .forEach { old -> if (old != file) runCatching { old.delete() } }
            }
            FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
        }

    /** 调起系统分享面板分享位图。 */
    suspend fun shareBitmap(context: Context, bitmap: Bitmap?, fallbackUrl: String? = null) {
        if (bitmap == null) {
            if (!fallbackUrl.isNullOrBlank()) {
                val intent = Intent(Intent.ACTION_SEND).apply {
                    type = "text/plain"
                    putExtra(Intent.EXTRA_TEXT, fallbackUrl)
                }
                withContext(Dispatchers.Main) {
                    context.startActivity(Intent.createChooser(intent, "分享图片链接".loc).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                }
            } else {
                toast(context, "图片未就绪，无法分享".loc)
            }
            return
        }
        try {
            val uri = writeToCache(context, bitmap, "images")
            val intent = Intent(Intent.ACTION_SEND).apply {
                type = "image/png"
                putExtra(Intent.EXTRA_STREAM, uri)
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            }
            withContext(Dispatchers.Main) {
                startShare(context, intent, "分享图片".loc)
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            toast(context, "分享失败: %s".loc(e.localizedMessage ?: e.message.orEmpty()))
        }
    }

    /** 将位图作为图片 Uri 写入系统剪贴板。 */
    suspend fun copyBitmapToClipboard(context: Context, bitmap: Bitmap?) {
        if (bitmap == null) {
            toast(context, "图片未就绪，无法拷贝".loc)
            return
        }
        try {
            val uri = writeToCache(context, bitmap, "images")
            withContext(Dispatchers.Main) {
                val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                clipboard.setPrimaryClip(ClipData.newUri(context.contentResolver, "image", uri))
                Toast.makeText(context, "已拷贝图片".loc, Toast.LENGTH_SHORT).show()
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (e: Exception) {
            toast(context, "拷贝失败: %s".loc(e.localizedMessage ?: e.message.orEmpty()))
        }
    }

    const val WECHAT_PACKAGE = "com.tencent.mm"

    fun isWeChatInstalled(context: Context): Boolean = try {
        context.packageManager.getPackageInfo(WECHAT_PACKAGE, 0)
        true
    } catch (e: Exception) {
        false
    }

    /**
     * 统一的分享出口：已安装微信则直接定向微信（跳过系统选择器），否则回落系统分享面板。
     * 调用方只需构造好 ACTION_SEND Intent（含 EXTRA_STREAM 及读权限 flag）。
     */
    fun startShare(context: Context, intent: Intent, chooserTitle: String) {
        if (isWeChatInstalled(context)) {
            try {
                val direct = Intent(intent).setPackage(WECHAT_PACKAGE).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                context.startActivity(direct)
                return
            } catch (e: Exception) {
                // 微信无法处理该内容 → 回落系统分享
            }
        }
        context.startActivity(Intent.createChooser(intent, chooserTitle).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    private suspend fun toast(context: Context, message: String) {
        withContext(Dispatchers.Main) {
            Toast.makeText(context, message, Toast.LENGTH_SHORT).show()
        }
    }
}
