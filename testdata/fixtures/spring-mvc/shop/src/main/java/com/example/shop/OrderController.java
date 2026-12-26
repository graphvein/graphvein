package com.example.shop;

import java.util.List;

import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/orders")
public class OrderController {
    // SM-P2: no method-level path is the class-level one.
    @GetMapping
    public List<String> list() {
        return List.of();
    }

    // SM-P3: a variable.
    @GetMapping("/{id}")
    public String one(@PathVariable String id) {
        return id;
    }

    // SM-P2: a missing slash is added.
    @PostMapping(value = "bulk", consumes = MediaType.APPLICATION_JSON_VALUE)
    public String bulk() {
        return "";
    }

    // SM-P1: two paths, two routes.
    @PutMapping(path = {"/{id}", "/{id}/replace"})
    public String replace(@PathVariable String id) {
        return id;
    }

    @PatchMapping("/{id}/state/")
    public String state(@PathVariable String id) {
        return id;
    }

    @DeleteMapping("/{id:[0-9]{1,9}}")
    public String remove(@PathVariable String id) {
        return id;
    }

    // SM-M2: no method answers every method.
    @RequestMapping("/any")
    public String any() {
        return "";
    }

    @RequestMapping(value = "/two", method = {RequestMethod.GET, RequestMethod.POST})
    public String two() {
        return "";
    }

    // SM-X3: conditions are attributes.
    @GetMapping(value = "/search", params = "q")
    public String search() {
        return "";
    }

    // Two methods on one method and path get two route nodes.
    @GetMapping(value = "/search", params = "tag")
    public String searchByTag() {
        return "";
    }

    @GetMapping("/files/**")
    public String files() {
        return "";
    }

    @GetMapping("/*/label")
    public String label() {
        return "";
    }

    // SM-R6: forms that are not read.
    @GetMapping("/report-{year}")
    public String report(@PathVariable String year) {
        return year;
    }

    @GetMapping("/page?")
    public String page() {
        return "";
    }

    // Not a mapping: no annotation.
    public String helper() {
        return "";
    }
}
