package app

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/xibolun/fssh-go/internal/version"
)

var ErrExecutionNotImplemented = errors.New("SSH execution is not implemented in the planning scaffold")

type Options struct {
	HostFile    string
	Command     string
	GrayHost    string
	GrayFirst   bool
	Source      string
	Destination string
}

func Run(args []string, stdout, stderr io.Writer) error {
	if hasVersionFlag(args) {
		fmt.Fprintln(stdout, version.String())
		return nil
	}

	fs := flag.NewFlagSet("fssh", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts Options
	fs.StringVar(&opts.HostFile, "f", "ip_list_servers.txt", "host list file")
	fs.StringVar(&opts.Command, "i", "", "inline remote command")
	fs.StringVar(&opts.GrayHost, "g", "", "run only on this host")
	fs.BoolVar(&opts.GrayFirst, "gray-first", false, "run only on the first host")
	fs.StringVar(&opts.Source, "s", "", "local file or directory to transfer")
	fs.StringVar(&opts.Destination, "d", "", "remote transfer destination")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if (opts.Source == "") != (opts.Destination == "") {
		return errors.New("both -s and -d are required for file transfer")
	}
	if opts.Command == "" && opts.Source == "" {
		return errors.New("provide -i command or -s source with -d destination")
	}
	hosts, err := ReadHosts(opts.HostFile)
	if err != nil {
		return err
	}
	hosts, err = SelectHosts(hosts, opts.GrayHost, opts.GrayFirst)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "planned hosts: %d\n", len(hosts))
	for _, host := range hosts {
		fmt.Fprintln(stdout, host)
	}
	return ErrExecutionNotImplemented
}

func hasVersionFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--version" {
			return true
		}
	}
	return false
}

func ReadHosts(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open host list: %w", err)
	}
	defer f.Close()
	var hosts []string
	seen := make(map[string]struct{})
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		hosts = append(hosts, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read host list: %w", err)
	}
	if len(hosts) == 0 {
		return nil, errors.New("host list is empty")
	}
	return hosts, nil
}

func SelectHosts(hosts []string, grayHost string, grayFirst bool) ([]string, error) {
	if grayHost != "" && grayFirst {
		return nil, errors.New("-g and -gray-first cannot be used together")
	}
	if grayFirst {
		return hosts[:1], nil
	}
	if grayHost == "" {
		return hosts, nil
	}
	for _, host := range hosts {
		if host == grayHost {
			return []string{host}, nil
		}
	}
	return nil, fmt.Errorf("gray host %q not found in host list", grayHost)
}
