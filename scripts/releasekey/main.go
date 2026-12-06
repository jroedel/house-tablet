// Command releasekey makes and keeps the release signing key: the key every
// APK the tablet installs is signed with (docs/13-releases-and-ci.md, "The
// release signing key"; docs/14).
//
// Android installs an update only if it is signed with the same key as the
// app already installed, so this key is the one thing that can put code on
// the kitchen wall, and losing it means the tablet can't take another update
// until it is provisioned again by hand (docs/04).
//
// It is an RSA key and a self-signed certificate, which apksigner takes as two
// files (--key, a PKCS#8 private key; --cert, the X.509 certificate), so no
// Java keystore and no keytool are involved. Both live in secrets.env at the
// repository's root, which the person keeps in their password vault, as every
// sibling project keeps its secrets.env. From there they go to one place only:
// the GitHub Actions secrets RELEASE_APK_KEY and RELEASE_APK_CERT, which the
// release job signs with. What is committed is release-cert.sha256, the
// certificate's SHA-256: the same digest `apksigner verify --print-certs`
// prints, which the release job checks every APK against, and the release
// job's `ready` gate waits for.
//
//	releasekey keygen         make the key: key and certificate into secrets.env, the digest into release-cert.sha256
//	releasekey secret key     print RELEASE_APK_KEY's value, for `gh secret set` (make release-send-secret)
//	releasekey secret cert    the same for RELEASE_APK_CERT
//	releasekey check          do secrets.env's key and certificate belong together, and match release-cert.sha256?
//	releasekey fingerprint    the certificate's SHA-256, from secrets.env
//
// Every command reads secrets.env, so every command is a person's, reached
// through the `make release-*` targets that .claude/settings.json denies to
// agents (CLAUDE.md, section 6). Its tests make throwaway keys of their own.
//
// Adapted from reconcile-checks' releasekey, which signs with Ed25519; only
// its handling of secrets.env and its shape are kept.
package main

import (
	"bufio"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"strings"
	"time"
)

// The lines in secrets.env: the standard base64 of the PKCS#8 private key, and
// of the certificate's DER.
const (
	envKey  = "RELEASE_APK_KEY_B64"
	envCert = "RELEASE_APK_CERT_B64"
)

// keyBits: RSA, which every Android signs and verifies, at a size that will
// outlive the tablet. The certificate's validity is long for the same reason:
// Android does not check it on install, but the advice is 25 years or more,
// and nothing is gained by a key that has to be replaced.
const (
	keyBits  = 4096
	validity = 30 * 365 * 24 * time.Hour
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("releasekey", flag.ContinueOnError)
	fs.SetOutput(stderr)
	env := fs.String("env", "secrets.env", "the secrets file")
	example := fs.String("example", "secrets.env.example", "what a new secrets file starts from")
	digest := fs.String("digest", "release-cert.sha256", "the committed certificate digest")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	var err error

	switch cmd := fs.Arg(0); cmd {
	case "keygen":
		err = keygen(*env, *example, *digest, stdout)
	case "secret":
		err = secret(*env, fs.Arg(1), stdout)
	case "check":
		err = check(*env, *digest, stdout)
	case "fingerprint":
		err = fingerprint(*env, stdout)
	default:
		fmt.Fprintln(stderr, "usage: releasekey keygen | secret key|cert | check | fingerprint")
		return 2
	}

	if err != nil {
		fmt.Fprintln(stderr, "releasekey:", err)
		return 1
	}

	return 0
}

func keygen(env, example, digest string, stdout io.Writer) error {
	lines, err := readLines(env)

	switch {
	case errors.Is(err, os.ErrNotExist):
		if lines, err = readLines(example); err != nil {
			return fmt.Errorf("there is no %s, and no %s to start one from: %w", env, example, err)
		}
	case err != nil:
		return err
	}

	if v, _ := value(lines, envKey); v != "" {
		return fmt.Errorf("%s already holds a release key. Replacing it would leave the tablet unable to take another update without being provisioned again, so it is not done by running this again; see docs/13, \"The release signing key\"", env)
	}

	key, cert, err := makeKey(time.Now())
	if err != nil {
		return err
	}

	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}

	lines = set(lines, envKey, base64.StdEncoding.EncodeToString(pkcs8))
	lines = set(lines, envCert, base64.StdEncoding.EncodeToString(cert))

	if err := writeLines(env, lines, 0o600); err != nil {
		return err
	}

	sum := certDigest(cert)
	if err := os.WriteFile(digest, []byte(sum+"\n"), 0o644); err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Made the release key; its certificate's SHA-256 is %s.\n", sum)
	fmt.Fprintf(stdout, "  The key and certificate are in %s: save that file in your password vault now.\n", env)
	fmt.Fprintf(stdout, "  The digest is %s: commit it, by pull request.\n", digest)
	fmt.Fprintln(stdout, "  Then: make release-send-secret, and make release-status.")

	return nil
}

// makeKey makes the key and its self-signed certificate, as DER.
func makeKey(now time.Time) (*rsa.PrivateKey, []byte, error) {
	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return nil, nil, err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, err
	}

	// A name that says what it is and nothing about the house: the
	// certificate travels inside every APK, in a public repository's
	// releases (CLAUDE.md, "This repository is public").
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "house-tablet release"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(validity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}

	cert, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}

	return key, cert, nil
}

// secret prints one of the two values the GitHub secrets hold: the base64 of
// the key or of the certificate, as the release job decodes them.
func secret(env, which string, stdout io.Writer) error {
	name := map[string]string{"key": envKey, "cert": envCert}[which]
	if name == "" {
		return errors.New("which secret: key or cert")
	}

	lines, err := readLines(env)
	if err != nil {
		return err
	}

	v, _ := value(lines, name)
	if v == "" {
		return fmt.Errorf("%s has no %s; run make release-keygen", env, name)
	}

	fmt.Fprint(stdout, v)

	return nil
}

func check(env, digest string, stdout io.Writer) error {
	cert, err := fromEnv(env)
	if err != nil {
		return err
	}

	b, err := os.ReadFile(digest)
	if err != nil {
		return fmt.Errorf("%w (made by make release-keygen, committed by pull request)", err)
	}

	sum := certDigest(cert)
	if strings.TrimSpace(string(b)) != sum {
		return fmt.Errorf("%s says %s, but %s's certificate is %s", digest, strings.TrimSpace(string(b)), env, sum)
	}

	fmt.Fprintf(stdout, "%s holds a release key and its certificate, and %s matches it: %s\n", env, digest, sum)

	return nil
}

func fingerprint(env string, stdout io.Writer) error {
	cert, err := fromEnv(env)
	if err != nil {
		return err
	}

	fmt.Fprintln(stdout, certDigest(cert))

	return nil
}

// fromEnv reads the key and the certificate from secrets.env, checks they
// belong together, and returns the certificate's DER.
func fromEnv(env string) ([]byte, error) {
	lines, err := readLines(env)
	if err != nil {
		return nil, err
	}

	keyB64, _ := value(lines, envKey)
	certB64, _ := value(lines, envCert)
	if keyB64 == "" || certB64 == "" {
		return nil, fmt.Errorf("%s has no release key; run make release-keygen", env)
	}

	keyDER, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		return nil, fmt.Errorf("%s in %s is not base64: %w", envKey, env, err)
	}
	certDER, err := base64.StdEncoding.DecodeString(certB64)
	if err != nil {
		return nil, fmt.Errorf("%s in %s is not base64: %w", envCert, env, err)
	}

	key, err := x509.ParsePKCS8PrivateKey(keyDER)
	if err != nil {
		return nil, fmt.Errorf("%s in %s: %w", envKey, env, err)
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, fmt.Errorf("%s in %s: %w", envCert, env, err)
	}

	priv, ok := key.(*rsa.PrivateKey)
	pub, ok2 := cert.PublicKey.(*rsa.PublicKey)
	if !ok || !ok2 || !priv.PublicKey.Equal(pub) {
		return nil, fmt.Errorf("the certificate in %s is not the key's", env)
	}

	return certDER, nil
}

// certDigest is the SHA-256 of the certificate, in the lower-case hex that
// apksigner prints as "certificate SHA-256 digest".
func certDigest(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// --- secrets.env, as reconcile-checks reads and writes it ---------------------

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}

	return lines, sc.Err()
}

func value(lines []string, key string) (string, bool) {
	for _, l := range lines {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if ok && strings.TrimSpace(k) == key {
			v = strings.TrimSpace(v)
			if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
				v = v[1 : len(v)-1]
			}

			return v, true
		}
	}

	return "", false
}

func set(lines []string, key, v string) []string {
	for i, l := range lines {
		if k, _, ok := strings.Cut(strings.TrimSpace(l), "="); ok && strings.TrimSpace(k) == key {
			lines[i] = key + "=" + v
			return lines
		}
	}

	return append(lines, key+"="+v)
}

func writeLines(path string, lines []string, mode os.FileMode) error {
	data := strings.Join(lines, "\n") + "\n"

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(data), mode); err != nil {
		return err
	}

	return os.Rename(tmp, path)
}
