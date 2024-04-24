package schemaregistry

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"

	"github.com/pkg/errors"
)

type SchemaRegistry struct {
	url        string
	httpClient *http.Client
}

func (sr *SchemaRegistry) RegisterSchemaFile(ctx context.Context, subject, schemaFile string) (uint32, error) {
	if schema, err := os.ReadFile(schemaFile); err != nil {
		return 0, err
	} else {
		return sr.RegisterSchema(ctx, subject, schema)
	}
}

func (sr *SchemaRegistry) RegisterSchema(ctx context.Context, subject string, schema []byte) (uint32, error) {
	var (
		body              = fmt.Sprintf("{\"schema\": %s}", strconv.Quote(string(schema)))
		url               = fmt.Sprintf("%s/subjects/%s/versions", sr.url, subject)
		reqCtx, reqCancel = context.WithCancel(ctx)
		req               *http.Request
		res               *http.Response
		err               error
	)
	defer reqCancel()
	if req, err = http.NewRequestWithContext(reqCtx, "POST", url, bytes.NewBuffer([]byte(body))); err != nil {
		return 0, err
	}
	if res, err = sr.httpClient.Do(req); err != nil {
		return 0, err
	}
	defer res.Body.Close()

	id := &struct{ Id uint32 }{}
	if err = json.NewDecoder(res.Body).Decode(id); err != nil {
		return 0, err
	}
	return id.Id, nil
}

// GetLatestSchema will get latest version schema from registry by its subject name
// refer: https://docs.confluent.io/platform/current/schema-registry/develop/api.html#get--subjects-(string-%20subject)-versions-(versionId-%20version)
func (sr *SchemaRegistry) GetLatestSchema(ctx context.Context, subject string) (string, error) {
	var (
		url               = fmt.Sprintf("%s/subjects/%s/versions/latest", sr.url, subject)
		reqCtx, reqCancel = context.WithCancel(ctx)
		req               *http.Request
		res               *http.Response
		err               error
	)
	defer reqCancel()
	if req, err = http.NewRequestWithContext(reqCtx, "GET", url, nil); err != nil {
		return "", err
	}
	if res, err = sr.httpClient.Do(req); err != nil {
		return "", err
	}
	defer res.Body.Close()

	var schema struct {
		ErrorCode int    `json:"error_code"`
		Subject   string `json:"subject"`
		Version   int    `json:"version"`
		Schema    string `json:"schema"`
		ID        int    `json:"id"`
	}
	if err = json.NewDecoder(res.Body).Decode(&schema); err != nil {
		return "", err
	}
	if err = handleError(schema.ErrorCode); err != nil {
		return "", err
	}
	return schema.Schema, nil
}

// GetSchema will get schema from registry by its id
// refer: https://docs.confluent.io/platform/current/schema-registry/develop/api.html#schemas
func (sr *SchemaRegistry) GetSchema(ctx context.Context, id uint32) (string, error) {
	var (
		url               = fmt.Sprintf("%s/schemas/ids/%d", sr.url, id)
		reqCtx, reqCancel = context.WithCancel(ctx)
		req               *http.Request
		res               *http.Response
		err               error
	)
	defer reqCancel()
	if req, err = http.NewRequestWithContext(reqCtx, "GET", url, nil); err != nil {
		return "", err
	}
	if res, err = sr.httpClient.Do(req); err != nil {
		return "", err
	}
	defer res.Body.Close()

	var schema struct {
		ErrorCode int    `json:"error_code"`
		Subject   string `json:"subject"`
		Version   int    `json:"version"`
		Schema    string `json:"schema"`
		ID        int    `json:"id"`
	}
	if err = json.NewDecoder(res.Body).Decode(&schema); err != nil {
		return "", err
	}
	if err = handleError(schema.ErrorCode); err != nil {
		return "", err
	}
	return schema.Schema, nil
}

type Option func(*builder)

type builder struct {
	ca            string
	cert          string
	key           string
	minTlsVersion string
}

func WithCA(ca string) Option {
	return func(builder *builder) {
		builder.ca = ca
	}
}

func WithCert(cert string) Option {
	return func(builder *builder) {
		builder.cert = cert
	}
}

func WithKey(key string) Option {
	return func(builder *builder) {
		builder.key = key
	}
}

func WithMinTlsVersion(minTlsVersion string) Option {
	return func(builder *builder) {
		builder.minTlsVersion = minTlsVersion
	}
}

func New(url string, opts ...Option) (*SchemaRegistry, error) {
	if len(url) == 0 {
		return nil, errors.New("schema registry url can't be empty")
	}
	var (
		builder    = &builder{}
		httpClient *http.Client
		err        error
	)
	defer func() {
		if err != nil {
			err = errors.Wrap(err, "error init schema registry client")
		}
	}()
	// apply options
	for _, op := range opts {
		op(builder)
	}

	if len(builder.ca) == 0 && len(builder.cert) == 0 && len(builder.key) == 0 {
		httpClient = &http.Client{}
	} else {
		tlsConfig := &tls.Config{InsecureSkipVerify: true}
		// config ca
		if len(builder.ca) > 0 {
			var certPool *x509.CertPool
			if certPool, err = createCACertPool(builder.ca); err != nil {
				return nil, err
			}
			tlsConfig.RootCAs = certPool
		}

		// config client key and cert
		if len(builder.cert) > 0 && len(builder.key) > 0 {
			var cert tls.Certificate
			if cert, err = tls.LoadX509KeyPair(builder.cert, builder.key); err != nil {
				return nil, err
			}
			tlsConfig.Certificates = []tls.Certificate{cert}
		}

		// config min tls version
		if len(builder.minTlsVersion) > 0 {
			var minTlsVersion uint16
			if minTlsVersion, err = parseTlsVersion(builder.minTlsVersion); err != nil {
				return nil, err
			}
			tlsConfig.MinVersion = minTlsVersion
		}

		httpClient = &http.Client{Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		}}
	}
	return &SchemaRegistry{url: url, httpClient: httpClient}, nil
}

func createCACertPool(caFile string) (*x509.CertPool, error) {
	var (
		bs       []byte
		err      error
		certPool *x509.CertPool
	)
	if bs, err = os.ReadFile(caFile); err != nil {
		return nil, err
	}
	certPool = x509.NewCertPool()
	if ok := certPool.AppendCertsFromPEM(bs); !ok {
		return nil, errors.New("can't add ca file to cert pool")
	}
	return certPool, nil
}

// parseTlsVersion parses version from job yml config, supported values are 1.0/1.1/1.2/1.3
func parseTlsVersion(version string) (uint16, error) {
	switch version {
	case "1.0":
		return tls.VersionTLS10, nil
	case "1.1":
		return tls.VersionTLS11, nil
	case "1.2":
		return tls.VersionTLS12, nil
	case "1.3":
		return tls.VersionTLS13, nil
	}
	return 0, errors.New("unknown tls version, only 1.0/1.1/1.2/1.3 are supported")
}

func handleError(errorCode int) error {
	switch errorCode {
	case 0:
		return nil
	case 40401:
		return errors.New("subject not found")
	case 40402:
		return errors.New("version not found")
	case 40403:
		return errors.New("schema not found")
	case 42202:
		return errors.New("invalid version")
	case 50001:
		return errors.New("error in the backend data store")
	}
	return errors.New(fmt.Sprintf("error %d when sending request to schema registry", errorCode))
}
