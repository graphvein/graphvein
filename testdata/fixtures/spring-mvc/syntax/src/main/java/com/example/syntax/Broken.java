package com.example.syntax;

import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.bind.annotation.GetMapping;

// A file with a syntax error: nothing in it is read.
@RestController
class Broken {
    @GetMapping("/broken")
    String broken( {
    }
}

@interface PostMapping {
}
