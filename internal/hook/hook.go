package hook

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/textproto"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/invopop/yaml"
	secure "github.com/soulteary/secure-kit/v2"
	"github.com/soulteary/webhook/internal/logger"
)

// Constants used to specify the parameter source
const (
	SourceHeader         string = "header"
	SourceQuery          string = "url"
	SourceQueryAlias     string = "query"
	SourcePayload        string = "payload"
	SourceRawRequestBody string = "raw-request-body"
	SourceRequest        string = "request"
	SourceString         string = "string"
	SourceEntirePayload  string = "entire-payload"
	SourceEntireQuery    string = "entire-query"
	SourceEntireHeaders  string = "entire-headers"
)

const (
	// EnvNamespace is the prefix used for passing arguments into the command
	// environment.
	EnvNamespace string = "HOOK_"
)

// ParameterNodeError describes an error walking a parameter node.
type ParameterNodeError struct {
	Key string
}

func (e *ParameterNodeError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("parameter node not found: %s", e.Key)
}

// IsParameterNodeError returns whether err is of type ParameterNodeError.
func IsParameterNodeError(err error) bool {
	switch err.(type) {
	case *ParameterNodeError:
		return true
	default:
		return false
	}
}

// SignatureError describes an invalid payload signature passed to Hook.
type SignatureError struct {
	Signature  string
	Signatures []string

	EmptyPayload bool
}

func (e *SignatureError) Error() string {
	if e == nil {
		return "<nil>"
	}

	var empty string
	if e.EmptyPayload {
		empty = " on empty payload"
	}

	if e.Signatures != nil {
		return fmt.Sprintf("invalid payload signatures %s%s", e.Signatures, empty)
	}

	return fmt.Sprintf("invalid payload signature %s%s", e.Signature, empty)
}

// IsSignatureError returns whether err is of type SignatureError.
func IsSignatureError(err error) bool {
	switch err.(type) {
	case *SignatureError:
		return true
	default:
		return false
	}
}

// ArgumentError describes an invalid argument passed to Hook.
type ArgumentError struct {
	Argument Argument
}

func (e *ArgumentError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("couldn't retrieve argument for %+v", e.Argument)
}

// SourceError describes an invalid source passed to Hook.
type SourceError struct {
	Argument Argument
}

func (e *SourceError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("invalid source for argument %+v", e.Argument)
}

// ParseError describes an error parsing user input.
type ParseError struct {
	Err error
}

func (e *ParseError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return e.Err.Error()
}

// ExtractCommaSeparatedValues will extract the values matching the key.
func ExtractCommaSeparatedValues(source, prefix string) []string {
	parts := strings.Split(source, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, prefix) {
			values = append(values, strings.TrimPrefix(part, prefix))
		}
	}

	return values
}

// ExtractSignatures will extract all the signatures from the source.
// This function delegates to secure-kit's ExtractSignatures for consistent behavior.
func ExtractSignatures(source, prefix string) []string {
	return secure.ExtractSignatures(source, prefix)
}

// CheckPayloadSignature calculates and verifies SHA1 signature of the given payload
// using secure-kit's HMAC verifier with constant-time comparison.
func CheckPayloadSignature(payload []byte, secret, signature string) (string, error) {
	if secret == "" {
		return "", errors.New("signature validation secret can not be empty")
	}

	// Create HMAC verifier using secure-kit
	verifier := secure.NewHMACVerifier(secure.HMACSHA1, secret)

	// Extract and verify signatures
	signatures := ExtractSignatures(signature, "sha1=")
	valid, actualMAC := verifier.VerifyAny(payload, signatures)

	if valid {
		return actualMAC, nil
	}

	e := &SignatureError{Signatures: signatures}
	if len(payload) == 0 {
		e.EmptyPayload = true
	}
	return actualMAC, e
}

// CheckPayloadSignature256 calculates and verifies SHA256 signature of the given payload
// using secure-kit's HMAC verifier with constant-time comparison.
func CheckPayloadSignature256(payload []byte, secret, signature string) (string, error) {
	if secret == "" {
		return "", errors.New("signature validation secret can not be empty")
	}

	// Create HMAC verifier using secure-kit
	verifier := secure.NewHMACVerifier(secure.HMACSHA256, secret)

	// Extract and verify signatures
	signatures := ExtractSignatures(signature, "sha256=")
	valid, actualMAC := verifier.VerifyAny(payload, signatures)

	if valid {
		return actualMAC, nil
	}

	e := &SignatureError{Signatures: signatures}
	if len(payload) == 0 {
		e.EmptyPayload = true
	}
	return actualMAC, e
}

// CheckPayloadSignature512 calculates and verifies SHA512 signature of the given payload
// using secure-kit's HMAC verifier with constant-time comparison.
func CheckPayloadSignature512(payload []byte, secret, signature string) (string, error) {
	if secret == "" {
		return "", errors.New("signature validation secret can not be empty")
	}

	// Create HMAC verifier using secure-kit
	verifier := secure.NewHMACVerifier(secure.HMACSHA512, secret)

	// Extract and verify signatures
	signatures := ExtractSignatures(signature, "sha512=")
	valid, actualMAC := verifier.VerifyAny(payload, signatures)

	if valid {
		return actualMAC, nil
	}

	e := &SignatureError{Signatures: signatures}
	if len(payload) == 0 {
		e.EmptyPayload = true
	}
	return actualMAC, e
}

// CheckMSTeamsSignature verifies MS Teams webhook signatures using secure-kit.
// MS Teams uses base64-encoded HMAC-SHA256 signatures.
func CheckMSTeamsSignature(r *Request, signingKey string) (bool, error) {
	if r.Headers == nil {
		return false, nil
	}

	// Check if the signing key is valid
	if signingKey == "" {
		return false, errors.New("signature validation key can not be empty")
	}
	secret, err := base64.StdEncoding.DecodeString(signingKey)
	if err != nil {
		return false, errors.New("signature validation key must be valid base64")
	}

	// Check if a valid HMAC header was provided
	authorization, ok := r.Headers["Authorization"].(string)
	if !ok {
		return false, nil
	}
	headerParts := strings.SplitN(authorization, " ", 2)
	if len(headerParts) != 2 || headerParts[0] != "HMAC" {
		return false, errors.New("malformed 'Authorization' header")
	}
	providedSignature := headerParts[1]

	// Use secure-kit for HMAC verification with base64 encoding
	verifier := secure.NewHMACVerifierFromBytes(secure.HMACSHA256, secret)
	if !verifier.VerifyBase64(r.Body, providedSignature) {
		return false, &SignatureError{Signature: providedSignature}
	}
	return true, nil
}

// CheckScalrSignature verifies Scalr webhook signatures using secure-kit.
// Scalr uses HMAC-SHA1 with the body and date header combined.
func CheckScalrSignature(r *Request, signingKey string, checkDate bool) (bool, error) {
	if r.Headers == nil {
		return false, nil
	}

	// Check for the signature and date headers
	providedSignature, ok := r.Headers["X-Signature"].(string)
	if !ok {
		return false, nil
	}
	dateHeader, ok := r.Headers["Date"].(string)
	if !ok {
		return false, nil
	}
	if signingKey == "" {
		return false, errors.New("signature validation signing key can not be empty")
	}

	// Scalr combines body + date for signature, use secure-kit for HMAC.
	// Build a fresh slice: appending to r.Body could write into its spare capacity.
	combinedPayload := make([]byte, 0, len(r.Body)+len(dateHeader))
	combinedPayload = append(combinedPayload, r.Body...)
	combinedPayload = append(combinedPayload, dateHeader...)
	expectedSignature := secure.ComputeHMACSHA1(combinedPayload, signingKey)

	// Use constant-time comparison from secure-kit
	if !secure.ConstantTimeEqual(providedSignature, expectedSignature) {
		return false, &SignatureError{Signature: providedSignature}
	}

	if !checkDate {
		return true, nil
	}

	// Example format: Fri 08 Sep 2017 11:24:32 UTC
	date, err := time.Parse("Mon 02 Jan 2006 15:04:05 MST", dateHeader)
	if err != nil {
		return false, err
	}
	now := time.Now()
	delta := math.Abs(now.Sub(date).Seconds())

	if delta > 300 {
		return false, &SignatureError{Signature: "outdated"}
	}
	return true, nil
}

// CheckIPWhitelist makes sure the provided remote address (of the form IP:port) falls within the provided IP range
// (in CIDR form or a single IP address).
func CheckIPWhitelist(remoteAddr, ipRange string) (bool, error) {
	// Extract IP address from remote address.

	// IPv6 addresses will likely be surrounded by [].
	ip := strings.Trim(remoteAddr, " []")

	if i := strings.LastIndex(ip, ":"); i != -1 {
		ip = ip[:i]
		ip = strings.Trim(ip, " []")
	}

	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false, fmt.Errorf("invalid IP address found in remote address '%s'", remoteAddr)
	}

	for _, r := range strings.Fields(ipRange) {
		// Extract IP range in CIDR form. If a single IP address is provided, turn it into CIDR form.
		if !strings.Contains(r, "/") {
			// The prefix length follows the entry's own address family, so a
			// list mixing IPv4 and IPv6 entries works for clients of either.
			entryIP := net.ParseIP(r)
			if entryIP == nil {
				return false, fmt.Errorf("invalid IP address '%s' in ip-whitelist", r)
			}
			if entryIP.To4() != nil {
				r += "/32" // IPv4
			} else {
				r += "/128" // IPv6
			}
		}

		_, cidr, err := net.ParseCIDR(r)
		if err != nil {
			return false, err
		}

		if cidr.Contains(parsedIP) {
			return true, nil
		}
	}

	return false, nil
}

// ReplaceParameter replaces parameter value with the passed value in the passed map
// (please note you should pass pointer to the map, because we're modifying it)
// based on the passed string
func ReplaceParameter(s string, params, value interface{}) bool {
	if mapPtr, ok := params.(*map[string]interface{}); ok {
		if mapPtr == nil {
			return false
		}
		params = *mapPtr
	}

	switch node := params.(type) {
	case []interface{}:
		p := strings.SplitN(s, ".", 2)
		index, err := strconv.ParseUint(p[0], 10, 64)
		if err != nil || index >= uint64(len(node)) {
			return false
		}
		if len(p) == 1 {
			node[index] = value
			return true
		}
		return ReplaceParameter(p[1], node[index], value)

	case map[string]interface{}:
		if node == nil {
			return false
		}
		// Raw key first, so keys that contain dots keep working.
		if _, ok := node[s]; ok {
			node[s] = value
			return true
		}
		if p := strings.SplitN(s, ".", 2); len(p) > 1 {
			if pValue, ok := node[p[0]]; ok {
				return ReplaceParameter(p[1], pValue, value)
			}
		}
	}

	return false
}

// GetParameter extracts interface{} value based on the passed string
func GetParameter(s string, params interface{}) (interface{}, error) {
	if params == nil {
		return nil, errors.New("no parameters")
	}

	paramsValue := reflect.ValueOf(params)

	switch paramsValue.Kind() {
	case reflect.Slice:
		paramsValueSliceLength := paramsValue.Len()
		if paramsValueSliceLength == 0 {
			return nil, &ParameterNodeError{s}
		}

		// Check if we need to traverse deeper
		if p := strings.SplitN(s, ".", 2); len(p) > 1 {
			index, err := strconv.ParseUint(p[0], 10, 64)
			if err != nil || index > math.MaxInt || int(index) >= paramsValueSliceLength {
				return nil, &ParameterNodeError{s}
			}
			items, ok := params.([]interface{})
			if !ok {
				return nil, &ParameterNodeError{s}
			}
			return GetParameter(p[1], items[index])
		}

		// Direct index access
		index, err := strconv.ParseUint(s, 10, 64)
		if err != nil || index > math.MaxInt || int(index) >= paramsValueSliceLength {
			return nil, &ParameterNodeError{s}
		}
		items, ok := params.([]interface{})
		if !ok {
			return nil, &ParameterNodeError{s}
		}
		return items[index], nil

	case reflect.Map:
		paramsMap, ok := params.(map[string]interface{})
		if !ok {
			return nil, &ParameterNodeError{s}
		}
		// Check for raw key
		if v, ok := paramsMap[s]; ok {
			return v, nil
		}

		// Check for dotted references
		p := strings.Split(s, ".")
		var refBuilder strings.Builder
		for i := range p {
			if i > 0 {
				refBuilder.WriteByte('.')
			}
			refBuilder.WriteString(p[i])
			ref := refBuilder.String()
			if pValue, ok := paramsMap[ref]; ok {
				if i == len(p)-1 {
					return pValue, nil
				}
				// Build remaining path for recursive call
				var remainingBuilder strings.Builder
				for j := i + 1; j < len(p); j++ {
					if j > i+1 {
						remainingBuilder.WriteByte('.')
					}
					remainingBuilder.WriteString(p[j])
				}
				return GetParameter(remainingBuilder.String(), pValue)
			}
		}
	}

	return nil, &ParameterNodeError{s}
}

// ExtractParameterAsString extracts value from interface{} as string based on
// the passed string.  Complex data types are rendered as JSON instead of the Go
// Stringer format.
func ExtractParameterAsString(s string, params interface{}) (string, error) {
	pValue, err := GetParameter(s, params)
	if err != nil {
		return "", err
	}

	switch v := reflect.ValueOf(pValue); v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice:
		r, err := json.Marshal(pValue)
		if err != nil {
			return "", err
		}

		return string(r), nil

	default:
		return fmt.Sprintf("%v", pValue), nil
	}
}

// Argument type specifies the parameter key name and the source it should
// be extracted from
type Argument struct {
	Source       string `json:"source,omitempty"`
	Name         string `json:"name,omitempty"`
	EnvName      string `json:"envname,omitempty"`
	Base64Decode bool   `json:"base64decode,omitempty"`
}

// Get Argument method returns the value for the Argument's key name
// based on the Argument's source
func (ha *Argument) Get(r *Request) (string, error) {
	var source *map[string]interface{}
	key := ha.Name

	switch ha.Source {
	case SourceHeader:
		source = &r.Headers
		key = textproto.CanonicalMIMEHeaderKey(ha.Name)

	case SourceQuery, SourceQueryAlias:
		source = &r.Query

	case SourcePayload:
		source = &r.Payload

	case SourceString:
		return ha.Name, nil

	case SourceRawRequestBody:
		return string(r.Body), nil

	case SourceRequest:
		if r == nil || r.RawRequest == nil {
			return "", errors.New("request is nil")
		}

		switch strings.ToLower(ha.Name) {
		case "remote-addr":
			return r.RawRequest.RemoteAddr, nil
		case "method":
			return r.RawRequest.Method, nil
		default:
			return "", fmt.Errorf("unsupported request key: %q", ha.Name)
		}

	case SourceEntirePayload:
		res, err := json.Marshal(&r.Payload)
		if err != nil {
			return "", err
		}

		return string(res), nil

	case SourceEntireHeaders:
		res, err := json.Marshal(&r.Headers)
		if err != nil {
			return "", err
		}

		return string(res), nil

	case SourceEntireQuery:
		res, err := json.Marshal(&r.Query)
		if err != nil {
			return "", err
		}

		return string(res), nil
	}

	if source != nil {
		return ExtractParameterAsString(key, *source)
	}

	return "", errors.New("no source for value retrieval")
}

// Header is a structure containing header name and it's value
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ResponseHeaders is a slice of Header objects
type ResponseHeaders []Header

func (h *ResponseHeaders) String() string {
	// a 'hack' to display name=value in flag usage listing
	if len(*h) == 0 {
		return "name=value"
	}

	result := make([]string, len(*h))

	for idx, responseHeader := range *h {
		result[idx] = fmt.Sprintf("%s=%s", responseHeader.Name, responseHeader.Value)
	}

	return strings.Join(result, ", ")
}

// Set method appends new Header object from header=value notation
func (h *ResponseHeaders) Set(value string) error {
	splitResult := strings.SplitN(value, "=", 2)

	if len(splitResult) != 2 {
		return errors.New("header flag must be in name=value format")
	}

	*h = append(*h, Header{Name: splitResult[0], Value: splitResult[1]})
	return nil
}

// HooksFiles is a slice of String
type HooksFiles []string

func (h *HooksFiles) String() string {
	if len(*h) == 0 {
		return "hooks.json"
	}

	return strings.Join(*h, ", ")
}

// Set method appends new string
func (h *HooksFiles) Set(value string) error {
	*h = append(*h, value)
	return nil
}

// Hook type is a structure containing details for a single hook
type Hook struct {
	ID                                  string          `json:"id,omitempty"`
	ExecuteCommand                      string          `json:"execute-command,omitempty"`
	CommandWorkingDirectory             string          `json:"command-working-directory,omitempty"`
	ResponseMessage                     string          `json:"response-message,omitempty"`
	ResponseHeaders                     ResponseHeaders `json:"response-headers,omitempty"`
	CaptureCommandOutput                bool            `json:"include-command-output-in-response,omitempty"`
	StreamCommandOutput                 bool            `json:"stream-command-output,omitempty"`
	CaptureCommandOutputOnError         bool            `json:"include-command-output-in-response-on-error,omitempty"`
	PassEnvironmentToCommand            []Argument      `json:"pass-environment-to-command,omitempty"`
	PassArgumentsToCommand              []Argument      `json:"pass-arguments-to-command,omitempty"`
	PassFileToCommand                   []Argument      `json:"pass-file-to-command,omitempty"`
	JSONStringParameters                []Argument      `json:"parse-parameters-as-json,omitempty"`
	TriggerRule                         *Rules          `json:"trigger-rule,omitempty"`
	TriggerRuleMismatchHttpResponseCode int             `json:"trigger-rule-mismatch-http-response-code,omitempty"`
	TriggerSignatureSoftFailures        bool            `json:"trigger-signature-soft-failures,omitempty"`
	IncomingPayloadContentType          string          `json:"incoming-payload-content-type,omitempty"`
	SuccessHttpResponseCode             int             `json:"success-http-response-code,omitempty"`
	HTTPMethods                         []string        `json:"http-methods"`
}

// ParseJSONParameters decodes specified arguments to JSON objects and replaces the
// string with the newly created object
func (h *Hook) ParseJSONParameters(r *Request) []error {
	if len(h.JSONStringParameters) == 0 {
		return nil
	}

	var errs []error
	for i := range h.JSONStringParameters {
		arg, err := h.JSONStringParameters[i].Get(r)
		if err != nil {
			errs = append(errs, &ArgumentError{h.JSONStringParameters[i]})
			continue
		}

		var newArg map[string]interface{}
		decoder := json.NewDecoder(strings.NewReader(arg))
		decoder.UseNumber()

		if err := decoder.Decode(&newArg); err != nil {
			errs = append(errs, &ParseError{err})
			continue
		}

		var source *map[string]interface{}
		key := h.JSONStringParameters[i].Name

		switch h.JSONStringParameters[i].Source {
		case SourceHeader:
			source = &r.Headers
			key = textproto.CanonicalMIMEHeaderKey(key)
		case SourcePayload:
			source = &r.Payload
		case SourceQuery, SourceQueryAlias:
			source = &r.Query
		default:
			errs = append(errs, &SourceError{h.JSONStringParameters[i]})
			continue
		}

		if source != nil {
			ReplaceParameter(key, source, newArg)
		}
	}

	return errs
}

// ExtractCommandArguments creates a list of arguments, based on the
// PassArgumentsToCommand property that is ready to be used with exec.Command()
func (h *Hook) ExtractCommandArguments(r *Request) ([]string, []error) {
	args := make([]string, 0, 1+len(h.PassArgumentsToCommand))
	args = append(args, h.ExecuteCommand)

	var errs []error
	for i := range h.PassArgumentsToCommand {
		arg, err := h.PassArgumentsToCommand[i].Get(r)
		if err != nil {
			args = append(args, "")
			errs = append(errs, &ArgumentError{h.PassArgumentsToCommand[i]})
			continue
		}
		args = append(args, arg)
	}

	return args, errs
}

// ExtractCommandArgumentsForEnv creates a list of arguments in key=value
// format, based on the PassEnvironmentToCommand property that is ready to be used
// with exec.Command().
func (h *Hook) ExtractCommandArgumentsForEnv(r *Request) ([]string, []error) {
	args := make([]string, 0, len(h.PassEnvironmentToCommand))
	var errs []error

	for i := range h.PassEnvironmentToCommand {
		arg, err := h.PassEnvironmentToCommand[i].Get(r)
		if err != nil {
			errs = append(errs, &ArgumentError{h.PassEnvironmentToCommand[i]})
			continue
		}

		envName := h.PassEnvironmentToCommand[i].EnvName
		if envName == "" {
			envName = EnvNamespace + h.PassEnvironmentToCommand[i].Name
		}
		args = append(args, envName+"="+arg)
	}

	return args, errs
}

// FileParameter describes a pass-file-to-command instance to be stored as file
type FileParameter struct {
	File    *os.File
	EnvName string
	Data    []byte
}

// ExtractCommandArgumentsForFile creates a list of arguments in key=value
// format, based on the PassFileToCommand property that is ready to be used
// with exec.Command().
func (h *Hook) ExtractCommandArgumentsForFile(r *Request) ([]FileParameter, []error) {
	args := make([]FileParameter, 0, len(h.PassFileToCommand))
	var errs []error

	for i := range h.PassFileToCommand {
		arg, err := h.PassFileToCommand[i].Get(r)
		if err != nil {
			errs = append(errs, &ArgumentError{h.PassFileToCommand[i]})
			continue
		}

		envName := h.PassFileToCommand[i].EnvName
		if envName == "" {
			envName = EnvNamespace + strings.ToUpper(h.PassFileToCommand[i].Name)
			// 不回写 h：Hook 被并发请求共享，写入会造成数据竞争
			logger.Debugf("no ENVVAR name specified, falling back to [%s]", envName)
		}

		var fileContent []byte
		if h.PassFileToCommand[i].Base64Decode {
			dec, err := base64.StdEncoding.DecodeString(arg)
			if err != nil {
				logger.Errorf("error decoding base64 string for hook %s (parameter: %s, arg_length: %d): %v", h.ID, h.PassFileToCommand[i].Name, len(arg), err)
				errs = append(errs, fmt.Errorf("base64 decode error for parameter %s: %w", h.PassFileToCommand[i].Name, err))
				continue
			}
			fileContent = dec
		} else {
			fileContent = []byte(arg)
		}

		args = append(args, FileParameter{EnvName: envName, Data: fileContent})
	}

	return args, errs
}

// Hooks is an array of Hook objects
type Hooks []Hook

// LoadFromFile attempts to load hooks from the specified file, which
// can be either JSON or YAML.  The asTemplate parameter causes the file
// contents to be parsed as a Go text/template prior to unmarshalling.
func (h *Hooks) LoadFromFile(path string, asTemplate bool) error {
	return h.LoadFromFileWithOptions(path, asTemplate, false)
}

// LoadFromFileStrict loads a hook file and rejects fields that are not part of
// the hook configuration contract. This catches misspelled keys before the
// server starts while LoadFromFile remains backward compatible.
func (h *Hooks) LoadFromFileStrict(path string, asTemplate bool) error {
	return h.LoadFromFileWithOptions(path, asTemplate, true)
}

// LoadFromFileWithOptions loads hooks from JSON or YAML. When strict is true,
// unknown object fields are rejected at every nesting level.
func (h *Hooks) LoadFromFileWithOptions(path string, asTemplate, strict bool) error {
	return h.loadFromFileWithOptions(path, asTemplate, strict, strict)
}

// LoadFromFileForValidation loads hooks compatibly while rejecting invalid
// HTTP method values before normalization. Unknown fields remain accepted.
func (h *Hooks) LoadFromFileForValidation(path string, asTemplate bool) error {
	return h.loadFromFileWithOptions(path, asTemplate, false, true)
}

func (h *Hooks) loadFromFileWithOptions(path string, asTemplate, strict, validateMethods bool) error {
	if path == "" {
		return nil
	}

	// parse hook file for hooks
	file, e := os.ReadFile(filepath.Clean(path))

	if e != nil {
		return e
	}

	if asTemplate {
		tmpl, err := template.New("hooks").Funcs(templateFunctions()).Parse(string(file))
		if err != nil {
			return err
		}

		var buf bytes.Buffer

		err = tmpl.Execute(&buf, nil)
		if err != nil {
			return err
		}

		file = buf.Bytes()
	}

	var err error
	if strict {
		jsonFile, conversionErr := yaml.YAMLToJSON(file)
		if conversionErr != nil {
			return conversionErr
		}
		decoder := json.NewDecoder(bytes.NewReader(jsonFile))
		decoder.DisallowUnknownFields()
		err = decoder.Decode(h)
		if err == nil {
			var extra any
			if extraErr := decoder.Decode(&extra); extraErr != io.EOF {
				if extraErr == nil {
					err = errors.New("hook file contains multiple JSON values")
				} else {
					err = extraErr
				}
			}
		}
	} else {
		err = yaml.Unmarshal(file, h)
	}
	if err != nil {
		return err
	}

	if validateMethods {
		for i := range *h {
			for _, method := range (*h)[i].HTTPMethods {
				if _, valid := normalizeHTTPMethod(method); !valid {
					return fmt.Errorf("hook %q has invalid HTTP method %q", (*h)[i].ID, method)
				}
			}
		}
	}

	// 清理和验证所有 hook 的 HTTP 方法
	for i := range *h {
		(*h)[i].SanitizeHTTPMethods()
	}

	return nil
}

var validHTTPMethods = map[string]bool{
	"GET":     true,
	"POST":    true,
	"PUT":     true,
	"PATCH":   true,
	"DELETE":  true,
	"HEAD":    true,
	"OPTIONS": true,
	"CONNECT": true,
	"TRACE":   true,
}

func normalizeHTTPMethod(method string) (string, bool) {
	cleaned := strings.ToUpper(strings.TrimSpace(method))
	return cleaned, cleaned != "" && validHTTPMethods[cleaned]
}

// IsValidHTTPMethod reports whether method is one of the HTTP methods accepted
// by hook and global method allowlists.
func IsValidHTTPMethod(method string) bool {
	_, valid := normalizeHTTPMethod(method)
	return valid
}

// SanitizeHTTPMethods 清理和验证 HTTP 方法，移除空白字符并转换为大写
// 同时移除重复的方法和无效的方法
func (h *Hook) SanitizeHTTPMethods() {
	if len(h.HTTPMethods) == 0 {
		return
	}

	// 使用 map 去重并清理
	seen := make(map[string]bool)
	sanitized := make([]string, 0, len(h.HTTPMethods))

	for _, method := range h.HTTPMethods {
		// 清理：去除空白字符并转换为大写
		cleaned, valid := normalizeHTTPMethod(method)
		if !valid {
			logger.Warnf("invalid HTTP method '%s' for hook %s, ignoring", method, h.ID)
			continue
		}

		// 去重
		if !seen[cleaned] {
			seen[cleaned] = true
			sanitized = append(sanitized, cleaned)
		}
	}

	h.HTTPMethods = sanitized
}

// Append appends hooks unless the new hooks contain a hook with an ID that already exists
func (h *Hooks) Append(other *Hooks) error {
	for _, hook := range *other {
		if h.Match(hook.ID) != nil {
			return fmt.Errorf("hook with ID %s is already defined", hook.ID)
		}

		*h = append(*h, hook)
	}

	return nil
}

// Match iterates through Hooks and returns first one that matches the given ID,
// if no hook matches the given ID, nil is returned
func (h *Hooks) Match(id string) *Hook {
	for i := range *h {
		if (*h)[i].ID == id {
			return &(*h)[i]
		}
	}

	return nil
}

// Rules is a structure that contains one of the valid rule types
type Rules struct {
	And   *AndRule   `json:"and,omitempty"`
	Or    *OrRule    `json:"or,omitempty"`
	Not   *NotRule   `json:"not,omitempty"`
	Match *MatchRule `json:"match,omitempty"`
}

// Evaluate finds the first rule property that is not nil and returns the value
// it evaluates to
func (r Rules) Evaluate(req *Request) (bool, error) {
	switch {
	case r.And != nil:
		return r.And.Evaluate(req)
	case r.Or != nil:
		return r.Or.Evaluate(req)
	case r.Not != nil:
		return r.Not.Evaluate(req)
	case r.Match != nil:
		return r.Match.Evaluate(req)
	}

	return false, nil
}

// AndRule will evaluate to true if and only if all of the ChildRules evaluate to true
type AndRule []Rules

// Evaluate AndRule will return true if and only if all of ChildRules evaluate to true
func (r AndRule) Evaluate(req *Request) (bool, error) {
	res := true

	for _, v := range r {
		rv, err := v.Evaluate(req)
		if err != nil {
			return false, err
		}

		res = res && rv
		if !res {
			return res, nil
		}
	}

	return res, nil
}

// OrRule will evaluate to true if any of the ChildRules evaluate to true
type OrRule []Rules

// Evaluate OrRule will return true if any of ChildRules evaluate to true
func (r OrRule) Evaluate(req *Request) (bool, error) {
	res := false
	var parameterErr error

	for _, v := range r {
		rv, err := v.Evaluate(req)
		if err != nil {
			if IsParameterNodeError(err) {
				// A branch that cannot resolve its parameter must not count as a
				// match. If no other branch matches, return the lookup error so an
				// enclosing not() fails closed.
				if parameterErr == nil {
					parameterErr = err
				}
				continue
			}
			if !req.AllowSignatureErrors || !IsSignatureError(err) {
				return false, err
			}
		}

		res = res || rv
		if res {
			return res, nil
		}
	}

	if parameterErr != nil {
		return false, parameterErr
	}

	return false, nil
}

// NotRule will evaluate to true if any and only if the ChildRule evaluates to false
type NotRule Rules

// Evaluate NotRule will return true if and only if ChildRule evaluates to false
func (r NotRule) Evaluate(req *Request) (bool, error) {
	rv, err := Rules(r).Evaluate(req)
	// A parameter that cannot be resolved is not a "false" sub-rule result:
	// inverting the lookup error would turn it into "true" and let the hook
	// fire when the parameter is absent. Fail closed instead.
	if IsParameterNodeError(err) {
		return false, err
	}
	return !rv, err
}

// regexCache 缓存编译后的正则表达式，避免重复编译
var regexCache sync.Map // map[string]*regexp.Regexp

// getCompiledRegex 获取或编译正则表达式，使用缓存提高性能
func getCompiledRegex(pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, errors.New("empty regex pattern")
	}

	// 尝试从缓存获取
	if cached, ok := regexCache.Load(pattern); ok {
		return cached.(*regexp.Regexp), nil
	}

	// 编译正则表达式
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}

	// 存储到缓存
	regexCache.Store(pattern, re)
	return re, nil
}

// MatchRule will evaluate to true based on the type
type MatchRule struct {
	Type      string   `json:"type,omitempty"`
	Regex     string   `json:"regex,omitempty"`
	Secret    string   `json:"secret,omitempty"`
	Value     string   `json:"value,omitempty"`
	Parameter Argument `json:"parameter,omitempty"`
	IPRange   string   `json:"ip-range,omitempty"`
}

// Constants for the MatchRule type
const (
	MatchValue       string = "value"
	MatchRegex       string = "regex"
	MatchHMACSHA1    string = "payload-hmac-sha1"
	MatchHMACSHA256  string = "payload-hmac-sha256"
	MatchHMACSHA512  string = "payload-hmac-sha512"
	MatchHashSHA1    string = "payload-hash-sha1"
	MatchHashSHA256  string = "payload-hash-sha256"
	MatchHashSHA512  string = "payload-hash-sha512"
	IPWhitelist      string = "ip-whitelist"
	ScalrSignature   string = "scalr-signature"
	MSTeamsSignature string = "msteams-signature"
)

// Evaluate MatchRule will return based on the type
func (r MatchRule) Evaluate(req *Request) (bool, error) {
	if r.Type == IPWhitelist {
		return CheckIPWhitelist(req.RawRequest.RemoteAddr, r.IPRange)
	}
	if r.Type == ScalrSignature {
		return CheckScalrSignature(req, r.Secret, true)
	}
	if r.Type == MSTeamsSignature {
		return CheckMSTeamsSignature(req, r.Secret)
	}

	arg, err := r.Parameter.Get(req)
	if err == nil {
		switch r.Type {
		case MatchValue:
			// 空的期望值几乎总是配置错误（例如模板里的 getenv 读到未设置的环境变量）。
			// 若放行，任何人提交空参数即可通过校验，因此一律视为不匹配。
			if r.Value == "" {
				logger.Warn(`warn: match rule of type "value" has an empty value and never matches; check the hook configuration (use getenvRequired for secrets from the environment)`)
				return false, nil
			}
			return compare(arg, r.Value), nil
		case MatchRegex:
			re, err := getCompiledRegex(r.Regex)
			if err != nil {
				return false, err
			}
			return re.MatchString(arg), nil
		case MatchHashSHA1:
			logger.Warn(`warn: use of deprecated option payload-hash-sha1; use payload-hmac-sha1 instead`)
			fallthrough
		case MatchHMACSHA1:
			_, err := CheckPayloadSignature(req.Body, r.Secret, arg)
			return err == nil, err
		case MatchHashSHA256:
			logger.Warn(`warn: use of deprecated option payload-hash-sha256: use payload-hmac-sha256 instead`)
			fallthrough
		case MatchHMACSHA256:
			_, err := CheckPayloadSignature256(req.Body, r.Secret, arg)
			return err == nil, err
		case MatchHashSHA512:
			logger.Warn(`warn: use of deprecated option payload-hash-sha512: use payload-hmac-sha512 instead`)
			fallthrough
		case MatchHMACSHA512:
			_, err := CheckPayloadSignature512(req.Body, r.Secret, arg)
			return err == nil, err
		}
	}
	return false, err
}

// compare is a helper function for constant time string comparisons.
// Uses secure-kit's ConstantTimeEqual for consistent timing behavior.
func compare(a, b string) bool {
	return secure.ConstantTimeEqual(a, b)
}

// getenv provides a template function to retrieve OS environment variables.
func getenv(s string) string {
	return os.Getenv(s)
}

func getenvRequired(s string) (string, error) {
	value := os.Getenv(s)
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("required environment variable %s is empty", s)
	}
	return value, nil
}
