package com.example.shop.pages;

import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.ResponseBody;

// SM-C2 and SM-R5: a controller of pages with some API methods.
@Controller
public class PageController {
    @GetMapping("/home")
    public String home() {
        return "home";
    }

    @GetMapping("/home/data")
    @ResponseBody
    public String data() {
        return "";
    }

    @PostMapping("/home/save")
    public ResponseEntity<String> save() {
        return ResponseEntity.ok("");
    }
}
