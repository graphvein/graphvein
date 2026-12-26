import java.lang.annotation.Annotation;
import java.lang.reflect.Proxy;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.TreeSet;

import org.springframework.beans.factory.config.BeanDefinition;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.ClassPathScanningCandidateComponentProvider;
import org.springframework.core.type.filter.AnnotationTypeFilter;
import org.springframework.http.HttpMethod;
import org.springframework.mock.web.MockServletContext;
import org.springframework.stereotype.Controller;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.request.MockMvcRequestBuilders;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.context.support.AnnotationConfigWebApplicationContext;
import org.springframework.web.method.HandlerMethod;
import org.springframework.web.servlet.HandlerInterceptor;
import org.springframework.web.servlet.config.annotation.EnableWebMvc;
import org.springframework.web.servlet.config.annotation.InterceptorRegistry;
import org.springframework.web.servlet.config.annotation.PathMatchConfigurer;
import org.springframework.web.servlet.config.annotation.WebMvcConfigurer;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;
import org.springframework.web.util.pattern.PathPatternParser;

/**
 * Starts Spring MVC on the fixture's controllers and prints what it mapped
 * and which handler answers each probe. An interceptor records the handler
 * and stops the request, so no controller method runs.
 *
 * Arguments: the base package, "ant" or "pattern" (the path matcher), the
 * probe file ("METHOD path" lines) and the output file. Output lines:
 * M, methods (comma separated, ANY for none), pattern, class#method;
 * P, method, path, status, class#method or "-";
 * F, message (the context did not start).
 */
public class SpringMvcOracle {
    static boolean ant;
    static Object handled;

    @EnableWebMvc
    static class Config implements WebMvcConfigurer {
        @Override
        public void configurePathMatch(PathMatchConfigurer c) {
            if (!ant) {
                c.setPatternParser(new PathPatternParser());
            }
        }

        @Override
        public void addInterceptors(InterceptorRegistry registry) {
            registry.addInterceptor((HandlerInterceptor) Proxy.newProxyInstance(SpringMvcOracle.class.getClassLoader(),
                    new Class<?>[] {HandlerInterceptor.class}, (proxy, method, args) -> {
                        if (method.getName().equals("preHandle")) {
                            handled = args[2];
                            return false;
                        }
                        return method.getReturnType() == boolean.class ? Boolean.TRUE : null;
                    }));
        }
    }

    static String name(Object handler) {
        if (handler instanceof HandlerMethod) {
            HandlerMethod h = (HandlerMethod) handler;
            return h.getBeanType().getName() + "#" + h.getMethod().getName();
        }
        return handler == null ? "-" : handler.getClass().getName();
    }

    public static void main(String[] args) throws Exception {
        ant = args[1].equals("ant");
        List<String> out = new ArrayList<>();
        AnnotationConfigWebApplicationContext context = new AnnotationConfigWebApplicationContext();
        context.setServletContext(new MockServletContext());
        context.register(Config.class);
        ClassPathScanningCandidateComponentProvider scan = new ClassPathScanningCandidateComponentProvider(false);
        scan.addIncludeFilter(new AnnotationTypeFilter(Controller.class));
        scan.addIncludeFilter(new AnnotationTypeFilter(Configuration.class));
        for (BeanDefinition d : scan.findCandidateComponents(args[0])) {
            Class<?> found = Class.forName(d.getBeanClassName());
            // The application class would start Spring Boot's automatic
            // configuration, which the fixture does not depend on.
            boolean application = false;
            for (Annotation a : found.getAnnotations()) {
                application = application || a.annotationType().getSimpleName().equals("SpringBootApplication");
            }
            if (!application) {
                context.register(found);
            }
        }
        try {
            context.refresh();
        } catch (RuntimeException e) {
            Throwable cause = e;
            while (cause.getCause() != null) {
                cause = cause.getCause();
            }
            out.add("F\t" + String.valueOf(cause.getMessage()).replaceAll("\\s+", " "));
            Files.write(Path.of(args[3]), out, StandardCharsets.UTF_8);
            return;
        }
        RequestMappingHandlerMapping mapping = context.getBean("requestMappingHandlerMapping", RequestMappingHandlerMapping.class);
        for (Map.Entry<?, HandlerMethod> e : mapping.getHandlerMethods().entrySet()) {
            org.springframework.web.servlet.mvc.method.RequestMappingInfo info = (org.springframework.web.servlet.mvc.method.RequestMappingInfo) e.getKey();
            TreeSet<String> methods = new TreeSet<>();
            info.getMethodsCondition().getMethods().forEach(m -> methods.add(m.name()));
            for (String pattern : new TreeSet<>(info.getPatternValues())) {
                out.add("M\t" + (methods.isEmpty() ? "ANY" : String.join(",", methods)) + "\t" + pattern + "\t" + name(e.getValue()));
            }
        }
        MockMvc mvc = MockMvcBuilders.webAppContextSetup(context).build();
        for (String line : Files.readAllLines(Path.of(args[2]), StandardCharsets.UTF_8)) {
            if (line.isEmpty()) {
                continue;
            }
            String[] probe = line.split(" ", 2);
            handled = null;
            String status;
            try {
                status = String.valueOf(mvc.perform(MockMvcRequestBuilders.request(HttpMethod.valueOf(probe[0]), URI.create("http://localhost" + probe[1]))
                    .contentType("application/json")).andReturn().getResponse().getStatus());
            } catch (Exception e) {
                // Two patterns Spring does not choose between.
                status = "!" + String.valueOf(e.getMessage()).replaceAll("\\s+", " ");
            }
            out.add("P\t" + probe[0] + "\t" + probe[1] + "\t" + status + "\t" + name(handled));
        }
        Files.write(Path.of(args[3]), out, StandardCharsets.UTF_8);
    }
}
