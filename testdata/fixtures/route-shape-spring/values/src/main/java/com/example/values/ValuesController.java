package com.example.values;

import jakarta.validation.Valid;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class ValuesController {
    // Spring chooses the converter by the value that is returned.
    @GetMapping("/wild")
    public ResponseEntity<?> wild() {
        return ResponseEntity.badRequest().body("message");
    }

    @GetMapping("/object")
    public Object object() {
        return "text";
    }

    @GetMapping("/raw")
    public ResponseEntity raw() {
        return ResponseEntity.ok("text");
    }

    @GetMapping(value = "/produces", produces = MediaType.APPLICATION_JSON_VALUE)
    public Object produces() {
        return new Employee();
    }

    @GetMapping("/employee")
    public Employee employee() {
        return new Employee();
    }

    @PostMapping("/color")
    public String color(@RequestBody Color color) {
        return color.name();
    }

    @GetMapping("/color")
    public Color favourite() {
        return Color.RED;
    }

    @PostMapping("/tag")
    public String tag(@RequestBody Tag tag) {
        return tag.value();
    }

    @GetMapping("/filter")
    public String filter(@Valid Filter filter) {
        return filter.getQ();
    }

    @GetMapping("/pin")
    public Pin pin() {
        return new Pin();
    }

    @GetMapping("/later")
    @ResponseStatus(value = HttpStatus.ACCEPTED, reason = "later")
    public String later() {
        return "dropped";
    }

    @PostMapping("/person")
    public String person(@Valid @RequestBody Signup signup) {
        return signup.fullName();
    }
}
