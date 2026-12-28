package com.example.lists;

import java.util.List;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpMethod;
import org.springframework.security.authorization.AuthenticatedAuthorizationManager;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;

@Configuration
public class ListsConfig {
    @Autowired
    private Ignored ignored;

    @Autowired(required = false)
    private Decider decider;

    @Value("${app.open}")
    private List<String> open;

    @Value("${app.closed:/assumed/seen/default}")
    private List<String> closed;

    @Value("${app.late}")
    private List<String> late;

    @Bean
    SecurityFilterChain listed(HttpSecurity http) throws Exception {
        http.authorizeHttpRequests(rules -> {
            for (String url : ignored.getUrls()) {
                rules.requestMatchers(url).permitAll();
            }
            open.forEach(url -> rules.requestMatchers(url).permitAll());
            closed.forEach(url -> rules.requestMatchers(url).authenticated());
            rules.requestMatchers(HttpMethod.OPTIONS).permitAll();
        }).authorizeHttpRequests(rules -> rules.anyRequest()
                .access(decider == null ? AuthenticatedAuthorizationManager.authenticated() : decider));
        return http.build();
    }

    // Two files of the application set this list.
    @Bean
    @Order(1)
    SecurityFilterChain unlisted(HttpSecurity http) throws Exception {
        return http.securityMatcher("/unknown/late/**")
                .authorizeHttpRequests(rules -> {
                    late.forEach(url -> rules.requestMatchers(url).permitAll());
                    rules.anyRequest().authenticated();
                })
                .build();
    }
}
