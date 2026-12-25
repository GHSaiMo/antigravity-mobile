import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.serialization")
    id("org.jetbrains.kotlin.plugin.compose")
}

// Conditionally activate the Google Services plugin only when a private google-services.json
// is present (injected via CI secrets or placed locally for release/Play builds), so open-source
// contributors and PR checks build cleanly without Firebase credentials.
val hasGoogleServicesConfig = listOf(
    "google-services.json",
    "src/direct/google-services.json",
    "src/play/google-services.json"
).any { file(it).exists() }
if (hasGoogleServicesConfig) {
    apply(plugin = "com.google.gms.google-services")
}

val localProps = Properties().apply {
    val f = rootProject.file("local.properties")
    if (f.exists()) {
        f.inputStream().use { load(it) }
    }
}

fun resolveSigningValue(envKey: String, propKey: String): String? {
    return System.getenv(envKey)?.takeIf { it.isNotBlank() }
        ?: localProps.getProperty(propKey)?.takeIf { it.isNotBlank() }
}

val releaseKeystorePath = resolveSigningValue("MGY_KEYSTORE_PATH", "mgy.keystore.path")
val releaseKeystorePassword = resolveSigningValue("MGY_KEYSTORE_PASSWORD", "mgy.keystore.password")
val releaseKeyAlias = resolveSigningValue("MGY_KEY_ALIAS", "mgy.key.alias")
val releaseKeyPassword = resolveSigningValue("MGY_KEY_PASSWORD", "mgy.key.password")
val releaseKeystoreFile = releaseKeystorePath?.let { file(it) }?.takeIf { it.exists() }
val hasReleaseSigning = releaseKeystoreFile != null &&
    !releaseKeystorePassword.isNullOrBlank() &&
    !releaseKeyAlias.isNullOrBlank() &&
    !releaseKeyPassword.isNullOrBlank()

// Optional dedicated Play App Signing upload keystore (kept separate from the direct-distribution keystore).
val playKeystorePath = resolveSigningValue("MGY_PLAY_KEYSTORE_PATH", "mgy.play.keystore.path")
val playKeystorePassword = resolveSigningValue("MGY_PLAY_KEYSTORE_PASSWORD", "mgy.play.keystore.password")
val playKeyAlias = resolveSigningValue("MGY_PLAY_KEY_ALIAS", "mgy.play.key.alias")
val playKeyPassword = resolveSigningValue("MGY_PLAY_KEY_PASSWORD", "mgy.play.key.password")
val playKeystoreFile = playKeystorePath?.let { file(it) }?.takeIf { it.exists() }
val hasPlayReleaseSigning = playKeystoreFile != null &&
    !playKeystorePassword.isNullOrBlank() &&
    !playKeyAlias.isNullOrBlank() &&
    !playKeyPassword.isNullOrBlank()

android {
    namespace = "com.antigravity.mobile"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.antigravity.mobile"
        minSdk = 26
        targetSdk = 36
        versionCode = 111
        versionName = "1.4.0-beta.2"

        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        vectorDrawables {
            useSupportLibrary = true
        }
    }

    signingConfigs {
        create("release") {
            if (hasReleaseSigning) {
                storeFile = releaseKeystoreFile
                storePassword = releaseKeystorePassword
                keyAlias = releaseKeyAlias
                keyPassword = releaseKeyPassword
            }
        }
        if (hasPlayReleaseSigning) {
            create("playRelease") {
                storeFile = playKeystoreFile
                storePassword = playKeystorePassword
                keyAlias = playKeyAlias
                keyPassword = playKeyPassword
            }
        }
    }

    flavorDimensions += "distribution"
    productFlavors {
        create("direct") {
            dimension = "distribution"
            isDefault = true
            // GitHub Releases / Official Website / Obtainium build:
            // Keeps legacy applicationId, in-app self-update, and WeChat-style inline photo grid.
            buildConfigField("boolean", "ENABLE_SELF_UPDATE", "true")
            buildConfigField("boolean", "ENABLE_INLINE_PHOTO_LIBRARY", "true")
            buildConfigField("String", "DISTRIBUTION_CHANNEL", "\"direct\"")
            if (hasReleaseSigning) {
                signingConfig = signingConfigs.getByName("release")
            }
        }
        create("play") {
            dimension = "distribution"
            // Google Play Store distribution flavor:
            // - Distinct applicationId to avoid trademark collision & separate Play App Signing.
            // - Zero REQUEST_INSTALL_PACKAGES permission and zero self-update APK installer code.
            // - Zero READ_MEDIA_IMAGES / storage permissions (uses Android system Photo Picker).
            // - Zero FOREGROUND_SERVICE / FOREGROUND_SERVICE_DATA_SYNC permissions (uses FCM + standard notifications).
            applicationId = "com.ghsaimo.multigravity"
            buildConfigField("boolean", "ENABLE_SELF_UPDATE", "false")
            buildConfigField("boolean", "ENABLE_INLINE_PHOTO_LIBRARY", "false")
            buildConfigField("String", "DISTRIBUTION_CHANNEL", "\"play\"")
            when {
                hasPlayReleaseSigning -> signingConfig = signingConfigs.getByName("playRelease")
                hasReleaseSigning -> signingConfig = signingConfigs.getByName("release")
            }
        }
    }

    buildTypes {
        debug {
            // Explicitly pin debug builds to the debug signingConfig so flavor release configs
            // only apply to release variants.
            signingConfig = signingConfigs.getByName("debug")
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
    testOptions {
        unitTests.isReturnDefaultValues = true
        unitTests.all {
            it.systemProperty("kotlinx.coroutines.fast.service.loader", "false")
        }
    }
    lint {
        abortOnError = false
        checkReleaseBuilds = false
        disable += "InvalidFragmentVersionForActivityResult"
    }
}

dependencies {
    val composeBom = platform("androidx.compose:compose-bom:2024.04.01")
    implementation(composeBom)
    androidTestImplementation(composeBom)

    implementation("androidx.core:core-ktx:1.12.0")
    implementation("androidx.fragment:fragment-ktx:1.6.2")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.7.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.7.0")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.7.0")
    implementation("androidx.activity:activity-compose:1.8.2")

    // Startup Baseline Profile installer (compiles src/main/baseline-prof.txt into dexopt profile)
    implementation("androidx.profileinstaller:profileinstaller:1.3.1")

    // Jetpack Compose UI & Material 3
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.material3:material3:1.3.1")
    implementation("androidx.compose.material:material-icons-extended")

    // Navigation Compose
    implementation("androidx.navigation:navigation-compose:2.7.7")

    // Image Loading (Coil Compose + SVG Decoder)
    implementation("io.coil-kt:coil-compose:2.6.0")
    implementation("io.coil-kt:coil-svg:2.6.0")
    implementation("com.google.zxing:core:3.5.3")

    // Network: OkHttp 4.12.0 + WebSocket
    implementation("com.squareup.okhttp3:okhttp:4.12.0")

    // Serialization
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.6.3")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.8.0")

    // Security (Android Keystore / EncryptedSharedPreferences)
    implementation("androidx.security:security-crypto:1.1.0-alpha06")

    // QR Code Scanning (ZXing embedded, zero-GMS dependency)
    implementation("com.journeyapps:zxing-android-embedded:4.3.0")

    // ML Kit Document Scanner (Dynamic Google Play Services capability)
    implementation("com.google.android.gms:play-services-mlkit-document-scanner:16.0.0")

    // Push Notifications (Firebase Cloud Messaging)
    implementation("com.google.firebase:firebase-messaging:23.4.1")

    // In-App Browser (Chrome Custom Tabs)
    implementation("androidx.browser:browser:1.8.0")

    // Hardware-accelerated video compression for oversized video attachments
    implementation("androidx.media3:media3-common:1.5.1")
    implementation("androidx.media3:media3-effect:1.5.1")
    implementation("androidx.media3:media3-transformer:1.5.1")

    // Google Play In-App Review API (strictly play flavor only; direct APK keeps zero Play Core review dependency)
    "playImplementation"("com.google.android.play:review-ktx:2.0.2")

    // Testing
    testImplementation("junit:junit:4.13.2")
    androidTestImplementation("androidx.test.ext:junit:1.1.5")
    androidTestImplementation("androidx.test.espresso:espresso-core:3.5.1")
    debugImplementation("androidx.compose.ui:ui-tooling")
    debugImplementation("androidx.compose.ui:ui-test-manifest")
}

// Fail fast if packaging a release APK/AAB without the private signing keystore configured,
// while still allowing open-source contributors and CI PR checks to run compileReleaseKotlin / unit tests.
gradle.taskGraph.whenReady {
    val releasePackagingTasks = allTasks.filter { task ->
        val name = task.name
        (name.startsWith("assemble") ||
            name.startsWith("bundle") ||
            name.startsWith("package") ||
            name.startsWith("sign")) &&
            (name.endsWith("Release") || name.endsWith("ReleaseBundle"))
    }
    val requiresDirectReleaseSigning = releasePackagingTasks.any { !it.name.contains("Play") }
    val requiresPlayReleaseSigning = releasePackagingTasks.any { it.name.contains("Play") }

    if (requiresDirectReleaseSigning && !hasReleaseSigning) {
        throw GradleException(
            "❌ 致命错误: 未配置私有 Release 签名密钥库！禁止静默产出未签名或 debug 签名发包。\n" +
                "请通过环境变量 (MGY_KEYSTORE_PATH / MGY_KEYSTORE_PASSWORD / MGY_KEY_ALIAS / MGY_KEY_PASSWORD) " +
                "或本地 android/local.properties (mgy.keystore.path / mgy.keystore.password / mgy.key.alias / mgy.key.password) 提供私有 keystore。"
        )
    }
    if (requiresPlayReleaseSigning && !hasPlayReleaseSigning && !hasReleaseSigning) {
        throw GradleException(
            "❌ 致命错误: 未配置 Play Release 签名密钥库！禁止静默产出未签名或 debug 签名发包。\n" +
                "请通过环境变量 (MGY_PLAY_KEYSTORE_* 或 MGY_KEYSTORE_*) 或本地 android/local.properties 提供签名 keystore。"
        )
    }
}

// Preserve the standard `./gradlew compileReleaseKotlin` verification gate across both flavors.
// Serialize play after direct so the two full-codebase Compose compilations do not contend for
// the same Kotlin compiler heap and OOM on constrained CI runners or local machines.
tasks.matching { it.name == "compilePlayReleaseKotlin" }.configureEach {
    mustRunAfter("compileDirectReleaseKotlin")
}
tasks.register("compileReleaseKotlin") {
    group = "verification"
    description = "Compiles Release Kotlin sources for both direct and play distribution flavors."
    dependsOn("compileDirectReleaseKotlin", "compilePlayReleaseKotlin")
}
