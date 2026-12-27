// This phone as one of Multicam's cameras: the Multicam Phone app's own screens, without its icon and its updater.
plugins {
    id("com.android.library")
}

android {
    namespace = "multicam.phone"
    compileSdk = 37
    defaultConfig { minSdk = 29 }
    buildFeatures { buildConfig = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation(project(":link"))
    val camerax = "1.7.0"
    api("androidx.camera:camera-core:$camerax")
    implementation("androidx.camera:camera-camera2:$camerax")
    implementation("androidx.camera:camera-lifecycle:$camerax")
    implementation("androidx.camera:camera-video:$camerax")
    implementation("androidx.camera:camera-view:$camerax")
    implementation("androidx.core:core-ktx:1.17.0")
    implementation("androidx.activity:activity-ktx:1.13.1")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.11.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.11.0")
    implementation("org.slf4j:slf4j-nop:2.0.20")   // Ktor's log, not wanted
}
