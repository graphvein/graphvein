package com.example.clients;

import org.springframework.web.bind.annotation.RestController;

// Serves the routes of the client interface.
@RestController
class ServedClient implements OrdersClient {
    @Override
    public String remote() {
        return "";
    }
}
