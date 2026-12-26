import java.io.File;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;

import org.springframework.boot.Banner;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.WebApplicationType;
import org.springframework.boot.autoconfigure.web.ServerProperties;
import org.springframework.boot.autoconfigure.web.servlet.WebMvcProperties;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.annotation.PropertySource;
import org.springframework.core.io.DefaultResourceLoader;

/**
 * Starts a Spring Boot application, without a web server, on the
 * configuration of each generated case and prints the path prefix Spring
 * Boot binds.
 *
 * Arguments: the folder of the cases (each a class path root) and the
 * output file. The file "scenarios" of a case lists the profiles to run
 * with, one run per line, "-" for a run without any. Output lines: case,
 * scenario, prefix or "!" and the failure.
 */
public class SpringBootConfigOracle {
    @Configuration
    static class Plain {
    }

    @Configuration
    @PropertySource("classpath:extra.properties")
    static class Extra {
    }

    static String prefix(File root, String profiles) throws Exception {
        URLClassLoader loader = new URLClassLoader(new URL[] {root.toURI().toURL()}, SpringBootConfigOracle.class.getClassLoader());
        Thread.currentThread().setContextClassLoader(loader);
        boolean extra = new File(root, "extra.properties").exists();
        SpringApplication app = new SpringApplication(new DefaultResourceLoader(loader), extra ? Extra.class : Plain.class);
        app.setWebApplicationType(WebApplicationType.NONE);
        app.setBannerMode(Banner.Mode.OFF);
        app.setLogStartupInfo(false);
        app.setRegisterShutdownHook(false);
        String[] args = profiles.equals("-") ? new String[0] : new String[] {"--spring.profiles.active=" + profiles};
        try (ConfigurableApplicationContext context = app.run(args)) {
            Binder binder = Binder.get(context.getEnvironment());
            ServerProperties server = new ServerProperties();
            server.getServlet().setContextPath(binder.bind("server.servlet.context-path", String.class).orElse(""));
            WebMvcProperties mvc = new WebMvcProperties();
            mvc.getServlet().setPath(binder.bind("spring.mvc.servlet.path", String.class).orElse("/"));
            String contextPath = server.getServlet().getContextPath() == null ? "" : server.getServlet().getContextPath();
            String servlet = mvc.getServlet().getServletPrefix();
            if (!contextPath.isEmpty() && !contextPath.startsWith("/") || !servlet.isEmpty() && !servlet.startsWith("/")) {
                return "!the path does not start with a slash";
            }
            return contextPath + servlet;
        } catch (Exception e) {
            return "!" + String.valueOf(e.getMessage()).replaceAll("\\s+", " ");
        }
    }

    public static void main(String[] args) throws Exception {
        List<String> out = new ArrayList<>();
        File[] cases = new File(args[0]).listFiles(File::isDirectory);
        java.util.Arrays.sort(cases);
        for (File root : cases) {
            for (String scenario : Files.readAllLines(new File(root, "scenarios").toPath(), StandardCharsets.UTF_8)) {
                out.add(root.getName() + "\t" + scenario + "\t" + prefix(root, scenario));
            }
        }
        Files.write(Path.of(args[1]), out, StandardCharsets.UTF_8);
    }
}
