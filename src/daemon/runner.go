package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/schollz/croc/v11/src/croc"
	"github.com/schollz/croc/v11/src/models"
	"github.com/schollz/croc/v11/src/pakekey"
)

// CrocRunner uses a fixed relay for both sides of a transfer.
// Empty fields select croc's default relay and password.
type CrocRunner struct {
	RelayAddress  string
	RelayPassword string
}

func (r CrocRunner) Run(ctx context.Context, job *Job) error {
	opts := croc.Options{
		IsSender: job.Direction == "send", SharedSecret: job.Code,
		RelayAddress: r.RelayAddress, RelayPassword: r.RelayPassword,
		NoPrompt: true, DisableLocal: true, DisableClipboard: true,
		IgnoreStdin: true, NoUpdateCheck: true, Curve: pakekey.DefaultCurve,
		OutDir: job.OutDir, Overwrite: job.Overwrite,
		// Keep existing files by default. Explicit overwrite enables croc's
		// chunk-based resume on an existing destination.
		Rename: !job.Overwrite && job.Direction == "recv",
		Prompt: func(ctx context.Context, q croc.Question) (bool, error) {
			return q.Kind == croc.QuestionAccept && !q.Required, ctx.Err()
		},
	}
	if opts.RelayAddress == "" {
		opts.RelayAddress = models.DEFAULT_RELAY
	}
	if opts.RelayPassword == "" {
		opts.RelayPassword = models.DEFAULT_PASSPHRASE
	}
	if opts.IsSender {
		opts.Transport = croc.TransportRelay
	}
	client, err := croc.NewCtx(ctx, opts)
	if err != nil {
		return err
	}
	if opts.IsSender {
		files, folders, count, err := croc.GetFilesInfoContext(ctx, job.Files, false, false, nil)
		if err != nil {
			return err
		}
		if err := client.Send(files, folders, count); err != nil {
			return err
		}
	} else {
		if err := client.Receive(); err != nil {
			return err
		}
	}
	// Only inspect the negotiated manifest after croc has stopped its workers.
	// A receive directory can hold unrelated files and other jobs' transfers.
	var root *os.Root
	if !opts.IsSender {
		dir := job.OutDir
		if dir == "" {
			dir = "."
		}
		root, err = os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
	}
	buf := make([]byte, 128*1024)
	for _, file := range client.FilesToTransfer {
		if file.IsIgnored || file.Symlink != "" {
			continue
		}
		name := filepath.Join(file.FolderSource, file.Name)
		if root != nil {
			name = filepath.Join(file.FolderRemote, file.Name)
		}
		record, err := fileRecord(ctx, root, name, file.Size, buf)
		if err != nil {
			return fmt.Errorf("record %q: %w", name, err)
		}
		job.Records = append(job.Records, record)
	}
	return nil
}

func fileRecord(ctx context.Context, root *os.Root, name string, size int64, buf []byte) (FileRecord, error) {
	var f *os.File
	var err error
	if root == nil {
		f, err = os.Open(name)
	} else {
		f, err = root.Open(name)
	}
	if err != nil {
		return FileRecord{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return FileRecord{}, err
	}
	if !info.Mode().IsRegular() || info.Size() != size {
		return FileRecord{}, errors.New("unexpected file type or size")
	}
	h := sha256.New()
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return FileRecord{}, err
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		total += int64(n)
		if err == io.EOF {
			break
		}
		if err != nil {
			return FileRecord{}, err
		}
	}
	after, err := f.Stat()
	if err != nil {
		return FileRecord{}, err
	}
	if total != size || !info.ModTime().Equal(after.ModTime()) {
		return FileRecord{}, errors.New("file changed during hashing")
	}
	return FileRecord{Path: name, Size: total, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}
