package com.example.broken;

import com.example.shop.Paths;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;

// Forms javac refuses, and names that are not in the repository.
@RestController
class NotConstant {
    @GetMapping(Paths.COMPUTED)
    String computed() {
        return "";
    }

    @GetMapping(com.example.missing.Paths.GONE)
    String gone() {
        return "";
    }

    @RequestMapping(value = "/method", method = Methods.READ)
    String method() {
        return "";
    }

    @RequestMapping(value = "/a", path = "/b", method = RequestMethod.GET)
    String both() {
        return "";
    }
}
