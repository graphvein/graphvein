package com.example.shop;

import lombok.AccessLevel;
import lombok.Data;
import lombok.Getter;

@Data
public class Product {
    private Long id;
    private String title;
    private boolean isNew;
    private String aCode;
    @Getter(AccessLevel.NONE)
    private String hidden;
}
