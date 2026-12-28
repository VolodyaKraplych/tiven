plugins {
    id("com.android.application")
}

android {
    namespace = "dev.tiven.app"
    compileSdk = 35

    defaultConfig {
        applicationId = "dev.tiven.app"
        minSdk = 26
        targetSdk = 35
        versionCode = 1
        versionName = "0.1.0"
        ndk {
            abiFilters += "arm64-v8a"
        }
    }

    externalNativeBuild {
        cmake {
            path = file("src/main/cpp/CMakeLists.txt")
            version = "3.22.1"
        }
    }
}
