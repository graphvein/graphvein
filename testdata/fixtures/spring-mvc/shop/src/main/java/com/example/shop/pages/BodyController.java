package com.example.shop.pages;

@org.springframework.stereotype.Controller
@org.springframework.web.bind.annotation.ResponseBody
@org.springframework.web.bind.annotation.RequestMapping(path = "/body/", method = org.springframework.web.bind.annotation.RequestMethod.POST)
public class BodyController {
    // SM-M2: the two levels' methods are joined.
    @org.springframework.web.bind.annotation.GetMapping("/both")
    public String both() {
        return "";
    }

    @org.springframework.web.bind.annotation.RequestMapping("inherit")
    public String inherit() {
        return "";
    }
}
