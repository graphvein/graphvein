package com.example.shop;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

// Test scope.
@RestController
class ProbeController {
    @GetMapping("/probe")
    String probe() {
        return "";
    }
}
