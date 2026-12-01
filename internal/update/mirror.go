package update

import (
	"context"
	"errors"
	"time"

	"github.com/WhitenWhiten/topophany/internal/management"
)

// PublicationDomain separates a publisher's confirmation of a released,
// immutable GitHub asset from the manifest signed while the release was a draft.
const PublicationDomain = "topophany.published-release.v1"

type MirrorPublication struct {
	Schema       int                 `json:"schema"`
	RepositoryID int64               `json:"repository_id"`
	OwnerID      int64               `json:"owner_id"`
	Commit       string              `json:"commit"`
	Release      Release             `json:"release"`
	Manifest     management.Envelope `json:"signed_manifest"`
}

func (g *GitHub) MirrorReceipt(ctx context.Context, root Root, version string, now time.Time) (MirrorPublication, error) {
	result, err := g.officialRelease(ctx, root, version, now)
	if err != nil {
		return MirrorPublication{}, err
	}
	catalog, err := g.readCatalog(ctx, "", root, 0, now)
	if err != nil {
		return MirrorPublication{}, err
	}
	var permitted bool
	for _, artifact := range result.Manifest.Artifacts {
		if err := matchPublishedAsset(result.Release, artifact); err != nil {
			return MirrorPublication{}, err
		}
		if catalog.Permits(result.Manifest, artifact, result.Envelope) == nil {
			permitted = true
		}
	}
	if !permitted {
		return MirrorPublication{}, errors.New("security catalog permits no artifact in this release")
	}
	return MirrorPublication{Schema: 1, RepositoryID: root.RepositoryID, OwnerID: root.OwnerID, Commit: result.Manifest.Commit, Release: result.Release, Manifest: result.Envelope}, nil
}

func (g *GitHub) mirrorMetadata(ctx context.Context, base, path string, limit int64) ([]byte, error) {
	r, err := g.mirrorRead(ctx, base, path, 15*time.Second)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	return readBounded(r.Body, limit)
}

func (g *GitHub) resolveMirror(ctx context.Context, base string, root Root, version, osName, arch string, floor uint64, now time.Time) (Resolution, error) {
	var out Resolution
	if err := root.Validate(now); err != nil {
		return out, err
	}
	if _, err := Version(version); err != nil {
		return out, err
	}
	raw, err := g.mirrorMetadata(ctx, base, "releases/"+version+".json", 512<<10)
	if err != nil {
		return out, err
	}
	catalog, err := g.readCatalog(ctx, base, root, floor, now)
	if err != nil {
		return out, err
	}
	return verifyPublication(raw, root, catalog, version, osName, arch, now)
}

func verifyPublication(raw []byte, root Root, catalog Catalog, version, osName, arch string, now time.Time) (Resolution, error) {
	var out Resolution
	var signed management.Envelope
	if err := management.Decode(raw, &signed, 512<<10); err != nil {
		return out, err
	}
	payload, err := management.Verify(PublicationDomain, "release", signed, root.Trust, now, 256<<10)
	if err != nil {
		return out, err
	}
	var publication MirrorPublication
	if err := management.Decode(payload, &publication, 256<<10); err != nil {
		return out, err
	}
	manifest, err := VerifyManifest(publication.Manifest, root, now)
	if err != nil {
		return out, err
	}
	if publication.Schema != 1 || publication.RepositoryID != root.RepositoryID || publication.OwnerID != root.OwnerID || publication.Commit != manifest.Commit || manifest.Version != version {
		return out, errors.New("mirror_publication_identity_mismatch")
	}
	out, err = resolutionFor(root, publication.Release, manifest, publication.Manifest, catalog, osName, arch, now)
	if err != nil {
		return Resolution{}, err
	}
	if err := catalog.Permits(manifest, out.Artifact, signed); err != nil {
		return Resolution{}, err
	}
	out.publication = &signed
	return out, nil
}

// CheckCatalog applies fresh revocations to every signature that authorized the
// selected archive, including a mirror's post-publication receipt when present.
func (r Resolution) CheckCatalog(catalog Catalog) error {
	if err := catalog.Permits(r.Manifest, r.Artifact, r.Envelope); err != nil {
		return err
	}
	if r.publication != nil {
		return catalog.Permits(r.Manifest, r.Artifact, *r.publication)
	}
	return nil
}
