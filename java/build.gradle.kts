plugins {
    java
}

repositories {
    mavenCentral()
}

dependencies {
    implementation("dev.ferogram:ferogram:0.6.8")
}

java {
    toolchain.languageVersion.set(JavaLanguageVersion.of(11))
}

val offlineTests by tasks.registering(JavaExec::class) {
    classpath = sourceSets["test"].runtimeClasspath
    mainClass.set("SmokeTest")
}

// The tests are plain programs run by offlineTests, so Gradle's JUnit-style test task has
// nothing to discover. Gradle 9 fails a build whose test task finds no tests, so switch it off.
tasks.named("test") {
    enabled = false
}

tasks.named("check") {
    dependsOn(offlineTests)
}
