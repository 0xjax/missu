import org.gradle.api.artifacts.repositories.MavenArtifactRepository

pluginManagement {
    repositories {
        // NOTE: 阿里云镜像放前面——dl.google.com / repo1 在国内容易超时或中断（曾把模拟器镜像传到 Premature EOF）。
        maven { url = uri("https://maven.aliyun.com/repository/gradle-plugin") }
        maven { url = uri("https://maven.aliyun.com/repository/google") }
        maven { url = uri("https://maven.aliyun.com/repository/central") }
        google()
        mavenCentral()
        gradlePluginPortal()
        // NOTE: 阿里云镜像对仅含 POM 的 KSP 插件 marker 坐标的 .jar 探测返回 502 而非 404，
        // 会触发 Gradle 在本次构建内熔断整个阿里云 central 仓库，连带阻断其他 release AAR 下载。
        all {
            if (this is org.gradle.api.artifacts.repositories.MavenArtifactRepository &&
                url.host == "maven.aliyun.com"
            ) {
                content { excludeModule("com.google.devtools.ksp", "com.google.devtools.ksp.gradle.plugin") }
            }
        }
    }
}

dependencyResolutionManagement {
    // NOTE: 不设 FAIL_ON_PROJECT_REPOS——本机 GRADLE_USER_HOME 里的 init.d/mirrors.gradle 会在
    // project 级注入阿里云镜像，那是国内加速用的，禁止它会直接让构建失败。
    repositories {
        maven { url = uri("https://maven.aliyun.com/repository/google") }
        maven { url = uri("https://maven.aliyun.com/repository/central") }
        maven { url = uri("https://maven.aliyun.com/repository/public") }
        google()
        mavenCentral()
        all {
            if (this is MavenArtifactRepository && url.host == "maven.aliyun.com") {
                content { excludeModule("com.google.devtools.ksp", "com.google.devtools.ksp.gradle.plugin") }
            }
        }
    }
}

gradle.allprojects {
    buildscript.repositories.all {
        if (this is MavenArtifactRepository && url.host == "maven.aliyun.com") {
            content { excludeModule("com.google.devtools.ksp", "com.google.devtools.ksp.gradle.plugin") }
        }
    }
    repositories.all {
        if (this is MavenArtifactRepository && url.host == "maven.aliyun.com") {
            content { excludeModule("com.google.devtools.ksp", "com.google.devtools.ksp.gradle.plugin") }
        }
    }
}

rootProject.name = "missu-native"
include(":app")
include(":core")
include(":baselineprofile")
