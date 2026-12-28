package com.example.forms;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@PreAuthorize("hasRole('ADMIN')")
public class Closed implements Open {
    @Override
    @GetMapping("/unknown/interface/open")
    public String open() {
        return "open";
    }

    @GetMapping("/seen/interface/other")
    public String other() {
        return "other";
    }
}
