# Android Build Environment & Toolchain Specification

This document defines the official build environment, toolchain versions, product flavors, and compilation commands for the **Multigravity** (`antigravity-mobile`) Android application (current stable release: **`v1.3.0`**).

## 🛠 Core Toolchain Versions

| Component | Version | Description |
| :--- | :--- | :--- |
| **Gradle** | `9.7.1` | Gradle build system (`gradle-9.7.1-bin.zip`) |
| **Android Gradle Plugin (AGP)** | `9.3.1` | Android build plugin for Gradle |
| **Kotlin** | `2.2.10` | Kotlin programming language |
| **Compose Compiler Plugin** | `2.2.10` | Jetpack Compose compiler plugin |
| **Kotlin Serialization Plugin** | `2.0.21` | Kotlinx serialization compiler plugin |
| **Java / JVM Target** | `17` | Source and Target compatibility (Temurin JDK 17 recommended) |

---

## 📱 Android SDK & Product Flavor Configurations

| Setting | Value |
| :--- | :--- |
| **Namespace** | `com.antigravity.mobile` |
| **Compile SDK** | `36` (Android 16) |
| **Target SDK** | `36` (Android 16) |
| **Min SDK** | `26` (Android 8.0 Oreo) |
| **Version Name** | `1.3.0` |
| **Version Code** | `53` |

### Product Flavors (`distribution`)

| Flavor | Application ID | Target Channel & Behavior |
| :--- | :--- | :--- |
| **`direct`** | `com.antigravity.mobile` | GitHub Release & Obtainium direct-install build. Includes SHA-256 verified in-app self-update (`REQUEST_INSTALL_PACKAGES`) and WeChat-style inline media picker. |
| **`play`** | `com.ghsaimo.multigravity` | Google Play compliant flavor. Zero self-update code or `REQUEST_INSTALL_PACKAGES` permission; uses the system Android Photo Picker for API 36 compliance. |

> **Signing note**: Official `direct` releases are signed with an out-of-repo private release keystore configured via gitignored `android/local.properties` or `MGY_KEYSTORE_*` environment variables (never commit `.jks` / `.keystore` files). Debug builds always use the standard Android debug keystore.

---

## 🎨 UI & Framework Libraries

- **Jetpack Compose BOM**: `2024.04.01`
- **Compose Material 3**: `1.3.1`
- **Navigation Compose**: `2.7.7`
- **Lifecycle & ViewModel**: `2.7.0`
- **Activity Compose**: `1.8.2`
- **Coil Compose & SVG**: `2.6.0`

---

## 🌐 Networking & Utilities

- **OkHttp & Logging Interceptor**: `4.12.0`
- **Kotlinx Serialization JSON**: `1.6.3`
- **Kotlinx Coroutines Android**: `1.8.0`
- **AndroidX Security Crypto**: `1.1.0-alpha06`
- **ZXing Core & Android Embedded (QR Code)**: `3.5.3` / `4.3.0`

---

## 🚀 Build & Compilation Instructions

Always run commands from `android/` using the bundled Gradle wrapper:

```bash
cd android

# Fast Kotlin release compilation gate (recommended before pushing changes)
./gradlew compileReleaseKotlin

# Build Direct Debug APK (for local device / emulator testing)
./gradlew :app:assembleDirectDebug

# Build Direct Release APK (GitHub Release artifact; requires release signing config)
./gradlew :app:assembleDirectRelease

# Build Google Play Release APK / AAB (zero self-update compliant variant)
./gradlew :app:assemblePlayRelease
```
