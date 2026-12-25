//go:build integration || e2e

// Package fixtures holds shared test harness helpers. StartPostgres boots a
// PostgreSQL 19 testcontainer (the platform RDS major version) and returns
// its superuser DSN — mirroring the sibling IAM services' setupTestDB
// (retry ×3, wait for the second "ready" log line).
package fixtures

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// PostgresImage is the platform's RDS major version (LLD §3 stack).
const PostgresImage = "postgres:19-alpine"

// StartPostgres starts a disposable `audit` database and returns the
// superuser DSN. The container is terminated when t finishes.
func StartPostgres(t testing.TB) string {
	t.Helper()
	_, dsn := startPostgres(t)
	return dsn
}

// StartPostgresTLS is StartPostgres serving TLS with a throwaway certificate
// for 127.0.0.1 / localhost; the DSN verifies it (APP_ENV=prod requires a
// verified connection).
func StartPostgresTLS(t testing.TB) string {
	t.Helper()
	c, dsn := startPostgres(t)
	ctx := context.Background()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("tls key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.IPv6loopback},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("tls certificate: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("tls key encoding: %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	for path, b := range map[string][]byte{"/tmp/server.crt": certPEM, "/tmp/server.key": keyPEM} {
		if err := c.CopyToContainer(ctx, b, path, 0o644); err != nil {
			t.Fatalf("copy %s: %v", path, err)
		}
	}
	for _, cmd := range [][]string{
		{"sh", "-c", "chown postgres /tmp/server.key /tmp/server.crt && chmod 600 /tmp/server.key"},
		{"psql", "-U", "postgres", "-d", "audit", "-c", "ALTER SYSTEM SET ssl_cert_file = '/tmp/server.crt'"},
		{"psql", "-U", "postgres", "-d", "audit", "-c", "ALTER SYSTEM SET ssl_key_file = '/tmp/server.key'"},
		{"psql", "-U", "postgres", "-d", "audit", "-c", "ALTER SYSTEM SET ssl = 'on'"},
		{"psql", "-U", "postgres", "-d", "audit", "-c", "SELECT pg_reload_conf()"},
	} {
		code, _, err := c.Exec(ctx, cmd)
		if err != nil || code != 0 {
			t.Fatalf("enable tls (%v): exit %d: %v", cmd, code, err)
		}
	}
	ca := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(ca, certPEM, 0o600); err != nil {
		t.Fatalf("write ca: %v", err)
	}
	return strings.Replace(dsn, "sslmode=disable", "sslmode=verify-full&sslrootcert="+url.QueryEscape(ca), 1)
}

func startPostgres(t testing.TB) (container *tcpostgres.PostgresContainer, superDSN string) {
	t.Helper()
	if testing.Short() {
		t.Skip("postgres testcontainer skipped in -short mode")
	}
	ctx := context.Background()
	var (
		c   *tcpostgres.PostgresContainer
		dsn string
		err error
	)
	// On a loaded Docker host the "ready" log line can come before the port
	// mapping is published ("port 5432/tcp not found"), so the wait includes
	// the listening port, and a container whose DSN still cannot be resolved
	// counts as a failed attempt: it is terminated and a fresh one started.
	for attempt := 1; attempt <= 3; attempt++ {
		c, err = tcpostgres.Run(ctx, PostgresImage,
			tcpostgres.WithDatabase("audit"),
			tcpostgres.WithUsername("postgres"),
			tcpostgres.WithPassword("testpassword"),
			testcontainers.WithWaitStrategy(wait.ForAll(
				wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
				wait.ForListeningPort("5432/tcp"),
			).WithDeadline(90*time.Second)),
		)
		if err == nil {
			dsn, err = c.ConnectionString(ctx, "sslmode=disable")
			if err == nil {
				break
			}
			_ = c.Terminate(ctx) //nolint:errcheck // discarding a half-started container before retrying
			c = nil
		}
		time.Sleep(time.Duration(attempt) * time.Second)
	}
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		if err := c.Terminate(context.Background()); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})
	return c, dsn
}
