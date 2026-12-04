package api

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jraylan/wsl3-socket/common"
)

func (s *Server) networksList(c *gin.Context) {
	writeDefaultHeader(c.Header)
	if c.Request.Method != "GET" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	out, err := s.WSL.NetworkList("--format", "json")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	rawObjs, _ := parseJSONLines(out)
	objs := make([]map[string]any, 0, len(rawObjs))
	for _, o := range rawObjs {
		objs = append(objs, normalizeNetworkObj(o))
	}
	c.JSON(http.StatusOK, objs)
}

func (s *Server) networkInspect(c *gin.Context) {
	if c.Request.Method != "GET" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	name := c.Param("id")
	out, err := s.WSL.NetworkInspect(name)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": ERROR_404})
		return
	}
	obj, err := parseJSON(out)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, obj)
}

func (s *Server) networkCreate(c *gin.Context) {
	if c.Request.Method != "POST" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	var req struct {
		Name       string            `json:"Name"`
		Driver     string            `json:"Driver,omitempty"`
		Internal   bool              `json:"Internal,omitempty"`
		Attachable bool              `json:"Attachable,omitempty"`
		IPAM       *ipam             `json:"IPAM,omitempty"`
		Options    map[string]string `json:"Options,omitempty"`
		Labels     map[string]string `json:"Labels,omitempty"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	opts := []string{}
	if req.Driver != "" && req.Driver != "bridge" {
		opts = append(opts, "--driver", req.Driver)
	}
	if req.Internal {
		opts = append(opts, "--internal")
	}
	if req.Attachable {
		opts = append(opts, "--attachable")
	}
	for k, v := range req.Options {
		opts = append(opts, "--opt", k+"="+v)
	}
	for k, v := range req.Labels {
		opts = append(opts, "--label", k+"="+v)
	}
	if req.IPAM != nil {
		for _, cfg := range req.IPAM.Config {
			if cfg.Subnet != "" {
				opts = append(opts, "--subnet", cfg.Subnet)
			}
			if cfg.Gateway != "" {
				opts = append(opts, "--gateway", cfg.Gateway)
			}
		}
	}
	out, err := s.WSL.NetworkCreate(req.Name, opts...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	obj, _ := parseJSON(out)
	id := str(obj["Id"])
	if id == "" {
		id = common.Sha256Hex(req.Name)
		obj["Id"] = id
	}
	c.JSON(http.StatusCreated, gin.H{
		"Id":      id,
		"Warning": "",
	})
}

type ipam struct {
	Config []ipamConfig `json:"Config,omitempty"`
}

type ipamConfig struct {
	Subnet  string `json:"Subnet,omitempty"`
	Gateway string `json:"Gateway,omitempty"`
}

func (s *Server) networkDelete(c *gin.Context) {
	if c.Request.Method != "DELETE" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	name := c.Param("id")
	if _, err := s.WSL.NetworkRemove(name); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) networkConnect(c *gin.Context) {
	if c.Request.Method != "POST" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	network := c.Param("id")
	var req struct {
		Container      string         `json:"Container"`
		EndpointConfig map[string]any `json:"EndpointConfig,omitempty"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	containerName := s.lookupContainerName(req.Container)
	opts := []string{}
	if aliases, ok := req.EndpointConfig["Aliases"].([]any); ok {
		for _, a := range aliases {
			opts = append(opts, "--alias", str(a))
		}
	}
	if _, err := s.WSL.NetworkConnect(network, containerName, opts...); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.Status(http.StatusOK)
}

func (s *Server) networkDisconnect(c *gin.Context) {
	if c.Request.Method != "POST" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	network := c.Param("id")
	var req struct {
		Container string `json:"Container"`
		Force     bool   `json:"Force,omitempty"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	containerName := s.lookupContainerName(req.Container)
	opts := []string{}
	if req.Force {
		opts = append(opts, "--force")
	}
	if _, err := s.WSL.NetworkDisconnect(network, containerName, opts...); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}
	c.Status(http.StatusOK)
}

func (s *Server) networksPrune(c *gin.Context) {
	if c.Request.Method != "POST" {
		c.JSON(http.StatusMethodNotAllowed, gin.H{"message": ERROR_405})
		return
	}
	_, _ = s.WSL.NetworkPrune("--force")
	c.JSON(http.StatusOK, gin.H{
		"NetworksDeleted": []string{},
	})
}
