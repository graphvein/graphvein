package com.example.values;

/** Its getters keep the annotations of those they override. */
public class Employee extends Person {
    @Override
    public String getName() {
        return "e";
    }

    @Override
    public String getSecret() {
        return "t";
    }

    public String getNote() {
        return "o";
    }
}
