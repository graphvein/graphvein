package com.example.shop.refused;

import com.example.shop.Paths;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
class ValuesController {
    @GetMapping({"/known", "${shop.path:/placeholder}"})
    String placeholder() {
        return "";
    }
}

@RestController
@RequestMapping("${shop.base:/configured}")
class ConfiguredController {
    @GetMapping("/below/{id}")
    String below() {
        return "";
    }

    @GetMapping
    String at() {
        return "";
    }
}

@RestController
@RequestMapping("/twice")
class TwiceController {
    @GetMapping("/twice/")
    String twice() {
        return "";
    }
}

// Several class-level paths: those that are read give full paths.
@RestController
@RequestMapping({"/first", "second/", "${shop.third:/third}"})
class SeveralController {
    @GetMapping({"/x", "y"})
    String several() {
        return "";
    }
}
