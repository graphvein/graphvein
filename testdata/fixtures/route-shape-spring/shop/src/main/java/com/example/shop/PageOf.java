package com.example.shop;

import java.util.List;

public record PageOf<T>(List<T> items, long total) {}
