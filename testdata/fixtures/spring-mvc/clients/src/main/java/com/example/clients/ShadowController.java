package com.example.clients;

import org.springframework.web.bind.annotation.*;

// SM-A1: the package's own type comes before the on-demand import.
@RestController
class ShadowController {
    @GetMapping("/shadowed")
    String shadowed() {
        return "";
    }
}
