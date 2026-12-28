package com.example.values;

import com.fasterxml.jackson.annotation.JsonCreator;

public record Tag(String value) {
    @JsonCreator(mode = JsonCreator.Mode.DELEGATING)
    public Tag {
    }
}
