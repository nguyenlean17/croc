package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/schollz/croc/v11/src/daemon"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--worker" {
		if err := daemon.RunWorker(); err != nil {
			os.Exit(1)
		}
		return
	}
	addr := flag.String("listen", daemon.DefaultListen, "local API address")
	limit := flag.Int("max-concurrent", daemon.DefaultMaxConcurrent, "maximum active transfers")
	relay := flag.String("relay", os.Getenv("CROC_RELAY"), "transfer relay host:port")
	background := flag.Bool("background", false, "send startup result to the parent process")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := daemon.Serve(ctx, *addr, *limit, *relay, func(bound string) {
		if *background {
			fmt.Println(bound)
			os.Stdout.Close()
		} else {
			fmt.Println("crocd listening on", bound)
		}
	})
	if err != nil {
		if *background {
			fmt.Println(err)
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}
