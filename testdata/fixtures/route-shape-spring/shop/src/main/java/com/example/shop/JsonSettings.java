package com.example.shop;

import com.fasterxml.jackson.databind.module.SimpleModule;
import com.fasterxml.jackson.databind.ser.std.ToStringSerializer;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class JsonSettings {
    @Bean
    public SimpleModule currencies() {
        SimpleModule module = new SimpleModule();
        module.addSerializer(java.util.Currency.class, ToStringSerializer.instance);
        return module;
    }
}
