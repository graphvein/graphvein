package com.example.custom;

import com.fasterxml.jackson.databind.PropertyNamingStrategies;
import org.springframework.boot.autoconfigure.jackson.Jackson2ObjectMapperBuilderCustomizer;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.convert.converter.Converter;
import org.springframework.web.bind.WebDataBinder;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.bind.annotation.InitBinder;

@Configuration
@ControllerAdvice
public class WebSettings {
    @Bean
    public Jackson2ObjectMapperBuilderCustomizer names() {
        return builder -> builder.propertyNamingStrategy(PropertyNamingStrategies.SNAKE_CASE);
    }

    @Bean
    public Converter<String, Color> colors() {
        return new ColorConverter();
    }

    static class ColorConverter implements Converter<String, Color> {
        @Override
        public Color convert(String text) {
            return Color.valueOf(text.toUpperCase());
        }
    }

    @InitBinder
    public void fields(WebDataBinder binder) {
        binder.setDisallowedFields("id");
    }
}
