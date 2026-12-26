package remote

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// BuildArtifact is the Actions artifact that holds a build of adp: the
// archives and checksums file GoReleaser writes, uploaded by the home
// repository's run that built them (#3's design, The remote tier installs
// the build).
const BuildArtifact = "adp-dist"

// ChecksumsFile is the build's checksums file, in sha256sum's format.
const ChecksumsFile = "checksums.txt"

// fetchBuild downloads BuildArtifact from the home repository's run
// BuildRun, checks the archive for this platform against the checksums
// file, and unpacks adp from it into dir. It gives adp's path. It reads the
// archive by its name, adp_<version>_<os>_<arch>.tar.gz, and never a
// release tool's own metadata.
func (r *Run) fetchBuild(ctx context.Context, dir string) (string, error) {
	home := r.Config.HomeRepo
	_, name, _ := strings.Cut(home, "/")
	tok, err := r.API.Token(ctx, r.Config.DispatchApp, r.Config.homeInstallation(), []string{name}, map[string]string{"actions": "read"})
	if err != nil {
		return "", fmt.Errorf("minting the token to download the build: %w", err)
	}
	auth := "token " + tok
	var list struct {
		Artifacts []struct {
			ID      int64  `json:"id"`
			Name    string `json:"name"`
			Expired bool   `json:"expired"`
		} `json:"artifacts"`
	}
	runPath := fmt.Sprintf("/repos/%s/actions/runs/%s", home, r.BuildRun)
	if err := r.API.Do(ctx, auth, http.MethodGet, runPath+"/artifacts?name="+BuildArtifact, nil, &list); err != nil {
		return "", fmt.Errorf("listing run %s's artifacts: %w", r.BuildRun, err)
	}
	var id int64
	for _, a := range list.Artifacts {
		if a.Name != BuildArtifact {
			continue
		}
		if a.Expired {
			return "", fmt.Errorf("run %s's artifact %s has expired: run the build again", r.BuildRun, BuildArtifact)
		}
		id = a.ID
	}
	if id == 0 {
		return "", fmt.Errorf("%s's run %s has no artifact %s", home, r.BuildRun, BuildArtifact)
	}
	data, err := r.API.Download(ctx, auth, fmt.Sprintf("/repos/%s/actions/artifacts/%d/zip", home, id))
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", BuildArtifact, err)
	}
	return unpackBuild(data, runtime.GOOS, runtime.GOARCH, dir)
}

// unpackBuild finds the archive for goos and goarch in the artifact's zip,
// checks it against the checksums file, and unpacks adp into dir.
func unpackBuild(zipData []byte, goos, goarch, dir string) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return "", fmt.Errorf("reading %s's zip: %w", BuildArtifact, err)
	}
	suffix := "_" + goos + "_" + goarch + ".tar.gz"
	var archive, sums *zip.File
	for _, f := range zr.File {
		base := path.Base(f.Name)
		switch {
		case base == ChecksumsFile:
			sums = f
		case strings.HasPrefix(base, "adp_") && strings.HasSuffix(base, suffix):
			if archive != nil {
				return "", fmt.Errorf("%s has two archives for %s/%s: %s and %s", BuildArtifact, goos, goarch, archive.Name, f.Name)
			}
			archive = f
		}
	}
	if archive == nil {
		return "", fmt.Errorf("%s has no archive for %s/%s, adp_<version>%s", BuildArtifact, goos, goarch, suffix)
	}
	if sums == nil {
		return "", fmt.Errorf("%s has no %s", BuildArtifact, ChecksumsFile)
	}
	archiveData, err := readZipped(archive)
	if err != nil {
		return "", err
	}
	sumsData, err := readZipped(sums)
	if err != nil {
		return "", err
	}
	name := path.Base(archive.Name)
	want, ok := checksumOf(sumsData, name)
	if !ok {
		return "", fmt.Errorf("%s has no line for %s", ChecksumsFile, name)
	}
	got := sha256.Sum256(archiveData)
	if hex.EncodeToString(got[:]) != want {
		return "", fmt.Errorf("%s's sha256 is %x, which doesn't match %s's %s", name, got, ChecksumsFile, want)
	}
	bin := filepath.Join(dir, "adp")
	if err := untarAdp(archiveData, bin); err != nil {
		return "", fmt.Errorf("unpacking %s: %w", name, err)
	}
	return bin, nil
}

func readZipped(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("reading %s from %s: %w", f.Name, BuildArtifact, err)
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// checksumOf is name's sha256 in a checksums file in sha256sum's format:
// "<hex>  <name>" per line, with "*" before the name in binary mode.
func checksumOf(sums []byte, name string) (string, bool) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		sum, file, ok := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		if ok && strings.TrimPrefix(strings.TrimSpace(file), "*") == name {
			return strings.ToLower(sum), true
		}
	}
	return "", false
}

// untarAdp writes the archive's top-level file adp to bin, executable.
func untarAdp(data []byte, bin string) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("the archive has no adp")
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || path.Clean(h.Name) != "adp" {
			continue
		}
		f, err := os.OpenFile(bin, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, tr); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
}
