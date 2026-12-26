package com.example.answers;

import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseBody;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.servlet.ModelAndView;
import org.springframework.web.servlet.view.RedirectView;

@ResponseBody
abstract class BodyBase {
}

// @ResponseBody comes from the superclass.
@Controller
@RequestMapping(path = "/inherited", params = "a=1", headers = "X-Outer")
class InheritedController extends BodyBase {
    @GetMapping(path = "/name", params = "b=2")
    String name() {
        return "";
    }
}

@RestController
@RequestMapping("/rest")
class RestViewController {
    @GetMapping("/redirect")
    RedirectView redirect() {
        return null;
    }

    @GetMapping("/view")
    ModelAndView view() {
        return null;
    }

    // An expression, a wildcard and variables in one place.
    @GetMapping({"/r/{id:[0-9]+}", "/pair/*/x", "/pair/{a}/{b}"})
    String values() {
        return "";
    }
}

@RestController
class RootController {
    static final int VERSION = 2;
    static final char LETTER = 'x';
    static final boolean BETA = false;

    // Two spellings of one path.
    @GetMapping({"", "/"})
    String root() {
        return "";
    }

    @GetMapping({"/v" + VERSION + "/typed", "/" + LETTER, BETA ? "/beta" : "/stable"})
    String typed() {
        return "";
    }
}
