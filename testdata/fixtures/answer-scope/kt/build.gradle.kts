dependencies {
    implementation("io.javalin:javalin:6.1.0")
    // A version catalog reference: not read, so the manifest is read in
    // part (row FN-P, review finding F6).
    implementation(libs.spring.boot.starter.web)
}
