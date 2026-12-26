package com.example.billing;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

// SM-P4: every path is below the context path.
@RestController
@RequestMapping("/invoices")
public class InvoiceController {
    @GetMapping
    public String list() {
        return "";
    }

    @GetMapping("/")
    public String slash() {
        return "";
    }

    @GetMapping("/{number}")
    public String one(@PathVariable String number) {
        return number;
    }

    @GetMapping("/tree/{*rest}")
    public String tree(@PathVariable String rest) {
        return rest;
    }
}
