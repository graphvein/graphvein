package routes

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/testscope"
)

// springAppWide are the places of the repository that change, for every
// route, what a request or response holds (row SH-J18). A place found in a
// text that has no such effect only makes a section say less.
type springAppWide struct {
	// json changes the names or types of JSON fields.
	json *routeshape.Step
	// types are the types whose JSON a serializer added by class changes,
	// by simple name.
	types map[string]*routeshape.Step
	// mapper replaces the JSON settings Spring Boot starts with.
	mapper *routeshape.Step
	// dates and enums change how those are written.
	dates, enums *routeshape.Step
	// converter turns text into a type of the repository.
	converter *routeshape.Step
	// requestAdvice and responseAdvice change bodies; elsewhere reads the
	// request without a parameter; binder restricts bound fields.
	requestAdvice, responseAdvice, elsewhere, binder *routeshape.Step
	// page changes the names Spring Data reads a page from.
	page *routeshape.Step
	// formats is a library that adds formats beside JSON.
	formats *routeshape.Step
	// lombok is a setting that changes the methods Lombok writes.
	lombok *routeshape.Step
}

// springPattern is a search over whole files. Every text it matches holds one
// of its words when it is written in small letters, so a file without them
// needs no search.
type springPattern struct {
	re    *regexp.Regexp
	words []string
}

// springSearched is a text to search, and the same in small letters.
type springSearched struct{ text, small []byte }

func newSpringSearched(text []byte) springSearched { return springSearched{text, bytes.ToLower(text)} }

// may reports a text in which the pattern can match. A long s (ſ) is an s for
// an expression that takes both cases, but stays itself in small letters.
func (p springPattern) may(t springSearched) bool {
	return slices.ContainsFunc(p.words, func(w string) bool { return bytes.Contains(t.small, []byte(w)) }) || bytes.Contains(t.small, []byte("ſ"))
}

func (p springPattern) match(t springSearched) bool { return p.may(t) && p.re.Match(t.text) }

var (
	springJSONText = springPattern{regexp.MustCompile(`(?i)property[-_]?naming[-_]?strateg|PropertyNamingStrateg|NamingStrategies|@Json(?:Component|MixIn)\b|@JacksonComponent\b|\b(?:addMixIn|mixIns?|setMixIns|serializers|deserializers|serializersByType|deserializersByType|setAnnotationIntrospector|annotationIntrospector|setVisibility|visibility|setSerializerFactory|setSerializerModifier|setDeserializerModifier|activateDefaultTyping|enableDefaultTyping|setDefaultTyping|configOverride)\s*\(|\bMapperFeature\b|spring[._]jackson[._](?:mapper|visibility)|(?:FastJson|Gson)\w*HttpMessageConverter|wrap[-_]?root[-_]?value|single[-_]elem|single[-_]value[-_]as|numbers[-_]as[-_]strings|preferred[-_]json[-_]mapper|preferredJsonMapper|(?m:^\s+(?:mapper|visibility):\s*$)`), []string{"naming", "@json", "jackson", "mixin", "serializer", "introspector", "visibility", "defaulttyping", "configoverride", "mapperfeature", "httpmessageconverter", "wraproot", "wrap-root", "wrap_root", "single-elem", "single_elem", "single-value", "single_value", "numbers-as", "numbers_as", "preferred", "mapper:"}}
	// springTypeJSON is a serializer added for one class, or for one that is
	// not read.
	springTypeJSON = springPattern{regexp.MustCompile(`\b(?:addSerializer|addDeserializer|serializerByType|deserializerByType)\s*\((?:\s*([\w.]+)\.(?:class|TYPE)\s*,)?`), []string{"addserializer", "adddeserializer", "serializerbytype"}}
	// springLocalMapper marks a file whose own mapper is no web setting,
	// unless springWebMapper finds a way for it to become one.
	springLocalMapper = springPattern{regexp.MustCompile(`new\s+(?:ObjectMapper|JsonMapper)\s*\(|JsonMapper\.builder\s*\(|\bRedis(?:Serializer|Template)\b`), []string{"objectmapper", "jsonmapper", "redisserializer", "redistemplate"}}
	springWebMapper   = regexp.MustCompile(`HttpMessageConverter|MessageConverters|ObjectMapperBuilder|MapperBuilderCustomizer|@JsonComponent|@JacksonComponent|@JsonMixin|@Autowired|@Bean[^;{}]*\b(?:ObjectMapper|JsonMapper|\w*Module)\s+\w+\s*\(`)
	springMapperBean  = springPattern{regexp.MustCompile(`@Bean[^;{}]*\b(?:ObjectMapper|JsonMapper|Jackson2ObjectMapperBuilder|MappingJackson2HttpMessageConverter|JacksonJsonHttpMessageConverter)\s+\w+\s*\(|new\s+(?:MappingJackson2|JacksonJson)HttpMessageConverter\s*\(\s*[^)\s]|(?i:fail[-_]on[-_](?:missing|unknown|null|ignored|absent))|@EnableWebMvc\b|extends\s+(?:WebMvcConfigurationSupport|DelegatingWebMvcConfiguration)\b`), []string{"objectmapper", "jsonmapper", "httpmessageconverter", "fail-on", "fail_on", "@enablewebmvc", "webmvcconfigurationsupport", "delegatingwebmvcconfiguration"}}
	springDateText    = springPattern{regexp.MustCompile(`(?i)dates[-_]?as[-_]?timestamps|(?:Local|Zoned|Offset)?Date(?:Time)?Serializer\b|InstantSerializer\b`), []string{"timestamps", "dateserializer", "datetimeserializer", "instantserializer"}}
	springEnumText    = springPattern{regexp.MustCompile(`(?i)enums?[-_]using|enum[-_]?as[-_]?`), []string{"enum-using", "enum_using", "enums-using", "enums_using", "enumas", "enum-as", "enum_as"}}
	springConverts    = springPattern{regexp.MustCompile(`\bConverter(?:Factory)?\s*<\s*(?:java\.lang\.)?String\s*,|\bGenericConverter\b|\bimplements\s+[^{]*\bFormatter\s*<|\bPropertyEditorSupport\b|\bAnnotationFormatterFactory\b|\baddFormatter\w*\s*\([^)]*,|\bregisterCustomEditor\b|\baddConverter\s*\(`), []string{"converter", "formatter", "propertyeditorsupport", "registercustomeditor"}}
	springBodyAdvice  = springPattern{regexp.MustCompile(`\bRequestBodyAdvice(?:Adapter)?\b`), []string{"requestbodyadvice"}}
	springReplyAdvice = springPattern{regexp.MustCompile(`\b(?:ResponseBodyAdvice|HandlerMethodReturnValueHandler|AbstractMappingJacksonResponseBodyAdvice)\b`), []string{"responsebodyadvice", "handlermethodreturnvaluehandler"}}
	springElsewhere   = springPattern{regexp.MustCompile(`\bRequestContextHolder\b|(?m:^\s*(?:@\w+(?:\([^)]*\))?\s+)*(?:(?:private|protected|public|final)\s+)+(?:HttpServletRequest|NativeWebRequest|WebRequest)\s+\w+\s*;)`), []string{"requestcontextholder", "httpservletrequest", "webrequest"}}
	springBinder      = springPattern{regexp.MustCompile(`\b(?:setAllowedFields|setDisallowedFields|setFieldDefaultPrefix|setFieldMarkerPrefix|setDeclarativeBinding|initDirectFieldAccess|setBindingInitializer)\s*\(`), []string{"allowedfields", "setfielddefaultprefix", "setfieldmarkerprefix", "setdeclarativebinding", "initdirectfieldaccess", "setbindinginitializer"}}
	springPageText    = springPattern{regexp.MustCompile(`(?i)spring[._]data[._]web|\bPageableHandlerMethodArgumentResolver\w*|\bSortHandlerMethodArgumentResolver\w*|@EnableSpringDataWebSupport|(?m:^\s+pageable:\s*$)`), []string{"data.web", "data_web", "pageablehandlermethod", "sorthandlermethod", "@enablespringdataweb", "pageable:"}}
	springFormats     = regexp.MustCompile(`jackson-dataformat-|spring-boot-starter-hateoas|spring-boot-starter-data-rest`)
	springLombokText  = regexp.MustCompile(`(?i)lombok\.(?:accessors|getter|setter|data|value|fieldDefaults|copyableAnnotations|jacksonized)`)
)

// springCodePatterns are the searches readSpringAppWide makes in code and
// settings.
var springCodePatterns = []springPattern{springJSONText, springTypeJSON, springMapperBean, springDateText, springEnumText, springConverts, springBodyAdvice, springReplyAdvice, springElsewhere, springBinder, springPageText}

// springWideTypes are supertypes of types the rows read: a serializer for
// one may take them all.
var springWideTypes = map[string]bool{"Object": true, "Number": true, "Enum": true, "Temporal": true, "TemporalAccessor": true, "Comparable": true, "Serializable": true, "Iterable": true, "Collection": true, "CharSequence": true}

// addTypes notes the serializers a file adds for single classes.
func (w *springAppWide) addTypes(file string, text []byte) {
	for _, m := range springTypeJSON.re.FindAllSubmatchIndex(text, -1) {
		step := &routeshape.Step{File: file, Line: 1 + bytes.Count(text[:m[0]], []byte("\n")), Function: "serializer"}
		name := ""
		if m[2] >= 0 {
			name = string(text[m[2]:m[3]])
			name = name[strings.LastIndexByte(name, '.')+1:]
		}
		if name == "" || springWideTypes[name] {
			springShapeTag("app:json")
			if w.json == nil {
				w.json = step
			}
			continue
		}
		springShapeTag("app:json-type")
		if w.types == nil {
			w.types = map[string]*routeshape.Step{}
		}
		if name = springBoxed(name); w.types[name] == nil {
			w.types[name] = step
		}
	}
}

// springBoxed is the wrapper of a primitive type's name, else the name.
func springBoxed(name string) string {
	switch name {
	case "int":
		return "Integer"
	case "char":
		return "Character"
	case "long", "short", "byte", "double", "float", "boolean":
		return strings.ToUpper(name[:1]) + name[1:]
	}
	return name
}

// springNoEffect are the lines and annotations that change nothing for the
// whole application: imports, comment lines and a naming strategy one class
// chooses for itself.
var springNoEffect = regexp.MustCompile(`(?m:^[ \t]*(?:import\b|//|/\*|\*).*$)|@JsonNaming\s*\([^)]*\)`)

// springEffective blanks what springNoEffect finds, lines kept.
func springEffective(text []byte) []byte {
	return springNoEffect.ReplaceAllFunc(text, func(m []byte) []byte {
		return bytes.Repeat([]byte("\n"), bytes.Count(m, []byte("\n")))
	})
}

// readSpringAppWide searches the main sources and configuration once.
func readSpringAppWide(sources map[string][]byte, rules testscope.Rules) springAppWide {
	var w springAppWide
	files := make([]string, 0, len(sources))
	for f := range sources {
		files = append(files, f)
	}
	slices.Sort(files)
	for _, file := range files {
		base := file[strings.LastIndexByte(file, '/')+1:]
		code := strings.HasSuffix(base, ".java") || strings.HasSuffix(base, ".kt") || strings.HasSuffix(base, ".groovy")
		settings := strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".properties") || strings.HasSuffix(base, ".env") || strings.HasPrefix(base, "Dockerfile")
		build := base == "pom.xml" || strings.HasSuffix(base, ".gradle") || strings.HasSuffix(base, ".gradle.kts") || strings.HasSuffix(base, ".versions.toml")
		if !code && !settings && !build && base != "lombok.config" || testscope.Classify(file, rules) == testscope.Test {
			continue
		}
		whole := build || base == "lombok.config"
		if !whole {
			// springEffective adds no word: it only leaves parts out.
			raw := newSpringSearched(sources[file])
			if !slices.ContainsFunc(springCodePatterns, func(p springPattern) bool { return p.may(raw) }) {
				continue
			}
		}
		text := springEffective(sources[file])
		small := newSpringSearched(text)
		search := func(to **routeshape.Step, re *regexp.Regexp, form string) {
			if *to != nil {
				return
			}
			if at := re.FindIndex(text); at != nil {
				name := strings.TrimSpace(string(text[at[0]:at[1]]))
				if i := strings.IndexAny(name, "(\n"); i > 0 {
					name = strings.TrimSpace(name[:i])
				}
				start := at[0]
				for start < at[1] && (text[start] == '\n' || text[start] == ' ' || text[start] == '\t') {
					start++
				}
				*to = &routeshape.Step{File: file, Line: 1 + bytes.Count(text[:start], []byte("\n")), Function: name}
				if form != "" {
					springShapeTag(form)
				}
			}
		}
		switch {
		case build:
			search(&w.formats, springFormats, "")
			continue
		case whole:
			search(&w.lombok, springLombokText, "")
			continue
		}
		find := func(to **routeshape.Step, p springPattern, form string) {
			if p.may(small) {
				search(to, p.re, form)
			}
		}
		if !code || !springLocalMapper.match(small) || springWebMapper.Match(text) {
			find(&w.json, springJSONText, "app:json")
			if springTypeJSON.may(small) {
				w.addTypes(file, text)
			}
			find(&w.dates, springDateText, "")
			find(&w.enums, springEnumText, "")
		}
		find(&w.mapper, springMapperBean, "")
		find(&w.page, springPageText, "")
		if code {
			find(&w.converter, springConverts, "app:converter")
			find(&w.requestAdvice, springBodyAdvice, "app:request-advice")
			find(&w.responseAdvice, springReplyAdvice, "app:response-advice")
			find(&w.elsewhere, springElsewhere, "app:request-elsewhere")
			find(&w.binder, springBinder, "app:binder")
		}
	}
	return w
}
