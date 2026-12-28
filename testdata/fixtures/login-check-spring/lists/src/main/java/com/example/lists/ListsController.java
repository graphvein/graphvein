package com.example.lists;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class ListsController {
    @GetMapping("/none/listed/x")
    public String page0() {
        return "/none/listed/x";
    }

    @GetMapping("/none/one")
    public String page1() {
        return "/none/one";
    }

    @GetMapping("/none/value")
    public String page2() {
        return "/none/value";
    }

    @GetMapping("/assumed/seen/other")
    public String page3() {
        return "/assumed/seen/other";
    }

    @GetMapping("/assumed/seen/default")
    public String page4() {
        return "/assumed/seen/default";
    }

    @GetMapping("/unknown/late/x")
    public String page5() {
        return "/unknown/late/x";
    }
}
