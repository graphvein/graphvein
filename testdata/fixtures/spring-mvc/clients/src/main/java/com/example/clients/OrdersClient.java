package com.example.clients;

import org.springframework.cloud.openfeign.FeignClient;
import org.springframework.web.bind.annotation.PostMapping;

// A client interface: these are requests it sends, not routes.
@FeignClient(name = "orders")
public interface OrdersClient {
    @PostMapping("/orders/remote")
    String remote();
}
