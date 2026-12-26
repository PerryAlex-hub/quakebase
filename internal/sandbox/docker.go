package sandbox

import (
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const defaultImage = "postgres:16-alpine"

type container struct {
	id  string
	url string
}

func startDocker(ctx context.Context, opts Options) (Sandbox, error) {
	password := newPassword()
	args := []string{
		"run", "--detach", "--rm",
		"--label", "quakebase=true",
		"--shm-size", "256m",
		"--env", "POSTGRES_PASSWORD=" + password,
		"--publish", "127.0.0.1::5432",
	}
	if opts.CPUs != "" {
		args = append(args, "--cpus", opts.CPUs)
	}
	if opts.Memory != "" {
		args = append(args, "--memory", opts.Memory)
	}
	args = append(args, cmp.Or(opts.Image, defaultImage), "-c", "max_connections="+strconv.Itoa(opts.MaxConnections))

	id, err := docker(ctx, args...)
	if err != nil {
		return nil, err
	}
	c := &container{id: id}

	address, err := docker(ctx, "port", id, "5432/tcp")
	if err != nil {
		c.Close()
		return nil, err
	}
	c.url = fmt.Sprintf("postgresql://postgres:%s@%s/postgres?sslmode=disable", password, address)

	if err := waitUntilReady(ctx, c.url); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *container) URL() string { return c.url }

func (c *container) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := docker(ctx, "rm", "--force", "--volumes", c.id)
	return err
}

func docker(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}
