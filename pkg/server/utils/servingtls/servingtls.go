/*
Copyright 2026 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package servingtls serves VelaUX over https from a Secret, making a CA and
// a certificate there when the operator supplies none.
package servingtls

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// CAKey holds the CA a generated certificate chains to: what a portal
	// is given to trust the hub.
	CAKey = "ca.crt"
	// caPrivateKey holds the generated CA's key, for renewing under it.
	caPrivateKey = "ca.key"
	// AnnotationGenerated marks a Secret VelaUX made and so may renew; an
	// operator's Secret is used as it is.
	AnnotationGenerated = "velaux.oam.dev/generated-tls"

	// CALifetime is how long a generated CA lives.
	CALifetime = 10 * 365 * 24 * time.Hour
	// CertLifetime is how long a generated serving certificate lives.
	CertLifetime = 365 * 24 * time.Hour
	// RenewBefore is how long before it expires a generated certificate is
	// replaced.
	RenewBefore = 30 * 24 * time.Hour
)

var now = time.Now

// Ensure returns the serving Secret ns/name, making it with a new CA when it
// does not exist and renewing a generated certificate that nears its end or
// no longer covers hosts.
func Ensure(ctx context.Context, cli client.Client, ns, name string, hosts []string) (*corev1.Secret, error) {
	sec := &corev1.Secret{}
	err := cli.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, sec)
	switch {
	case apierrors.IsNotFound(err):
		made, err := generated(ns, name, hosts, nil)
		if err != nil {
			return nil, err
		}
		if err := cli.Create(ctx, made); err != nil {
			if apierrors.IsAlreadyExists(err) {
				// Another replica made it first; serve the one it made.
				return Ensure(ctx, cli, ns, name, hosts)
			}
			return nil, fmt.Errorf("create the serving Secret %s/%s: %w", ns, name, err)
		}
		return made, nil
	case err != nil:
		return nil, fmt.Errorf("read the serving Secret %s/%s: %w", ns, name, err)
	case empty(sec):
		// Made empty by the install, which a portal may fill but not create.
		made, err := generated(ns, name, hosts, nil)
		if err != nil {
			return nil, err
		}
		if sec.Annotations == nil {
			sec.Annotations = map[string]string{}
		}
		sec.Annotations[AnnotationGenerated] = "true"
		sec.Data = made.Data
		if err := cli.Update(ctx, sec); err != nil {
			return nil, fmt.Errorf("fill the serving Secret %s/%s: %w", ns, name, err)
		}
		return sec, nil
	}
	cert, err := certOf(sec)
	if err != nil {
		return nil, fmt.Errorf("the serving Secret %s/%s: %w", ns, name, err)
	}
	if sec.Annotations[AnnotationGenerated] != "true" || !needsRenewal(cert, hosts) {
		return sec, nil
	}
	renewed, err := generated(ns, name, hosts, sec)
	if err != nil {
		return nil, err
	}
	sec.Data = renewed.Data
	if err := cli.Update(ctx, sec); err != nil {
		return nil, fmt.Errorf("renew the serving Secret %s/%s: %w", ns, name, err)
	}
	return sec, nil
}

// empty is whether sec holds nothing yet: every key, if any, is empty.
func empty(sec *corev1.Secret) bool {
	for _, v := range sec.Data {
		if len(v) > 0 {
			return false
		}
	}
	return true
}

func certOf(sec *corev1.Secret) (*x509.Certificate, error) {
	pair, err := tls.X509KeyPair(sec.Data[corev1.TLSCertKey], sec.Data[corev1.TLSPrivateKeyKey])
	if err != nil {
		return nil, fmt.Errorf("no usable %s and %s: %w", corev1.TLSCertKey, corev1.TLSPrivateKeyKey, err)
	}
	return x509.ParseCertificate(pair.Certificate[0])
}

func needsRenewal(cert *x509.Certificate, hosts []string) bool {
	if now().Add(RenewBefore).After(cert.NotAfter) {
		return true
	}
	dns, ips := splitHosts(hosts)
	for _, h := range dns {
		if !slices.Contains(cert.DNSNames, h) {
			return true
		}
	}
	for _, ip := range ips {
		if !slices.ContainsFunc(cert.IPAddresses, ip.Equal) {
			return true
		}
	}
	return false
}

// generated is a Secret with a serving certificate for hosts, signed by the
// CA in from, or by a new CA when from has none.
func generated(ns, name string, hosts []string, from *corev1.Secret) (*corev1.Secret, error) {
	if len(hosts) == 0 {
		return nil, errors.New("set --tls-hosts to the names VelaUX is reached by, so a certificate can be made for them")
	}
	caCert, caKey, err := caFrom(from)
	if err != nil {
		return nil, err
	}
	if caCert != nil && now().Add(RenewBefore).After(caCert.NotAfter) {
		klog.Warningf("the CA in the serving Secret %s/%s nears its end and is replaced: give its new %s to whatever was given the old one", ns, name, CAKey)
		caCert = nil
	}
	if caCert == nil {
		if caCert, caKey, err = newCA(); err != nil {
			return nil, err
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	start := now()
	end := start.Add(CertLifetime)
	if end.After(caCert.NotAfter) {
		end = caCert.NotAfter
	}
	dns, ips := splitHosts(hosts)
	tmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: hosts[0]},
		DNSNames:     dns,
		IPAddresses:  ips,
		NotBefore:    start.Add(-time.Hour),
		NotAfter:     end,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &key.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	caKeyDER, err := x509.MarshalECPrivateKey(caKey)
	if err != nil {
		return nil, err
	}
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, Annotations: map[string]string{AnnotationGenerated: "true"}},
		Type:       corev1.SecretTypeTLS,
		Data: map[string][]byte{
			corev1.TLSCertKey:       pemOf("CERTIFICATE", der),
			corev1.TLSPrivateKeyKey: pemOf("EC PRIVATE KEY", keyDER),
			CAKey:                   pemOf("CERTIFICATE", caCert.Raw),
			caPrivateKey:            pemOf("EC PRIVATE KEY", caKeyDER),
		},
	}, nil
}

// splitHosts is hosts as the names and the IP addresses a certificate covers.
func splitHosts(hosts []string) ([]string, []net.IP) {
	var dns []string
	var ips []net.IP
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			ips = append(ips, ip)
		} else {
			dns = append(dns, h)
		}
	}
	return dns, ips
}

func caFrom(sec *corev1.Secret) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	if sec == nil || len(sec.Data[CAKey]) == 0 || len(sec.Data[caPrivateKey]) == 0 {
		return nil, nil, nil
	}
	cb, _ := pem.Decode(sec.Data[CAKey])
	kb, _ := pem.Decode(sec.Data[caPrivateKey])
	if cb == nil || kb == nil {
		return nil, nil, fmt.Errorf("the serving Secret %s/%s has an unreadable CA", sec.Namespace, sec.Name)
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	key, err := x509.ParseECPrivateKey(kb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func newCA() (*x509.Certificate, *ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	start := now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "VelaUX serving CA"},
		NotBefore:             start.Add(-time.Hour),
		NotAfter:              start.Add(CALifetime),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	return cert, key, err
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	return n
}

func pemOf(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

// Source serves the certificate in a serving Secret, kept current by Refresh.
type Source struct {
	cli       client.Client
	ns, name  string
	hosts     []string
	mu        sync.RWMutex
	cert      *tls.Certificate
	caBundle  []byte
	certBytes []byte
}

// NewSource reads, or makes, the serving Secret ns/name.
func NewSource(ctx context.Context, cli client.Client, ns, name string, hosts []string) (*Source, error) {
	s := &Source{cli: cli, ns: ns, name: name, hosts: hosts}
	return s, s.Refresh(ctx)
}

// Refresh reads the Secret again, renewing a generated certificate when due.
func (s *Source) Refresh(ctx context.Context) error {
	sec, err := Ensure(ctx, s.cli, s.ns, s.name, s.hosts)
	if err != nil {
		return err
	}
	s.mu.RLock()
	same := s.cert != nil && bytes.Equal(s.certBytes, sec.Data[corev1.TLSCertKey])
	s.mu.RUnlock()
	if same {
		return nil
	}
	pair, err := tls.X509KeyPair(sec.Data[corev1.TLSCertKey], sec.Data[corev1.TLSPrivateKeyKey])
	if err != nil {
		return fmt.Errorf("the serving Secret %s/%s: %w", s.ns, s.name, err)
	}
	s.mu.Lock()
	s.cert, s.certBytes, s.caBundle = &pair, sec.Data[corev1.TLSCertKey], sec.Data[CAKey]
	s.mu.Unlock()
	return nil
}

// Run refreshes the certificate every interval until ctx ends.
func (s *Source) Run(ctx context.Context, interval time.Duration, onError func(error)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Refresh(ctx); err != nil && onError != nil {
				onError(err)
			}
		}
	}
}

// GetCertificate is the tls.Config hook serving the current certificate.
func (s *Source) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cert, nil
}

// CABundle is the CA a generated certificate chains to; empty for an
// operator's Secret that carries none.
func (s *Source) CABundle() []byte {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.caBundle
}

// ServerConfig serves s's current certificate, TLS 1.2 and up.
func ServerConfig(s *Source) *tls.Config {
	return &tls.Config{GetCertificate: s.GetCertificate, MinVersion: tls.VersionTLS12}
}

// CAOf is the CA in the serving Secret ns/name, for a peer to trust; empty
// when the Secret does not exist or carries none.
func CAOf(ctx context.Context, cli client.Client, ns, name string) (string, error) {
	sec := &corev1.Secret{}
	if err := cli.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, sec); err != nil {
		if apierrors.IsNotFound(err) {
			return "", nil
		}
		return "", fmt.Errorf("read the serving Secret %s/%s: %w", ns, name, err)
	}
	return string(sec.Data[CAKey]), nil
}
