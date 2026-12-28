package routes

import (
	"math/rand"
	"strings"
	"testing"
)

// TestSpringPatternWords: a text without the words of a pattern has no match
// of it, so leaving the search out changes nothing.
func TestSpringPatternWords(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	glue := []string{" ", "\n", "\t", "(", ")", "<", ">", ",", ".", "_", "-", ":", ";", "{", "x", "@Bean ", "@Bean\nObjectMapper m(", "String", " String,", "new ", "private ", "implements A, ", "as", "using", "value", "spring", "class", "\u212a", "ſ"}
	forms := map[string]struct {
		p     springPattern
		texts []string
	}{
		"springJSONText":    {springJSONText, []string{"property-naming-strategy", "PROPERTY_NAMING_STRATEGY", "propertynamingſtrategy", "PropertyNamingStrategies", "NamingStrategies", "@JsonComponent", "@JsonMixIn", "@JacksonComponent", "addMixIn(", "mixIns(", "mixIn (", "setMixIns(", "serializers(", "deserializers(", "serializersByType(", "deserializersByType(", "setAnnotationIntrospector(", "annotationIntrospector(", "setVisibility(", "visibility(", "setSerializerFactory(", "setSerializerModifier(", "setDeserializerModifier(", "activateDefaultTyping(", "enableDefaultTyping(", "setDefaultTyping(", "configOverride(", "MapperFeature", "spring.jackson.mapper", "SPRING_JACKSON_VISIBILITY", "FastJsonHttpMessageConverter", "GsonHttpMessageConverter", "wrap-root-value", "WRAP_ROOT_VALUE", "wrapRootValue", "wrap_rootvalue", "single-elem", "single_value_as", "numbers-as-strings", "NUMBERS_AS_STRINGS", "preferred-json-mapper", "preferredJsonMapper", "\n  mapper:\n", "\n  visibility: \n"}},
		"springTypeJSON":    {springTypeJSON, []string{"addSerializer(A.class,", "addDeserializer(", "serializerByType(Long.TYPE,", "deserializerByType ("}},
		"springLocalMapper": {springLocalMapper, []string{"new ObjectMapper(", "new  JsonMapper (", "JsonMapper.builder(", "RedisSerializer", "RedisTemplate"}},
		"springMapperBean":  {springMapperBean, []string{"@Bean ObjectMapper m(", "@Bean public JsonMapper m(", "@Bean Jackson2ObjectMapperBuilder b(", "@Bean MappingJackson2HttpMessageConverter c(", "@Bean JacksonJsonHttpMessageConverter c(", "new MappingJackson2HttpMessageConverter(m", "new JacksonJsonHttpMessageConverter( m", "FAIL_ON_UNKNOWN", "fail-on-missing", "Fail_on-null", "@EnableWebMvc", "extends WebMvcConfigurationSupport", "extends DelegatingWebMvcConfiguration"}},
		"springDateText":    {springDateText, []string{"dates-as-timestamps", "DATES_AS_TIMESTAMPS", "datesAsTimestamps", "LocalDateSerializer", "ZonedDateTimeSerializer", "DateSerializer", "InstantSerializer", "datesaſtimestamps"}},
		"springEnumText":    {springEnumText, []string{"enums_using", "ENUM-USING", "enumAs", "enum_as_", "ENUM-AS-"}},
		"springConverts":    {springConverts, []string{"Converter<String,", "ConverterFactory < java.lang.String ,", "GenericConverter", "implements A, Formatter<", "PropertyEditorSupport", "AnnotationFormatterFactory", "addFormatterForFieldType(A.class,", "registerCustomEditor", "addConverter("}},
		"springBodyAdvice":  {springBodyAdvice, []string{"RequestBodyAdvice", "RequestBodyAdviceAdapter"}},
		"springReplyAdvice": {springReplyAdvice, []string{"ResponseBodyAdvice", "HandlerMethodReturnValueHandler", "AbstractMappingJacksonResponseBodyAdvice"}},
		"springElsewhere":   {springElsewhere, []string{"RequestContextHolder", "\n  @Autowired private HttpServletRequest r;", "\nprotected final NativeWebRequest r ;", "\npublic WebRequest w;"}},
		"springBinder":      {springBinder, []string{"setAllowedFields(", "setDisallowedFields(", "setFieldDefaultPrefix(", "setFieldMarkerPrefix(", "setDeclarativeBinding(", "initDirectFieldAccess(", "setBindingInitializer("}},
		"springAround":      {springAround, []string{"LoginFilter", "Interceptor", "@Aspect", "ArgumentResolver", "@ModelAttribute", "@InitBinder", "FilterRegistrationBean", "Advisor"}},
		"springQuick":       {springQuick, []string{"contextPath", "CONTEXT_PATH", "context-path", "Servlet", "\u017fervlet", "basePath", "base-path", "BASE_PATH", "spring", "Apollo"}},
		"springPageText":    {springPageText, []string{"spring.data.web", "SPRING_DATA_WEB", "spring.data_web", "PageableHandlerMethodArgumentResolver", "SortHandlerMethodArgumentResolverCustomizer", "@EnableSpringDataWebSupport", "\n  pageable:\n"}},
	}
	if len(forms) != len(springCodePatterns)+3 {
		t.Errorf("%d patterns tested, want %d", len(forms), len(springCodePatterns)+3)
	}
	for name, f := range forms {
		for _, text := range f.texts {
			if !f.p.re.MatchString(text) {
				t.Errorf("%s does not match %q", name, text)
			}
		}
		without := 0
		for range 20000 {
			var b strings.Builder
			for range 1 + r.Intn(6) {
				switch r.Intn(5) {
				case 0:
					b.WriteString(f.texts[r.Intn(len(f.texts))])
				case 1:
					// Half a form: what holds a word need not match.
					text := f.texts[r.Intn(len(f.texts))]
					b.WriteString(text[r.Intn(len(text)):])
				default:
					b.WriteString(glue[r.Intn(len(glue))])
				}
			}
			text := newSpringSearched([]byte(b.String()))
			may := f.p.may(text)
			if !may && f.p.re.Match(text.text) {
				t.Fatalf("%s matches %q, which holds none of its words", name, b.String())
			}
			if !may {
				without++
			}
		}
		if without < 100 {
			t.Errorf("%s: %d texts without a word", name, without)
		}
	}
}
