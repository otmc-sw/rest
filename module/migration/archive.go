/**
 * @License Apache License 2.0
 * @Copyright (c) 2026 OTMC Softwares. OTMC Golang REST.
 * @Contributors Nguyen Van Trung, Nguyen Thi Hoai, OTMC Contributors.
**/
package migration

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/otmc-sw/logger"
	rest "github.com/otmc-sw/rest"
)

// DataDir returns the configured data directory, created if needed.
func (m *Module) DataDir() (string, error) {
	if err := os.MkdirAll(m.cfg.DataDir, 0o755); err != nil {
		return "", fmt.Errorf("create data dir %q: %w", m.cfg.DataDir, err)
	}
	return filepath.Abs(m.cfg.DataDir)
}

// DoDirectoryBackup zips the data directory into the backup dir. The
// include/exclude globs come from Config.ArchiveIncludes/ArchiveExcludes.
func (m *Module) DoDirectoryBackup() (BackupFile, error) {
	dataDir, err := m.DataDir()
	if err != nil {
		return BackupFile{}, err
	}
	d, err := m.BackupDir()
	if err != nil {
		return BackupFile{}, err
	}

	// Never archive the backup or staging directories themselves. Both paths
	// must be absolute before Rel: DataDir is absolute while cfg.Dir/TempDir
	// may be relative, and a failed Rel silently skips the exclusion
	// (backups then zip themselves).
	excludes := append([]string{}, m.cfg.ArchiveExcludes...)
	includes := m.cfg.ArchiveIncludes
	for _, dir := range []string{d, m.cfg.TempDir} {
		if absDir, err := filepath.Abs(dir); err == nil {
			if rel, err := filepath.Rel(dataDir, absDir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				rel = filepath.ToSlash(rel)
				excludes = append(excludes, rel, rel+"/**")
			}
		}
	}

	name := fmt.Sprintf("%s_%s.zip", m.cfg.FilenamePrefix, time.Now().Format("20060102_150405"))
	zipPath := filepath.Join(d, name)

	// Write to a temp file in the staging dir first, then move it into the
	// backup dir: a failed archive never leaves a partial .zip behind and
	// the backup dir only contains finished files.
	tmpDir, err := m.TempDir()
	if err != nil {
		return BackupFile{}, err
	}
	tmp, err := os.CreateTemp(tmpDir, m.cfg.FilenamePrefix+"-*.zip")
	if err != nil {
		return BackupFile{}, fmt.Errorf("create temp archive file: %w", err)
	}
	tmpPath := tmp.Name()

	logger.Debug("📦 DoDirectoryBackup: archiving %s -> %s (includes: %v, excludes: %v)", dataDir, zipPath, includes, excludes)
	zw := zip.NewWriter(tmp)

	var count int
	walkErr := filepath.WalkDir(dataDir, func(p string, de os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dataDir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if de.IsDir() {
			return nil
		}
		if !matchAny(excludes, rel) && (len(includes) == 0 || matchAny(includes, rel)) {
			if err := addFileToZip(zw, p, rel); err != nil {
				return err
			}
			logger.Debug("📦 DoDirectoryBackup: added %s", rel)
			count++
		}
		return nil
	})

	if cerr := zw.Close(); cerr != nil && walkErr == nil {
		walkErr = cerr
	}
	if cerr := tmp.Close(); cerr != nil && walkErr == nil {
		walkErr = cerr
	}
	if walkErr != nil {
		os.Remove(tmpPath)
		return BackupFile{}, fmt.Errorf("archive data dir: %w", walkErr)
	}
	if count == 0 {
		os.Remove(tmpPath)
		return BackupFile{}, rest.NewError().BadRequest().Summary("no files matched the include/exclude patterns").Build()
	}

	if err := os.Rename(tmpPath, zipPath); err != nil {
		os.Remove(tmpPath)
		return BackupFile{}, fmt.Errorf("rename archive file: %w", err)
	}

	info, err := os.Stat(zipPath)
	if err != nil {
		return BackupFile{}, err
	}
	logger.Debug("✅ DoDirectoryBackup completed: %s (%d files, %d bytes)", name, count, info.Size())
	m.pruneBackups(context.Background())
	return BackupFile{
		Filename:  name,
		Filesize:  info.Size(),
		Timestamp: info.ModTime().Format(time.RFC3339),
		Message:   fmt.Sprintf("Archived %d file(s)", count),
	}, nil
}

func addFileToZip(zw *zip.Writer, fsPath, entryName string) error {
	info, err := os.Stat(fsPath)
	if err != nil {
		return err
	}
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	hdr.Name = entryName
	hdr.Method = zip.Deflate

	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	f, err := os.Open(fsPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

// DoDirectoryRestore extracts a stored .zip archive back into the data dir.
// Existing files are overwritten; files absent from the archive are kept.
func (m *Module) DoDirectoryRestore(filename string) (BackupFile, error) {
	if !strings.HasSuffix(strings.ToLower(filename), ".zip") {
		return BackupFile{}, rest.NewError().BadRequest().Summary("only .zip archives can be restored as directory backups").Build()
	}
	archivePath, err := m.BackupPath(filename)
	if err != nil {
		return BackupFile{}, err
	}
	return m.DoDirectoryRestoreFromPath(archivePath, filename)
}

// DoDirectoryRestoreFromPath extracts an archive file at an explicit path
// (e.g. a freshly uploaded temp file) into the data dir.
func (m *Module) DoDirectoryRestoreFromPath(archivePath, filename string) (BackupFile, error) {
	if _, err := os.Stat(archivePath); err != nil {
		return BackupFile{}, rest.NewError().NotFound().Summary("archive not found: " + filename).Build()
	}

	dataDir, err := m.DataDir()
	if err != nil {
		return BackupFile{}, err
	}

	logger.Debug("📂 DoDirectoryRestoreFromPath: extracting %s into %s", archivePath, dataDir)
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return BackupFile{}, fmt.Errorf("open archive: %w", err)
	}
	defer r.Close()

	var count int
	for _, f := range r.File {
		// Guard against zip-slip.
		clean := path.Clean(f.Name)
		if strings.HasPrefix(clean, "..") || path.IsAbs(clean) {
			return BackupFile{}, fmt.Errorf("archive contains unsafe path %q", f.Name)
		}
		target := filepath.Join(dataDir, filepath.FromSlash(clean))
		if !strings.HasPrefix(target+string(os.PathSeparator), dataDir+string(os.PathSeparator)) {
			return BackupFile{}, fmt.Errorf("archive contains unsafe path %q", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return BackupFile{}, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return BackupFile{}, err
		}
		if err := extractZipFile(f, target); err != nil {
			return BackupFile{}, fmt.Errorf("extract %s: %w", f.Name, err)
		}
		logger.Debug("📂 DoDirectoryRestoreFromPath: extracted %s", f.Name)
		count++
	}

	logger.Debug("✅ DoDirectoryRestoreFromPath completed: %d file(s)", count)
	return BackupFile{Filename: filename, Message: fmt.Sprintf("Restored %d file(s) into %s", count, dataDir)}, nil
}

func extractZipFile(f *zip.File, target string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, rc)
	return err
}

// matchAny reports whether rel matches at least one glob pattern. Patterns
// support `**` (any number of path segments), `*` and `?` within a segment.
func matchAny(patterns []string, rel string) bool {
	for _, p := range patterns {
		if p == "" {
			continue
		}
		if matchPattern(p, rel) {
			return true
		}
	}
	return false
}

func matchPattern(pattern, rel string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "/")
	rel = strings.TrimPrefix(rel, "/")
	patSegs := strings.Split(pattern, "/")
	pathSegs := strings.Split(rel, "/")
	return matchSegments(patSegs, pathSegs)
}

func matchSegments(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if matchSegments(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], segs[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(pat[1:], segs[1:])
}
