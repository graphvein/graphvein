package t212p;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class CartController {
  @GetMapping("/t212p/carts")
  public String carts() { return "[]"; }
}
