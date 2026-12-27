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
        resources.excludes += setOf("META-INF/INDEX.LIST", "META-INF/io.netty.*", "META-INF/DEPENDENCIES")
        jniLibs {
            useLegacyPackaging = true           // unpacked when it is installed: they are programs, and have to be files
            keepDebugSymbols += "**/*.so"       // stripped already
        }
    }

    androidResources { noCompress += "zip" }        // squeezed already, and its size is only known if it isn't again

    buildFeatures { buildConfig = true }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

// Reading an address and looking round the Wi-Fi are the TV app's, not a second copy of them
val fromTv = tasks.register<Sync>("fromTv") {
    from(rootProject.file("../../tv/app/src/main/kotlin")) { include("gorillagear/tv/Address.kt", "gorillagear/tv/Finder.kt") }
    into(layout.buildDirectory.dir("from-tv"))
}
android.sourceSets.getByName("main").kotlin.directories.add(layout.buildDirectory.dir("from-tv").get().asFile.path)
tasks.named("preBuild") { dependsOn(fromTv) }

dependencies {
    implementation(project(":camera"))
    implementation(project(":link"))
    implementation("androidx.core:core-ktx:1.17.0")
    implementation("androidx.activity:activity-ktx:1.13.1")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.11.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517")      // Android's own is empty in tests
}
