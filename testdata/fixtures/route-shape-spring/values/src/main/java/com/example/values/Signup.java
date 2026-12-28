package com.example.values;

import com.fasterxml.jackson.annotation.JsonProperty;
import jakarta.validation.constraints.NotBlank;

public record Signup(@JsonProperty("full_name") @NotBlank String fullName) {}
