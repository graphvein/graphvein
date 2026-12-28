package com.example.twins;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.Bean;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;

/** Its chain has the order of the two others; Spring makes scanned beans first. */
@SpringBootApplication
public class TwinsApplication {
    public static void main(String[] args) {
        SpringApplication.run(TwinsApplication.class, args);
    }

    @Bean
    SecurityFilterChain everything(HttpSecurity http) throws Exception {
        return http.authorizeHttpRequests(a -> a.anyRequest().permitAll()).build();
    }
}
