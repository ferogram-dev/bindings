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

tasks.named("check") {
    dependsOn(offlineTests)
}
