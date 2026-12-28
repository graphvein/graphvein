package com.example.twins;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;

@Configuration
public class MidConfig {
    @Bean
    SecurityFilterChain middle(HttpSecurity http) throws Exception {
        return http.securityMatcher("/admin/**").authorizeHttpRequests(a -> a.anyRequest().denyAll()).build();
    }
}
