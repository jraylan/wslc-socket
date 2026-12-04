package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jraylan/wsl3-socket/common"
)

func (s *Server) ping(c *gin.Context) {
	if c.Request.Method == "GET" {
		c.String(http.StatusOK, "%s", "")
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
	// empty there; the shim's own commit goes in the wsl3-socket component.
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
				"Name":    "wsl3-socket",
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
	c.Header("Content-Type", "application/json")
	c.Status(http.StatusOK)
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return
	}

	// wslc events streams one JSON object per line. We translate each
	// line to a Docker event shape and forward.
	// Since the WSLContainer.buildCmd buffers stdout, we exec wslc.exe
	// directly here for streaming.
	cmd := s.WSL.Command("events")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	if err := cmd.Start(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	defer cmd.Wait()

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	ctx := c.Request.Context()
	go func() {
		<-ctx.Done()
		_ = cmd.Process.Kill()
	}()
	for scanner.Scan() {
		raw := scanner.Bytes()
		var wslcEvt map[string]any
		if err := json.Unmarshal(raw, &wslcEvt); err != nil {
			continue
		}
		evt := s.translateEvent(wslcEvt)
		b, _ := json.Marshal(evt)
		b = append(b, '\n')
		c.Writer.Write(b)
		flusher.Flush()
	}
}

func (s *Server) translateEvent(in map[string]any) gin.H {
	now := time.Now()
	typ := str(in["Type"])
	if typ == "" {
		typ = "container"
	}
	action := str(in["Action"])
	if action == "" {
		action = "create"
	}
	actorID := str(in["Id"])
	if actorID == "" {
		if actor, ok := in["Actor"].(map[string]any); ok {
			actorID = str(actor["ID"])
		}
	}
	if actorID == "" {
		actorID = str(in["Name"])
	}
	// If the wslc event carries a wslc name, promote it to a synthetic
	// Docker ID (sha256(name)). If it already looks like a 64-char hex
	// Docker ID, leave it alone.
	if !isHexID(actorID) && actorID != "" {
		s.Store.Register(actorID)
		actorID = common.Sha256Hex(actorID)
	}
	ts := str(in["time"])
	if ts == "" {
		ts = strconv.FormatInt(now.Unix(), 10)
	}
	return gin.H{
		"status":   action,
		"id":       actorID,
		"from":     str(in["Image"]),
		"Type":     typ,
		"Action":   action,
		"Actor":    gin.H{"ID": actorID, "Attributes": in["Attributes"]},
		"scope":    "local",
		"time":     ts,
		"timeNano": now.UnixNano(),
	}
}

func (s *Server) systemDf(c *gin.Context) {
	writeDefaultHeader(c.Header)
	if c.Request.Method != "GET" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	imgOut, _ := s.WSL.ImageList("--format", "json")
	rawImages, _ := parseJSONLines(imgOut)
	images := make([]map[string]any, 0, len(rawImages))
	for _, img := range rawImages {
		cp := make(map[string]any, len(img))
		for k, v := range img {
			cp[k] = v
		}
		cp["Labels"] = normalizeStringMap(img["Labels"])
		images = append(images, cp)
	}

	ctrOut, _ := s.WSL.ContainerList("--format", "json")
	rawContainers, _ := parseJSONLines(ctrOut)
	containers := make([]gin.H, 0, len(rawContainers))
	for _, ctr := range rawContainers {
		containers = append(containers, normalizeContainerSummary(ctr))
	}

	volOut, _ := s.WSL.VolumeList("--format", "json")
	rawVolumes, _ := parseJSONLines(volOut)
	volumes := make([]map[string]any, 0, len(rawVolumes))
	for _, vol := range rawVolumes {
		volumes = append(volumes, normalizeVolumeObj(vol))
	}

	c.JSON(http.StatusOK, gin.H{
		"LayersSize": 0,
		"Images":     images,
		"Containers": containers,
		"Volumes":    volumes,
		"BuildCache": []any{},
	})
}

func (s *Server) systemPrune(c *gin.Context) {
	if c.Request.Method != "POST" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	_, _ = s.WSL.ContainerPrune("--force")
	_, _ = s.WSL.ImagePrune("--force")
	_, _ = s.WSL.NetworkPrune("--force")
	_, _ = s.WSL.VolumePrune("--force")
	c.JSON(http.StatusOK, gin.H{
		"ContainersDeleted": []string{},
		"ImagesDeleted":     []string{},
		"NetworksDeleted":   []string{},
		"VolumesDeleted":    []string{},
		"SpaceReclaimed":    0,
	})
}
