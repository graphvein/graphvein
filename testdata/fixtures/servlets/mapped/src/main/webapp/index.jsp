<%@ page contentType="text/html" %>
<%@ taglib prefix="c" uri="http://java.sun.com/jsp/jstl/core" %>
<%-- <form action="/old"></form> --%>
<form action="<c:url value="/legacy"/>" method="post"></form>
<form action="${pageContext.request.contextPath}/library/search"></form>
<jsp:include page="WEB-INF/views/footer.jspf"/>
