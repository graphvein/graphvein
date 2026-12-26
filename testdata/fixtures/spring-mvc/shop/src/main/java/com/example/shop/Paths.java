package com.example.shop;

public final class Paths {
    public static final String API = "/api";
    public static final String CARTS = API + "/carts";
    public static final String COMPUTED = String.valueOf("/computed");
    static String notFinal = "/not-final";

    private Paths() {
    }

    public interface Items {
        String LIST = "/items";
    }
}
