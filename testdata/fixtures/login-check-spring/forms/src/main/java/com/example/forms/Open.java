package com.example.forms;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.GetMapping;

public interface Open {
    @GetMapping("/unknown/interface/open")
    @PreAuthorize("permitAll()")
    String open();
}
