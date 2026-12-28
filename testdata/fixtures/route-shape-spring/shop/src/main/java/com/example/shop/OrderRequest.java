package com.example.shop;

import com.fasterxml.jackson.annotation.JsonIgnore;
import com.fasterxml.jackson.annotation.JsonProperty;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.List;
import java.util.Map;
import java.util.Optional;

public record OrderRequest(
        @NotBlank String customer,
        @JsonProperty("due_date") LocalDate dueDate,
        @Min(1) int quantity,
        BigDecimal total,
        Status status,
        Size size,
        Channel channel,
        List<Line> lines,
        Map<String, String> labels,
        Optional<String> note,
        Object extra,
        @JsonIgnore String internal) {

    public record Line(String sku, Integer count, Line replacement) {}
}
