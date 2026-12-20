package backup

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Credentials struct {
	AccessKeyID     string
	SecretAccessKey string
	Region          string
	Service         string
}

const amzDateFormat = "20060102T150405Z"

func Sign(req *http.Request, payloadSHA256 string, c Credentials, at time.Time) {
	at = at.UTC()
	amzDate := at.Format(amzDateFormat)
	day := at.Format("20060102")
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadSHA256)

	signedHeaders, canonicalHeaders := canonicalize(req)
	canonicalRequest := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.Query().Encode(),
		canonicalHeaders,
		signedHeaders,
		payloadSHA256,
	}, "\n")
	signature, scope := c.signature(canonicalRequest, amzDate, day)

	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.AccessKeyID+"/"+scope+
		", SignedHeaders="+signedHeaders+", Signature="+signature)
}

func (c Credentials) scope(day string) string {
	return strings.Join([]string{day, c.Region, c.Service, "aws4_request"}, "/")
}

func (c Credentials) signature(canonicalRequest, amzDate, day string) (signature, scope string) {
	scope = c.scope(day)
	stringToSign := strings.Join([]string{"AWS4-HMAC-SHA256", amzDate, scope, sha256Hex([]byte(canonicalRequest))}, "\n")
	key := hmacSHA256([]byte("AWS4"+c.SecretAccessKey), day)
	key = hmacSHA256(key, c.Region)
	key = hmacSHA256(key, c.Service)
	key = hmacSHA256(key, "aws4_request")
	return hex.EncodeToString(hmacSHA256(key, stringToSign)), scope
}

const unsignedPayload = "UNSIGNED-PAYLOAD"

func Presign(req *http.Request, c Credentials, at time.Time, life time.Duration) string {
	at = at.UTC()
	amzDate := at.Format(amzDateFormat)
	day := at.Format("20060102")
	signedHeaders, canonicalHeaders := canonicalize(req)
	query := req.URL.Query()
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Credential", c.AccessKeyID+"/"+c.scope(day))
	query.Set("X-Amz-Date", amzDate)
	query.Set("X-Amz-Expires", strconv.Itoa(int(life.Seconds())))
	query.Set("X-Amz-SignedHeaders", signedHeaders)
	canonicalRequest := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		canonicalQuery(query),
		canonicalHeaders,
		signedHeaders,
		unsignedPayload,
	}, "\n")
	signature, _ := c.signature(canonicalRequest, amzDate, day)
	query.Set("X-Amz-Signature", signature)
	presigned := *req.URL
	presigned.RawQuery = canonicalQuery(query)
	return presigned.String()
}

func canonicalQuery(query url.Values) string {
	return strings.ReplaceAll(query.Encode(), "+", "%20")
}

func canonicalize(req *http.Request) (signedHeaders, canonicalHeaders string) {
	values := map[string]string{"host": req.URL.Host}
	for name, vs := range req.Header {
		values[strings.ToLower(name)] = strings.TrimSpace(strings.Join(vs, ","))
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		b.WriteString(name + ":" + values[name] + "\n")
	}
	return strings.Join(names, ";"), b.String()
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(message))
	return mac.Sum(nil)
}
