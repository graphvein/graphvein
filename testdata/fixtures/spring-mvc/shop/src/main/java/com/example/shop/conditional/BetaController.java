package com.example.shop.conditional;

import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Profile;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@ConditionalOnProperty("shop.beta")
class BetaController {
    @GetMapping("/beta")
    String beta() {
        return "";
    }
}

@RestController
@Profile("!prod")
class DebugController {
    @GetMapping("/debug")
    String debug() {
        return "";
    }
}
