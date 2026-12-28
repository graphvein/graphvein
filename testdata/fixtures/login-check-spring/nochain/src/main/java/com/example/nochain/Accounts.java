package com.example.nochain;

import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.web.context.request.RequestContextHolder;
import org.springframework.web.server.ResponseStatusException;

@Service
public class Accounts {
    public String mine() {
        if (RequestContextHolder.currentRequestAttributes().getAttribute("user", 1) == null) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED);
        }
        return "mine";
    }
}
