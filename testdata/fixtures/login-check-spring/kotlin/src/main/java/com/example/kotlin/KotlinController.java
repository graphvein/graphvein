package com.example.kotlin;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class KotlinController {
    @GetMapping("/unknown/hello")
    public String page1() {
        return "/unknown/hello";
    }
}
