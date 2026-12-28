package com.example.forms;

import jakarta.annotation.security.PermitAll;
import jakarta.annotation.security.RolesAllowed;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RolesAllowed("ADMIN")
public class RolesController {
    @GetMapping("/unknown/roles/open")
    @PermitAll
    public String open() {
        return "open";
    }

    @GetMapping("/seen/roles/closed")
    public String closed() {
        return "closed";
    }
}
