package com.example.shop;

public class Failure extends RuntimeException {
    private String code;

    public String getCode() {
        return code;
    }
}
