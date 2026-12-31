package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/schollz/croc/v11/internal/cli"
	"github.com/schollz/croc/v11/src/daemon"
)

func daemonCommand() *cli.Command {
	start := &cli.Command{Name: "start", Usage: "launch crocd in the background", Flags: []cli.Flag{
		&cli.StringFlag{Name: "listen", Value: daemon.DefaultListen, Usage: "loopback API address"},
		&cli.IntFlag{Name: "max-concurrent", Value: daemon.DefaultMaxConcurrent, Usage: "maximum active transfers"},
		&cli.StringFlag{Name: "relay", EnvVars: []string{"CROC_RELAY"}, Usage: "transfer relay host:port"},
	}, Action: func(c *cli.Context) error {
		if c.Args().Present() {
			return errors.New("unexpected arguments after start")
		}
		addr, err := daemon.Start(c.Context, c.String("listen"), c.Int("max-concurrent"), c.String("relay"))
		if err == nil {
			fmt.Println("crocd listening on", addr)
		}
		return err
	}}
	transfer := func(direction, usage, args string, extra ...cli.Flag) *cli.Command {
		flags := []cli.Flag{
			&cli.StringFlag{Name: "priority", Value: "normal", Usage: "high, normal or low"},
			&cli.StringFlag{Name: "code", Usage: "transfer code", EnvVars: []string{"CROC_SECRET"}},
		}
		return &cli.Command{Name: direction, Usage: usage, ArgsUsage: args, Flags: append(flags, extra...), Action: enqueueTransfer}
	}
	enqueue := &cli.Command{Name: "enqueue", Usage: "queue a transfer", Subcommands: []*cli.Command{
		transfer("send", "send files or folders", "FILE..."),
		transfer("recv", "receive files", "[CODE]",
			&cli.StringFlag{Name: "out", Value: ".", Usage: "destination directory"},
			&cli.BoolFlag{Name: "overwrite", Usage: "allow overwriting or resuming existing files"}),
	}}
	root := &cli.Command{Name: "daemon", Usage: "manage background file transfers", Subcommands: []*cli.Command{start, enqueue}}
	for _, item := range []struct{ name, usage, args string }{
		{"status", "show daemon status", ""}, {"list", "list transfers", ""},
		{"pause", "pause a transfer", "ID"}, {"resume", "resume a transfer", "ID"},
		{"cancel", "cancel a transfer", "ID"}, {"history", "show finished transfers and SHA-256 hashes", ""},
		{"top", "monitor and control transfers", ""}, {"stop", "stop crocd and save the queue", ""},
	} {
		root.Subcommands = append(root.Subcommands, &cli.Command{Name: item.name, Usage: item.usage, ArgsUsage: item.args, Action: daemonAction})
	}
	return root
}

func enqueueTransfer(c *cli.Context) error {
	tr := daemon.Transfer{Direction: c.Command.Name, Priority: daemon.Priority(c.String("priority")), Code: c.String("code")}
	if tr.Direction == "send" {
		if !c.Args().Present() {
			return errors.New("provide a file or folder to send")
		}
		for _, arg := range c.Args().Slice() {
			path, err := filepath.Abs(arg)
			if err != nil {
				return err
			}
			if _, err := os.Stat(path); err != nil {
				return err
			}
			tr.Files = append(tr.Files, path)
		}
	} else {
		if c.Args().Len() == 1 && tr.Code == "" {
			tr.Code = c.Args().First()
		} else if c.Args().Present() || tr.Code == "" {
			return errors.New("provide one receive code")
		}
		dir, err := filepath.Abs(c.String("out"))
		if err != nil {
			return err
		}
		info, err := os.Stat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("--out must be a directory")
		}
		tr.OutDir = dir
		tr.Overwrite = c.Bool("overwrite")
	}
	client, err := daemon.Connect()
	if err != nil {
		return err
	}
	job, err := client.Enqueue(c.Context, tr)
	if err != nil {
		return err
	}
	fmt.Println("Queued", job.ID)
	if tr.Direction == "send" {
		fmt.Println("Code", job.Code)
	}
	return nil
}

func daemonAction(c *cli.Context) error {
	action := c.Command.Name
	control := action == "pause" || action == "resume" || action == "cancel"
	if control && c.Args().Len() != 1 {
		return fmt.Errorf("usage: croc daemon %s ID", action)
	}
	if !control && c.Args().Present() {
		return fmt.Errorf("unexpected arguments after %s", action)
	}
	client, err := daemon.Connect()
	if err != nil {
		return err
	}
	switch action {
	case "status":
		status, err := client.Status(c.Context)
		if err != nil {
			return err
		}
		fmt.Printf("crocd running on %s  max-concurrent=%d\n", client.Address, status.MaxConcurrent)
		for _, state := range []daemon.State{daemon.Running, daemon.Queued, daemon.Paused, daemon.Completed, daemon.Failed, daemon.Canceled} {
			fmt.Printf("%s=%d ", state, status.Counts[state])
		}
		fmt.Println()
	case "stop":
		if err := client.Stop(c.Context); err != nil {
			return err
		}
		fmt.Println("crocd stopped")
	case "list", "history":
		jobs, err := client.Jobs(c.Context, action == "history")
		if err != nil {
			return err
		}
		daemon.PrintJobs(os.Stdout, jobs, action == "history")
	case "top":
		return client.Top(c.Context)
	default:
		if err := client.Change(c.Context, c.Args().First(), action); err != nil {
			return err
		}
		fmt.Println(action, c.Args().First())
	}
	return nil
}
