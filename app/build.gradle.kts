plugins {
    id("com.android.application") version "8.9.3"
    id("org.jetbrains.kotlin.android") version "2.1.20"
}

android {
    namespace = "org.loitsch.tvproxy"
    compileSdk = 36
    defaultConfig {
        applicationId = "org.loitsch.tvproxy"
        minSdk = 31
        targetSdk = 36
        versionCode = 1
        versionName = "0.1"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    sourceSets["main"].jniLibs.srcDir(rootProject.file("build/native"))
}

val nativeLibrary by tasks.registering(Exec::class) {
    workingDir(rootDir)
    commandLine("./native.sh", "offline")
}
tasks.named("preBuild") { dependsOn(nativeLibrary) }
