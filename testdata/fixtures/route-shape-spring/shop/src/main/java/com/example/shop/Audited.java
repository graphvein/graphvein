package com.example.shop;

import java.time.Instant;

public abstract class Audited<K> {
    private K id;
    private Instant createdAt;

    public K getId() {
        return id;
    }

    public void setId(K id) {
        this.id = id;
    }

    public Instant getCreatedAt() {
        return createdAt;
    }
}
