package com.example.older;

import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.builders.WebSecurity;
import org.springframework.security.config.annotation.web.configuration.WebSecurityConfigurerAdapter;

@Configuration
public class OldConfig extends WebSecurityConfigurerAdapter {
    @Override
    public void configure(WebSecurity web) {
        web.ignoring().antMatchers("/old/ignored");
    }

    @Override
    protected void configure(HttpSecurity http) throws Exception {
        http.csrf().disable()
                .cors().and()
                .authorizeRequests()
                .antMatchers(HttpMethod.GET, "/old/open/**").permitAll()
                .antMatchers("/old/exact").authenticated()
                .antMatchers("/old/open/**", "/old/below/**").authenticated()
                .antMatchers("/old/ip").hasIpAddress("10.0.0.1")
                .antMatchers("/old/expression").access("hasRole('ADMIN')")
                .and()
                .httpBasic();
    }
}
