package com.example.values;

import com.fasterxml.jackson.annotation.JsonCreator;

public enum Color {
    RED("r"),
    BLUE("b");

    private final String code;

    Color(String code) {
        this.code = code;
    }

    @JsonCreator
    static Color of(String code) {
        return code.equals("r") ? RED : BLUE;
    }
}
