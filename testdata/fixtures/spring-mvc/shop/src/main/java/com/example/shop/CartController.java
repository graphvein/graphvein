package com.example.shop;

import static com.example.shop.Paths.Items.LIST;

import org.springframework.web.bind.annotation.*;

// SM-A1: the annotations come from an on-demand import; SM-K1: constants.
@RestController
@RequestMapping(Paths.CARTS)
class CartController {
    private static final String ONE = "/{cart}";

    @GetMapping(ONE)
    String cart(@PathVariable String cart) {
        return cart;
    }

    @GetMapping(ONE + LIST)
    String items(@PathVariable String cart) {
        return cart;
    }

    @GetMapping("" + ("/sum" + "mary"))
    String summary() {
        return "";
    }
}
