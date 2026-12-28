package com.example.shop;

import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.annotation.JsonValue;

public enum Channel {
    WEB("w"),
    PHONE("p");

    private final String code;

    Channel(String code) {
        this.code = code;
    }

    @JsonValue
    public String getCode() {
        return code;
    }
}
