package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jraylan/wslc-socket/common"
)

func (s *Server) ping(c *gin.Context) {
	if c.Request.Method == "GET" {
		c.String(http.StatusOK, "OK")
	} else if c.Request.Method != "HEAD" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
	}
}

func (s *Server) version(c *gin.Context) {
	if c.Request.Method != "GET" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	// The Engine is wslc. It doesn't report a commit, so GitCommit stays
	// empty there; the shim's own commit goes in the wslc-socket component.
	engine := s.engineVersion()
	c.JSON(http.StatusOK, gin.H{
		"Version":       engine,
		"ApiVersion":    API_VERSION,
		"MinAPIVersion": fmt.Sprintf("%d.%d", API_MAJOR_VERSION, MIN_API_MINOR_VERSION),
		"GoVersion":     runtime.Version(),
		"BuildTime":     Build.Time,
		"Os":            "linux",
		"Arch":          hostArch(),
		"KernelVersion": "wslc",
		"Components": []gin.H{
			{
				"Name":    "Engine",
				"Version": engine,
				"Details": gin.H{
					"ApiVersion":    API_VERSION,
					"MinAPIVersion": fmt.Sprintf("%d.%d", API_MAJOR_VERSION, MIN_API_MINOR_VERSION),
					"GoVersion":     runtime.Version(),
					"BuildTime":     Build.Time,
					"Os":            "linux",
					"Arch":          hostArch(),
				},
			},
			{
				"Name":    "wslc-socket",
				"Version": Build.Version,
				"Details": gin.H{
					"GitCommit": Build.Commit,
					"GoVersion": runtime.Version(),
					"BuildTime": Build.Time,
				},
			},
		},
	})
}

func (s *Server) info(c *gin.Context) {
	if c.Request.Method != "GET" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	out, _ := s.WSL.ContainerList("--format", "json")
	containers := 0
	if objs, _ := parseJSONLines(out); objs != nil {
		containers = len(objs)
	}
	imgOut, _ := s.WSL.ImageList("--format", "json")
	images := 0
	if objs, _ := parseJSONLines(imgOut); objs != nil {
		images = len(objs)
	}
	c.JSON(http.StatusOK, gin.H{
		"ID":                "WSLC:SHIM:" + common.Sha256Hex("wslc-shim")[:12],
		"Containers":        containers,
		"ContainersRunning": containers,
		"ContainersPaused":  0,
		"ContainersStopped": 0,
		"Images":            images,
		"Driver":            "wslc",
		"DriverStatus":      []gin.H{},
		"SystemStatus":      []gin.H{},
		"KernelVersion":     "wslc",
		"OperatingSystem":   "WSL Containers",
		"OSType":            "linux",
		"Architecture":      unameArch(hostArch()),
		"NCPU":              runtime.NumCPU(),
		"MemTotal":          0,
		"Name":              "wslc-shim",
		"ServerVersion":     s.engineVersion(),
		"ApiVersion":        API_VERSION,
		"Swarm":             gin.H{"NodeID": "", "LocalNodeState": "inactive"},
		"DockerRootDir":     "/var/lib/wslc",
		"Debug":             false,
		"Warnings":          []string{},
	})
}

func (s *Server) events(c *gin.Context) {
	if c.Request.Method != "GET" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "streaming unsupported"})
		return
	}
	filters, err := parseFilters(c.Query("filters"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	args, err := eventArgs(c.Query("since"), c.Query("until"), filters)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	// WSLContainer.buildCmd buffers stdout, so run wslc directly to stream it.
	cmd := s.WSL.CommandContext(c.Request.Context(), args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	if err := cmd.Start(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	defer func() {
		if err := cmd.Wait(); err != nil && c.Request.Context().Err() == nil {
			slog.Warn("wslc events ended", "err", err, "stderr", strings.TrimSpace(stderr.String()))
		}
	}()

	// Docker clients take the response header as the sign that they are
	// subscribed. `docker stats` waits for it before it reads anything else,
	// so it must not wait for the first event.
	c.Header("Content-Type", "application/json")
	c.Status(http.StatusOK)
	c.Writer.WriteHeaderNow()
	flusher.Flush()

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var in wslcEvent
		if err := json.Unmarshal(scanner.Bytes(), &in); err != nil {
			slog.Debug("skipped an event", "line", scanner.Text(), "err", err)
			continue
		}
		id := s.eventActorID(in)
		if wanted := filters["container"]; len(wanted) > 0 && !slices.ContainsFunc(wanted, func(v string) bool {
			return strings.HasPrefix(id, v) || strings.HasPrefix(in.Actor.Attributes["name"], v)
		}) {
			continue
		}
		b, _ := json.Marshal(translateEvent(in, id))
		c.Writer.Write(append(b, '\n'))
		flusher.Flush()
	}
}

// eventArgs builds the wslc command for GET /events. wslc prints a table unless
// asked for JSON, and it takes the same timestamps and filters as Docker.
//
// The container filter stays here: clients send our container IDs, which wslc
// does not know, and the name may be gone from the store by the time somebody
// asks for the events of a removed container.
func eventArgs(since, until string, filters map[string][]string) ([]string, error) {
	if since == "" {
		// The header goes out before wslc listens. Asking for everything from
		// now on covers the events in between.
		now := time.Now()
		since = fmt.Sprintf("%d.%09d", now.Unix(), now.Nanosecond())
		if until != "" {
			since = "0" // like Docker; wslc would start now and find nothing
		}
	}
	args := []string{"events", "--format", "json", "--since", since}
	if until != "" {
		args = append(args, "--until", until)
	}
	if strings.HasPrefix(since, "-") || strings.HasPrefix(until, "-") {
		return nil, errors.New("invalid timestamp")
	}
	for _, k := range slices.Sorted(maps.Keys(filters)) {
		if k == "container" {
			continue
		}
		for _, v := range filters[k] {
			args = append(args, "--filter", k+"="+v)
		}
	}
	return args, nil
}

// wslcEvent is a line of `wslc events --format json`. It has the shape of a
// Docker event, except that containers carry wslc's own ID.
type wslcEvent struct {
	Type   string `json:"Type"`
	Action string `json:"Action"`
	From   string `json:"from"`
	Actor  struct {
		ID         string            `json:"ID"`
		Attributes map[string]string `json:"Attributes"`
	} `json:"Actor"`
	Time     int64 `json:"time"`
	TimeNano int64 `json:"timeNano"`
}

// eventActorID returns the ID that list, create and inspect report for the
// container of an event, so clients can match the two.
func (s *Server) eventActorID(in wslcEvent) string {
	name := in.Actor.Attributes["name"]
	if in.Type != "container" || name == "" {
		return in.Actor.ID
	}
	if in.Action == "destroy" {
		return common.Sha256Hex(name)
	}
	return s.Store.Register(name)
}

func translateEvent(in wslcEvent, id string) gin.H {
	evt := gin.H{
		"Type":     in.Type,
		"Action":   in.Action,
		"Actor":    gin.H{"ID": id, "Attributes": in.Actor.Attributes},
		"scope":    "local",
		"time":     in.Time,
		"timeNano": in.TimeNano,
	}
	if in.Type == "container" {
		// Deprecated in the API, but older clients still read them.
		evt["status"], evt["id"], evt["from"] = in.Action, id, in.From
	}
	return evt
}

// systemDf answers GET /system/df in the API's current shape (v1.53 and
// later): one usage block per object type, with the items only when
// verbose is set. `type` limits the answer to the types asked for.
func (s *Server) systemDf(c *gin.Context) {
	writeDefaultHeader(c.Header)
	if c.Request.Method != "GET" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	types := c.QueryArray("type")
	want := func(t string) bool { return len(types) == 0 || slices.Contains(types, t) }
	verbose := c.Query("verbose") == "1" || c.Query("verbose") == "true"
	resp := gin.H{}

	if want("image") {
		images, _ := s.imageSummaries()
		u := diskUsage{}
		for _, img := range images {
			size, _ := img["Size"].(int64)
			u.add(size, img["Containers"].(int64) > 0)
		}
		resp["ImageUsage"] = u.json(verbose, images)
	}

	if want("container") || want("volume") {
		out, _ := s.WSL.ContainerList("--all", "--size", "--format", "json")
		rows, _ := parseJSONLines(out)

		if want("container") {
			containers := make([]gin.H, 0, len(rows))
			u := diskUsage{}
			for _, row := range rows {
				ctr := normalizeContainerSummary(row)
				rw, rootFs := containerSizes(str(row["Size"]))
				ctr["SizeRw"], ctr["SizeRootFs"] = rw, rootFs
				containers = append(containers, ctr)
				u.add(rw, str(row["State"]) == "running")
			}
			resp["ContainerUsage"] = u.json(verbose, containers)
		}

		if want("volume") {
			refs := s.volumeRefCounts(rows)
			volOut, _ := s.WSL.VolumeList("--format", "json")
			rawVolumes, _ := parseJSONLines(volOut)
			volumes := make([]map[string]any, 0, len(rawVolumes))
			u := diskUsage{}
			for _, raw := range rawVolumes {
				vol := normalizeVolumeObj(raw)
				n := refs[str(vol["Name"])]
				// wslc doesn't report volume sizes; -1 is the API's "unknown".
				vol["UsageData"] = gin.H{"Size": -1, "RefCount": n}
				volumes = append(volumes, vol)
				u.add(0, n > 0)
			}
			resp["VolumeUsage"] = u.json(verbose, volumes)
		}
	}

	if want("build-cache") {
		resp["BuildCacheUsage"] = diskUsage{}.json(verbose, []any{})
	}
	c.JSON(http.StatusOK, resp)
}

// diskUsage accumulates one of /system/df's usage blocks.
type diskUsage struct {
	total, active, size, reclaimable int64
}

func (u *diskUsage) add(size int64, active bool) {
	u.total++
	u.size += size
	if active {
		u.active++
	} else {
		u.reclaimable += size
	}
}

func (u diskUsage) json(verbose bool, items any) gin.H {
	h := gin.H{
		"TotalCount":  u.total,
		"ActiveCount": u.active,
		"TotalSize":   u.size,
		"Reclaimable": u.reclaimable,
	}
	if verbose {
		h["Items"] = items
	}
	return h
}

// containerSizes reads `container ls --size`'s "0B (virtual 1.64GB)": the
// writable layer, and the whole root filesystem.
func containerSizes(s string) (rw, rootFs int64) {
	rwText, virtual, _ := strings.Cut(s, "(virtual")
	rw = parseHumanSize(rwText)
	rootFs = parseHumanSize(strings.TrimSuffix(strings.TrimSpace(virtual), ")"))
	if rootFs == 0 {
		rootFs = rw
	}
	return rw, rootFs
}

// volumeRefCounts counts the containers that mount each volume. The list
// truncates mount names, so they come from one inspect of every container.
func (s *Server) volumeRefCounts(rows []map[string]any) map[string]int {
	refs := map[string]int{}
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		if n := str(row["Names"]); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return refs
	}
	out, err := s.WSL.ContainerInspectAll(names...)
	if err != nil {
		return refs
	}
	objs, _ := parseJSONLines(out)
	for _, o := range objs {
		mounts, _ := o["Mounts"].([]any)
		for _, m := range mounts {
			if mm, ok := m.(map[string]any); ok && str(mm["Type"]) == "volume" {
				refs[str(mm["Name"])]++
			}
		}
	}
	return refs
}

func (s *Server) systemPrune(c *gin.Context) {
	if c.Request.Method != "POST" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	parsed, err := parseFilters(c.Query("filters"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	filters, err := buildPruneFilterArgs(parsed, "until", "label", "label!")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	args := append([]string{"--force"}, filters...)
	fns := []func(...string) (string, error){s.WSL.ContainerPrune, s.WSL.ImagePrune, s.WSL.NetworkPrune}
	if len(parsed["until"]) == 0 {
		fns = append(fns, s.WSL.VolumePrune)
	}
	outs := make([]string, 4)
	for i, fn := range fns {
		if outs[i], err = fn(args...); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"ContainersDeleted": parsePrunedItems(outs[0]),
		"ImagesDeleted":     parsePrunedImages(outs[1]),
		"NetworksDeleted":   parsePrunedItems(outs[2]),
		"VolumesDeleted":    parsePrunedItems(outs[3]),
		"SpaceReclaimed":    parseReclaimedSpace(outs[0]) + parseReclaimedSpace(outs[1]) + parseReclaimedSpace(outs[3]),
	})
}
