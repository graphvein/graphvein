package com.example.scripted;

import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@SpringBootApplication
public class ScriptedApplication {
}

@RestController
class ScriptedController {
    @GetMapping("/scripted")
    String scripted() {
        return "";
    }
}
