package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// S3Options configures an S3-compatible disk.
type S3Options struct {
	Key       string
	Secret    string
	Region    string
	Bucket    string
	Endpoint  string
	UseSSL    bool
	PublicURL string
}

// S3Disk talks to Amazon S3, MinIO, Cloudflare R2, DigitalOcean Spaces, and
// other S3-compatible services using AWS Signature Version 4.
type S3Disk struct {
	options S3Options
	baseURL *url.URL
}

// NewS3Disk creates an S3 disk.
func NewS3Disk(options S3Options) *S3Disk {
	if options.Region == "" {
		options.Region = "us-east-1"
	}
	endpoint := options.Endpoint
	if endpoint == "" {
		endpoint = fmt.Sprintf("s3.%s.amazonaws.com", options.Region)
	}
	if !strings.Contains(endpoint, "://") {
		scheme := "https"
		if !options.UseSSL {
			scheme = "http"
		}
		endpoint = scheme + "://" + endpoint
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		parsed = &url.URL{Scheme: "https", Host: endpoint}
	}
	disk := &S3Disk{options: options, baseURL: parsed}
	return disk
}

func (d *S3Disk) objectURL(path string) string {
	path = strings.TrimLeft(filepath.ToSlash(path), "/")
	base := strings.TrimRight(d.baseURL.String(), "/")
	return base + "/" + url.PathEscape(d.options.Bucket) + "/" + escapePath(path)
}

func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for index, part := range parts {
		parts[index] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (d *S3Disk) request(method, path string, body []byte, headers http.Header, query url.Values) (*http.Response, error) {
	target := d.objectURL(path)
	if path == "" {
		target = strings.TrimRight(d.baseURL.String(), "/") + "/" + url.PathEscape(d.options.Bucket)
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	if query != nil {
		parsed.RawQuery = query.Encode()
	}
	request, err := http.NewRequest(method, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	payloadHash := sha256Hex(body)
	request.Header.Set("X-Amz-Content-Sha256", payloadHash)
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	if body != nil {
		request.Body = io.NopCloser(strings.NewReader(string(body)))
		request.ContentLength = int64(len(body))
	}
	d.sign(request, parsed, body, time.Now().UTC())
	client := &http.Client{Timeout: 60 * time.Second}
	return client.Do(request)
}

func (d *S3Disk) sign(request *http.Request, parsed *url.URL, body []byte, now time.Time) {
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	request.Header.Set("X-Amz-Date", amzDate)
	payloadHash := sha256Hex(body)

	canonicalURI := parsed.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalQuery := canonicalQueryString(parsed.Query())

	headerNames := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	if contentType := request.Header.Get("Content-Type"); contentType != "" {
		headerNames = append(headerNames, "content-type")
	}
	sort.Strings(headerNames)
	var canonicalHeaders strings.Builder
	for _, name := range headerNames {
		value := request.Header.Get(name)
		if name == "host" {
			value = parsed.Host
		}
		canonicalHeaders.WriteString(name + ":" + strings.TrimSpace(value) + "\n")
	}
	signedHeaders := strings.Join(headerNames, ";")

	canonicalRequest := strings.Join([]string{
		request.Method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := dateStamp + "/" + d.options.Region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := hmacSHA256([]byte("AWS4"+d.options.Secret), dateStamp)
	signingKey = hmacSHA256(signingKey, d.options.Region)
	signingKey = hmacSHA256(signingKey, "s3")
	signingKey = hmacSHA256(signingKey, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	request.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		d.options.Key, scope, signedHeaders, signature,
	))
}

func canonicalQueryString(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{}
	for _, key := range keys {
		entries := append([]string{}, values[key]...)
		sort.Strings(entries)
		for _, value := range entries {
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(value))
		}
	}
	return strings.Join(parts, "&")
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func (d *S3Disk) Put(path string, contents []byte, options ...Options) error {
	headers := http.Header{}
	contentType := "application/octet-stream"
	if len(options) > 0 && options[0].ContentType != "" {
		contentType = options[0].ContentType
	} else {
		contentType = detectContentType(path, contents)
	}
	headers.Set("Content-Type", contentType)
	response, err := d.request(http.MethodPut, path, contents, headers, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		data, _ := io.ReadAll(response.Body)
		return fmt.Errorf("s3 put failed (%d): %s", response.StatusCode, strings.TrimSpace(string(data)))
	}
	return nil
}

func (d *S3Disk) PutFile(directory string, file *multipart.FileHeader, options ...Options) (string, error) {
	if file == nil {
		return "", errors.New("nil uploaded file")
	}
	source, err := file.Open()
	if err != nil {
		return "", err
	}
	defer source.Close()
	data, err := io.ReadAll(source)
	if err != nil {
		return "", err
	}
	path := filepath.ToSlash(filepath.Join(directory, GeneratedName(file.Filename)))
	if len(options) == 0 && file.Header.Get("Content-Type") != "" {
		options = []Options{{ContentType: file.Header.Get("Content-Type")}}
	}
	return path, d.Put(path, data, options...)
}

func (d *S3Disk) Get(path string) ([]byte, error) {
	response, err := d.request(http.MethodGet, path, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		return nil, fmt.Errorf("s3 get failed (%d)", response.StatusCode)
	}
	return io.ReadAll(response.Body)
}

func (d *S3Disk) Exists(path string) bool {
	response, err := d.request(http.MethodHead, path, nil, nil, nil)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode < 300
}

func (d *S3Disk) Delete(path string) error {
	response, err := d.request(http.MethodDelete, path, nil, nil, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 && response.StatusCode != http.StatusNotFound {
		return fmt.Errorf("s3 delete failed (%d)", response.StatusCode)
	}
	return nil
}

func (d *S3Disk) Size(path string) (int64, error) {
	response, err := d.request(http.MethodHead, path, nil, nil, nil)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		return 0, os.ErrNotExist
	}
	var size int64
	_, _ = fmt.Sscan(response.Header.Get("Content-Length"), &size)
	return size, nil
}

func (d *S3Disk) URL(path string) string {
	if d.options.PublicURL != "" {
		return strings.TrimRight(d.options.PublicURL, "/") + "/" + strings.TrimLeft(filepath.ToSlash(path), "/")
	}
	return d.objectURL(path)
}

type listBucketResult struct {
	Contents []struct {
		Key string `xml:"Key"`
	} `xml:"Contents"`
}

func (d *S3Disk) Files(directory string) ([]string, error) {
	query := url.Values{}
	query.Set("list-type", "2")
	prefix := strings.TrimLeft(directory, "/")
	if prefix != "" {
		query.Set("prefix", prefix+"/")
	}
	response, err := d.request(http.MethodGet, "", nil, nil, query)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		return nil, fmt.Errorf("s3 list failed (%d)", response.StatusCode)
	}
	var result listBucketResult
	if err := xml.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, err
	}
	files := []string{}
	for _, entry := range result.Contents {
		files = append(files, entry.Key)
	}
	sort.Strings(files)
	return files, nil
}

func detectContentType(path string, contents []byte) string {
	if extension := strings.ToLower(filepath.Ext(path)); extension != "" {
		if value := mimeTypeByExtension(extension); value != "" {
			return value
		}
	}
	return http.DetectContentType(contents)
}
