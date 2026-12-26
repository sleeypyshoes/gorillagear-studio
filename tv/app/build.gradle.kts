plugins {
    id("com.android.application")
}

android {
    namespace = "gorillagear.tv"
    compileSdk = 36

    defaultConfig {
        applicationId = "io.github.sleeypyshoes.gorillagear.tv"
        minSdk = 28          // Android 9, which is Fire OS 7
        targetSdk = 36
        versionCode = 1
        versionName = "0.1.0"
    }

    // One key for every build, so a new one installs over the last. Not in git: see README.md.
    val ourKey = rootProject.file("keys/tv.keystore")
    if (ourKey.exists()) signingConfigs.create("ours") {
        storeFile = ourKey
        storePassword = "android"
        keyAlias = "tv"
        keyPassword = "android"
    }
    buildTypes.getByName("release") { signingConfig = signingConfigs.findByName("ours") ?: signingConfigs.getByName("debug") }

    buildFeatures { buildConfig = true }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation("androidx.activity:activity-ktx:1.11.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.9.4")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.10.2")
    testImplementation("junit:junit:4.13.2")
}
