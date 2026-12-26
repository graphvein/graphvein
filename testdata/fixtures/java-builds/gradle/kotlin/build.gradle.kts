dependencies {
    implementation("org.springframework:spring-webmvc:6.1.2")
    implementation(group = "commons-codec", name = "commons-codec", version = "1.16.0")
    implementation(libs.jackson.databind)
    implementation(project(":lib:inner"))
    implementation("com.google.code.gson:gson:2.+")
    testImplementation(platform("org.junit:junit-bom:5.10.1"))
}
