package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)

const (
	privatePEM = "server.pem"
	publicPEM  = "certificate.pem"
)

func loadLocalCertificate(workspace, directory, host string, now time.Time) (tls.Certificate, string, error) {
	root, err := openTLSDirectory(workspace, directory)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("open generated TLS directory: %w", err)
	}
	defer root.Close()
	if info, err := root.Stat("."); err != nil {
		return tls.Certificate{}, "", err
	} else if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return tls.Certificate{}, "", errors.New("the generated TLS directory must be private (mode 0700); use -tls-dir on a filesystem that supports private files")
	}
	pair, err := readLocalKeyPair(root)
	if errors.Is(err, os.ErrNotExist) {
		var generated []byte
		generated, err = generateLocalPEM(host, now)
		if err == nil {
			err = publishTLSFile(root, privatePEM, generated, 0o600)
			clear(generated)
		}
		if err == nil {
			pair, err = readLocalKeyPair(root)
		}
	}
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("load generated TLS identity in %s: %w", root.Name(), err)
	}
	if err := checkCertificate(pair, host, now); err != nil {
		return tls.Certificate{}, "", fmt.Errorf("generated TLS identity in %s: %w; use a supplied pair or deliberately replace the local identity and trust its new certificate", root.Name(), err)
	}
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Leaf.Raw})
	if err := publishTLSFile(root, publicPEM, certificate, 0o644); err != nil {
		return tls.Certificate{}, "", fmt.Errorf("publish the local public TLS certificate: %w", err)
	}
	if info, err := root.Lstat(publicPEM); err != nil || !info.Mode().IsRegular() {
		return tls.Certificate{}, "", errors.New("the local public TLS certificate must be a regular file")
	}
	public, err := root.ReadFile(publicPEM)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("read the local public TLS certificate: %w", err)
	}
	if !bytes.Equal(public, certificate) {
		return tls.Certificate{}, "", fmt.Errorf("%s does not match the saved TLS identity; restore the matching certificate or remove the public certificate file to regenerate it", filepath.Join(root.Name(), publicPEM))
	}
	return pair, filepath.Join(root.Name(), publicPEM), nil
}

func openTLSDirectory(workspace, directory string) (*os.Root, error) {
	if directory != "" {
		return openOrCreateTLSRoot(directory)
	}
	root, err := openOrCreateTLSRoot(workspace)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	const local = ".skyview/tls"
	if err := root.MkdirAll(local, 0o700); err != nil {
		return nil, err
	}
	return root.OpenRoot(local)
}

func openOrCreateTLSRoot(directory string) (*os.Root, error) {
	path, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	var missing string
	for {
		root, err := os.OpenRoot(path)
		if err == nil {
			if missing == "" {
				return root, nil
			}
			defer root.Close()
			// Create missing directories through the open ancestor instead of reopening their path.
			if err := root.MkdirAll(missing, 0o700); err != nil {
				return nil, err
			}
			return root.OpenRoot(missing)
		}
		parent := filepath.Dir(path)
		if !errors.Is(err, os.ErrNotExist) || parent == path {
			return nil, err
		}
		missing = filepath.Join(filepath.Base(path), missing)
		path = parent
	}
}

func readLocalKeyPair(root *os.Root) (tls.Certificate, error) {
	info, err := root.Lstat(privatePEM)
	if err != nil {
		return tls.Certificate{}, err
	}
	if !info.Mode().IsRegular() {
		return tls.Certificate{}, errors.New("generated server.pem must be a regular file")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return tls.Certificate{}, errors.New("generated server.pem is accessible to other users; restrict its permissions or use -tls-dir on a filesystem that supports private files")
	}
	data, err := root.ReadFile(privatePEM)
	if err != nil {
		return tls.Certificate{}, err
	}
	defer clear(data)
	return tls.X509KeyPair(data, data)
}

// Publish a complete file without replacing a concurrently created identity.
func publishTLSFile(root *os.Root, name string, data []byte, mode os.FileMode) error {
	if _, err := root.Lstat(name); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	temporary := ".tls-" + rand.Text()
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer root.Remove(temporary)
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if err := root.Link(temporary, name); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}

func generateLocalPEM(host string, now time.Time) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	leaf := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "SkyView local workbench"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	if ip := net.ParseIP(host); ip != nil {
		if !slices.ContainsFunc(leaf.IPAddresses, ip.Equal) {
			leaf.IPAddresses = append(leaf.IPAddresses, ip)
		}
	} else if host != "" && host != "localhost" {
		leaf.DNSNames = append(leaf.DNSNames, host)
	}
	certificate, err := x509.CreateCertificate(rand.Reader, leaf, leaf, key.Public(), key)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	defer clear(private)
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})...), nil
}

func checkCertificate(pair tls.Certificate, host string, now time.Time) error {
	leaf := pair.Leaf
	if leaf == nil {
		return errors.New("TLS certificate has no readable leaf")
	}
	if now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return fmt.Errorf("TLS certificate is not valid at the current time (valid %s through %s)", leaf.NotBefore.Format(time.RFC3339), leaf.NotAfter.Format(time.RFC3339))
	}
	if len(leaf.ExtKeyUsage) != 0 && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageAny) {
		return errors.New("TLS certificate does not allow server authentication")
	}
	if host != "" {
		if err := leaf.VerifyHostname(host); err != nil {
			return fmt.Errorf("TLS certificate does not cover %q: %w", host, err)
		}
	}
	return nil
}
