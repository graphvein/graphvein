package com.example.shop;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.validation.Valid;
import jakarta.validation.constraints.Min;
import java.net.URI;
import java.security.Principal;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.Callable;
import org.springframework.data.domain.Pageable;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.multipart.MultipartFile;

@RestController
@RequestMapping("/orders")
public class OrderController implements OrderApi {
    private Customer found;

    @GetMapping
    public List<Customer> list(@RequestParam Status status, @RequestParam(defaultValue = "20") @Min(1) int limit,
            @RequestParam(required = false) String sort, @RequestParam("tag") List<String> tags, @RequestParam Optional<UUID> after) {
        return List.of();
    }

    @GetMapping("/{id}")
    public ResponseEntity<Customer> one(@PathVariable long id, @RequestHeader("X-Trace") String trace,
            @RequestHeader(name = "X-Mode", required = false) String mode, @CookieValue(name = "cart", defaultValue = "none") String cart) {
        if (id == 0) {
            return ResponseEntity.notFound().build();
        }
        if (id == 1) {
            return ResponseEntity.status(HttpStatus.CONFLICT).body(null);
        }
        return found == null ? ResponseEntity.unprocessableEntity().build() : ResponseEntity.ok(found);
    }

    @PostMapping
    @ResponseStatus(HttpStatus.CREATED)
    public Customer create(@Valid @RequestBody OrderRequest order, Principal user) {
        return found;
    }

    @PutMapping("/{id}")
    public ResponseEntity<Void> replace(@PathVariable("id") Long key, @RequestBody Customer customer) {
        return ResponseEntity.noContent().build();
    }

    @PostMapping("/created")
    public ResponseEntity<Product> created(@RequestBody(required = false) Product product, @RequestParam boolean notify) {
        return ResponseEntity.created(URI.create("/orders/1")).body(product);
    }

    @PostMapping("/new")
    public ResponseEntity<PageOf<Product>> constructed(@RequestBody String text) {
        HttpStatus chosen = HttpStatus.OK;
        if (text.isEmpty()) {
            return new ResponseEntity<>(HttpStatus.BAD_REQUEST);
        }
        if (text.length() > 9) {
            return new ResponseEntity<>(new PageOf<>(List.of(), 0), chosen);
        }
        return new ResponseEntity<>(new PageOf<>(List.of(), 0), HttpStatus.ACCEPTED);
    }

    @DeleteMapping("/{id}")
    public void remove(@PathVariable UUID id) {}

    @PostMapping("/implicit")
    public String implicit(String name, int count) {
        return name;
    }

    @GetMapping("/primitive")
    public String primitive(@RequestParam(required = false) int page) {
        return "";
    }

    @GetMapping("/search")
    public PageOf<Product> search(Search search, Pageable pageable) {
        return null;
    }

    @GetMapping("/any")
    public Map<String, Object> any(@RequestParam Map<String, String> all, @RequestHeader HttpHeaders headers) {
        return Map.of();
    }

    @PostMapping("/file")
    public Callable<String> upload(@RequestParam("file") MultipartFile file, @RequestPart("meta") PageOf<String> meta, @RequestParam String label) {
        return () -> label;
    }

    @PostMapping("/entity")
    public Shape entity(HttpEntity<Money> money) {
        return null;
    }

    @GetMapping("/servlet")
    public Fluent servlet(HttpServletRequest request) {
        String agent = request.getHeader("User-Agent");
        String q = request.getParameter("q");
        request.getSession();
        return null;
    }

    @PostMapping("/raw")
    public void raw(HttpServletRequest request, HttpServletResponse response) throws Exception {
        request.getInputStream().transferTo(response.getOutputStream());
    }

    @GetMapping("/custom")
    public Failure custom(@CurrentUser Customer customer) {
        return null;
    }

    @PostMapping("/point")
    public Point point(@RequestBody Point point) {
        return point;
    }

    @Override
    @GetMapping("/inherited")
    public String inherited(String text) {
        return text;
    }

    @GetMapping("/files/**")
    @ResponseStatus(HttpStatus.PARTIAL_CONTENT)
    public byte[] files() {
        return new byte[0];
    }

    @GetMapping(value = "/export", produces = MediaType.TEXT_PLAIN_VALUE)
    public String export() {
        return "";
    }

    @GetMapping("/status")
    public <T> List<T> generic() {
        return null;
    }

    @GetMapping("/teams/{team}/members")
    public Point[] members() {
        return null;
    }

    @GetMapping("/wild")
    public PageOf<?> wild() {
        return null;
    }

    @GetMapping("/maybe")
    public ResponseEntity<Product> maybe(@RequestParam Optional<Product> held) {
        return held.map(ResponseEntity::ok).orElseGet(() -> ResponseEntity.status(HttpStatus.GONE).build());
    }

    @GetMapping("/lookup")
    public Lookup lookup() {
        return new Lookup();
    }

    @GetMapping("/price")
    public Price price() {
        return null;
    }
}
