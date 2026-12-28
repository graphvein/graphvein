package com.example.nochain;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class PlainController {
    private final Notes notes;

    public PlainController(Notes notes) {
        this.notes = notes;
    }

    @GetMapping("/notes")
    public String all() {
        return notes.all();
    }
}
