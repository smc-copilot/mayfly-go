package entity

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
)

const apiSuffix = "/api/v1"

// ManagementEndpoint accepts the product base or its API prefix, retaining a reverse-proxy subpath.
func ManagementEndpoint(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	u, err := url.Parse(value)
	if err != nil || len(value) > 512 || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(value, "#") || u.RawPath != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("invalid WeKnora management URL")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return "", errors.New("invalid WeKnora hostname")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		host = ip.String()
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", errors.New("invalid WeKnora port")
		}
		port = strconv.FormatUint(n, 10)
	}
	if port == "80" && u.Scheme == "http" || port == "443" && u.Scheme == "https" {
		port = ""
	}
	u.Host = host
	if port != "" {
		u.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path != "" && (u.Path != path.Clean(u.Path) || strings.ContainsAny(u.Path, "\\%?#")) {
		return "", errors.New("invalid WeKnora management URL path")
	}
	u.Path = strings.TrimSuffix(u.Path, apiSuffix)
	return u.String(), nil
}

func InstanceEndpointKey(machineID uint64, endpoint string) string {
	sum := sha256.Sum256([]byte(strconv.FormatUint(machineID, 10) + "\x00" + endpoint))
	return hex.EncodeToString(sum[:])
}
