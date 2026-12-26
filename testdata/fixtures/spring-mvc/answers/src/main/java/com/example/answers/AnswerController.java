package com.example.answers;

import java.util.concurrent.Callable;
import java.util.concurrent.CompletableFuture;

import jakarta.servlet.http.HttpServletResponse;

import org.springframework.http.HttpStatus;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.servlet.ModelAndView;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;
import org.springframework.web.servlet.mvc.method.annotation.StreamingResponseBody;

// What a method of a plain controller answers with, by its return type.
@Controller
@RequestMapping("/answers")
public class AnswerController {
    @GetMapping("/void-response")
    public void voidResponse(HttpServletResponse response) {
    }

    @GetMapping("/void-status")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    public void voidStatus() {
    }

    @GetMapping("/sse")
    public SseEmitter sse() {
        return null;
    }

    @GetMapping("/stream")
    public StreamingResponseBody stream() {
        return null;
    }

    @GetMapping("/callable")
    public Callable<ResponseEntity<String>> callable() {
        return null;
    }

    @GetMapping("/future")
    public CompletableFuture<ResponseEntity<String>> future() {
        return null;
    }

    @GetMapping("/problem")
    public ProblemDetail problem() {
        return null;
    }

    @GetMapping("/view-name")
    public String viewName() {
        return "";
    }

    @GetMapping("/void")
    public void nothing() {
    }

    @GetMapping("/model-and-view")
    public ModelAndView modelAndView() {
        return null;
    }

    @GetMapping("/callable-name")
    public Callable<String> callableName() {
        return null;
    }

    @GetMapping("/object")
    public Object object() {
        return null;
    }
}
