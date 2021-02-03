package testhelper

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/pem"
	"fmt"
	"io/ioutil"
	"math/big"
	"net"
	"os"
	"strings"

	"sync"
	"time"

	"github.com/onsi/ginkgo"
	"github.com/onsi/gomega"
)

type DBConnection interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
}

func AssertQueryRuns(connection DBConnection, query string) {
	_, err := connection.Exec(query)
	gomega.Expect(err).To(gomega.BeNil(), "%s", query)
}

func ShouldPanicWithMessage(message string) {
	if r := recover(); r != nil {
		errorMessage := strings.TrimSpace(fmt.Sprintf("%v", r))
		if !strings.Contains(errorMessage, message) {
			ginkgo.Fail(fmt.Sprintf("Expected panic message '%s', got '%s'", message, errorMessage))
		}
	} else {
		ginkgo.Fail("Function did not panic as expected")
	}
}

func WaitTimeout(waitgroup *sync.WaitGroup, timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		waitgroup.Wait()
		close(done)
	}()
	select {
	case <-time.After(timeout):
		// timed out
		return false
	case <-done:
		// Wait returned
		return true
	}
}

func WaitDefaultTimeout(waitgroup *sync.WaitGroup) bool {
	return WaitTimeout(waitgroup, time.Duration(30)*time.Second)
}

// generate a self-signed certificate and its private key, using hostname as common name
func GenerateKeyPair(certfile, keyfile string) error {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	keyUsage := x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign
	notBefore := time.Now()
	notAfter := notBefore.AddDate(1, 0, 0)

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		return err
	}
	name, _ := os.Hostname()
	ip := net.ParseIP("127.0.0.1")
	cert := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName: name,
		},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              keyUsage,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{name},
		IPAddresses:           []net.IP{ip},
	}

	data, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &priv.PublicKey, priv)
	if err != nil {
		return err
	}
	pemdata := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: data})
	err = ioutil.WriteFile(certfile, pemdata, 0666)
	if err != nil {
		return err
	}
	privBytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}
	pemdata = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privBytes})
	return ioutil.WriteFile(keyfile, pemdata, 0666)
}
