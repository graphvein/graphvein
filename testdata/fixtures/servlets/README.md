# servlets fixture

Rows FN-E1 to FN-E5 of `docs/extract/frameworks-not-read.md`: servlets and
JSP pages that are found and not read. No route is stored.

- `annotated`: `@WebServlet`, a servlet through an abstract class of the
  repository, a servlet of the tests.
- `mapped`: `WEB-INF/web.xml` maps a servlet, one whose base class is a
  library's, and one of a library; one class is not mapped. JSP pages, a
  fragment, and a `.jsp` file outside a web application.
- `front`: Spring's front controller and a class that extends it: no servlet.
- `spring`: declares the Servlet API and has no servlet.
- `own-name`: a class of the repository named `HttpServlet`.
