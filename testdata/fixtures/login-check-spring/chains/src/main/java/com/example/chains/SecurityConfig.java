package com.example.chains;

import java.util.List;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.Profile;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.method.configuration.EnableMethodSecurity;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.EnableWebSecurity;
import org.springframework.security.config.annotation.web.configuration.WebSecurityCustomizer;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.HttpStatusEntryPoint;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;

@Configuration
@EnableWebSecurity
@EnableMethodSecurity(securedEnabled = true)
public class SecurityConfig {
    private static final String[] OPEN = {"/web/open", "/web/open/**"};

    @Value("${app.open:/web/late}")
    private List<String> late;

    @Bean
    public WebSecurityCustomizer ignored() {
        return web -> web.ignoring().requestMatchers("/ignored/**");
    }

    @Bean
    @Order(1)
    public SecurityFilterChain api(HttpSecurity http) throws Exception {
        http.securityMatcher("/api/**")
                .csrf(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(rules -> rules
                        .requestMatchers(HttpMethod.GET, "/api/news").permitAll()
                        .requestMatchers("/api/admin/**").hasRole("ADMIN")
                        .requestMatchers("/api/items/first").permitAll()
                        .requestMatchers("/api/closed").denyAll()
                        .requestMatchers("/api/annotated/**").permitAll()
                        .anyRequest().authenticated())
                .httpBasic(Customizer.withDefaults());
        return http.build();
    }

    @Bean
    @Order(2)
    public SecurityFilterChain token(HttpSecurity http) throws Exception {
        http.securityMatcher("/token/**");
        http.csrf(csrf -> csrf.disable());
        http.addFilterBefore(new TokenFilter(), UsernamePasswordAuthenticationFilter.class);
        http.exceptionHandling(e -> e.authenticationEntryPoint(new HttpStatusEntryPoint(HttpStatus.UNAUTHORIZED)));
        http.authorizeHttpRequests(rules -> rules.requestMatchers("/token/listed").hasAnyAuthority("READ", "WRITE"));
        return http.build();
    }

    @Bean
    public SecurityFilterChain web(HttpSecurity http) throws Exception {
        return http
                .csrf(csrf -> csrf.ignoringRequestMatchers("/web/**"))
                .authorizeHttpRequests(rules -> {
                    rules.requestMatchers(OPEN).permitAll();
                    rules.requestMatchers("/web/number/latest").permitAll();
                    rules.requestMatchers("/web/early").authenticated();
                    late.forEach(path -> rules.requestMatchers(path).permitAll());
                    rules.anyRequest().authenticated();
                })
                .formLogin(Customizer.withDefaults())
                .build();
    }

    @Bean
    @Profile("demo")
    @Order(0)
    public SecurityFilterChain demo(HttpSecurity http) throws Exception {
        return http.securityMatcher("/api/demo/**").authorizeHttpRequests(rules -> rules.anyRequest().permitAll()).build();
    }
}
