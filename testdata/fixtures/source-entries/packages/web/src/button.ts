import { Plain, plain } from "@x/plain";
import { cn } from "@x/ui";
import { gone } from "@x/ui/gone";
import { useName } from "@x/ui/hooks/useName";

export function button(): string {
  plain(); // WS-5, from the field source
  new Plain();
  gone(); // nothing: the source is not there
  return cn("a", useName()); // WS-5, from the condition source
}
