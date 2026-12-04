package api

import (
	"archive/tar"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// pathStatHeader carries a base64 JSON pathStat. Docker clients require it on
// both HEAD and GET /containers/{id}/archive and fail with "unable to decode
// container path stat header: EOF" when it is missing.
const pathStatHeader = "X-Docker-Container-Path-Stat"

// pathStat mirrors Docker's container.PathStat.
type pathStat struct {
	Name       string      `json:"name"`
	Size       int64       `json:"size"`
	Mode       fs.FileMode `json:"mode"`
	Mtime      time.Time   `json:"mtime"`
	LinkTarget string      `json:"linkTarget"`
}

func setPathStatHeader(c *gin.Context, st pathStat) {
	b, _ := json.Marshal(st)
	c.Header(pathStatHeader, base64.StdEncoding.EncodeToString(b))
}

// statFromTar builds the stat of containerPath from the first entry of the
// archive wslc produced for it, which is the path itself.
func statFromTar(archive []byte, containerPath string) (pathStat, error) {
	hdr, err := tar.NewReader(bytes.NewReader(archive)).Next()
	if err != nil {
		return pathStat{}, fmt.Errorf("read tar header: %w", err)
	}
	return pathStat{
		Name:       path.Base(containerPath),
		Size:       hdr.Size,
		Mode:       hdr.FileInfo().Mode(),
		Mtime:      hdr.ModTime,
		LinkTarget: hdr.Linkname,
	}, nil
}

// statFormat is passed to stat(1) inside the container: size, raw mode in
// hex, mtime as epoch seconds. GNU coreutils and busybox both support it.
const statFormat = "%s %f %Y"

// parseStatOutput reads the output of `stat -c statFormat`.
func parseStatOutput(out, containerPath string) (pathStat, error) {
	fields := strings.Fields(out)
	if len(fields) != 3 {
		return pathStat{}, fmt.Errorf("unexpected stat output %q", out)
	}
	size, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return pathStat{}, fmt.Errorf("stat size: %w", err)
	}
	raw, err := strconv.ParseUint(fields[1], 16, 32)
	if err != nil {
		return pathStat{}, fmt.Errorf("stat mode: %w", err)
	}
	mtime, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return pathStat{}, fmt.Errorf("stat mtime: %w", err)
	}
	return pathStat{
		Name:  path.Base(containerPath),
		Size:  size,
		Mode:  unixModeToFileMode(uint32(raw)),
		Mtime: time.Unix(mtime, 0).UTC(),
	}, nil
}

// Unix st_mode bits, as stat %f prints them.
const (
	sIFMT   = 0o170000
	sIFSOCK = 0o140000
	sIFLNK  = 0o120000
	sIFBLK  = 0o060000
	sIFDIR  = 0o040000
	sIFCHR  = 0o020000
	sIFIFO  = 0o010000
	sISUID  = 0o4000
	sISGID  = 0o2000
	sISVTX  = 0o1000
)

// unixModeToFileMode converts a raw st_mode into the fs.FileMode encoding
// Docker clients expect (type bits in the high bits, not the Unix layout).
func unixModeToFileMode(raw uint32) fs.FileMode {
	m := fs.FileMode(raw & 0o777)
	switch raw & sIFMT {
	case sIFDIR:
		m |= fs.ModeDir
	case sIFLNK:
		m |= fs.ModeSymlink
	case sIFSOCK:
		m |= fs.ModeSocket
	case sIFIFO:
		m |= fs.ModeNamedPipe
	case sIFCHR:
		m |= fs.ModeDevice | fs.ModeCharDevice
	case sIFBLK:
		m |= fs.ModeDevice
	}
	if raw&sISUID != 0 {
		m |= fs.ModeSetuid
	}
	if raw&sISGID != 0 {
		m |= fs.ModeSetgid
	}
	if raw&sISVTX != 0 {
		m |= fs.ModeSticky
	}
	return m
}

// statInContainer stats containerPath by running stat(1) inside the
// container. found is false when the path doesn't exist. Images without a
// stat binary (distroless, scratch) fall back to `test -e` and a stat with
// only the name filled in.
func (s *Server) statInContainer(name, containerPath string) (st pathStat, found bool) {
	out, err := s.WSL.Command("container", "exec", name, "stat", "-c", statFormat, containerPath).Output()
	if err == nil {
		st, perr := parseStatOutput(string(out), containerPath)
		if perr == nil {
			if st.Mode&fs.ModeSymlink != 0 {
				if link, lerr := s.WSL.Command("container", "exec", name, "readlink", containerPath).Output(); lerr == nil {
					st.LinkTarget = strings.TrimSpace(string(link))
				}
			}
			return st, true
		}
		slog.Debug("unparseable stat output", "container", name, "path", containerPath, "err", perr)
	}
	if s.WSL.Command("container", "exec", name, "test", "-e", containerPath).Run() != nil {
		return pathStat{}, false
	}
	return pathStat{Name: path.Base(containerPath), Mode: 0o644, Mtime: time.Now().UTC()}, true
}
