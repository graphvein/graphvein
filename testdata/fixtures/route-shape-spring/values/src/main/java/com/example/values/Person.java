package com.example.values;

import com.fasterxml.jackson.annotation.JsonIgnore;
import com.fasterxml.jackson.annotation.JsonProperty;

public class Person {
    @JsonProperty("full_name")
    public String getName() {
        return "p";
    }

    @JsonIgnore
    public String getSecret() {
        return "s";
    }
}
