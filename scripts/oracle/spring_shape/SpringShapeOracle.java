package com.example.shop;

import com.fasterxml.jackson.databind.JavaType;
import com.fasterxml.jackson.databind.JsonDeserializer;
import com.fasterxml.jackson.databind.JsonMappingException;
import com.fasterxml.jackson.databind.JsonSerializer;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.deser.BeanDeserializerBase;
import com.fasterxml.jackson.databind.deser.DefaultDeserializationContext;
import com.fasterxml.jackson.databind.deser.SettableBeanProperty;
import com.fasterxml.jackson.databind.jsonFormatVisitors.*;
import com.fasterxml.jackson.databind.ser.PropertyWriter;
import java.io.PrintWriter;
import java.lang.reflect.Type;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.*;
import java.util.stream.Collectors;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.web.servlet.context.ServletWebServerApplicationContext;
import org.springframework.core.ResolvableType;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.method.HandlerMethod;
import org.springframework.web.servlet.mvc.method.annotation.RequestMappingHandlerMapping;

/**
 * Starts the fixture application and prints the fields Jackson, set up by
 * Spring Boot, reads and writes for the types of its handlers, then the
 * status of each probe of the file named by the first argument.
 */
public class SpringShapeOracle {
    static ObjectMapper mapper;
    static PrintWriter out;
    static final Set<String> seen = new HashSet<>();

    public static void main(String[] args) throws Exception {
        out = new PrintWriter(Files.newBufferedWriter(Path.of(args[1])));
        var app = (ServletWebServerApplicationContext) SpringApplication.run(ShopApplication.class, "--server.port=0", "--shop.base=/moved", "--logging.level.root=ERROR");
        mapper = app.getBean(ObjectMapper.class);
        for (HandlerMethod h : app.getBean("requestMappingHandlerMapping", RequestMappingHandlerMapping.class).getHandlerMethods().values()) {
            if (!h.getBeanType().getName().startsWith("com.example.")) continue;
            type(ResolvableType.forMethodReturnType(h.getMethod()).getType(), false);
            for (var p : h.getMethodParameters()) {
                if (p.hasParameterAnnotation(RequestBody.class) || p.getParameterType().getSimpleName().equals("PageOf")) type(p.getGenericParameterType(), true);
            }
        }
        HttpClient client = HttpClient.newHttpClient();
        for (String line : Files.readAllLines(Path.of(args[0]))) {
            String[] f = line.split("\t", -1);
            var body = f[4].isEmpty() ? HttpRequest.BodyPublishers.noBody() : HttpRequest.BodyPublishers.ofString(f[4]);
            var b = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + app.getWebServer().getPort() + f[2])).method(f[1], body);
            for (String h : f[3].split("\\|")) if (!h.isEmpty()) b.header(h.substring(0, h.indexOf('=')), h.substring(h.indexOf('=') + 1));
            HttpResponse<String> got = client.send(b.build(), HttpResponse.BodyHandlers.ofString());
            out.println("probe\t" + f[0] + "\t" + got.statusCode() + "\t" + got.headers().firstValue("content-type").orElse(""));
        }
        out.close();
        app.close();
        System.exit(0);
    }

    static String name(JavaType t) {
        String s = t.getRawClass().getSimpleName();
        for (JavaType a : t.getBindings().getTypeParameters()) if (a.getRawClass() != Object.class) s += "_" + a.getRawClass().getSimpleName();
        return s;
    }

    static void type(Type type, boolean in) {
        type(mapper.constructType(type), in);
    }

    static void type(JavaType t, boolean in) {
        if (t.isContainerType() || t.isReferenceType() || !t.getRawClass().getName().startsWith("com.example.")) {
            for (JavaType a : t.getBindings().getTypeParameters()) type(a, in);
            if (t.getContentType() != null) type(t.getContentType(), in);
            return;
        }
        if (t.isEnumType() || t.isInterface() || !seen.add(in + t.toCanonical())) return;
        try {
            if (in) {
                var ctx = ((DefaultDeserializationContext) mapper.getDeserializationContext()).createInstance(mapper.getDeserializationConfig(), mapper.createParser("{}"), null);
                JsonDeserializer<Object> d = ctx.findRootValueDeserializer(t);
                if (!(d instanceof BeanDeserializerBase bean)) return;
                out.println("type\tin\t" + name(t));
                for (Iterator<SettableBeanProperty> i = bean.properties(); i.hasNext(); ) {
                    var p = i.next();
                    if (!p.isIgnorable()) out.println("field\tin\t" + name(t) + "\t" + p.getName() + "\t" + kind(p.getType()));
                    type(p.getType(), true);
                }
            } else {
                JsonSerializer<Object> s = mapper.getSerializerProviderInstance().findValueSerializer(t);
                out.println("type\tout\t" + name(t));
                for (Iterator<PropertyWriter> i = s.properties(); i.hasNext(); ) {
                    var p = i.next();
                    out.println("field\tout\t" + name(t) + "\t" + p.getName() + "\t" + kind(p.getType()));
                    type(p.getType(), false);
                }
            }
        } catch (Exception e) {
            out.println("error\t" + (in ? "in" : "out") + "\t" + name(t) + "\t" + e);
        }
    }

    /** What JSON holds for a value of a type. */
    static String kind(JavaType t) throws JsonMappingException {
        String[] got = {"any"};
        mapper.acceptJsonFormatVisitor(t, new JsonFormatVisitorWrapper.Base() {
            @Override public JsonObjectFormatVisitor expectObjectFormat(JavaType x) { got[0] = "object"; return null; }
            @Override public JsonMapFormatVisitor expectMapFormat(JavaType x) { got[0] = "object"; return null; }
            @Override public JsonArrayFormatVisitor expectArrayFormat(JavaType x) { got[0] = "array"; return null; }
            @Override public JsonNumberFormatVisitor expectNumberFormat(JavaType x) { got[0] = "number"; return null; }
            @Override public JsonIntegerFormatVisitor expectIntegerFormat(JavaType x) { got[0] = "integer"; return null; }
            @Override public JsonBooleanFormatVisitor expectBooleanFormat(JavaType x) { got[0] = "boolean"; return null; }
            @Override public JsonStringFormatVisitor expectStringFormat(JavaType x) {
                got[0] = "string";
                return new JsonStringFormatVisitor.Base() {
                    @Override public void enumTypes(Set<String> values) { got[0] = "enum " + values.stream().sorted().collect(Collectors.joining(",")); }
                };
            }
        });
        return got[0];
    }
}
