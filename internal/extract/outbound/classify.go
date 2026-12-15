package outbound

// ShownValue is the value written for the environment variable key (an
// environment default in code, or a value of an environment file) as it
// may be read, stored and shown (section "Environment files" of the claim
// document): the secret classifier (Redact) keeps it, masked where a URL
// carries a secret, and it is a host, a host:port or an http/https URL
// (ValueShape). ok is false for a withheld value, which is never stored,
// logged, shown or used to resolve. It is the one classifier every
// language pass and the identity pass share.
func ShownValue(key, value string) (shown string, ok bool) {
	shown, _, withheld := Redact(key, value)
	if withheld {
		return "", false
	}
	switch ValueShape(shown).Kind {
	case ShapeURL, ShapeHost, ShapeHostPort:
		return shown, true
	}
	return "", false
}

// Shown reports whether ShownValue keeps the value.
func Shown(key, value string) bool {
	_, ok := ShownValue(key, value)
	return ok
}
