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

package servingtls

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

var hosts = []string{"velaux-server.vela-system.svc", "velaux-server.vela-system.svc.cluster.local"}

func newClient(objs ...client.Object) client.Client {
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	return fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build()
}

func leaf(t *testing.T, sec *corev1.Secret) *x509.Certificate {
	pair, err := tls.X509KeyPair(sec.Data[corev1.TLSCertKey], sec.Data[corev1.TLSPrivateKeyKey])
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	require.NoError(t, err)
	return cert
}

func verify(t *testing.T, sec *corev1.Secret, host string) error {
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(sec.Data[CAKey]))
	_, err := leaf(t, sec).Verify(x509.VerifyOptions{DNSName: host, Roots: pool})
	return err
}

func TestAMissingSecretIsMadeWithACAForTheHosts(t *testing.T) {
	cli := newClient()
	sec, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	for _, h := range hosts {
		assert.NoError(t, verify(t, sec, h), h)
	}
	assert.Error(t, verify(t, sec, "elsewhere.example.com"))

	stored := &corev1.Secret{}
	require.NoError(t, cli.Get(context.Background(), client.ObjectKey{Namespace: "vela-system", Name: "velaux-tls"}, stored))
	assert.Equal(t, corev1.SecretTypeTLS, stored.Type)
	assert.Equal(t, "true", stored.Annotations[AnnotationGenerated])
	assert.Equal(t, sec.Data, stored.Data)
}

func TestAGeneratedSecretIsKeptWhileItServes(t *testing.T) {
	cli := newClient()
	first, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	again, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	assert.Equal(t, first.Data, again.Data, "every replica serves the same cert")
}

func TestAGeneratedCertIsRenewedUnderTheSameCA(t *testing.T) {
	cli := newClient()
	first, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	now = func() time.Time { return time.Now().Add(CertLifetime - RenewBefore/2) }
	defer func() { now = time.Now }()
	renewed, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	assert.NotEqual(t, first.Data[corev1.TLSCertKey], renewed.Data[corev1.TLSCertKey])
	assert.Equal(t, first.Data[CAKey], renewed.Data[CAKey], "a portal trusting the CA keeps trusting the hub")
}

func TestAGeneratedCertIsRenewedForNewHosts(t *testing.T) {
	cli := newClient()
	_, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts[:1])
	require.NoError(t, err)
	sec, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	assert.NoError(t, verify(t, sec, hosts[1]))
}

func TestASuppliedSecretIsUsedAsItIs(t *testing.T) {
	cli := newClient()
	made, err := Ensure(context.Background(), cli, "vela-system", "other", []string{"operator.example.com"})
	require.NoError(t, err)
	supplied := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: "velaux-tls"},
		Type:       corev1.SecretTypeTLS,
		Data:       map[string][]byte{corev1.TLSCertKey: made.Data[corev1.TLSCertKey], corev1.TLSPrivateKeyKey: made.Data[corev1.TLSPrivateKeyKey]},
	}
	cli = newClient(supplied)
	sec, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	assert.Equal(t, supplied.Data, sec.Data, "an operator's cert is never replaced")
}

func TestASecretWithoutAKeyPairIsRefused(t *testing.T) {
	cli := newClient(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: "velaux-tls"}, Data: map[string][]byte{"x": []byte("y")}})
	_, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	assert.ErrorContains(t, err, "velaux-tls")
}

func TestHostsAreNeededToMakeACert(t *testing.T) {
	_, err := Ensure(context.Background(), newClient(), "vela-system", "velaux-tls", nil)
	assert.ErrorContains(t, err, "--tls-hosts")
}

func TestTheServerPicksUpARenewedCert(t *testing.T) {
	cli := newClient()
	ctx := context.Background()
	s, err := NewSource(ctx, cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	before, err := s.GetCertificate(nil)
	require.NoError(t, err)

	now = func() time.Time { return time.Now().Add(CertLifetime - RenewBefore/2) }
	defer func() { now = time.Now }()
	require.NoError(t, s.Refresh(ctx))
	after, err := s.GetCertificate(nil)
	require.NoError(t, err)
	assert.NotEqual(t, before.Certificate[0], after.Certificate[0])
	block, _ := pem.Decode(s.CABundle())
	assert.NotNil(t, block)
}

func TestAClientTrustingTheCAReachesTheServer(t *testing.T) {
	s, err := NewSource(context.Background(), newClient(), "vela-system", "velaux-tls", []string{"localhost"})
	require.NoError(t, err)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	srv.TLS = ServerConfig(s)
	srv.StartTLS()
	defer srv.Close()

	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(s.CABundle()))
	cli := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS12}}}
	res, err := cli.Get(srv.URL)
	require.NoError(t, err)
	_ = res.Body.Close()
	assert.Equal(t, http.StatusOK, res.StatusCode)

	_, err = http.Get(srv.URL) //nolint:noctx
	assert.Error(t, err, "a client without the CA is refused")
}

func TestTheCAOfAServingSecretIsReadForAPeer(t *testing.T) {
	cli := newClient()
	made, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	got, err := CAOf(context.Background(), cli, "vela-system", "velaux-tls")
	require.NoError(t, err)
	assert.Equal(t, string(made.Data[CAKey]), got)

	got, err = CAOf(context.Background(), newClient(), "vela-system", "velaux-tls")
	require.NoError(t, err)
	assert.Empty(t, got, "no Secret yet, so no CA to give")
}

func TestAnIPHostIsCoveredAsAnIPAddress(t *testing.T) {
	sec, err := Ensure(context.Background(), newClient(), "vela-system", "tls", []string{"10.0.0.5"})
	require.NoError(t, err)
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(sec.Data[CAKey]))
	_, err = leaf(t, sec).Verify(x509.VerifyOptions{DNSName: "10.0.0.5", Roots: pool})
	assert.NoError(t, err, "a client connecting to https://10.0.0.5 checks IP SANs")
	assert.True(t, leaf(t, sec).IPAddresses[0].Equal(net.ParseIP("10.0.0.5")))
}

func TestACertificateRenewedNearTheCAsEndIsUnderANewCA(t *testing.T) {
	ctx := context.Background()
	cli := newClient()
	_, err := Ensure(ctx, cli, "vela-system", "tls", hosts)
	require.NoError(t, err)
	late := time.Now().Add(CALifetime - CertLifetime/2)
	now = func() time.Time { return late }
	defer func() { now = time.Now }()
	sec, err := Ensure(ctx, cli, "vela-system", "tls", hosts)
	require.NoError(t, err)
	assert.False(t, leaf(t, sec).NotAfter.After(caOf(t, sec).NotAfter), "never valid past its CA")

	later := time.Now().Add(CALifetime + 24*time.Hour)
	now = func() time.Time { return later }
	sec, err = Ensure(ctx, cli, "vela-system", "tls", hosts)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(sec.Data[CAKey]))
	_, err = leaf(t, sec).Verify(x509.VerifyOptions{DNSName: hosts[0], Roots: pool, CurrentTime: later})
	assert.NoError(t, err)
}

func caOf(t *testing.T, sec *corev1.Secret) *x509.Certificate {
	t.Helper()
	b, _ := pem.Decode(sec.Data[CAKey])
	require.NotNil(t, b)
	c, err := x509.ParseCertificate(b.Bytes)
	require.NoError(t, err)
	return c
}

func TestAnEmptySecretTheInstallMadeIsFilledIn(t *testing.T) {
	made := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: "velaux-tls"},
		Type:       corev1.SecretTypeTLS,
		Data:       map[string][]byte{corev1.TLSCertKey: {}, corev1.TLSPrivateKeyKey: {}},
	}
	s := runtime.NewScheme()
	_ = corev1.AddToScheme(s)
	cli := fake.NewClientBuilder().WithScheme(s).WithObjects(made).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(context.Context, client.WithWatch, client.Object, ...client.CreateOption) error {
			return errors.New("the portal may not create Secrets in vela-system")
		},
	}).Build()

	sec, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)

	require.NoError(t, err)
	assert.Equal(t, hosts[0], leaf(t, sec).Subject.CommonName)
	assert.Equal(t, "true", sec.Annotations[AnnotationGenerated], "made here, so renewed here")
	again, err := Ensure(context.Background(), cli, "vela-system", "velaux-tls", hosts)
	require.NoError(t, err)
	assert.Equal(t, sec.Data[corev1.TLSCertKey], again.Data[corev1.TLSCertKey])
}
