package format

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pkg/errors"
	"golang.org/x/crypto/pbkdf2"
)

const (
	confluentAvroMagic = "AC"
	defaultAESPassword = "gpsskafkaschemaregistry"
)

// ConfluentAvroFormat handles avro format using schema registry
type ConfluentAvroFormat struct {
	schemaURL              string
	bytesToBase64          bool
	ignoreDeserializeError bool
	schemaCaOnGpdb         string
	schemaCertOnGpdb       string
	schemaKeyOnGpdb        string
	schemaMinTlsVersion    string
	shadowPasswd           bool
}

type ConfluentAvroFormatOpts struct {
	SchemaURL              string
	BytesToBase64          bool
	IgnoreDeserializeError bool
	SchemaCaOnGpdb         string
	SchemaCertOnGpdb       string
	SchemaKeyOnGpdb        string
	SchemaMinTlsVersion    string
	ShadowPasswd           bool
}

// pkcs7Padding use PKCS7 to fill data blcok
// https://tools.ietf.org/html/rfc5652#section-6.3
func pkcs7Padding(text []byte, blockSize int) []byte {
	padding := blockSize - len(text)%blockSize
	padtext := bytes.Repeat([]byte{byte(padding)}, padding)
	return append(text, padtext...)
}

func shadowAvroPassword(realPwd string) (string, error) {
	size := 32
	var passwd string
	homeDir, _ := os.UserHomeDir()
	passwdDir := filepath.Join(homeDir, "/.gpss_schema_registry_passwd")
	passwdBytes, err := os.ReadFile(passwdDir)
	if err != nil {
		passwd = defaultAESPassword
	} else {
		if len(passwdBytes) >= 1024 {
			return "", errors.Errorf("the length of password should be less than 1024.")
		}
		passwd = string(passwdBytes)
	}

	// should keep aligned with gpfmt_confluent_avro_impl.c
	nrounds := 15432
	pwsalt := []byte{'g', 'p', 's', 'c', 'h', 'e', 'm', 'a', 'r', 'e', 'g', 'i', 's', 't', 'r', 'y'}
	salt := []byte{'g', 'p', 's', 'c', 'h', 'e', 'm', 'a', 'r', 'e', 'g', 'i', 's', 't', 'r', 'y'}

	key := pbkdf2.Key([]byte(passwd), pwsalt, nrounds, size, sha256.New)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	plaintext := []byte(realPwd)

	paddedtext := pkcs7Padding(plaintext, aes.BlockSize)
	ciphertext := make([]byte, len(paddedtext))
	blk := cipher.NewCBCEncrypter(block, salt)
	blk.CryptBlocks(ciphertext, paddedtext)

	return base64.StdEncoding.WithPadding(base64.StdPadding).EncodeToString(ciphertext), nil
}

/*
 * There are 3 kinds of schemal url
 * (1) without username and password:   http://localhost:8081
 * (2) without password:                http://gpadmin@localhost:8081
 * (3) with username and password:      http://gpadmin:changeme@localhost:8081
 */
func shadowSchemaURL(schemaURL string) (string, error) {
	schemaUrlList := strings.Split(schemaURL, ",")
	var schemaUrlRes []string
	for _, s := range schemaUrlList {
		u, err := url.Parse(s)
		if err != nil {
			return "", err
		}
		username := u.User.Username()
		pwd, isPwdSet := u.User.Password()

		if isPwdSet {
			cipherPwd, err := shadowAvroPassword(pwd)
			if err != nil {
				return "", err
			}
			u.User = url.UserPassword(username, "SHADOW_"+cipherPwd)
			urlUnescape, _ := url.PathUnescape(u.String())
			schemaUrlRes = append(schemaUrlRes, urlUnescape)
		} else {
			schemaUrlRes = append(schemaUrlRes, s)
		}
	}
	return strings.Join(schemaUrlRes, `,`), nil
}

// NewConfluentAvroFormat creates ConfluentAvroFormat instance
func NewConfluentAvroFormat(opts *ConfluentAvroFormatOpts) (_ *ConfluentAvroFormat, err error) {
	gpss.Glogger.Debugf("NewConfluentAvroFormat ShadowPasswd = %v\n", opts.ShadowPasswd)
	if opts.ShadowPasswd {
		opts.SchemaURL, err = shadowSchemaURL(opts.SchemaURL)
		if err != nil {
			return nil, err
		}
	}
	return &ConfluentAvroFormat{
		schemaURL:              opts.SchemaURL,
		bytesToBase64:          opts.BytesToBase64,
		ignoreDeserializeError: opts.IgnoreDeserializeError,
		schemaCaOnGpdb:         opts.SchemaCaOnGpdb,
		schemaCertOnGpdb:       opts.SchemaCertOnGpdb,
		schemaKeyOnGpdb:        opts.SchemaKeyOnGpdb,
		schemaMinTlsVersion:    opts.SchemaMinTlsVersion,
		shadowPasswd:           opts.ShadowPasswd,
	}, nil
}

// GetFormat returns formatter name
func (caf *ConfluentAvroFormat) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns formatter UDF name
func (caf *ConfluentAvroFormat) GetFormatFunction() string {
	return "confluent_avro_in"
}

// GetFormatOption returns formatter option strings
func (caf *ConfluentAvroFormat) GetFormatOption() []string {
	options := []string{}
	postfix := 0
	posStart := 0
	for posStart+64 < len(caf.schemaURL) {
		options = append(options, fmt.Sprintf("schema_url_%d='%s'", postfix, caf.schemaURL[posStart:posStart+64]))
		posStart += 64
		postfix++
	}
	if posStart < len(caf.schemaURL) {
		options = append(options, fmt.Sprintf("schema_url_%d='%s'", postfix, caf.schemaURL[posStart:len(caf.schemaURL)]))
	}

	if caf.bytesToBase64 {
		options = append(options, "bytes_to_base64='1'")
	}

	if caf.ignoreDeserializeError {
		options = append(options, "ignore_deserialize_error='1'")
	}

	if len(caf.schemaCaOnGpdb) > 0 {
		options = append(options, fmt.Sprintf("schema_ca_path='%s'", caf.schemaCaOnGpdb))
	}
	if len(caf.schemaCertOnGpdb) > 0 {
		options = append(options, fmt.Sprintf("schema_cert_path='%s'", caf.schemaCertOnGpdb))
	}
	if len(caf.schemaKeyOnGpdb) > 0 {
		options = append(options, fmt.Sprintf("schema_key_path='%s'", caf.schemaKeyOnGpdb))
	}
	if len(caf.schemaMinTlsVersion) > 0 {
		options = append(options, fmt.Sprintf("schema_min_tls='%s'", caf.schemaMinTlsVersion))
	}
	if caf.shadowPasswd {
		options = append(options, "shadow_passwd='1'")
	}
	return options
}

// FormatData adds confluent avro header for input and writes it into FData
func (caf *ConfluentAvroFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, confluentAvroMagicByte)
}

var confluentAvroMagicByte []byte

func init() {
	confluentAvroMagicByte = []byte(confluentAvroMagic)
}
