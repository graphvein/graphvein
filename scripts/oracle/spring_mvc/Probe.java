package app;

import java.net.HttpURLConnection;
import java.net.URL;

import org.springframework.boot.CommandLineRunner;
import org.springframework.core.env.Environment;
import org.springframework.stereotype.Component;

/** Asks the started application where it serves /x, prints it and stops. */
@Component
class Probe implements CommandLineRunner {
    private final Environment environment;

    Probe(Environment environment) {
        this.environment = environment;
    }

    @Override
    public void run(String... args) throws Exception {
        String found = "none";
        for (String prefix : new String[] {"", "/p", "/base", "/p/s", "/s", "/base/s", "/base/p"}) {
            URL url = new URL("http://127.0.0.1:" + environment.getProperty("local.server.port") + prefix + "/x");
            if (((HttpURLConnection) url.openConnection()).getResponseCode() == 200) {
                found = "at:" + prefix;
            }
        }
        System.out.println("PROBE " + found);
        System.out.flush();
        Runtime.getRuntime().halt(0);
    }
}
