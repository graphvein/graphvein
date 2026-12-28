package com.example.shop;

import com.fasterxml.jackson.annotation.JsonFormat;
import com.fasterxml.jackson.annotation.JsonIgnore;
import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import com.fasterxml.jackson.annotation.JsonProperty;
import com.fasterxml.jackson.databind.annotation.JsonSerialize;
import com.fasterxml.jackson.databind.ser.std.ToStringSerializer;
import java.util.Date;

@JsonIgnoreProperties({"secret"})
public class Customer extends Audited<Long> {
    private String name;
    private String email;
    private String password;
    private String secret;
    private String cache;
    private boolean active;
    public int points;

    @JsonProperty(access = JsonProperty.Access.READ_ONLY)
    private String tier;

    @JsonFormat(pattern = "yyyy-MM-dd")
    private Date birthday;

    @JsonSerialize(using = ToStringSerializer.class)
    private Long number;

    public String getName() {
        return name;
    }

    public void setName(String name) {
        this.name = name;
    }

    @JsonProperty("mail")
    public String getEmail() {
        return email;
    }

    @JsonIgnore
    public String getPassword() {
        return password;
    }

    @JsonProperty
    public void setPassword(String password) {
        this.password = password;
    }

    public String getSecret() {
        return secret;
    }

    public boolean isActive() {
        return active;
    }

    public String getTier() {
        return tier;
    }

    public Date getBirthday() {
        return birthday;
    }

    public Long getNumber() {
        return number;
    }

    void warm() {
        cache = name;
    }
}
