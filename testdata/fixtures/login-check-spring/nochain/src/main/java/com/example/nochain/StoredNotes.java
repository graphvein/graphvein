package com.example.nochain;

import org.springframework.stereotype.Service;

@Service
public class StoredNotes implements Notes {
    @Override
    public String all() {
        return "all";
    }
}
