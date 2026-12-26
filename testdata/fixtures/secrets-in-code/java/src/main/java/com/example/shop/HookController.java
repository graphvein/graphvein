package com.example.shop;

import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.context.annotation.PropertySource;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.client.RestTemplate;

@SpringBootApplication
@PropertySource("https://svc:{{P:spring-property-source}}@h.example.net/a.properties?token={{P:spring-property-source-query}}")
@RestController
public class HookController {
    static final String TOKEN = "{{P:java-const-token}}";
    static final String PATH = "/hooks/{{K:java-const-path}}";

    @PostMapping("/hooks/{{K:spring-path}}")
    public String hook(@RequestParam(defaultValue = "{{P:spring-param-default}}") String token) {
        new RestTemplate().getForObject("https://svc:{{P:java-user}}@api.example.net/api/items?token={{P:java-query}}", String.class);
        return "https://svc:{{P:java-return}}@h.example.net";
    }

    @GetMapping(PATH)
    public String constant() { return ""; }

    @GetMapping("${missing.path:/x?token={{P:spring-placeholder}}}")
    public String placeholder() { return ""; }

    @GetMapping("${hooks.path}")
    public String property() { return ""; }

    @GetMapping("${api.token:{{P:spring-secret-placeholder}}}")
    public String secret() { return ""; }

    @GetMapping(value = "/y", params = "accesstoken={{P:spring-params-word}}", headers = "Authorization={{P:spring-headers-word}}")
    public String words() { return ""; }

    @GetMapping(value = "/x", params = "token={{P:spring-params}}", headers = "X-Api-Key={{P:spring-headers}}")
    public String conditions() { return ""; }
}
