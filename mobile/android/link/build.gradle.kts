// The link to multicam, with no Android in it, so it can be tested on any computer.
plugins {
    kotlin("jvm")
    application
}

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

kotlin {
    compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) }
}

dependencies {
    api("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.11.0")
    api("org.jetbrains.kotlinx:kotlinx-serialization-json:1.13.0")
    implementation("io.ktor:ktor-server-cio:3.6.3")
    implementation("io.ktor:ktor-server-websockets:3.6.3")
    implementation("io.ktor:ktor-client-cio:3.6.3")
    implementation("io.ktor:ktor-client-websockets:3.6.3")
    testImplementation(kotlin("test"))
}

tasks.test { useJUnitPlatform() }

// ./gradlew :link:run --args="8099"  starts a pretend phone (see FakePhone.kt)
application { mainClass.set("multicam.phone.link.FakePhoneKt") }
