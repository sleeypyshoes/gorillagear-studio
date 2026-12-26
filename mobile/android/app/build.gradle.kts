plugins {
    id("com.android.application")
}

android {
    namespace = "gorillagear.studio"
    compileSdk = 37
    ndkVersion = "28.2.13676358"

    defaultConfig {
        // Not settled: Google never lets a published app change it. Suhail chooses before the first release.
        applicationId = "uk.gorillagear.studio"
        minSdk = 29          // Android 10
        targetSdk = 36       // 37 (Android 17) also needs the ACCESS_LOCAL_NETWORK permission asked for
        versionCode = 1
        versionName = "0.1.0"
    }

    val ourKey = rootProject.file("keys/studio.keystore")
    if (ourKey.exists()) signingConfigs.create("ours") {
        storeFile = ourKey
        storePassword = "android"
        keyAlias = "studio"
        keyPassword = "android"
    }
    buildTypes {
        getByName("debug") {
            applicationIdSuffix = ".test"       // beside the real one
            ndk { abiFilters += listOf("arm64-v8a", "x86_64") }     // x86_64: the pretend phone
        }
        getByName("release") {
            ndk { abiFilters += "arm64-v8a" }
            signingConfig = signingConfigs.findByName("ours")
        }
    }

    // What build_runtime.py gathers: run it first
    sourceSets.getByName("main") {
        jniLibs.directories.add(rootProject.file("build/runtime/jniLibs").path)
        assets.directories.add(rootProject.file("build/runtime/assets").path)
    }
    packaging {
        jniLibs {
            useLegacyPackaging = true           // unpacked when it is installed: they are programs, and have to be files
            keepDebugSymbols += "**/*.so"       // stripped already
        }
    }

    buildFeatures { buildConfig = true }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation("androidx.core:core-ktx:1.17.0")
    implementation("androidx.activity:activity-ktx:1.13.1")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.11.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    testImplementation("junit:junit:4.13.2")
}
