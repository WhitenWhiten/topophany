package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/WhitenWhiten/topophany/internal/management"
)

const OCIArchiveName = "topophany.oci.tar"
const maxOCIArchiveBytes = 1 << 30

const OfficialRepositoryID int64 = 1417739003
const OfficialOwnerID int64 = 31219380

func DecodeRelease(raw []byte) (Release, error) {
	var fields map[string]json.RawMessage
	if e := management.Decode(raw, &fields, 1<<20); e != nil {
		return Release{}, e
	}
	var r Release
	e := json.Unmarshal(raw, &r)
	return r, e
}
func BuildManifest(root Root, release Release, sourceCommit, dir string, rollback []string, compatibleWorkers ...[]string) (Manifest, error) {
	if e := root.Validate(time.Now()); e != nil {
		return Manifest{}, e
	}
	if _, e := Version(release.Tag); e != nil {
		return Manifest{}, e
	}
	if release.ID <= 0 || !release.Draft || release.Prerelease || !commit.MatchString(sourceCommit) || !filepath.IsAbs(dir) {
		return Manifest{}, errors.New("managed_manifest_requires_stable_draft_and_exact_commit")
	}
	if e := management.ValidateDirectory(dir, false); e != nil {
		return Manifest{}, e
	}
	m := Manifest{CompatibleWorkers: []string{release.Tag}, Schema: 1, RepositoryID: root.RepositoryID, ReleaseID: release.ID, Version: release.Tag, Commit: sourceCommit, ControlProtocol: 1, RollbackFrom: rollback}
	if len(compatibleWorkers) > 0 && len(compatibleWorkers[0]) > 0 {
		m.CompatibleWorkers = compatibleWorkers[0]
	}
	for _, v := range m.CompatibleWorkers {
		if _, e := Version(v); e != nil {
			return m, e
		}
	}
	for _, v := range rollback {
		if _, e := Version(v); e != nil {
			return m, e
		}
	}
	scratch, e := os.MkdirTemp("", "topophany-release-inspection-")
	if e != nil {
		return m, e
	}
	defer os.RemoveAll(scratch)
	for _, osName := range []string{"linux", "darwin", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name, _ := ArtifactName(release.Tag, osName, arch)
			var asset GitHubAsset
			count := 0
			for _, a := range release.Assets {
				if a.Name == name {
					asset = a
					count++
				}
			}
			if count != 1 || asset.ID <= 0 || asset.State != "uploaded" || asset.Size < 1 || asset.Size > 128<<20 {
				return m, errors.New("draft_archive_missing_or_invalid")
			}
			path := filepath.Join(dir, name)
			if e = management.ValidateLocalFile(path, false, false); e != nil {
				return m, e
			}
			archive, e := os.Open(path)
			if e != nil {
				return m, e
			}
			a := Artifact{ID: asset.ID, Name: name, OS: osName, Arch: arch, Size: asset.Size}
			if len(asset.Digest) != 71 || asset.Digest[:7] != "sha256:" {
				archive.Close()
				return m, errors.New("github_asset_digest_required")
			}
			a.SHA256 = asset.Digest[7:]
			binary, e := os.CreateTemp(scratch, "candidate-")
			if e != nil {
				archive.Close()
				return m, e
			}
			e = extractArchive(archive, &a, binary, true)
			archive.Close()
			binary.Close()
			if e != nil {
				return m, e
			}
			if a.BinarySize < 1 {
				return m, errors.New("empty_release_binary")
			}
			m.Artifacts = append(m.Artifacts, a)
		}
	}
	return m, nil
}

type PublicationReceipt struct {
	Schema         int           `json:"schema"`
	Version        string        `json:"version"`
	ReleaseID      int64         `json:"release_id"`
	Commit         string        `json:"commit"`
	Assets         []GitHubAsset `json:"assets"`
	ManifestSHA256 string        `json:"manifest_sha256"`
}

func VerifyDraft(root Root, release Release, sourceCommit, dir string) (PublicationReceipt, error) {
	receipt := PublicationReceipt{}
	raw, e := management.ReadLocal(filepath.Join(dir, "topophany-update.json"), 256<<10, false, false)
	if e != nil {
		return receipt, e
	}
	var env management.Envelope
	if e = management.Decode(raw, &env, 256<<10); e != nil {
		return receipt, e
	}
	m, e := VerifyManifest(env, root, time.Now())
	if e != nil {
		return receipt, e
	}
	// Reverification after immutable publication supports retrying an interrupted
	// registry copy without rebuilding or accepting a mutable published release.
	inspection := release
	if !inspection.Draft && inspection.Immutable {
		inspection.Draft = true
	}
	inspected, e := BuildManifest(root, inspection, sourceCommit, dir, m.RollbackFrom, m.CompatibleWorkers)
	if e != nil {
		return receipt, e
	}
	if management.Digest(management.Marshal(inspected)) != management.Digest(management.Marshal(m)) {
		return receipt, errors.New("signed_manifest_differs_from_uploaded_archives")
	}
	allowed := map[string]bool{"topophany-update.json": true, "SHA256SUMS.txt": true, "CHANGELOG.md": true, "RELEASE_NOTES.md": true, OCIArchiveName: true}
	for _, a := range m.Artifacts {
		allowed[a.Name] = true
	}
	seen := map[string]bool{}
	found := false
	for _, a := range release.Assets {
		if !allowed[a.Name] || seen[a.Name] || a.State != "uploaded" {
			return receipt, errors.New("unexpected_release_asset")
		}
		seen[a.Name] = true
		if a.Name == OCIArchiveName {
			if e := verifyOCIAsset(dir, a); e != nil {
				return receipt, e
			}
		}
		if a.Name == "topophany-update.json" {
			found = true
			if a.Size != int64(len(raw)) || a.Digest != "sha256:"+management.Digest(raw) {
				return receipt, errors.New("uploaded_signature_differs")
			}
		}
	}
	if !found {
		return receipt, errors.New("upload_signed_manifest_before_publication")
	}
	return PublicationReceipt{1, m.Version, m.ReleaseID, m.Commit, release.Assets, management.Digest(raw)}, nil
}

// OCI provenance and the platform index are checked by the read-only workflow.
// This gate binds the optional fixed-name archive to GitHub's exact bytes.
func verifyOCIAsset(dir string, asset GitHubAsset) error {
	if asset.ID <= 0 || asset.Size <= 0 || asset.Size > maxOCIArchiveBytes || len(asset.Digest) != 71 || asset.Digest[:7] != "sha256:" || !management.HashOK(asset.Digest[7:]) {
		return errors.New("invalid_oci_asset")
	}
	path := filepath.Join(dir, OCIArchiveName)
	if err := management.ValidateLocalFile(path, false, false); err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != asset.Size {
		return errors.New("oci_asset_size_differs")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, asset.Size+1))
	if err != nil {
		return err
	}
	if n != asset.Size || hex.EncodeToString(hash.Sum(nil)) != asset.Digest[7:] {
		return errors.New("oci_asset_digest_differs")
	}
	return nil
}
