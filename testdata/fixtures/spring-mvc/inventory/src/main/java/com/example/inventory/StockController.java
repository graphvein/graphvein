package com.example.inventory;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

// SM-X2 and SM-L2: no application class and no version.
@RestController
public class StockController {
    @GetMapping("/stock")
    public String stock() {
        return "";
    }
}
