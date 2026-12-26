package com.example.syntax;

import org.springframework.web.bind.annotation.*;

// PostMapping may be the type of Broken.java; GetMapping is Spring's.
@RestController
class BesideController {
    @GetMapping("/beside-broken")
    String read() {
        return "";
    }

    @PostMapping("/hidden")
    String hidden() {
        return "";
    }
}
