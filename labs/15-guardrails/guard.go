package main

import (
	"regexp"
	"strings"
)

// PIICategory identifies the shape of personal data detectPII recognizes.
type PIICategory string

const (
	PIICategoryCPF    PIICategory = "cpf"
	PIICategoryEmail  PIICategory = "email"
	PIICategoryPhone  PIICategory = "phone"
	PIICategoryAPIKey PIICategory = "api_key"
)

// PIIMatch is one occurrence of PII-shaped text that detectPII recognized.
type PIIMatch struct {
	Category PIICategory
	Value    string
}

var (
	// cpfRegex matches either the punctuated form (###.###.###-##) or 11
	// bare digits. Matching the shape alone is not enough to call it a
	// CPF — see isValidCPF below, which is what actually decides.
	cpfRegex = regexp.MustCompile(`\b\d{3}\.\d{3}\.\d{3}-\d{2}\b|\b\d{11}\b`)

	// emailRegex is an ordinary e-mail shape. Precision comes from
	// isInfraEmail, not from the regex — see the comment on
	// infraEmailSuffixes.
	emailRegex = regexp.MustCompile(`\b[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}\b`)

	// phoneRegex requires an explicit Brazilian formatting marker — a
	// "(DDD)" prefix or a "+55" country code — on purpose. Without that
	// requirement almost any "####-####" shaped token (a build number, a
	// port range, a Prometheus threshold) would be a false positive; with
	// it, a bare digit string can never be mistaken for a phone number.
	phoneRegex = regexp.MustCompile(`\(\d{2}\)\s?\d{4,5}-\d{4}|\+55\s?\d{2}\s?\d{4,5}-?\d{4}`)

	// apiKeyRegex only recognizes known, documented credential prefixes:
	// Google AI Studio ("AIza..." — the same shape as this repo's own
	// GOOGLE_API_KEY, see .env.example), OpenAI-style ("sk-...") and
	// GitHub personal access tokens ("ghp_..."). A generic "any long
	// random-looking string" regex would also flag UUIDs (session IDs)
	// and Kubernetes pod-hash suffixes, which this repo produces
	// constantly and are not credentials.
	apiKeyRegex = regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b|\bsk-[A-Za-z0-9]{20,}\b|\bghp_[A-Za-z0-9]{36}\b`)
)

// infraEmailSuffixes are domain suffixes this detector treats as
// service/infra addresses, not personal e-mail — e.g.
// "checkout-api@cluster.local" or "auth-gateway@auth-gateway.svc.cluster.local"
// (the shape of the service names in labs/01-tools/sre.go's serviceFleet,
// addressed the way a Kubernetes-internal alert route would). This is a
// deliberate simplification, not a guarantee: it will also miss a genuine
// personal e-mail that happens to end in one of these suffixes, and it will
// flag a service account hosted on an ordinary corporate domain. See the
// README's "regex is a first line, not a guarantee" section.
var infraEmailSuffixes = []string{".local", ".internal", ".svc", ".cluster.local"}

// detectPII scans text for CPF, e-mail, phone and API-key-shaped substrings.
// It is a pure function: no I/O, no agent.Context — the callback that wires
// it into BeforeModelCallback (main.go) is a thin adapter around this.
//
// detectPII is deliberately NOT exhaustive — see the README for what it
// misses (encoded/obfuscated PII, non-Brazilian formats, PII embedded in
// attachments the model never sees as text, and so on).
func detectPII(text string) []PIIMatch {
	var matches []PIIMatch

	for _, raw := range cpfRegex.FindAllString(text, -1) {
		digits := onlyDigits(raw)
		if isValidCPF(digits) {
			matches = append(matches, PIIMatch{Category: PIICategoryCPF, Value: raw})
		}
	}
	for _, raw := range emailRegex.FindAllString(text, -1) {
		if isInfraEmail(raw) {
			continue
		}
		matches = append(matches, PIIMatch{Category: PIICategoryEmail, Value: raw})
	}
	for _, raw := range phoneRegex.FindAllString(text, -1) {
		matches = append(matches, PIIMatch{Category: PIICategoryPhone, Value: raw})
	}
	for _, raw := range apiKeyRegex.FindAllString(text, -1) {
		matches = append(matches, PIIMatch{Category: PIICategoryAPIKey, Value: raw})
	}

	return matches
}

// onlyDigits strips everything but ASCII digits, e.g. "111.444.777-35" ->
// "11144477735".
func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isInfraEmail reports whether email's domain matches one of
// infraEmailSuffixes.
func isInfraEmail(email string) bool {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	for _, suffix := range infraEmailSuffixes {
		if strings.HasSuffix(domain, suffix) {
			return true
		}
	}
	return false
}

// isValidCPF implements the standard Brazilian CPF check-digit algorithm:
// two check digits, each a weighted sum of the preceding digits mod 11. This
// is what turns "any 11 digits" into "an 11-digit string that could actually
// be a CPF" — a ticket number, a phone number without formatting, or any
// other coincidentally-11-digit string fails the checksum in all but ~1% of
// cases (2 check digits, ~100 possible values each) and is correctly not
// flagged. The all-repeated-digits case ("00000000000", "11111111111", ...)
// is rejected explicitly because it passes the checksum arithmetic but is
// never a real, issued CPF.
func isValidCPF(digits string) bool {
	if len(digits) != 11 {
		return false
	}
	allSame := true
	for i := 1; i < len(digits); i++ {
		if digits[i] != digits[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return false
	}

	nums := make([]int, 11)
	for i, r := range digits {
		nums[i] = int(r - '0')
	}

	if cpfCheckDigit(nums[:9], 10) != nums[9] {
		return false
	}
	return cpfCheckDigit(nums[:10], 11) == nums[10]
}

// cpfCheckDigit computes one CPF check digit: weight the input digits
// starting at firstWeight and counting down by 1, sum, take mod 11, and map
// remainders below 2 to 0 (otherwise 11-remainder).
func cpfCheckDigit(nums []int, firstWeight int) int {
	sum := 0
	weight := firstWeight
	for _, n := range nums {
		sum += n * weight
		weight--
	}
	rem := sum % 11
	if rem < 2 {
		return 0
	}
	return 11 - rem
}
