package com.example.twins;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class TwinsController {
    @GetMapping("/unknown/api/x")
    public String page1() {
        return "/unknown/api/x";
    }

    @GetMapping("/none/x")
    public String page2() {
        return "/none/x";
    }
}
