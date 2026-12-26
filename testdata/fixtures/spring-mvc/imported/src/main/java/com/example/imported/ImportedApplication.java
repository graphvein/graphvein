package com.example.imported;

import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@SpringBootApplication
public class ImportedApplication {
}

@RestController
class ImportedController {
    @GetMapping("/imported")
    String imported() {
        return "";
    }
}
