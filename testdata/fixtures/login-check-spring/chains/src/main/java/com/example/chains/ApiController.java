package com.example.chains;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class ApiController {
    @GetMapping("/api/news")
    public String news() {
        return "news";
    }

    @PostMapping("/api/news")
    public String write() {
        return "written";
    }

    @GetMapping("/api/admin/users")
    public String users() {
        return "users";
    }

    @GetMapping("/api/items/{name}")
    public String item(@PathVariable String name) {
        return name;
    }

    @GetMapping("/api/closed")
    public String closed() {
        return "closed";
    }

    @GetMapping("/api/demo/one")
    public String demo() {
        return "demo";
    }

    @GetMapping("/token/listed")
    public String listed() {
        return "listed";
    }

    @GetMapping("/token/other")
    public String other() {
        return "other";
    }

    @GetMapping("/ignored/page")
    public String ignored() {
        return "ignored";
    }

    @GetMapping("/web/open/{page}")
    public String open(@PathVariable String page) {
        return page;
    }

    @GetMapping("/web/early")
    public String early() {
        return "early";
    }

    @GetMapping("/web/late")
    public String late() {
        return "late";
    }

    @GetMapping("/web/number/{id}")
    public String number(@PathVariable long id) {
        return "number";
    }
}
