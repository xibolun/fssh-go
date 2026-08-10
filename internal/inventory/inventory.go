package inventory

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Target is a normalized SSH endpoint.
type Target struct {
	Original string
	User     string
	Host     string
	Port     int
}

func (t Target) Identity() string {
	address := net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
	if t.User != "" {
		return t.User + "@" + address
	}
	return address
}

var unsafeFilename = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func (t Target) LogID() string {
	identity := t.Identity()
	base := strings.Trim(unsafeFilename.ReplaceAllString(identity, "_"), "._-")
	if base == "" {
		base = "host"
	}
	if len(base) > 64 {
		base = base[:64]
	}
	digest := sha256.Sum256([]byte(identity))
	return base + "-" + hex.EncodeToString(digest[:4])
}

func Parse(value, defaultUser string, defaultPort int) (Target, error) {
	original := strings.TrimSpace(value)
	if original == "" {
		return Target{}, errors.New("empty target")
	}
	user := defaultUser
	hostport := original
	if at := strings.LastIndex(hostport, "@"); at >= 0 {
		user = hostport[:at]
		hostport = hostport[at+1:]
		if user == "" {
			return Target{}, errors.New("empty target user")
		}
	}
	host, port, err := splitHostPort(hostport, defaultPort)
	if err != nil {
		return Target{}, fmt.Errorf("target %q: %w", original, err)
	}
	return Target{Original: original, User: user, Host: host, Port: port}, nil
}

func splitHostPort(value string, defaultPort int) (string, int, error) {
	if strings.HasPrefix(value, "[") {
		if strings.HasSuffix(value, "]") {
			host := strings.TrimSuffix(strings.TrimPrefix(value, "["), "]")
			return validateHostPort(host, defaultPort)
		}
		host, portText, err := net.SplitHostPort(value)
		if err != nil {
			return "", 0, err
		}
		port, err := strconv.Atoi(portText)
		if err != nil {
			return "", 0, errors.New("invalid port")
		}
		return validateHostPort(host, port)
	}
	if strings.Count(value, ":") == 1 {
		host, portText, _ := strings.Cut(value, ":")
		port, err := strconv.Atoi(portText)
		if err != nil {
			return "", 0, errors.New("invalid port")
		}
		return validateHostPort(host, port)
	}
	return validateHostPort(value, defaultPort)
}

func validateHostPort(host string, port int) (string, int, error) {
	if strings.TrimSpace(host) == "" || strings.ContainsAny(host, " \t/\\") {
		return "", 0, errors.New("invalid host")
	}
	if port < 1 || port > 65535 {
		return "", 0, errors.New("port must be between 1 and 65535")
	}
	return host, port, nil
}

func Read(path, defaultUser string, defaultPort int) ([]Target, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open inventory: %w", err)
	}
	defer file.Close()
	var targets []Target
	seen := map[string]struct{}{}
	scanner := bufio.NewScanner(file)
	line := 0
	for scanner.Scan() {
		line++
		value := strings.TrimSpace(scanner.Text())
		if value == "" || strings.HasPrefix(value, "#") {
			continue
		}
		target, err := Parse(value, defaultUser, defaultPort)
		if err != nil {
			return nil, fmt.Errorf("inventory line %d: %w", line, err)
		}
		identity := target.Identity()
		if _, exists := seen[identity]; exists {
			continue
		}
		seen[identity] = struct{}{}
		targets = append(targets, target)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read inventory: %w", err)
	}
	if len(targets) == 0 {
		return nil, errors.New("inventory is empty")
	}
	return targets, nil
}

func Select(targets []Target, gray string, grayFirst bool, defaultUser string, defaultPort int) ([]Target, error) {
	if gray != "" && grayFirst {
		return nil, errors.New("-g and --gray-first cannot be used together")
	}
	if grayFirst {
		return targets[:1], nil
	}
	if gray == "" {
		return targets, nil
	}
	selected, err := Parse(gray, defaultUser, defaultPort)
	if err != nil {
		return nil, err
	}
	for _, target := range targets {
		if target.Identity() == selected.Identity() {
			return []Target{target}, nil
		}
	}
	return nil, fmt.Errorf("gray target %q not found in inventory", gray)
}
