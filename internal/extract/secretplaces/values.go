package secretplaces

import (
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/testscope"
)

// reader reads one file. A value is only looked at here: a place never
// holds a part of it.
type reader struct {
	file, source, group string
	kind                int
	places              []Place
	worker              *worker
	// tokenLines are the lines with a place of SO-1 or SO-2: the same text
	// is no second place.
	tokenLines map[int]bool
	// lineStarts are the offsets at which lines start.
	lineStarts []int
	// part says why the file was read for keys and tokens of services only,
	// or not in all its lines.
	part string
	// within is the section or mapping the lines read now stand in.
	within string
	// shell says that ${NAME-text} is a default here.
	shell bool
	// hides collects what a view must not show (HideLines); nil when places
	// are read.
	hides *hidden
	// secret is the password of the address read last.
	secret string
}

// add keeps a place under the name that is shown for it.
func (r *reader) add(p Place, g given) {
	if r.tokenLines[p.Line] {
		return
	}
	if p.Setting != p.Name {
		p.Setting = r.shown(p.Setting, noMember)
		p.Name = r.shown(p.Name, g)
	} else if p.Name = r.shown(p.Name, g); p.Setting != "" {
		p.Setting = p.Name
	}
	r.places = append(r.places, p)
}

// line is the line of an offset, from 1.
func (r *reader) line(offset int) int {
	if r.lineStarts == nil {
		r.lineStarts = []int{0}
		for i := 0; i < len(r.source); i++ {
			if r.source[i] == '\n' {
				r.lineStarts = append(r.lineStarts, i+1)
			}
		}
	}
	lo, hi := 0, len(r.lineStarts)
	for hi-lo > 1 {
		if mid := (lo + hi) / 2; r.lineStarts[mid] <= offset {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo + 1
}

func (r *reader) mark(line int) {
	if r.tokenLines == nil {
		r.tokenLines = map[int]bool{}
	}
	r.tokenLines[line] = true
}

var givenBefore = regexp.MustCompile("([A-Za-z_][A-Za-z0-9_.-]*)[\"'\\]]?\\s*(?::\\s*[&A-Za-z]*\\s*=|:=|=>|=|:)\\s*(?:[A-Za-z:.]{0,20}\\(|\\[\\]byte\\()?[|>\"'`]?[-]?[a-zA-Z0-9:/._@-]{0,60}$")

// Private keys (SO-1).

var (
	keyBlock  = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`)
	keyEnd    = regexp.MustCompile(`-----END (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`)
	keyHeader = regexp.MustCompile(`(?m)^[\s"'+]*(?:Proc-Type|DEK-Info|Version|Comment|Hash):.*$`)
	keyNoise  = regexp.MustCompile("\\\\[nr]|[\\s\"'`+,;\\\\]")
	keyText   = regexp.MustCompile(`^[A-Za-z0-9/=+]*$`)
)

const (
	// minKey is the length of the shortest key (Ed25519) as text.
	minKey = 60
	maxKey = 20000
)

func (r *reader) privateKeys() {
	if !strings.Contains(r.source, "PRIVATE KEY") {
		return
	}
	for _, m := range keyBlock.FindAllStringIndex(r.source, -1) {
		rest := r.source[m[1]:min(len(r.source), m[1]+maxKey)]
		end := keyEnd.FindStringIndex(rest)
		if end == nil {
			continue // a header alone, as code that checks one holds it
		}
		body := rest[:end[0]]
		first, last := r.line(m[0]), r.line(m[1]+end[1])
		body = keyNoise.ReplaceAllString(keyHeader.ReplaceAllString(body, ""), "")
		if keyText.MatchString(body) {
			r.hides.add(m[1], m[1]+end[0])
		}
		if len(body) < minKey || !keyText.MatchString(body) || sameText(body) {
			continue // a text that stands for a key
		}
		_, name := r.nameBefore(m[0])
		r.places = append(r.places, Place{Row: "SO-1", Form: PrivateKey, Name: name, Line: first})
		for l := first; l <= last; l++ {
			r.mark(l)
		}
	}
}

// Tokens of known services (SO-2).

type service struct {
	label string
	// signs are texts of which every token of the form holds one. They are
	// long enough to be rare, so few files are searched for the form.
	signs []string
	form  *regexp.Regexp
}

// services is the closed list of SO-2: forms a service gives its own tokens,
// so that no other text has them. Keys a service means to be public
// (Stripe's pk_, Sentry's address) are not in it.
var services = []service{
	{"AWS access key", []string{"AKIA", "ASIA"}, regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`)},
	{"GitHub token", []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_"}, regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`)},
	{"GitHub token", []string{"github_pat_"}, regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{40,}\b`)},
	{"GitLab token", []string{"glpat-"}, regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`)},
	{"Slack token", []string{"xox"}, regexp.MustCompile(`\bxox[abeoprs]-[A-Za-z0-9-]{20,}`)},
	{"Slack webhook", []string{"hooks.slack.com/"}, regexp.MustCompile(`\bhooks\.slack\.com/services/T[A-Z0-9]{6,}/B[A-Z0-9]{6,}/[A-Za-z0-9]{20,}`)},
	{"Discord webhook", []string{"/webhooks/"}, regexp.MustCompile(`\bdiscord(?:app)?\.com/api/(?:v[0-9]+/)?webhooks/[0-9]{16,}/[A-Za-z0-9_-]{60,}`)},
	{"Telegram bot token", []string{":AA"}, regexp.MustCompile(`\b[0-9]{8,10}:AA[A-Za-z0-9_-]{33}`)},
	{"Stripe key", []string{"k_live_", "k_test_"}, regexp.MustCompile(`\b[sr]k_(?:live|test)_[A-Za-z0-9]{20,}\b`)},
	{"Stripe webhook secret", []string{"whsec_"}, regexp.MustCompile(`\bwhsec_[A-Za-z0-9+/=]{24,}`)},
	{"Google API key", []string{"AIza"}, regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{35}`)},
	{"Google client secret", []string{"GOCSPX-"}, regexp.MustCompile(`\bGOCSPX-[A-Za-z0-9_-]{28}`)},
	{"Google access token", []string{"ya29."}, regexp.MustCompile(`\bya29\.[A-Za-z0-9_-]{40,}`)},
	{"Anthropic key", []string{"sk-ant-"}, regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{40,}`)},
	{"OpenAI key", []string{"sk-"}, regexp.MustCompile(`\bsk-(?:(?:proj|svcacct|admin)-[A-Za-z0-9_-]{40,}|[A-Za-z0-9]{48}\b)`)},
	{"SendGrid key", []string{"SG."}, regexp.MustCompile(`\bSG\.[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43}`)},
	{"npm token", []string{"npm_"}, regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`)},
	{"PyPI token", []string{"pypi-"}, regexp.MustCompile(`\bpypi-AgE[A-Za-z0-9_-]{50,}`)},
	{"Hugging Face token", []string{"hf_"}, regexp.MustCompile(`\bhf_[A-Za-z0-9]{34}\b`)},
	{"DigitalOcean token", []string{"doo_v1_", "dop_v1_", "dor_v1_"}, regexp.MustCompile(`\bdo[opr]_v1_[a-f0-9]{64}\b`)},
	{WebToken, []string{"eyJ"}, regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{20,}`)},
}

// WebToken is the label of a signed token (JWT), which any service may give.
const WebToken = "signed token (JWT)"

func (r *reader) serviceTokens() {
	if noFacts.MatchString(r.file) {
		return
	}
	held := servicesIn(r.source)
	for i, s := range services {
		if held&(1<<i) == 0 || s.label == WebToken && r.group == GroupTest && r.hides == nil {
			continue
		}
		for _, m := range s.form.FindAllStringIndex(r.source, -1) {
			text := r.source[m[0]:m[1]]
			if standsForToken(text) {
				continue
			}
			line := r.line(m[0])
			r.hides.add(m[0], m[1])
			if r.tokenLines[line] {
				continue // inside a key, or a token found by an earlier row
			}
			name, shown := r.nameBefore(m[0])
			p := Place{Row: "SO-2", Form: ServiceToken, Name: shown, Line: line, Service: s.label}
			if label := r.publicKey(s.label, text, name, m[0]); label != "" {
				p.Service, p.Public = label, true
			}
			r.places = append(r.places, p)
			r.mark(line)
		}
	}
}

// signStart holds the signs of services by their first two bytes, and startsSign
// says for every two bytes whether a sign starts with them, so that a text is
// gone through once for all of them.
var signStart, startsSign = func() (map[uint16][]serviceSign, *[1 << 10]uint64) {
	signs, starts := map[uint16][]serviceSign{}, new([1 << 10]uint64)
	for i, s := range services {
		for _, sign := range s.signs {
			two := uint16(sign[0])<<8 | uint16(sign[1])
			signs[two] = append(signs[two], serviceSign{sign, i})
			starts[two>>6] |= 1 << (two & 63)
		}
	}
	return signs, starts
}()

type serviceSign struct {
	text    string
	service int
}

// servicesIn has a bit for each of services whose sign stands in text.
func servicesIn(text string) (held uint64) {
	two := uint16(0)
	for i := range len(text) {
		two = two<<8 | uint16(text[i])
		if startsSign[two>>6]&(1<<(two&63)) == 0 || i == 0 {
			continue
		}
		for _, s := range signStart[two] {
			if held&(1<<s.service) == 0 && strings.HasPrefix(text[i-1:], s.text) {
				held |= 1 << s.service
			}
		}
	}
	return held
}

// Keys a service gives out for its web and mobile clients (SO-2).
const (
	supabaseAnon = "Supabase anon key"
	firebaseWeb  = "Firebase web key"
)

var (
	// firebaseNear are members of the configuration Firebase gives an app.
	firebaseNear = regexp.MustCompile(`(?i)auth_?domain|messaging_?sender_?id|firebaseapp\.com|mobilesdk_app_id|GOOGLE_APP_ID`)
	firebaseName = regexp.MustCompile(`(?i)firebase`)
	// serverName is a name that says the key is not for a client.
	serverName = regexp.MustCompile(`(?i)server|admin|private|secret|gemini|genai|vertex`)
)

// publicKey is the label of a key that its service means to be public, ""
// for any other. A Supabase anon key says so in its claims; a Google key does
// when it is the apiKey of a Firebase configuration.
func (r *reader) publicKey(label, text, name string, offset int) string {
	switch label {
	case WebToken:
		parts := strings.Split(text, ".")
		claims, err := base64.RawURLEncoding.DecodeString(parts[1])
		var c struct{ Iss, Role string }
		if err == nil && json.Unmarshal(claims, &c) == nil && c.Role == "anon" && strings.HasPrefix(c.Iss, "supabase") {
			return supabaseAnon
		}
	case "Google API key":
		if serverName.MatchString(name) {
			return ""
		}
		if firebaseName.MatchString(name) {
			return firebaseWeb
		}
		switch plainText(name) {
		case "", "apikey", "currentkey":
			if firebaseNear.MatchString(r.source[max(0, offset-600):min(len(r.source), offset+600)]) {
				return firebaseWeb
			}
		}
	}
	return ""
}

// standsForToken reports a text that only shows the form of a token: the
// example of a service's own documentation, or repeated and counted signs.
func standsForToken(text string) bool {
	lower := strings.ToLower(text)
	for _, s := range []string{"example", "xxxx", "abcdef", "12345678", "your", "fake", "dummy", "placeholder", "redacted", "....", "test_test"} {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return sameText(text) || strings.IndexFunc(text, func(c rune) bool { return c >= '0' && c <= '9' }) < 0
}

// sameText reports a text with one sign seven times in a row.
func sameText(text string) bool {
	run := 1
	for i := 1; i < len(text); i++ {
		if text[i] != text[i-1] {
			run = 1
			continue
		}
		if run++; run >= 7 {
			return true
		}
	}
	return false
}

// Addresses with a password (SO-3).

var (
	addressText = regexp.MustCompile(`^(?:jdbc:)?[A-Za-z][A-Za-z0-9+.-]*://([^\s/@:]*):([^\s/?#]+)@([^\s/?#@]*)(?:[/?#]\S*)?$`)
	// driverText is the address of Go's MySQL driver: user:password@tcp(host).
	driverText = regexp.MustCompile(`^([^\s/@:]+):([^\s@]+)@(?:tcp|udp)\(([^()\s]*)\)/\S*$`)
	// pairsText is a connection string: host=... password=...
	pairsText     = regexp.MustCompile(`(?i)(?:^|[\s;:])(?:host|hostaddr|server|data source|addr)\s*=\s*([^\s;]+)`)
	pairsPassword = regexp.MustCompile(`(?i)(?:^|[\s;])(?:password|passwd|pwd)\s*=\s*('[^']*'|[^\s;]+)`)
	pairsUser     = regexp.MustCompile(`(?i)(?:^|[\s;])(?:user|user id|uid|username)\s*=\s*([^\s;]+)`)
	// standInUser and standInPassword are words in capitals that show where a
	// user and a password go: USER:PASSWORD.
	standInUser     = regexp.MustCompile(`^[A-Z][A-Z_]*$`)
	standInPassword = regexp.MustCompile(`^(?:[A-Z]+_)*(?:PASS(?:WORD|WD)?|PWD|PW|SECRET|TOKEN)$`)
	// shownHost is a host no machine has: the address shows a form.
	shownHost = regexp.MustCompile(`(?i)^(?:host(?:name)?|your[-_.]?[a-z.-]*|server(?:name)?|domain(?:\.com)?|address|(?:[a-z0-9-]+\.)*example(?:\.(?:com|org|net))?|(?:[a-z0-9-]+\.)+(?:example|invalid|test)|foo|bar|x+)(?::[a-z0-9]*)?$|^(?-i:[A-Z_]+|[A-Z][a-z]+(?:[A-Z][a-z]+)+)(?::[A-Za-z0-9]*)?$`)
)

// address reads a whole value as an address with a fixed password. replace
// says that the password looks like a text to be replaced.
func (r *reader) address(value string) (local, replace, ok bool) {
	var user, password, host string
	if m := addressText.FindStringSubmatch(value); m != nil {
		user, password, host = m[1], m[2], m[3]
	} else if m := driverText.FindStringSubmatch(value); m != nil {
		user, password, host = m[1], m[2], m[3]
	} else if m := pairsPassword.FindStringSubmatch(value); m != nil {
		h := pairsText.FindStringSubmatch(value)
		if h == nil || strings.Contains(value, "\n") {
			return false, false, false
		}
		password, host = strings.Trim(m[1], "'"), h[1]
		if u := pairsUser.FindStringSubmatch(value); u != nil {
			user = u[1]
		}
	} else {
		return false, false, false
	}
	if password == "" || isMarker(password) || shownHost.MatchString(host) || r.toFillIn(password) || standIn(user, password) {
		return false, false, false
	}
	r.secret = password
	return localHost(host), toBeReplaced.MatchString(password), true
}

// standIn reports a user and a password that only show a form.
func standIn(user, password string) bool {
	return standInUser.MatchString(user) && standInPassword.MatchString(password)
}

// connection reports a connection string. address has read it: without a
// fixed password it is no secret, whatever name it is given to.
func connection(value string) bool {
	return pairsText.MatchString(value) && strings.Contains(value, "=") && !strings.Contains(value, "\n")
}

func localHost(host string) bool {
	host = strings.ToLower(host)
	if strings.HasPrefix(host, "[") {
		host, _, _ = strings.Cut(host[1:], "]")
	} else {
		host, _, _ = strings.Cut(host, ":")
	}
	host, _, _ = strings.Cut(host, ",")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}

// Values.

var (
	// marker is a text that stands for a value: a variable, a template, stars
	// or a text in angle brackets.
	marker = regexp.MustCompile("(?i)`|\\\\\\(|\\$\\{|\\$\\(|\\{\\{|\\}\\}|<[^<>]*>|^\\$?\\{.*\\}$|\\{[a-z_][a-z0-9_.]*\\}|%\\(?[a-z_]*\\)?[sdvq]\\b|%[a-z_]+%|^\\$\\$?[A-Za-z_][A-Za-z0-9_]*$|\\*{3,}|x{4,}|\\.{3}|…|^@[a-z_.]+@$|^#\\{|redacted|masked|^__.*__$|^\\[.*\\]$")
	// reference names a place the value is kept in.
	reference = regexp.MustCompile(`(?i)^(?:arn:|op://|vault:|ref\+|ssm:|secretsmanager:|enc\[|enc\(|awskms|gcpkms|env[:.]|file:|\$)`)
	// toReplace is a text written to be replaced.
	toReplace = regexp.MustCompile(`(?i)your|change[-_ ]?(?:me|this|it|in)|replace|fix[-_ ]?me|placeholder|[-_ ]here$|insert|enter[-_ ]|example|sample|dummy|todo|^(?:foo|bar|baz|foobar|secret|password|passwd|token|key|api[-_]?key|xxx|tbd|none|n/?a|null|nil|undefined|optional|required)$`)
	// noValue says itself that it is none: not-set, not-a-key,
	// no-authentication, ---.
	noValue = regexp.MustCompile(`(?i)^(?:not[-_ ]?(?:set|used|needed|required|configured|applicable|a[-_ ].*)|no[-_ ]?(?:auth|authentication|password|token|key)|unset|[^a-z0-9]+)$`)
	// instead is a text that says to put another in its place, and is no
	// value a program would accept as one.
	instead = regexp.MustCompile(`(?i)your[-_ ]?|placeholder|[-_ ]here$|insert[-_ ]|enter[-_ ]|^todo|fix[-_ ]?me|^(?:example|sample|dummy|none|null|nil|undefined|optional|required)$`)
	// toBeReplaced is a text that asks to be replaced. Where a program runs with
	// it, it is a place, and marked.
	toBeReplaced = regexp.MustCompile(`(?i)(?:^|[^a-z])your(?:[-_ ]|[a-z]*(?:password|secret|key|token)|$)|(?:^|[^x])change[-_ ]?(?:me|this|it|in)|replace[-_ ]?(?:me|this|with|it)|placeholder|[-_ ]here$|(?:^|[-_ ])(?:insert|enter)[-_ ]|^todo|fix[-_ ]?me`)
	// hashText is what a password was turned into, not the password.
	hashText = regexp.MustCompile(`^\$?\$(?:2[abxy]?|argon2(?:id|i|d)?|pbkdf2[a-z0-9-]*|scrypt|1|5|6|y|7|apr1)\$|^(?:pbkdf2_sha256|argon2|scrypt|bcrypt)[$:]|^(?:md5|SCRAM-SHA-256\$)|^\{(?:bcrypt|sha|ssha)`)
	number   = regexp.MustCompile(`^[0-9]+$`)
	// duration is a time a token is valid.
	duration = regexp.MustCompile(`^[0-9]+ ?(?:ms|s|m|h|d|w|y)$`)
	// limitText is a count with its seconds or a rate (10:60, 5/minute), and
	// the name of a cloud's region.
	limitText = regexp.MustCompile(`(?i)^[0-9]+:[0-9]+(?:,[0-9]+:[0-9]+)*$|^[0-9]+ ?/ ?[0-9]* ?(?:s|sec|second|m|min|minute|h|hr|hour|d|day|w|week|month)s?$|^(?:us|eu|ap|sa|ca|me|af|il|mx|cn)-(?:gov-|iso-)?(?:north|south|east|west|central|northeast|northwest|southeast|southwest)-?[0-9]$`)
	// syntaxClass is the class a highlighter gives a piece of a program, which
	// its grammar calls a token: token: "delimiter.curly".
	syntaxClass = regexp.MustCompile(`^(?:annotation|attribute|comment|constant|delimiter|entity|identifier|keyword|markup|meta|metatag|namespace|number|operator|predefined|punctuation|regexp|source|storage|string|support|tag|type|variable)(?:\.[A-Za-z$][A-Za-z0-9$_-]*)+$`)
	// keptWord says who sees a value or how it is kept or sent.
	keptWord = regexp.MustCompile(`(?i)^(?:private|public|protected|internal|external|hidden|visible|masked|hashed|encrypted|sensitive|cookie|header|bearer|basic|digest)$`)
	// settingWord is a word a setting takes that is no value of a secret.
	settingWord = regexp.MustCompile(`(?i)^(?:true|false|yes|no|on|off|read|write|none|null|nil|~|inherit|optional|required|enabled|disabled|always|never|auto|default|string|admin:org)$`)
	pathText    = regexp.MustCompile(`^(?:~|\.{1,2})?/[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)*/?$|^[A-Za-z]:\\|^[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)*\.(?:pem|key|crt|json|ya?ml|txt|env|jks|p12)$`)
	passwordEnd = regexp.MustCompile(`(?i)(?:password|passwd|pass|pwd|pw)$`)
)

func isMarker(v string) bool { return marker.MatchString(v) }

// setting decides the value a configuration file gives a secret name (SO-6).
// spaces says whether a value may hold them: an environment entry may, a
// sentence under a name of another YAML file is none.
func (r *reader) setting(name, value string, spaces bool) bool {
	value = strings.TrimSpace(value)
	if value == "" || settingWord.MatchString(value) || noValue.MatchString(value) || isMarker(value) || reference.MatchString(value) || hashText.MatchString(value) || pathText.MatchString(value) || strings.Contains(value, "://") {
		return false
	}
	if limitText.MatchString(value) || keptWord.MatchString(value) && !passwordEnd.MatchString(name) || connection(value) {
		return false
	}
	if duration.MatchString(value) || number.MatchString(value) && countName.MatchString(name) {
		return false
	}
	if number.MatchString(value) && len(value) <= 6 && !(passwordEnd.MatchString(name) && len(value) >= 3) {
		return false
	}
	if strings.ContainsAny(value, " \t\n") && r.hides == nil && (!spaces || r.group != GroupDeployment || strings.Count(value, " ") > 12) {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return false
		}
	}
	if strings.HasPrefix(value, "=") {
		return false // a comparison, such as pyjwt==2.15
	}
	if !spaces && secretclass.OrdinaryText(value) && !passwordEnd.MatchString(name) {
		// The name of a secret, a property: secretKey: password.
		return false
	}
	return !r.toFillIn(value) && !r.pretendValue(name, value) && !r.named(name, value)
}

// toFillIn reports a word that shows where a value goes. A deployment file, a
// workflow and a test run with it until someone replaces it, so there it is a
// value; a file to copy only shows a form, and a program is not started with
// "your-key-here".
func (r *reader) toFillIn(value string) bool {
	if r.hides != nil && r.group == "" && toReplace.MatchString(value) {
		r.group = Group(r.file, testscope.Rules{}, testscope.Rules{}) // looked up for the few files that ask
	}
	switch r.group {
	case GroupExample, GroupDocumentation:
		return toReplace.MatchString(value)
	case GroupCode:
		// A folder the user calls a test makes it one: what a view shows does
		// not rest on that.
		return r.hides == nil && instead.MatchString(value)
	}
	return false
}

// secretSetting reports a name of a configuration file that is given a
// secret.
func secretSetting(name string) bool {
	if k := strings.LastIndexByte(name, '.'); k >= 0 {
		name = name[k+1:]
	}
	lower := strings.ToLower(name)
	for _, s := range []string{"existing", "imagepull", "pullsecret", "tokenreview", "automount", "servicepassword", "nopass", "allow_empty", "random_root", "publickey", "public_key", "id-token", "secretkeyref", "externalsecret", "from_secret", "secretref", "secret_ref", "secret-ref"} {
		if strings.Contains(lower, s) {
			return false
		}
	}
	return secretclass.GivenName(name) && endsInSecret(name) && !hashedName.MatchString(name)
}

// secretEnds are the last words of a name whose value is the secret itself.
// Other words may stand before one (NEXT_PRIVATE_UPLOAD_REGION); the last one
// says what the value is.
var secretEnds = regexp.MustCompile(`^(?:PASS|PW|PIN|OTP|SALT|SID|SIG|HMAC|JWT|DSN|PRIVATE|AUTHORIZATION|[A-Z]*(?:PASSWORDS?|PASSWD|PWD|PASSCODE|PASSPHRASE|SECRETS?|TOKENS?|CREDENTIALS?|SIGNATURES?|KEYS?))$`)

// whichOne are words behind the last one that say which of several secrets it
// is, or how it is written.
var whichOne = map[string]bool{"": true, "BASE": true, "HEX": true, "B": true, "PLAIN": true, "RAW": true, "VALUE": true, "CONFIRM": true, "CONFIRMATION": true, "REPEAT": true, "OLD": true, "NEW": true, "CURRENT": true, "PREVIOUS": true, "NEXT": true,
	"PRIMARY": true, "SECONDARY": true, "DEFAULT": true, "FALLBACK": true, "DEV": true, "DEVELOPMENT": true, "PROD": true, "PRODUCTION": true, "STAGING": true, "TEST": true, "LOCAL": true, "ROOT": true, "ADMIN": true}

// endsInSecret reports a name whose last word is a secret's.
func endsInSecret(name string) bool {
	if lower := strings.ToLower(name); strings.HasSuffix(lower, "secret_id") || strings.HasSuffix(lower, "secret-id") {
		return true // HashiCorp Vault's credential
	}
	words := secretclass.KeyWords(name)
	for i := len(words) - 1; i >= 0; i-- {
		w := strings.TrimRight(words[i], "0123456789")
		if !whichOne[w] {
			return secretEnds.MatchString(w) || i > 1 && settingShape.MatchString(name) && ofProduct(words[i-2], words[i-1], w)
		}
	}
	return false
}

// ofProduct reports the name of a setting that ends with the product its secret
// is for: API_KEY_ACME. The two words before the last one have to name a secret
// together, and the last one must not say what else the value is (API_KEY_ID).
func ofProduct(first, second, last string) bool {
	return productSecret.MatchString(first+"_"+second) && len(last) > 1 && !kindOfValue.MatchString(last)
}

var (
	productSecret = regexp.MustCompile(`^(?:(?:API|SECRET|ACCESS|AUTH|PRIVATE|SIGNING|ENCRYPTION|MASTER)_KEY|(?:API|ACCESS|AUTH|BOT|SECRET|BEARER)_TOKEN|(?:CLIENT|APP|API|JWT|WEBHOOK)_SECRET|(?:DB|DATABASE|USER|ADMIN|ROOT|SMTP)_PASSWORD)$`)
	// kindOfValue are last words that say what a value is, when it is not the
	// secret the words before them name.
	kindOfValue = regexp.MustCompile(`^(?:IDS?|UUID|URLS?|URI|HOSTS?|PORT|DOMAIN|ENDPOINT|PATH|FILE|FILENAME|DIR|FOLDER|LOCATION|NAMES?|TITLE|LABEL|TEXT|MESSAGE|DESCRIPTION|HINT|HELP|ERROR|TYPE|KIND|FORMAT|PREFIX|SUFFIX|PATTERN|REGEX|HEADER|FIELD|PARAM|PARAMETER|COLUMN|TABLE|INDEX|COOKIE|STORAGE|CACHE|ENV|VAR|VARIABLE|REF|REFERENCE|SOURCE|STORE|PROVIDER|ISSUER|AUDIENCE|SCOPES?|ROLES?|USERS?|OWNER|EMAIL|ACCOUNT|GROUP|ALG|ALGORITHM|HASH|HASHED|ENCODING|CIPHER|CURVE|SIZE|LENGTH|LEN|BYTES|BITS|MIN|MAX|LIMIT|COUNT|NUMBER|RATE|QUOTA|WINDOW|TTL|EXP|EXPIRES?|EXPIRY|EXPIRED|EXPIRATION|LIFETIME|DURATION|TIMEOUT|INTERVAL|SECONDS|MINUTES|HOURS|DAYS|AGE|DATE|TIME|AT|IN|ROTATION|REFRESH|RESET|CHANGE|UPDATE|CREATE|DELETE|REVOKE|REQUIRED|OPTIONAL|ENABLED?|DISABLED?|ALLOWED|STATUS|STATE|MODE|POLICY|RULES?|LEVEL|STRENGTH|COMPLEXITY|HISTORY|VERSION|VERSIONS|METHOD|STRATEGY|AUTH|LOGIN|SERVICE|SERVER|CLIENT|SETTINGS?|CONFIG|OPTIONS?|DATA|INFO|COMMAND|CMD|SCRIPT|HANDLER|PLACEHOLDER|EXAMPLE|SET|LIST|MAP|FOR|FROM|TO|OF|BY|WITH|AND|OR|NOT|IS|HAS|USED?|MISSING|INVALID|VALID|REGION|PROJECT|ORG|ORGANIZATION|TENANT|WORKSPACE|NAMESPACE|VAULT|SHA|MD|BCRYPT|ARGON)$`)
)

// hashedName is the name of a password's hash: ROOT_PASSWORD_SHA2.
var hashedName = regexp.MustCompile(`(?i)sha(?:1|2|256|512)|md5|bcrypt|argon2`)

// asksToReplace reports a text that asks to be replaced, or that repeats the
// name it is given to: SMTP_PASS=SMTP_PASS, API_KEY=API_KEY_VAL.
func asksToReplace(name, value string) bool {
	return toBeReplaced.MatchString(value) || settingShape.MatchString(name) && strings.HasPrefix(value, name)
}

// countName is a name whose number counts tokens.
var countName = regexp.MustCompile(`(?i)tokens$`)
