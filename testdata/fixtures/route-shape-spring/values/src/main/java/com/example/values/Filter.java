package com.example.values;

import jakarta.validation.constraints.NotBlank;

public class Filter {
    private String q;

    @NotBlank
    public String getQ() {
        return q;
    }

    public void setQ(String q) {
        this.q = q;
    }
}
