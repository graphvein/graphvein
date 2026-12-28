package com.example.forms;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class FormsController {
    @GetMapping("/none/hello")
    public String page1() {
        return "/none/hello";
    }

    @GetMapping("/unknown/early/x")
    public String page2() {
        return "/unknown/early/x";
    }

    @GetMapping("/pages/none/signin")
    public String page3() {
        return "/pages/none/signin";
    }

    @GetMapping("/pages/none/login-error")
    public String page4() {
        return "/pages/none/login-error";
    }

    @GetMapping("/pages/none/bye")
    public String page5() {
        return "/pages/none/bye";
    }

    @GetMapping("/pages/seen/other")
    public String page6() {
        return "/pages/seen/other";
    }

    @GetMapping("/built/seen/plain")
    public String page7() {
        return "/built/seen/plain";
    }

    @GetMapping("/built/unknown/based")
    public String page8() {
        return "/built/unknown/based";
    }

    @GetMapping("/none/first/x")
    public String page9() {
        return "/none/first/x";
    }

    @GetMapping("/seen/second/x")
    public String page10() {
        return "/seen/second/x";
    }

    @GetMapping("/unknown/either/x")
    public String page11() {
        return "/unknown/either/x";
    }

    @GetMapping("/seen/configurer/x")
    public String page12() {
        return "/seen/configurer/x";
    }

    @GetMapping("/unknown/strict/x")
    public String page13() {
        return "/unknown/strict/x";
    }
}
