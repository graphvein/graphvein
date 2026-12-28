package com.example.older;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/old")
public class OldController {
    @GetMapping("/open/{name}")
    public String open(@PathVariable String name) {
        return name;
    }

    @PostMapping("/open/{name}")
    public String write(@PathVariable String name) {
        return name;
    }

    @GetMapping("/exact")
    public String exact() {
        return "exact";
    }

    @GetMapping("/below/{name}")
    public String below(@PathVariable String name) {
        return name;
    }

    @GetMapping("/ip")
    public String ip() {
        return "ip";
    }

    @GetMapping("/expression/")
    public String expression() {
        return "expression";
    }

    @GetMapping("/unlisted")
    public String unlisted() {
        return "unlisted";
    }

    @GetMapping("/ignored")
    public String ignored() {
        return "ignored";
    }
}
