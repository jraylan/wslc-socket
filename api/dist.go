package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *Server) distributionInspect(c *gin.Context) {
	s.distributionInspectByName(c, c.Param("name"))
}

func (s *Server) distributionInspectByName(c *gin.Context, name string) {
	if c.Request.Method == "GET" {
		_ = name
		c.JSON(http.StatusOK, gin.H{})
	} else {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
	}
}

func (s *Server) build(c *gin.Context) {
	if c.Request.Method != "POST" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	var opts []string
	for _, tag := range c.QueryArray("t") {
		if tag != "" {
			opts = append(opts, "--tag", tag)
		}
	}
	if df := c.Query("dockerfile"); df != "" {
		opts = append(opts, "--file", df)
	}
	if target := c.Query("target"); target != "" {
		opts = append(opts, "--target", target)
	}
	if nc := c.Query("nocache"); nc == "1" || nc == "true" {
		opts = append(opts, "--no-cache")
	}
	if pull := c.Query("pull"); pull != "" && pull != "0" && pull != "false" {
		opts = append(opts, "--pull")
	}
	if raw := c.Query("buildargs"); raw != "" {
		var args map[string]string
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		keys := make([]string, 0, len(args))
		for k := range args {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			opts = append(opts, "--build-arg", k+"="+args[k])
		}
	}
	if raw := c.Query("labels"); raw != "" {
		var labels map[string]string
		if err := json.Unmarshal([]byte(raw), &labels); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
			return
		}
		keys := make([]string, 0, len(labels))
		for k := range labels {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			opts = append(opts, "--label", k+"="+labels[k])
		}
	}

	out, err := s.WSL.ImageBuildStdin(c.Request.Body, opts...)
	c.Header("Content-Type", "application/json")
	c.Status(http.StatusOK)
	flusher, _ := c.Writer.(http.Flusher)
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		b, _ := json.Marshal(gin.H{"stream": line + "\n"})
		b = append(b, '\n')
		c.Writer.Write(b)
	}
	if err != nil {
		b, _ := json.Marshal(gin.H{
			"errorDetail": gin.H{"message": err.Error()},
			"error":       err.Error(),
		})
		b = append(b, '\n')
		c.Writer.Write(b)
	}
	if flusher != nil {
		flusher.Flush()
	}
}

func (s *Server) buildPrune(c *gin.Context) {
	if c.Request.Method == "POST" {
		c.JSON(http.StatusOK, gin.H{
			"CachesDeleted":  []string{},
			"SpaceReclaimed": 0,
		})
	} else {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
	}
}

func (s *Server) commit(c *gin.Context) {
	if c.Request.Method == "POST" {
		container := c.Query("container")
		_ = container
		// TODO: wslc image commit
		c.JSON(http.StatusCreated, gin.H{"Id": ""})
	} else {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
	}
}
