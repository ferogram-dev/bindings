plugins {
    kotlin("jvm") version "1.9.24"
    `maven-publish`
}

group = "dev.ferogram"
version = "0.6.8"

repositories {
    mavenCentral()
}

dependencies {
    api("net.java.dev.jna:jna:5.14.0")
}

kotlin {
    jvmToolchain(11)
}

java {
    withSourcesJar()
}

publishing {
    publications {
        create<MavenPublication>("maven") {
            artifactId = "ferogram"
            from(components["java"])
        }
    }
}

val offlineTests by tasks.registering(JavaExec::class) {
    classpath = sourceSets["test"].runtimeClasspath
    mainClass.set("ferogram.TestsKt")
}

// The tests are plain programs run by offlineTests, so Gradle's JUnit-style test task has
// nothing to discover. Gradle 9 fails a build whose test task finds no tests, so switch it off.
tasks.named("test") {
    enabled = false
}

tasks.named("check") {
    dependsOn(offlineTests)
}
