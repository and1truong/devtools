package artifacts

import (
	"archive/zip"
	"errors"
	"hash"
	"hash/crc32"
	"io"
	"io/fs"
	"log"
	"os"
	"strings"

	"ccviewer/internal/redact"
)

// A zip as an upload (spec 09 line 33). Nothing it says about itself is
// believed: sizes it declares only refuse it early, the bytes are counted and
// checked while they are copied.

// maxZipDirectoryBytes bounds what opening a zip may read: its list of files,
// which is loaded whole before the files can be counted. Twice the most files
// an artifact may have, with long names, take under 2 MiB.
const maxZipDirectoryBytes = 8 << 20

var errZipDirectory = errors.New("zip directory too large")

// budgetReader fails once more than left bytes were read through it, unless
// lifted.
type budgetReader struct {
	r      io.ReaderAt
	left   int64
	lifted bool
}

func (b *budgetReader) ReadAt(p []byte, off int64) (int, error) {
	if !b.lifted {
		if b.left -= int64(len(p)); b.left < 0 {
			return 0, errZipDirectory
		}
	}
	return b.r.ReadAt(p, off)
}

// crcReader checks the whole content against the CRC-32 of the central
// directory. archive/zip does not when that is 0.
type crcReader struct {
	io.ReadCloser
	sum  hash.Hash32
	want uint32
}

func (c *crcReader) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.sum.Write(p[:n])
	if err == io.EOF && c.sum.Sum32() != c.want {
		err = zip.ErrChecksum
	}
	return n, err
}

// openZip reads the list of files of the zip f, which the upload then owns.
func (s *Service) openZip(f *os.File, size int64, name string) (_ *upload, err error) {
	defer func() {
		if err != nil {
			f.Close()
		}
	}()
	if size > s.limit.bytes {
		return nil, ErrTooLarge
	}
	broken := redact.Safe(name + " could not be read as a zip")
	budget := &budgetReader{r: f, left: maxZipDirectoryBytes}
	z, err := zip.NewReader(budget, size)
	// ErrInsecurePath comes with a reader: the paths are checked here anyway.
	switch {
	case errors.Is(err, errZipDirectory):
		return nil, ErrTooManyFiles
	case err != nil && !errors.Is(err, zip.ErrInsecurePath):
		log.Printf("reading a zip: %v", err)
		return nil, broken
	}
	budget.lifted = true
	if len(z.File) > 2*s.limit.files {
		return nil, ErrTooManyFiles
	}
	var files []uploadFile
	var left skips
	// A directory left out is one, however many files it holds.
	skippedDirs := map[string]bool{}
	for _, member := range z.File {
		if strings.HasSuffix(member.Name, "/") {
			continue // a directory
		}
		if member.Mode()&fs.ModeType != 0 {
			return nil, symlinkPath(member.Name)
		}
		if err := checkPath(member.Name); err != nil {
			return nil, err
		}
		// Bit 0 of the flags marks an encrypted file.
		if member.Method != zip.Store && member.Method != zip.Deflate || member.Flags&1 != 0 {
			return nil, broken
		}
		if junkPath(member.Name) {
			continue
		}
		if part := skippedPart(member.Name, false); part != "" {
			if !skippedDirs[part] {
				left.addHidden(part)
			}
			if strings.HasSuffix(part, "/") {
				skippedDirs[part] = true
			}
			continue
		}
		if len(files) == s.limit.files {
			return nil, ErrTooManyFiles
		}
		files = append(files, uploadFile{
			path: member.Name,
			size: int64(min(member.UncompressedSize64, uint64(s.limit.bytes)+1)),
			open: func() (io.ReadCloser, error) {
				rc, err := member.Open()
				if err != nil {
					return nil, err
				}
				return &crcReader{ReadCloser: rc, sum: crc32.NewIEEE(), want: member.CRC32}, nil
			},
		})
	}
	// Adding up stops at the limit, so it cannot overflow.
	var declared int64
	for _, file := range files {
		if declared += file.size; declared > s.limit.bytes {
			return nil, ErrTooLarge
		}
	}
	if files, err = settle(files); err != nil {
		return nil, err
	}
	unwrap(files)
	return &upload{source: SourceZip, name: name, files: files, notes: left.notes(), unreadable: broken, close: f.Close}, nil
}
