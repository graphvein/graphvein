package com.example.guest;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class GuestController {
    @GetMapping("/assumed/signed-in")
    @PreAuthorize("isAuthenticated()")
    public String signedIn() {
        return "signed in";
    }
}
