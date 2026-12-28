package routes

// springShapeKnown are the names the shape rows ask about that an on-demand
// import can give (row SM-A1).
var springShapeKnown = map[string][]string{
	"org.springframework.web.bind.annotation":      {"RequestParam", "PathVariable", "RequestHeader", "CookieValue", "RequestPart", "RequestBody", "ModelAttribute", "RequestAttribute", "SessionAttribute", "MatrixVariable", "BindParam"},
	"org.springframework.web.multipart":            {"MultipartFile"},
	"org.springframework.http":                     {"HttpStatus", "HttpStatusCode", "RequestEntity", "HttpMethod", "MediaType"},
	"org.springframework.data.domain":              {"Pageable", "Sort", "Page", "Slice"},
	"org.springframework.validation":               {"BindingResult", "Errors"},
	"org.springframework.validation.annotation":    {"Validated"},
	"org.springframework.format.annotation":        {"DateTimeFormat", "NumberFormat"},
	"org.springframework.util":                     {"MultiValueMap"},
	"org.springframework.web.context.request":      {"WebRequest", "NativeWebRequest"},
	"org.springframework.web.util":                 {"UriComponentsBuilder"},
	"org.springframework.security.core":            {"Authentication"},
	"org.springframework.security.core.annotation": {"AuthenticationPrincipal"},
	"org.springframework.lang":                     {"Nullable", "NonNull"},
	"javax.servlet.http":                           {"HttpServletRequest", "HttpSession", "Cookie"},
	"jakarta.servlet.http":                         {"HttpServletRequest", "HttpSession", "Cookie"},
	"javax.servlet":                                {"ServletRequest"},
	"jakarta.servlet":                              {"ServletRequest"},
	"javax.validation":                             {"Valid"},
	"jakarta.validation":                           {"Valid"},
	"javax.validation.constraints":                 springConstraints,
	"jakarta.validation.constraints":               springConstraints,
	"java.util":                                    {"List", "ArrayList", "LinkedList", "Collection", "Set", "HashSet", "LinkedHashSet", "SortedSet", "TreeSet", "Map", "HashMap", "LinkedHashMap", "TreeMap", "SortedMap", "Optional", "OptionalInt", "OptionalLong", "OptionalDouble", "UUID", "Date", "Calendar", "Locale", "TimeZone", "Currency", "Iterator"},
	"java.util.stream":                             {"Stream"},
	"java.time":                                    {"LocalDate", "LocalDateTime", "LocalTime", "Instant", "ZonedDateTime", "OffsetDateTime", "OffsetTime", "ZoneId", "Duration", "Period", "Year", "YearMonth"},
	"java.math":                                    {"BigDecimal", "BigInteger"},
	"java.io":                                      {"InputStream", "Reader", "Serializable", "File"},
	"java.net":                                     {"URI", "URL"},
	"java.security":                                {"Principal"},
	"lombok":                                       {"Data", "Getter", "Setter", "Value", "Builder", "NoArgsConstructor", "AllArgsConstructor", "RequiredArgsConstructor", "NonNull", "ToString", "EqualsAndHashCode", "AccessLevel"},
	"lombok.experimental":                          {"Accessors", "SuperBuilder", "FieldDefaults", "Delegate"},
	"com.fasterxml.jackson.annotation":             springJacksonNames,
	"com.fasterxml.jackson.databind.annotation":    {"JsonSerialize", "JsonDeserialize", "JsonNaming", "JsonTypeResolver", "JsonTypeIdResolver", "JsonAppend", "JsonPOJOBuilder", "JsonValueInstantiator"},
	"tools.jackson.databind.annotation":            {"JsonSerialize", "JsonDeserialize", "JsonNaming", "JsonTypeResolver", "JsonTypeIdResolver", "JsonAppend", "JsonPOJOBuilder", "JsonValueInstantiator"},
}

var springConstraints = []string{"AssertFalse", "AssertTrue", "DecimalMax", "DecimalMin", "Digits", "Email", "Future", "FutureOrPresent", "Max", "Min", "Negative", "NegativeOrZero", "NotBlank", "NotEmpty", "NotNull", "Null", "Past", "PastOrPresent", "Pattern", "Positive", "PositiveOrZero", "Size"}

var springJacksonNames = []string{"JacksonAnnotationsInside", "JacksonInject", "JsonAlias", "JsonAnyGetter", "JsonAnySetter", "JsonAutoDetect", "JsonBackReference", "JsonClassDescription", "JsonCreator", "JsonEnumDefaultValue", "JsonFilter", "JsonFormat", "JsonGetter", "JsonIdentityInfo", "JsonIdentityReference", "JsonIgnore", "JsonIgnoreProperties", "JsonIgnoreType", "JsonInclude", "JsonIncludeProperties", "JsonKey", "JsonManagedReference", "JsonMerge", "JsonProperty", "JsonPropertyDescription", "JsonPropertyOrder", "JsonRawValue", "JsonRootName", "JsonSetter", "JsonSubTypes", "JsonTypeId", "JsonTypeInfo", "JsonTypeName", "JsonUnwrapped", "JsonValue", "JsonView"}

// springJavaLang are the types of java.lang the rows read; no import gives
// them.
var springJavaLang = map[string]bool{"String": true, "Integer": true, "Long": true, "Short": true, "Byte": true, "Double": true, "Float": true, "Boolean": true, "Character": true, "Object": true, "Number": true, "Void": true, "CharSequence": true, "Iterable": true, "Class": true, "Enum": true, "Record": true}

// springStatus are the constants of HttpStatus.
var springStatus = map[string]string{"CONTINUE": "100", "SWITCHING_PROTOCOLS": "101", "PROCESSING": "102", "EARLY_HINTS": "103",
	"OK": "200", "CREATED": "201", "ACCEPTED": "202", "NON_AUTHORITATIVE_INFORMATION": "203", "NO_CONTENT": "204", "RESET_CONTENT": "205", "PARTIAL_CONTENT": "206", "MULTI_STATUS": "207", "ALREADY_REPORTED": "208", "IM_USED": "226",
	"MULTIPLE_CHOICES": "300", "MOVED_PERMANENTLY": "301", "FOUND": "302", "SEE_OTHER": "303", "NOT_MODIFIED": "304", "TEMPORARY_REDIRECT": "307", "PERMANENT_REDIRECT": "308",
	"BAD_REQUEST": "400", "UNAUTHORIZED": "401", "PAYMENT_REQUIRED": "402", "FORBIDDEN": "403", "NOT_FOUND": "404", "METHOD_NOT_ALLOWED": "405", "NOT_ACCEPTABLE": "406", "PROXY_AUTHENTICATION_REQUIRED": "407", "REQUEST_TIMEOUT": "408", "CONFLICT": "409", "GONE": "410", "LENGTH_REQUIRED": "411", "PRECONDITION_FAILED": "412", "PAYLOAD_TOO_LARGE": "413", "CONTENT_TOO_LARGE": "413", "URI_TOO_LONG": "414", "UNSUPPORTED_MEDIA_TYPE": "415", "REQUESTED_RANGE_NOT_SATISFIABLE": "416", "EXPECTATION_FAILED": "417", "I_AM_A_TEAPOT": "418", "UNPROCESSABLE_ENTITY": "422", "UNPROCESSABLE_CONTENT": "422", "LOCKED": "423", "FAILED_DEPENDENCY": "424", "TOO_EARLY": "425", "UPGRADE_REQUIRED": "426", "PRECONDITION_REQUIRED": "428", "TOO_MANY_REQUESTS": "429", "REQUEST_HEADER_FIELDS_TOO_LARGE": "431", "UNAVAILABLE_FOR_LEGAL_REASONS": "451",
	"INTERNAL_SERVER_ERROR": "500", "NOT_IMPLEMENTED": "501", "BAD_GATEWAY": "502", "SERVICE_UNAVAILABLE": "503", "GATEWAY_TIMEOUT": "504", "HTTP_VERSION_NOT_SUPPORTED": "505", "VARIANT_ALSO_NEGOTIATES": "506", "INSUFFICIENT_STORAGE": "507", "LOOP_DETECTED": "508", "BANDWIDTH_LIMIT_EXCEEDED": "509", "NOT_EXTENDED": "510", "NETWORK_AUTHENTICATION_REQUIRED": "511"}
