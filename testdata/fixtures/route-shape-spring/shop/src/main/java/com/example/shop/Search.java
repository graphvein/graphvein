package com.example.shop;

import jakarta.validation.constraints.Max;
import java.util.List;

public class Search {
    private String text;
    @Max(100)
    private int limit;
    private List<Status> states;
    private Search inner;

    public void setText(String text) {
        this.text = text;
    }

    public void setLimit(int limit) {
        this.limit = limit;
    }

    public void setStates(List<Status> states) {
        this.states = states;
    }

    public void setInner(Search inner) {
        this.inner = inner;
    }
}
