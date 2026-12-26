package com.example.shop.refused;

import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;

// SM-R1: the mapping is on the interface.
@RequestMapping("/contract")
interface Contract {
    @GetMapping("/declared")
    String declared();
}

// SM-R8: the class-level path comes from the interface.
@RestController
class ContractController implements Contract {
    @Override
    public String declared() {
        return "";
    }

    @GetMapping("/own")
    String own() {
        return "";
    }
}

// SM-R2: an abstract class is no controller.
abstract class BaseController {
    @GetMapping("/inherited")
    String inherited() {
        return "";
    }
}

@RestController
@RequestMapping("/derived")
class DerivedController extends BaseController {
}

// SM-R3: the parent's mapping is served again below the child's prefix.
@RestController
@RequestMapping("/parent")
class ParentController {
    @GetMapping("/again")
    String again() {
        return "";
    }
}

@RestController
@RequestMapping("/child")
class ChildController extends ParentController {
}

// SM-R4: composed annotations.
@Target(ElementType.METHOD)
@Retention(RetentionPolicy.RUNTIME)
@RequestMapping(method = RequestMethod.GET)
@interface ReadOnly {
    String[] value() default {};
}

@Target(ElementType.TYPE)
@Retention(RetentionPolicy.RUNTIME)
@RestController
@interface Api {
}

@RestController
class ComposedController {
    @ReadOnly("/composed")
    String composed() {
        return "";
    }
}

@Api
class ApiController {
    @GetMapping("/api-class")
    String apiClass() {
        return "";
    }
}

// SM-R2: no stereotype at all.
class PlainClass {
    @GetMapping("/plain")
    String plain() {
        return "";
    }
}

class Outer {
    @RestController
    static class NestedController {
        @GetMapping("/nested")
        String nested() {
            return "";
        }
    }

    @RestController
    class InnerController {
        @GetMapping("/inner")
        String inner() {
            return "";
        }
    }
}
