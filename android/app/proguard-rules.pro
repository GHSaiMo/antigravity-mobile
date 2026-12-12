# ==============================================================================
# General Attributes & Debugging Info
# ==============================================================================
-keepattributes *Annotation*,Signature,InnerClasses,EnclosingMethod
-keepattributes SourceFile,LineNumberTable
-renamesourcefileattribute SourceFile

# ==============================================================================
# Android WebKit / JavaScriptInterface (Mermaid Diagram Rendering)
# ==============================================================================
-keepattributes JavascriptInterface
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}

# ==============================================================================
# kotlinx.serialization & Data Models
# kotlinx-serialization-core ships its own conditional consumer ProGuard rules for
# @Serializable Companion/INSTANCE/serializer(). Keep serializer classes & enums
# narrowly so R8 can shrink and inline unrelated Companion objects & helpers.
# ==============================================================================
-if @kotlinx.serialization.Serializable class **
-keepclassmembers class <1> {
    static <1>$Companion Companion;
}
-keepnames class *$$serializer { *; }
-keepclassmembers class *$$serializer {
    public static final *** INSTANCE;
}
-keepclassmembers enum com.antigravity.mobile.data.model.** {
    public static **[] values();
    public static ** valueOf(java.lang.String);
}

# ==============================================================================
# AndroidX Security Crypto (Google Tink & Protobuf Lite)
# Essential for EncryptedSharedPreferences to avoid ClassNotFoundException on launch
# ==============================================================================
-keep class com.google.crypto.tink.** { *; }
-dontwarn com.google.crypto.tink.**
-keepclassmembers class * extends com.google.crypto.tink.shaded.protobuf.GeneratedMessageLite {
    *;
}
-keep class com.google.crypto.tink.shaded.protobuf.** { *; }
-dontwarn com.google.crypto.tink.shaded.protobuf.**
-keep class com.google.protobuf.** { *; }
-dontwarn com.google.protobuf.**

# ==============================================================================
# Network: OkHttp 4.12.0 & Okio & WebSockets
# OkHttp ships META-INF/proguard/okhttp3.pro; avoid blanket -keep okhttp3.** so R8
# can strip unused platform adapters and dead code.
# ==============================================================================
-dontwarn okhttp3.internal.platform.**
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn org.openjsse.**
-dontwarn okhttp3.**
-dontwarn okio.**

# ==============================================================================
# Kotlin Coroutines
# ==============================================================================
-keepnames class kotlinx.coroutines.internal.MainDispatcherFactory {}
-keepnames class kotlinx.coroutines.CoroutineExceptionHandler {}
-dontwarn kotlinx.coroutines.**

# ==============================================================================
# ZXing Android Embedded (QR Code Scanner & QR Generator)
# Narrow keep to CaptureActivity, XML-inflated scanner views, and QR codec so R8
# can strip unused 1D/PDF417/Aztec/DataMatrix codecs.
# ==============================================================================
-keep class com.journeyapps.barcodescanner.CaptureActivity { *; }
-keep class com.journeyapps.barcodescanner.** extends android.view.View {
    public <init>(android.content.Context);
    public <init>(android.content.Context, android.util.AttributeSet);
    public <init>(android.content.Context, android.util.AttributeSet, int);
}
-keep class com.google.zxing.qrcode.** { *; }
-keep class com.google.zxing.multi.qrcode.** { *; }
-dontwarn com.journeyapps.barcodescanner.**
-dontwarn com.google.zxing.**

# ==============================================================================
# Firebase Cloud Messaging
# ==============================================================================
-keep public class * extends com.google.firebase.messaging.FirebaseMessagingService { *; }
-keep class com.google.firebase.messaging.FirebaseMessagingRegistrar { *; }
-dontwarn com.google.firebase.messaging.**

# ==============================================================================
# Image Loading: Coil & SVG Decoder
# ==============================================================================
-dontwarn coil.**

# ==============================================================================
# Strip verbose/debug android.util.Log calls in Release builds
# ==============================================================================
-assumenosideeffects class android.util.Log {
    public static int v(...);
    public static int d(...);
}

# ==============================================================================
# Google Play Services & ML Kit Document Scanner
# play-services-basement ships consumer rules for @Keep / SafeParcelable / DynamiteApi;
# only keep GmsDocumentScanning explicitly for DocumentScannerHelper.kt Class.forName().
# ==============================================================================
-keep class com.google.mlkit.vision.documentscanner.GmsDocumentScanning { *; }
-dontwarn com.google.mlkit.**
-dontwarn com.google.android.gms.**
