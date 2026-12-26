import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.ClassPathScanningCandidateComponentProvider;
import org.springframework.core.type.filter.AnnotationTypeFilter;
import org.springframework.http.HttpMethod;
import org.springframework.mock.web.MockServletContext;
import org.springframework.stereotype.Controller;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.request.MockMvcRequestBuilders;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.context.support.AnnotationConfigWebApplicationContext;
import org.springframework.web.servlet.View;
import org.springframework.web.servlet.ViewResolver;
import org.springframework.web.servlet.config.annotation.EnableWebMvc;

/**
 * Calls every generated controller method and prints whether Spring renders
 * a view for it ("page") or the method answered itself ("body").
 *
 * Arguments: the base package, the file of the paths to ask for and the
 * output file.
 */
public class SpringAnswerOracle {
    @EnableWebMvc
    static class Config {
        @Bean
        ViewResolver views() {
            View nothing = (model, request, response) -> { };
            return (name, locale) -> nothing;
        }
    }

    public static void main(String[] args) throws Exception {
        AnnotationConfigWebApplicationContext context = new AnnotationConfigWebApplicationContext();
        context.setServletContext(new MockServletContext());
        context.register(Config.class);
        ClassPathScanningCandidateComponentProvider scan = new ClassPathScanningCandidateComponentProvider(false);
        scan.addIncludeFilter(new AnnotationTypeFilter(Controller.class));
        for (var d : scan.findCandidateComponents(args[0])) {
            context.register(Class.forName(d.getBeanClassName()));
        }
        context.refresh();
        MockMvc mvc = MockMvcBuilders.webAppContextSetup(context).build();
        List<String> out = new ArrayList<>();
        for (String path : Files.readAllLines(Path.of(args[1]), StandardCharsets.UTF_8)) {
            String answer;
            try {
                MvcResult result = mvc.perform(MockMvcRequestBuilders.request(HttpMethod.GET, path)).andReturn();
                if (result.getRequest().isAsyncStarted() && result.getAsyncResult(2000) != null) {
                    result = mvc.perform(asyncDispatch(result)).andReturn();
                }
                answer = result.getHandler() == null ? "none" : result.getModelAndView() != null ? "page" : "body";
            } catch (IllegalStateException e) {
                // A stream that never sets an asynchronous result.
                answer = "body";
            } catch (Exception e) {
                Throwable cause = e.getCause() == null ? e : e.getCause();
                answer = "!" + String.valueOf(cause).replaceAll("\\s+", " ");
            }
            out.add(path + "\t" + answer);
        }
        Files.write(Path.of(args[2]), out, StandardCharsets.UTF_8);
    }

    static org.springframework.test.web.servlet.RequestBuilder asyncDispatch(MvcResult result) {
        return MockMvcRequestBuilders.asyncDispatch(result);
    }
}
