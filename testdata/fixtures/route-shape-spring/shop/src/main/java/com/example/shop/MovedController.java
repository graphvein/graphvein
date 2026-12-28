package com.example.shop;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("${shop.base}")
public class MovedController {
    @GetMapping("/{code}")
    public Product moved(@PathVariable String code) {
        return null;
    }
}
