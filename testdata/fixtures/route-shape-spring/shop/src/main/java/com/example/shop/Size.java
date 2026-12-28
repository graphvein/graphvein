package com.example.shop;

import com.fasterxml.jackson.annotation.JsonProperty;

public enum Size {
    @JsonProperty("small")
    SMALL,
    @JsonProperty("large")
    LARGE
}
