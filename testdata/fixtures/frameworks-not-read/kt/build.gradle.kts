plugins {
    id("org.springframework.boot") version "3.3.0"
}

dependencies {
    implementation("org.springframework.boot:spring-boot-starter-webflux")
    implementation(platform("io.micronaut:micronaut-http-server-netty:4.0.0"))
    implementation(libs.javalin)
    testImplementation("org.hibernate.orm:hibernate-core:6.5.0.Final") // a comment
    /*
    implementation("com.sparkjava:spark-core:2.9.4")
    */
    classpath("io.grpc:grpc-stub:1.60.0")
    implementation("org.mybatis:mybatis:$mybatisVersion")
}
