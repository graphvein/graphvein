package com.example.forms;

import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;

public class Rules extends AbstractHttpConfigurer<Rules, HttpSecurity> {
    @Override
    public void init(HttpSecurity http) throws Exception {
        http.authorizeHttpRequests(a -> a.anyRequest().authenticated());
    }
}
