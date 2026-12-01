package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/management"
)

func TestMirrorResolvesPublishedReleaseAndRechecksRevocations(t *testing.T) {
	root, releaseKey := publisher(t)
	public, receiptKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root.Trust.Keys = append(root.Trust.Keys, management.Key{ID: "receipt", Roles: []string{"release"}, Public: base64.RawURLEncoding.EncodeToString(public)})
	now := time.Now().UTC()
	raw, artifact := archive(t, "")
	manifest := Manifest{Schema: 1, RepositoryID: root.RepositoryID, ReleaseID: 789, Version: "v1.7.0", Commit: strings.Repeat("a", 40), Artifacts: []Artifact{artifact}, ControlProtocol: 1, CompatibleWorkers: []string{"v1.7.0"}}
	signed := envelope(t, ReleaseDomain, manifest, releaseKey)
	release := Release{ID: manifest.ReleaseID, Tag: manifest.Version, Immutable: true, Published: now, Assets: []GitHubAsset{{ID: artifact.ID, Name: artifact.Name, Size: artifact.Size, Digest: "sha256:" + artifact.SHA256, State: "uploaded"}}}
	publication := MirrorPublication{Schema: 1, RepositoryID: root.RepositoryID, OwnerID: root.OwnerID, Commit: manifest.Commit, Release: release, Manifest: signed}
	signReceipt := func(p MirrorPublication) []byte {
		t.Helper()
		env, err := management.Sign(PublicationDomain, management.Marshal(p), "receipt", receiptKey)
		if err != nil {
			t.Fatal(err)
		}
		return management.Marshal(env)
	}
	receipt := signReceipt(publication)
	catalog, err := NewCatalog(root, 5, manifest.Version, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	catalogBytes := management.Marshal(envelope(t, CatalogDomain, catalog, releaseKey))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("credentials reached the mirror")
		}
		switch r.URL.Path {
		case "/topo/releases/v1.7.0.json":
			w.Write(receipt)
		case "/topo/security.json":
			w.Write(catalogBytes)
		case "/topo/sha256/" + artifact.SHA256:
			w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("TOPO_RELEASE_METADATA_MIRROR", server.URL+"/topo")
	t.Setenv("TOPO_RELEASE_MIRROR", "")
	t.Setenv("TOPO_RELEASE_GITHUB_TOKEN", "github-only")
	client := NewGitHub()
	defer client.Close()
	client.mirror.TLSClientConfig.RootCAs = x509.NewCertPool()
	client.mirror.TLSClientConfig.RootCAs.AddCert(server.Certificate())
	client.metadata.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("mirror resolution contacted the GitHub API")
		return nil, nil
	})
	ctx := t.Context()
	result, err := client.Resolve(ctx, root, manifest.Version, "linux", "amd64", 4, now)
	if err != nil || result.Artifact != artifact {
		t.Fatalf("verified mirror resolution = %+v, %v", result.Artifact, err)
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "archive"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := client.Download(ctx, result.Artifact, f); err != nil {
		t.Fatal(err)
	}
	if saved, err := os.ReadFile(f.Name()); err != nil || !bytes.Equal(saved, raw) {
		t.Fatal("downloaded archive differs", err)
	}
	if _, err := client.Resolve(ctx, root, manifest.Version, "linux", "amd64", 6, now); err == nil {
		t.Fatal("mirror served a catalog below the recorded floor")
	}
	if _, err := verifyPublication(management.Marshal(signed), root, catalog, manifest.Version, "linux", "amd64", now); err == nil {
		t.Fatal("draft manifest used in place of a publication receipt")
	}
	for _, change := range []func(*MirrorPublication){
		func(p *MirrorPublication) { p.Release.Draft = true },
		func(p *MirrorPublication) { p.Release.Immutable = false },
		func(p *MirrorPublication) { p.Release.Tag = "v1.6.0" },
		func(p *MirrorPublication) { p.OwnerID++ },
		func(p *MirrorPublication) { p.Commit = strings.Repeat("b", 40) },
	} {
		p := publication
		change(&p)
		if _, err := verifyPublication(signReceipt(p), root, catalog, manifest.Version, "linux", "amd64", now); err == nil {
			t.Fatal("inconsistent publication accepted")
		}
	}
	for _, id := range []string{"release", "receipt"} {
		catalog.RevokedKeys = []string{id}
		if result.CheckCatalog(catalog) == nil {
			t.Fatal("cached mirror resolution accepted revoked signer", id)
		}
		if _, err := verifyPublication(receipt, root, catalog, manifest.Version, "linux", "amd64", now); err == nil {
			t.Fatal("new mirror resolution accepted revoked signer", id)
		}
	}
}
