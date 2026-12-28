package com.example.library;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class LibraryController {
    @GetMapping("/unknown/hello")
    public String page1() {
        return "/unknown/hello";
    }
}
