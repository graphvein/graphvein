package com.example.chains;

import org.springframework.security.access.annotation.Secured;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.Authentication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/annotated")
@PreAuthorize("isAuthenticated()")
public class AnnotatedController {
    @GetMapping("/class")
    public String ofClass() {
        return "class";
    }

    @GetMapping("/role")
    @PreAuthorize("hasRole('ADMIN') and hasAuthority('X') or hasAnyRole('A', 'B')")
    public String role() {
        return "role";
    }

    @GetMapping("/open")
    @PreAuthorize("permitAll()")
    public String open() {
        return "open";
    }

    @GetMapping("/mixed")
    @PreAuthorize("isAnonymous() or hasRole('ADMIN')")
    public String mixed() {
        return "mixed";
    }

    @GetMapping("/bean")
    @PreAuthorize("@ss.may('read')")
    public String bean() {
        return "bean";
    }

    @GetMapping("/nobean")
    @PreAuthorize("@missing.may('read')")
    public String nobean() {
        return "nobean";
    }

    @GetMapping("/owner/{name}")
    @PreAuthorize("#name == authentication.name")
    public String owner(@PathVariable String name) {
        return "owner";
    }

    @GetMapping("/secured")
    @Secured("ROLE_ADMIN")
    public String secured() {
        return "secured";
    }

    @GetMapping("/admin")
    @Admin
    public String admin() {
        return "admin";
    }

    @GetMapping("/self")
    @PreAuthorize("permitAll()")
    public String self(Authentication user) {
        return user == null ? "nobody" : user.getName();
    }
}
