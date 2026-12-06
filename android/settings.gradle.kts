// The Kotlin shell (docs/02-architecture.md): one app module. Kept small on
// purpose, because it holds the updater, and a broken updater can't be fixed
// by the next release (CLAUDE.md, section 0).

pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    // Every dependency from these two, and nothing a module adds for itself.
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "house-tablet"
include(":app")
