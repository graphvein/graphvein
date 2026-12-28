package com.example.custom;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class PaintController {
    @GetMapping("/paints")
    public Paint find(@RequestParam Color color, Paint filter) {
        return null;
    }

    @PostMapping("/paints")
    public void add(@RequestBody Paint paint) {}
}
