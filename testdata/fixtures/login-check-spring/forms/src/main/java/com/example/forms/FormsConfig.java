package com.example.forms;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.actuate.autoconfigure.security.servlet.EndpointRequest;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.method.configuration.EnableMethodSecurity;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.servlet.util.matcher.PathPatternRequestMatcher;

@Configuration
@EnableMethodSecurity(jsr250Enabled = true)
public class FormsConfig {
    @Value("${app.secure:false}")
    private boolean secure;

    // The endpoints of Actuator are no routes of the controllers.
    @Bean
    @Order(1)
    SecurityFilterChain actuator(HttpSecurity http) throws Exception {
        return http.securityMatcher(EndpointRequest.toAnyEndpoint())
                .authorizeHttpRequests(a -> a.anyRequest().hasRole("ADMIN"))
                .httpBasic(Customizer.withDefaults())
                .build();
    }

    @Bean
    @Order(2)
    SecurityFilterChain early(HttpSecurity http) throws Exception {
        http.securityMatcher("/unknown/early/**");
        if (!secure) {
            http.csrf(c -> c.disable());
            return http.build();
        }
        http.authorizeHttpRequests(a -> a.anyRequest().authenticated()).httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(3)
    SecurityFilterChain pages(HttpSecurity http) throws Exception {
        return http.securityMatcher("/pages/**")
                .authorizeHttpRequests(a -> a.anyRequest().authenticated())
                .formLogin(f -> f.loginPage("/pages/none/signin").failureUrl("/pages/none/login-error").permitAll())
                .logout(l -> l.logoutSuccessUrl("/pages/none/bye").permitAll())
                .build();
    }

    @Bean
    @Order(4)
    SecurityFilterChain below(HttpSecurity http) throws Exception {
        return http.securityMatcher("/built/**")
                .authorizeHttpRequests(a -> a
                        .requestMatchers(PathPatternRequestMatcher.withDefaults().matcher("/built/seen/plain")).authenticated()
                        .requestMatchers(PathPatternRequestMatcher.withDefaults().basePath("/built").matcher("/unknown/based")).authenticated()
                        .anyRequest().permitAll())
                .httpBasic(Customizer.withDefaults())
                .build();
    }

    // The second matcher replaces the first.
    @Bean
    @Order(5)
    SecurityFilterChain twice(HttpSecurity http) throws Exception {
        return http.securityMatcher("/none/first/**").securityMatcher("/seen/second/**")
                .authorizeHttpRequests(a -> a.anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults())
                .build();
    }

    @Bean
    @Order(6)
    SecurityFilterChain either(HttpSecurity http) throws Exception {
        http.securityMatcher("/unknown/either/**");
        return secure ? http.authorizeHttpRequests(a -> a.anyRequest().authenticated()).build() : http.build();
    }

    @Bean
    @Order(7)
    SecurityFilterChain extended(HttpSecurity http) throws Exception {
        http.securityMatcher("/seen/configurer/**").with(new Rules(), Customizer.withDefaults());
        return http.httpBasic(Customizer.withDefaults()).build();
    }

    @Bean
    SecurityFilterChain open(HttpSecurity http) throws Exception {
        return http.authorizeHttpRequests(a -> a.anyRequest().permitAll()).build();
    }
}
