// The kitchen tablet's app: the Kotlin shell around the Go core
// (docs/02-architecture.md). The core arrives as build/core.aar, made by
// `make aar` at the repository's root; `make apk` makes it and then this.

plugins {
    alias(libs.plugins.android.application)
}

// The version, from the release workflow: -PappVersion=vX.Y.Z (docs/13).
// versionCode is derived from it, X*10000 + Y*100 + Z, so it always rises with
// the version, which is what lets Android install the next one over this one
// and refuse an older one (docs/12, "No downgrade, so no rollback"). Anything
// that is not a strict vX.Y.Z is a development build: versionCode 1, so that
// any release replaces it.
val appVersion: String = (findProperty("appVersion") as String?) ?: "dev"

// The processors to build for, from -Pabis=a,b: both unless some are named.
val abis: List<String> = (findProperty("abis") as String?)?.split(",") ?: listOf("arm64-v8a", "x86_64")
val strict = Regex("""^v(\d+)\.(\d+)\.(\d+)$""").matchEntire(appVersion)
val appVersionCode: Int = strict?.destructured?.let { (x, y, z) ->
    require(y.toInt() < 100 && z.toInt() < 100) { "$appVersion: minor and patch must stay below 100 for the versionCode" }
    x.toInt() * 10000 + y.toInt() * 100 + z.toInt()
} ?: 1

android {
    // The app's id never changes: a different id is a different app, and on
    // the wall that means provisioning again (docs/04). Nothing about the
    // house is in it (CLAUDE.md, "This repository is public").
    namespace = "io.github.jroedel.housetablet"
    compileSdk = 36

    defaultConfig {
        applicationId = "io.github.jroedel.housetablet"
        // The tablet's own Android, 13 (docs/03). Nothing the kiosk calls is
        // newer, so a lower one would cost nothing but the testing.
        minSdk = 33
        targetSdk = 36
        versionCode = appVersionCode
        versionName = appVersion
    }

    // One APK per kind of processor (docs/02, "The build"): arm64 for the
    // tablet, x86_64 for the emulator in CI. The updater takes the one for
    // its own (docs/12). Two small APKs rather than one with both, because
    // the tablet downloads every release. -Pabis=x86_64 builds the one
    // alone, for the update test, which has no use for the tablet's.
    splits {
        abi {
            isEnable = true
            reset()
            include("arm64-v8a", "x86_64")
            // Left out rather than a computed include, so Android's lint
            // still sees both processors named.
            exclude(*listOf("arm64-v8a", "x86_64").minus(abis.toSet()).toTypedArray())
            isUniversalApk = false
        }
    }

    // The Go core's library compressed in the APK, and unpacked at install.
    // The default since Android 6 keeps it uncompressed, so it can be mapped
    // straight from the APK, but that makes every release the tablet
    // downloads about twice the size, and it downloads every release (docs/12).
    packaging {
        jniLibs {
            useLegacyPackaging = true
        }
    }

    buildFeatures {
        buildConfig = true
    }

    buildTypes {
        release {
            // Not shrunk: the shell is small, and an obfuscated stack trace
            // in a log read over adb is one more thing between Jeff and the
            // cause. Signing is the release workflow's (docs/13).
            isMinifyEnabled = false
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    lint {
        // A lint finding fails the build, as a vet finding does for the Go.
        warningsAsErrors = true
        abortOnError = true
        // The shell is the Device Owner of a kiosk, not an app in a store:
        // these advise on what a store expects and don't apply.
        disable += setOf("OldTargetApi", "GradleDependency", "AndroidGradlePluginVersion", "NewerVersionAvailable")
    }
}

dependencies {
    // The Go core, bound by gomobile (mobile/). Not a published library: it
    // is built from this repository, every time.
    implementation(files("${rootDir}/../build/core.aar"))
}
