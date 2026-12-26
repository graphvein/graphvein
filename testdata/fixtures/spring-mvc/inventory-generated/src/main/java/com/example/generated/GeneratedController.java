package com.example.generated;

import com.example.generated.api.GeneratedApi;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

// SM-R3 and SM-V4: the interface is generated at build time.
@RestController
public class GeneratedController implements GeneratedApi {
    @Override
    public String generated() {
        return "";
    }

    @GetMapping("/beside")
    public String beside() {
        return "";
    }
}
