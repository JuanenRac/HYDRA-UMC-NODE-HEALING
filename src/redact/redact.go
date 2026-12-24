// =============================================================================
// HYDRA-UMC-NODE-HEALING - src/redact/redact.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
// =============================================================================

// Package redact hides well-known secret shapes in text and JSON-like values. It is a port of the
// shared module of the SDK (tools/canonical/redaction.py); the cases every implementation has to
// pass are in testdata/vectors.json, a copy of contracts/redaction/vectors.json of the SDK.
//
// A fixed list of real secret shapes, never a "looks random enough" heuristic. Go's regexp has no
// look-behind, look-ahead or back-references, so those three are done by hand (see lookbehind
// below); the one visible difference is that the length of a password inside a URL is capped at 1000
// characters instead of 1024 (the limit of Go's regexp repetition).
package redact

import (
	"regexp"
	"strings"
)

// Marker replaces every secret found.
const Marker = "[REDACTED]"

var secretKeyNames = []string{
	"password", "passwd", "pwd",
	"secret", "token", "api_key", "apikey", "api-key",
	"private_key", "privatekey", "private-key",
	"credential", "credentials",
	"ssh_key", "sshkey",
	"auth_key", "auth-key", "authkey", "access_key", "access-key", "accesskey",
	// the same words in the languages of the ecosystem
	"contraseña", "contrasena", "passwort", "kennwort", "senha", "palavra-passe", "palavra_passe",
	"mot de passe", "mot_de_passe", "motdepasse", "パスワード", "密码", "密碼",
}

var keys = strings.Join(secretKeyNames, "|")

const identRun = `[A-Za-z0-9_-]`

// A secret-named key: one of the words anywhere in the name, or a short word that only counts as a whole part of
// the name ("clave", "psk", and "pass" after a prefix: "wifi_pass", never "PASS: test" or "enclave").
var keyName = `(?:` + identRun + `*(?:` + keys + `)` + identRun + `*` +
	`|(?:` + identRun + `*[_-])?(?:clave|psk)(?:[_-]` + identRun + `*)?` +
	`|` + identRun + `*[_-]pass(?:[_-]` + identRun + `*)?)`

// What a command takes as the secret argument of a short flag; a $VARIABLE or a placeholder is not a secret.
const argument = `(?:"(?:[^$<{"\r\n][^"\r\n]*)?"|'(?:[^$<{'\r\n][^'\r\n]*)?'|[^$<{\s"'][^\s"']*)`

var (
	keyValueRe     = regexp.MustCompile(`(?i)((` + keyName + `)(\s*(?::=|[:=])\s*))(?:("[^\r\n]*?"|'[^\r\n]*?')|(\S+))`)
	jsonKeyValueRe = regexp.MustCompile(`(?i)("` + keyName + `"\s*:\s*)(?:"(?:[^"\\]|\\.)*"|-?\d+(?:\.\d+)?|true|false|null)`)
	bearerRe       = regexp.MustCompile(`(?i)\bBearer\s+(\S+)`)
	urlCredsRe     = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]{0,39}://)([^\s:/@]{1,256}):([^\s@]{1,1000})@`)
	pemBlockRe     = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	pemBeginRe     = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)
	basicAuthRe    = regexp.MustCompile(`(?i)\b((?:proxy-)?authorization\s*[:=]\s*)basic\s+[A-Za-z0-9+/=]{6,}`)
	flagValueRe    = regexp.MustCompile(`(?i)(--?` + keyName + `)([ \t]+)([^\s-]\S*)`)
	basicBareRe    = regexp.MustCompile(`\bBasic\s+([A-Za-z0-9+/=_-]{8,})`)
	cookieRe       = regexp.MustCompile(`(?i)(\b(?:Set-)?Cookie\s*:\s*)[^\r\n]+`)
	urlTokenRe     = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]{0,39}://)([^\s:/@]{16,1000})@`)
	secretKeyRe    = regexp.MustCompile(`(?i)"?` + keyName + `"?\s*[:=]\s*`)
	secretKeyFull  = regexp.MustCompile(`(?i)^"?` + keyName + `"?\s*[:=]\s*$`)
	skShapeRe      = regexp.MustCompile(`\bsk-(?:ant-|proj-)?([A-Za-z0-9_-]{20,})`)
	tokenShapes    = []*regexp.Regexp{
		regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{30,}\b`),
		regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
		regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`),
		regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`),
		regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{30,}`),                   // Google API key
		regexp.MustCompile(`\b(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}`), // Stripe
		regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`),                 // GitLab
		regexp.MustCompile(`\bhf_[A-Za-z0-9]{30,}`),                      // HuggingFace
		regexp.MustCompile(`[0-9]{8,10}:AA[A-Za-z0-9_-]{30,}`),           // Telegram bot token
	}
	// commands whose secret is the argument of a short flag, only next to the name of the command
	commandSecretRes = []*regexp.Regexp{
		regexp.MustCompile(`(\bsshpass[ \t]+-p[ \t]*)` + argument),
		regexp.MustCompile(`(\bmosquitto_(?:pub|sub|rr)\b[^\r\n]{0,512}?[ \t]-P[ \t]+)` + argument),
		regexp.MustCompile(`(\bcurl\b[^\r\n]{0,512}?[ \t](?:-u|--user)[ \t]+["']?[^\s:"']{1,256}:)[^$<{\s"'][^\s"']*`),
	}
	querySecretRe = regexp.MustCompile(`(?i)([?&](?:key|apikey|api_key|sig|auth|pass|pwd)=)[^&\s"'#{}$<>\[]{6,}`)
	proseSecretRe = regexp.MustCompile(`(?i)(\b(?:password|passphrase|token|secret|api key|contraseña|clave|passwort|senha|mot de passe)` +
		`[ \t]+(?:is|es|ist|est|é|è)[ \t]+)([^\s,;]{6,})`)

	// source code is not a secret: what an unquoted value after a secret-named key has to look like to be left alone
	callRe        = regexp.MustCompile(`^([A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*)(\((?:\)|["'A-Za-z_]|$)|\[["'A-Za-z_])`)
	typeNameRe    = regexp.MustCompile(`^(?:str|bytes|int|bool|float|string|String|Optional\[\w+\])[,)\]:]*$`)
	referenceRe   = regexp.MustCompile(`^([A-Za-z_]+(?:\.[A-Za-z_]+)*)[,);:]*$`)
	nameLiteralRe = regexp.MustCompile(`^(?:[A-Z][A-Z0-9_]*|[a-z_-]+|[\w./~-]*\.[a-z]{1,5}|[rwab+]{0,3}|utf-?8|)$`)
	literalRe     = regexp.MustCompile(`"([^"\r\n]*)"|'([^'\r\n]*)'`)
)

func isIdent(b byte) bool {
	return b == '_' || b == '-' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isSchemeChar(b byte) bool {
	return b == '+' || b == '.' || b == '-' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// replaceAll replaces every match of re that is not preceded by a byte for which forbidden is true
// (a negative look-behind). A match that is refused is retried one byte further on, as a regular
// expression engine with look-behind would.
func replaceAll(re *regexp.Regexp, s string, forbidden func(byte) bool, repl func(m []int) string) string {
	var out strings.Builder
	last, pos := 0, 0
	for pos <= len(s) {
		loc := re.FindStringSubmatchIndex(s[pos:])
		if loc == nil {
			break
		}
		for i := range loc {
			if loc[i] >= 0 {
				loc[i] += pos
			}
		}
		start := loc[0]
		if start > 0 && forbidden != nil && forbidden(s[start-1]) {
			pos = start + 1
			continue
		}
		out.WriteString(s[last:start])
		out.WriteString(repl(loc))
		last = loc[1]
		if loc[1] == loc[0] {
			pos = loc[1] + 1
		} else {
			pos = loc[1]
		}
	}
	out.WriteString(s[last:])
	return out.String()
}

func group(s string, m []int, n int) string {
	if m[2*n] < 0 {
		return ""
	}
	return s[m[2*n]:m[2*n+1]]
}

func hasAny(s, set string) bool { return strings.ContainsAny(s, set) }

func redactNested(s string) string {
	var pieces strings.Builder
	cursor, pos := 0, 0
	for pos <= len(s) {
		loc := secretKeyRe.FindStringIndex(s[pos:])
		if loc == nil {
			break
		}
		start, end := loc[0]+pos, loc[1]+pos
		if start > 0 && isIdent(s[start-1]) {
			pos = start + 1
			continue
		}
		pos = end
		if end == start {
			pos = end + 1
		}
		if start < cursor {
			continue
		}
		if end >= len(s) || (s[end] != '{' && s[end] != '[') {
			continue
		}
		opening := s[end]
		closing := byte('}')
		if opening == '[' {
			closing = ']'
		}
		depth, inString, escape, stop := 0, false, false, -1
		for i := end; i < len(s); i++ {
			ch := s[i]
			if inString {
				if escape {
					escape = false
				} else if ch == '\\' {
					escape = true
				} else if ch == '"' {
					inString = false
				}
				continue
			}
			if ch == '"' {
				inString = true
			} else if ch == opening {
				depth++
			} else if ch == closing {
				depth--
				if depth == 0 {
					stop = i + 1
					break
				}
			}
		}
		if stop < 0 {
			continue
		}
		pieces.WriteString(s[cursor:start])
		pieces.WriteString(s[start:end] + Marker)
		cursor = stop
		if stop > pos {
			pos = stop
		}
	}
	pieces.WriteString(s[cursor:])
	return pieces.String()
}

const maxExpression = 200

// isSourceCode says that the unquoted value of name<sep>value is an expression of a program and not the secret.
func isSourceCode(name, sep, value, rest string) bool {
	switch strings.TrimRight(value, ",);:") {
	case "None", "True", "False", "null", "nil", "undefined":
		return true
	}
	if strings.HasPrefix(value, "=") {
		return true // a comparison
	}
	if strings.TrimSpace(sep) == ":" && typeNameRe.MatchString(value) {
		return true // an annotation
	}
	spaced := sep != "" && strings.TrimLeft(sep, " \t\r\n") != sep
	if m := referenceRe.FindStringSubmatch(value); m != nil {
		ref := m[1]
		if ref == name[strings.LastIndex(name, ".")+1:] {
			return true
		}
		if spaced && strings.ContainsAny(ref, "_.") {
			for _, word := range secretKeyNames {
				if strings.Contains(strings.ToLower(ref), word) {
					return true
				}
			}
		}
	}
	call := callRe.FindStringSubmatch(value)
	if call == nil || !(spaced || strings.Contains(call[1], ".") || call[2] == "()") {
		return false
	}
	closing := "]"
	if strings.HasPrefix(call[2], "(") {
		closing = ")"
	}
	if !(strings.HasSuffix(value, "(") && rest == value) && !strings.Contains(rest, closing) {
		return false // an unclosed bracket on the line is a password with a bracket, not a call
	}
	for _, literal := range literalRe.FindAllStringSubmatch(rest, -1) {
		if !nameLiteralRe.MatchString(literal[1] + literal[2]) {
			return false
		}
	}
	return true
}

// codeAfterBearer says that what follows "Bearer " is source code or a placeholder, not a token.
func codeAfterBearer(rest string) bool {
	if rest == "" {
		return false
	}
	if strings.ContainsRune("{$<+%", rune(rest[0])) {
		return true
	}
	return (rest[0] == '"' || rest[0] == '\'') && (len(rest) == 1 || strings.ContainsRune(" \t\r\n\f\v+,)]};.%", rune(rest[1])))
}

// Secrets returns text with every recognised secret shape replaced by Marker.
func Secrets(text string) string {
	if text == "" {
		return text
	}
	result := text
	// a PEM block cut off before its END marker hides everything from its BEGIN marker on
	for _, m := range pemBeginRe.FindAllStringIndex(result, -1) {
		if !strings.Contains(result[m[1]:], "-----END") {
			result = result[:m[0]] + Marker
			break
		}
	}
	result = pemBlockRe.ReplaceAllString(result, Marker)
	bearer := result
	result = replaceAllWithoutLookbehind(bearerRe, bearer, func(m []int) string {
		if codeAfterBearer(bearer[m[2]:]) {
			return bearer[m[0]:m[1]]
		}
		return "Bearer " + Marker
	})
	result = basicAuthRe.ReplaceAllString(result, "${1}Basic "+Marker)
	result = replaceAllWithoutLookbehind(basicBareRe, result, func(m []int) string {
		if hasAny(group(result, m, 1), "0123456789+/=") {
			return "Basic " + Marker
		}
		return result[m[0]:m[1]]
	})
	result = cookieRe.ReplaceAllString(result, "${1}"+Marker)
	snapshot := result
	result = replaceAllWithoutLookbehind(skShapeRe, snapshot, func(m []int) string {
		if hasAny(group(snapshot, m, 1), "0123456789") {
			return Marker
		}
		return snapshot[m[0]:m[1]]
	})
	for _, shape := range tokenShapes {
		result = shape.ReplaceAllString(result, Marker)
	}
	for _, command := range commandSecretRes {
		result = command.ReplaceAllString(result, "${1}"+Marker)
	}
	result = querySecretRe.ReplaceAllString(result, "${1}"+Marker)
	prose := result
	result = replaceAllWithoutLookbehind(proseSecretRe, prose, func(m []int) string {
		value := group(prose, m, 2)
		if len(value) > 65 {
			value = value[:65]
		}
		if hasAny(value, "0123456789") {
			return group(prose, m, 1) + Marker
		}
		return prose[m[0]:m[1]]
	})
	userinfo := result
	result = replaceAll(urlTokenRe, userinfo, isSchemeChar, func(m []int) string { return group(userinfo, m, 1) + Marker + "@" })
	creds := result
	result = replaceAll(urlCredsRe, creds, isSchemeChar, func(m []int) string {
		return group(creds, m, 1) + group(creds, m, 2) + ":" + Marker + "@"
	})
	result = redactNested(result)
	result = jsonKeyValueRe.ReplaceAllString(result, "${1}"+Marker)
	kv := result
	result = replaceAll(keyValueRe, kv, isIdent, func(m []int) string {
		if m[10] >= 0 {
			end := m[10] + maxExpression
			if end > len(kv) {
				end = len(kv)
			}
			rest, _, _ := strings.Cut(kv[m[10]:end], "\n")
			if isSourceCode(group(kv, m, 2), group(kv, m, 3), group(kv, m, 5), rest) {
				return kv[m[0]:m[1]]
			}
		}
		return group(kv, m, 1) + Marker
	})
	flags := result
	result = replaceAll(flagValueRe, flags, isIdent, func(m []int) string { return group(flags, m, 1) + group(flags, m, 2) + Marker })
	return result
}

// replaceAllWithoutLookbehind is replaceAll for patterns that start with \b (they must see the text
// before the match, so the whole string is searched once with FindAll).
func replaceAllWithoutLookbehind(re *regexp.Regexp, s string, repl func(m []int) string) string {
	var out strings.Builder
	last := 0
	for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
		out.WriteString(s[last:m[0]])
		out.WriteString(repl(m))
		last = m[1]
	}
	out.WriteString(s[last:])
	return out.String()
}

// JSON applies Secrets to every string inside a JSON-like value (maps, slices, strings), and hides
// the value of any key whose name is a secret word when that value is a string or a number.
func JSON(value any) any {
	switch v := value.(type) {
	case string:
		return Secrets(v)
	case []string:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = Secrets(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = JSON(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			switch item.(type) {
			case string, float64, int, int64:
				if secretKeyFull.MatchString(key + ":") {
					out[key] = Marker
					continue
				}
			}
			out[key] = JSON(item)
		}
		return out
	default:
		return value
	}
}

// Lines applies Secrets across the whole joined text and splits it back, so a secret that spans
// several entries (a PEM block cut over two lines) is still recognised.
func Lines(lines []string) []string {
	if len(lines) == 0 {
		return []string{}
	}
	return strings.Split(Secrets(strings.Join(lines, "\n")), "\n")
}
