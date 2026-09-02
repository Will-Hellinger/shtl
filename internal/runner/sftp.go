package runner

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"github.com/will-hellinger/shtl/internal/state"
	"golang.org/x/crypto/ssh"
)

const pushWorkers = 8
const remoteStamp = ".shtl/sync"

type PushStats struct {
	Uploaded int
	Skipped  int
	Deleted  int
}

func Push(client *ssh.Client, localDir, remotePath, remoteKey string, exclude []string, verbose, force bool) (PushStats, error) {
	st := state.Load(localDir, remoteKey)
	if force {
		st = state.New(remoteKey)
	}

	stampCh := make(chan bool, 1)
	if !force && len(st.Files) > 0 {
		go func() {
			stampPath := Shellescape(filepath.ToSlash(filepath.Join(remotePath, remoteStamp)))
			stampCh <- runExec(client, "test -f "+stampPath) == nil
		}()
	} else {
		stampCh <- true
	}

	type fileEntry struct {
		localPath string
		rel       string
		info      os.FileInfo
	}
	var allFiles []fileEntry
	seen := map[string]bool{}

	walkErr := filepath.Walk(localDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(localDir, path)
		if err != nil {
			return err
		}
		if rel == ".shtl" {
			return filepath.SkipDir
		}
		if IsExcluded(rel, exclude) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.IsDir() {
			return nil
		}
		seen[rel] = true
		allFiles = append(allFiles, fileEntry{localPath: path, rel: rel, info: info})
		return nil
	})
	if walkErr != nil {
		<-stampCh
		return PushStats{}, walkErr
	}

	if stampOK := <-stampCh; !stampOK {
		st = state.New(remoteKey)
	}

	type job struct {
		localPath  string
		remotePath string
		rel        string
		info       os.FileInfo
	}
	var (
		jobs  []job
		stats PushStats
	)
	for _, f := range allFiles {
		if st.UpToDate(f.rel, f.info) {
			stats.Skipped++
			continue
		}
		jobs = append(jobs, job{
			localPath:  f.localPath,
			remotePath: filepath.ToSlash(filepath.Join(remotePath, f.rel)),
			rel:        f.rel,
			info:       f.info,
		})
	}

	var toDelete []string
	for rel := range st.Files {
		if !seen[rel] {
			toDelete = append(toDelete, filepath.ToSlash(filepath.Join(remotePath, rel)))
			st.Remove(rel)
			stats.Deleted++
		}
	}

	if len(jobs) == 0 && len(toDelete) == 0 {
		return stats, st.Save(localDir)
	}

	dirSet := map[string]bool{
		remotePath: true,
		filepath.ToSlash(filepath.Join(remotePath, ".shtl")): true,
	}
	for _, j := range jobs {
		dirSet[filepath.ToSlash(filepath.Dir(j.remotePath))] = true
	}
	dirs := make([]string, 0, len(dirSet))
	for d := range dirSet {
		dirs = append(dirs, d)
	}

	var (
		sc       *sftp.Client
		scErr    error
		mkdirErr error
		setupWg  sync.WaitGroup
		scDur    time.Duration
		mkdirDur time.Duration
	)

	setupWg.Add(2)
	go func() {
		defer setupWg.Done()
		t := time.Now()
		sc, scErr = sftp.NewClient(client,
			sftp.UseConcurrentWrites(true),
			sftp.MaxConcurrentRequestsPerFile(64),
		)
		scDur = time.Since(t)
	}()
	go func() {
		defer setupWg.Done()
		t := time.Now()
		mkdirErr = EnsureRemoteDirs(client, dirs)
		if mkdirErr == nil {
			mkdirErr = RemoveRemoteFiles(client, toDelete)
		}
		mkdirDur = time.Since(t)
	}()
	setupWg.Wait()

	if verbose {
		fmt.Printf("  setup: sftp=%v  mkdir=%v (concurrent)\n", scDur.Round(time.Millisecond), mkdirDur.Round(time.Millisecond))
	}
	if scErr != nil {
		return stats, fmt.Errorf("sftp client: %w", scErr)
	}
	if mkdirErr != nil {
		return stats, fmt.Errorf("remote setup: %w", mkdirErr)
	}
	defer sc.Close()

	if len(jobs) == 0 {
		return stats, st.Save(localDir)
	}

	workCh := make(chan job, len(jobs))
	for _, j := range jobs {
		workCh <- j
	}
	close(workCh)

	type result struct {
		rel  string
		info os.FileInfo
		err  error
	}
	results := make(chan result, len(jobs))

	workers := pushWorkers
	if len(jobs) < workers {
		workers = len(jobs)
	}

	t := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range workCh {
				err := uploadFile(sc, j.localPath, j.remotePath, verbose)
				results <- result{rel: j.rel, info: j.info, err: err}
			}
		}()
	}

	wg.Wait()
	close(results)

	if verbose {
		fmt.Printf("  upload: %v\n", time.Since(t).Round(time.Millisecond))
	}

	for r := range results {
		if r.err != nil {
			return stats, r.err
		}
		st.Record(r.rel, r.info)
		stats.Uploaded++
	}

	writeRemoteStamp(sc, remotePath)

	return stats, st.Save(localDir)
}

func writeRemoteStamp(sc *sftp.Client, remotePath string) {
	p := filepath.ToSlash(filepath.Join(remotePath, remoteStamp))
	f, err := sc.Create(p)
	if err != nil {
		return
	}
	f.Write([]byte("ok")) //nolint:errcheck
	f.Close()
}

func uploadFile(sc *sftp.Client, localPath, remotePath string, verbose bool) error {
	src, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := sc.Create(remotePath)
	if err != nil {
		return fmt.Errorf("creating remote file %s: %w", remotePath, err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("uploading %s: %w", localPath, err)
	}

	if verbose {
		fmt.Printf("  -> %s\n", remotePath)
	}
	return nil
}

func NewSFTPClient(client *ssh.Client) (*sftp.Client, error) {
	return sftp.NewClient(client,
		sftp.UseConcurrentReads(true),
		sftp.UseConcurrentWrites(true),
		sftp.MaxConcurrentRequestsPerFile(64),
	)
}

func Pull(sc *sftp.Client, remotePath string, artifacts []string, localDir string, verbose bool) error {
	if len(artifacts) == 0 {
		return nil
	}

	for _, artifact := range artifacts {
		remote := filepath.ToSlash(filepath.Join(remotePath, artifact))
		local := filepath.Join(localDir, filepath.FromSlash(artifact))

		if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
			return err
		}

		if err := downloadFile(sc, remote, local); err != nil {
			return fmt.Errorf("pulling %s: %w", artifact, err)
		}
		if verbose {
			fmt.Printf("  <- %s\n", local)
		}
	}
	return nil
}

func downloadFile(sc *sftp.Client, remotePath, localPath string) error {
	src, err := sc.Open(remotePath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(localPath)
	if err != nil {
		return err
	}
	defer dst.Close()

	_, err = io.Copy(dst, src)
	return err
}

func IsExcluded(rel string, patterns []string) bool {
	slashRel := filepath.ToSlash(rel)
	parts := strings.Split(slashRel, "/")
	for _, pattern := range patterns {
		if matched, _ := filepath.Match(pattern, slashRel); matched {
			return true
		}
		for _, part := range parts {
			if matched, _ := filepath.Match(pattern, part); matched {
				return true
			}
		}
	}
	return false
}
