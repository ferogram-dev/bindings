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

tasks.named("check") {
    dependsOn(offlineTests)
}
