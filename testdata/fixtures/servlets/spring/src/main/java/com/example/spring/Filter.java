package com.example.spring;

import jakarta.servlet.http.HttpServletRequest;

/** Uses the Servlet API and is no servlet. */
public class Filter {
    String path(HttpServletRequest request) {
        return request.getRequestURI();
    }
}
