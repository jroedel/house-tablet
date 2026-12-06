package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The tests make throwaway keys in temporary folders of their own: never the
// release key, and never secrets.env at the repository's root.

func files(t *testing.T) (env, example, digest string) {
	t.Helper()
	dir := t.TempDir()

	env = filepath.Join(dir, "secrets.env")
	example = filepath.Join(dir, "secrets.env.example")
	digest = filepath.Join(dir, "release-cert.sha256")

	if err := os.WriteFile(example, []byte("# the example\nOTHER=kept\nRELEASE_APK_KEY_B64=\nRELEASE_APK_CERT_B64=\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	return env, example, digest
}

func TestKeygenThenCheck(t *testing.T) {
	env, example, digest := files(t)

	var out bytes.Buffer
	if err := keygen(env, example, digest, &out); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(env)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("secrets.env is %v, want 0600", info.Mode().Perm())
	}

	lines, _ := readLines(env)
	if v, _ := value(lines, "OTHER"); v != "kept" {
		t.Errorf("keygen lost another line of secrets.env: OTHER=%q", v)
	}

	if err := check(env, digest, &out); err != nil {
		t.Fatalf("check after keygen: %v", err)
	}

	// The digest is the certificate's, as apksigner prints it.
	certB64, _ := value(lines, envCert)
	der, _ := base64.StdEncoding.DecodeString(certB64)
	sum := sha256.Sum256(der)
	b, _ := os.ReadFile(digest)
	if strings.TrimSpace(string(b)) != hex.EncodeToString(sum[:]) {
		t.Errorf("release-cert.sha256 is %q, not the certificate's SHA-256", b)
	}

	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	if cert.Subject.CommonName != "house-tablet release" || cert.NotAfter.Sub(cert.NotBefore) < validity {
		t.Errorf("the certificate: %s, valid %s to %s", cert.Subject, cert.NotBefore, cert.NotAfter)
	}
}

func TestKeygenRefusesToReplaceAKey(t *testing.T) {
	env, example, digest := files(t)

	var out bytes.Buffer
	if err := keygen(env, example, digest, &out); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(env)

	if err := keygen(env, example, digest, &out); err == nil {
		t.Fatal("a second keygen replaced the release key")
	}

	if after, _ := os.ReadFile(env); !bytes.Equal(before, after) {
		t.Error("a refused keygen changed secrets.env")
	}
}

func TestCheckFindsAMismatch(t *testing.T) {
	env, example, digest := files(t)

	var out bytes.Buffer
	if err := keygen(env, example, digest, &out); err != nil {
		t.Fatal(err)
	}

	// Another key's digest committed.
	if err := os.WriteFile(digest, []byte(strings.Repeat("ab", 32)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := check(env, digest, &out); err == nil {
		t.Error("check passed with another certificate's digest committed")
	}

	// A certificate that is not the key's.
	_, other, err := makeKey(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	lines, _ := readLines(env)
	lines = set(lines, envCert, base64.StdEncoding.EncodeToString(other))
	if err := writeLines(env, lines, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := fromEnv(env); err == nil {
		t.Error("a certificate that isn't the key's was accepted")
	}
}

func TestSecret(t *testing.T) {
	env, example, digest := files(t)

	var out bytes.Buffer
	if err := keygen(env, example, digest, &out); err != nil {
		t.Fatal(err)
	}
	lines, _ := readLines(env)

	for which, name := range map[string]string{"key": envKey, "cert": envCert} {
		var got bytes.Buffer
		if err := secret(env, which, &got); err != nil {
			t.Fatal(err)
		}
		if want, _ := value(lines, name); got.String() != want {
			t.Errorf("secret %s is not %s's value", which, name)
		}
	}

	if err := secret(env, "password", &out); err == nil {
		t.Error("an unknown secret was printed")
	}
}

// TestApksignerAgrees signs an APK with a throwaway key made as keygen makes
// one, and checks apksigner reads back the digest keygen would commit. It
// needs Android's build tools, so it runs only when pointed at them:
//
//	APKSIGNER=$ANDROID_HOME/build-tools/36.0.0/apksigner TEST_APK=some.apk go test ./scripts/releasekey
func TestApksignerAgrees(t *testing.T) {
	apksigner, apk := os.Getenv("APKSIGNER"), os.Getenv("TEST_APK")
	if apksigner == "" || apk == "" {
		t.Skip("APKSIGNER and TEST_APK not set")
	}

	key, cert, err := makeKey(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, _ := x509.MarshalPKCS8PrivateKey(key)

	dir := t.TempDir()
	keyFile, certFile, out := filepath.Join(dir, "k.pk8"), filepath.Join(dir, "c.der"), filepath.Join(dir, "signed.apk")
	os.WriteFile(keyFile, pkcs8, 0o600)
	os.WriteFile(certFile, cert, 0o600)

	if b, err := exec.Command(apksigner, "sign", "--key", keyFile, "--cert", certFile, "--out", out, apk).CombinedOutput(); err != nil {
		t.Fatalf("apksigner sign: %v\n%s", err, b)
	}

	b, err := exec.Command(apksigner, "verify", "--print-certs", out).CombinedOutput()
	if err != nil {
		t.Fatalf("apksigner verify: %v\n%s", err, b)
	}

	if want := "certificate SHA-256 digest: " + certDigest(cert); !strings.Contains(string(b), want) {
		t.Fatalf("apksigner printed\n%s\nwant a line with %q", b, want)
	}
}
