package com.example.shop;

import org.springframework.web.bind.annotation.RequestParam;

public interface OrderApi {
    String inherited(@RequestParam("term") String text);
}
