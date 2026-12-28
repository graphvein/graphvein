package com.example.elsewhere;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;

/** No component scan and no import takes this class. */
@Configuration
public class Strict {
    @Bean
    @Order(-1)
    SecurityFilterChain strict(HttpSecurity http) throws Exception {
        return http.securityMatcher("/unknown/strict/**").authorizeHttpRequests(a -> a.anyRequest().authenticated()).build();
    }
}
