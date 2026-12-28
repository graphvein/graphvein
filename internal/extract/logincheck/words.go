package logincheck

import (
	"regexp"
	"strings"
)

// credentialWord matches the name of a header, cookie or session value that
// carries a login (LC-2). otherWord matches those that carry something else:
// a machine's secret, a request's signature, a CSRF or captcha token.
var (
	credentialWord = regexp.MustCompile(`(?i)(auth|token|api[-_]?key|gotify-key|access[-_]?key|session|cookie|credential|bearer|jwt|sid$)`)
	otherWord      = regexp.MustCompile(`(?i)(csrf|xsrf|captcha|turnstile|webhook|signature|cron|idempot|oauth[-_]?state|page[-_]?token)`)
	// queryWord is the closed list for query parameters: a link holds many
	// other tokens (an invitation, a checkout session).
	queryWord = regexp.MustCompile(`(?i)^(access[-_]?token|auth[-_]?token|api[-_]?key|jwt|authorization)$`)
)

// CredentialName reports the name of a header, cookie or session value that
// carries a credential.
func CredentialName(name string) bool {
	return credentialWord.MatchString(name) && !otherWord.MatchString(name)
}

// CredentialQuery reports a query parameter that carries a credential.
func CredentialQuery(name string) bool { return queryWord.MatchString(name) }

// linkWord are query parameters that hold a login in one program and the
// token of a link in another.
var linkWord = regexp.MustCompile(`(?i)^(token|key|auth|secret|t)$`)

// Query is a query parameter of a request without a login: missing for the
// names that may carry one. Only a name of the closed list makes a refusal a
// login check; another one does beside a header or cookie that is asked for
// too.
func Query(name string) Value {
	switch {
	case CredentialQuery(name):
		return Value{K: Missing, Cred: true, Direct: true}
	case linkWord.MatchString(name):
		return Value{K: Missing}
	}
	return Value{}
}

// machineWord matches the name of a value that only a machine sends, such as
// a cron job's secret. What is compared with it is no login of a visitor.
var machineWord = regexp.MustCompile(`(?i)(cron|webhook)`)

// userWord matches the names under which an earlier step stores the user of
// the request (req.user, c.Set("userID")).
var userWord = regexp.MustCompile(`(?i)^(remote_?|current_?|my_?|request_?|logged_?in_?|auth_?|jwt_?)*(user|account|auth|session|token|claims|principal|identity|viewer|jwt|member|admin)(_?(id|name|info|claims|data|payload|model|object|key|email|role|roles|context|ctx))*$`)

// UserName reports a name under which a request's user is stored.
func UserName(name string) bool {
	if i := strings.LastIndex(name, "."); i >= 0 {
		name = name[i+1:]
	}
	return userWord.MatchString(name)
}

// writeWord matches a method that changes data; quietWord those of the same
// words that change nothing outside the program; writeName a function whose
// name starts with such a word.
//
// The words only ever take a claim away: a write in front of a check makes
// the route not known, and a call that is followed is judged by its body.
var (
	writeWord = regexp.MustCompile(`(?i)^(create|insert|update|upsert|delete|save|destroy|persist|commit|execute|publish|enqueue|send_?e?mail)(_?(one|many|all|or_?update|context|_[a-z]+))?$|^Exec(Context)?$`)
	quietWord = regexp.MustCompile(`(?i)^(crypto|hash|hmac|cookies?|headers?|map|set|url|params|query|searchparams|object|res|response|request|req)$`)
	writeName = regexp.MustCompile(`^(insert|update|upsert|delete|save|Insert|Update|Upsert|Delete|Save)(_|[A-Z])`)
)

// Writes reports a call that is not followed and that, by its dotted name,
// changes data: a method of an object (prisma.order.create) or a function
// such as saveOrder.
func Writes(dotted string) bool {
	i := strings.LastIndex(dotted, ".")
	if writeName.MatchString(dotted[i+1:]) {
		return true
	}
	if i < 0 || !writeWord.MatchString(dotted[i+1:]) {
		return false
	}
	owner := dotted[:i]
	return !quietWord.MatchString(owner[strings.LastIndex(owner, ".")+1:])
}

// rightWord matches a check whose name or argument, as written, asks for more
// than a login: requireAdmin, isAuthenticated(Permission.ADMIN).
var rightWord = regexp.MustCompile(`(?i)(admin|roles?|permissions?|authorit(y|ies)|scopes?|privileges?)([^a-z]|$)|Admin|Role|Permission|Scope[^a-z]`)

// NamesRight reports a check that names a role or a right. It is shown as
// written beside the check and decides nothing.
func NamesRight(name string) bool { return rightWord.MatchString(name) }

// logOwner and dataName match calls that are not read and refuse no request:
// a log line, and a method that changes or shapes a value. The names are
// closed lists; every other call stays unread.
var (
	logOwner = regexp.MustCompile(`(?i)^_*(log|logs|logger|logging|console|loguru|sentry_sdk|sentry|metrics|tracer|span|statsd)$`)
	dataName = regexp.MustCompile(`^(append|extend|add|add_all|push|unshift|pop|shift|concat|join|split|strip|lstrip|rstrip|trim|lower|upper|toLowerCase|toUpperCase|startswith|startsWith|endswith|endsWith|replace|format|encode|decode|toString|includes|indexOf|slice|map|forEach|keys|values|items|entries|copy|refresh|flush|commit|rollback|close|isoformat|model_dump|dict|json|set_attribute|setAttribute)$`)
)

// Logs reports a call of a logger, by its dotted name.
func Logs(dotted string) bool {
	i := strings.LastIndex(dotted, ".")
	if i < 0 {
		return false
	}
	owner := dotted[:i]
	return logOwner.MatchString(owner[strings.LastIndex(owner, ".")+1:])
}

// Harmless reports a call, by its dotted name, that is not followed and
// refuses no request: it logs, or works on a value.
func Harmless(dotted string) bool {
	i := strings.LastIndex(dotted, ".")
	if i < 0 {
		return false
	}
	owner := dotted[:i]
	return logOwner.MatchString(owner[strings.LastIndex(owner, ".")+1:]) || dataName.MatchString(dotted[i+1:])
}
