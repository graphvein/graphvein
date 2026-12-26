import java.io.File;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

import org.springframework.boot.Banner;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.WebApplicationType;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.core.io.DefaultResourceLoader;
import org.springframework.stereotype.Controller;

/**
 * Starts the application of each generated case, without automatic
 * configuration, and prints the controllers it registered.
 *
 * Arguments: the folder of the cases and the output file. Each case holds
 * the folders "app" and, when the application depends on it, "lib" with the
 * compiled classes.
 */
public class SpringScanOracle {
    public static void main(String[] args) throws Exception {
        List<String> out = new ArrayList<>();
        File[] cases = new File(args[0]).listFiles(File::isDirectory);
        Arrays.sort(cases);
        for (File root : cases) {
            List<URL> path = new ArrayList<>();
            for (String part : new String[] {"app", "lib"}) {
                File dir = new File(root, part);
                if (dir.exists()) {
                    path.add(dir.toURI().toURL());
                }
            }
            URLClassLoader loader = new URLClassLoader(path.toArray(new URL[0]), SpringScanOracle.class.getClassLoader());
            Thread.currentThread().setContextClassLoader(loader);
            SpringApplication app = new SpringApplication(new DefaultResourceLoader(loader), Class.forName(root.getName() + ".App", true, loader));
            app.setWebApplicationType(WebApplicationType.NONE);
            app.setBannerMode(Banner.Mode.OFF);
            app.setLogStartupInfo(false);
            app.setRegisterShutdownHook(false);
            try (ConfigurableApplicationContext context = app.run("--spring.boot.enableautoconfiguration=false")) {
                List<String> names = new ArrayList<>();
                for (Object bean : context.getBeansWithAnnotation(Controller.class).values()) {
                    names.add(bean.getClass().getSimpleName());
                }
                java.util.Collections.sort(names);
                out.add(root.getName() + "\t" + String.join(",", names));
            }
        }
        Files.write(Path.of(args[1]), out, StandardCharsets.UTF_8);
    }
}
