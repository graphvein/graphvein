package com.example.annotated;

import jakarta.servlet.annotation.WebServlet;
import jakarta.servlet.http.HttpServlet;

@WebServlet("/orders")
public class OrderServlet extends HttpServlet {
}
