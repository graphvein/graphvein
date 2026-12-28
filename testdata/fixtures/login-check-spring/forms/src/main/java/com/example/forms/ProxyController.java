package com.example.forms;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class ProxyController {
    @GetMapping("/unknown/method/private")
    @PreAuthorize("hasRole('ADMIN')")
    private String closed() {
        return "private";
    }

    @GetMapping("/unknown/method/final")
    @PreAuthorize("hasRole('ADMIN')")
    public final String last() {
        return "final";
    }

    @GetMapping("/unknown/method/static")
    @PreAuthorize("hasRole('ADMIN')")
    public static String shared() {
        return "static";
    }

    @GetMapping("/seen/method/package")
    @PreAuthorize("hasRole('ADMIN')")
    String plain() {
        return "package";
    }
}
