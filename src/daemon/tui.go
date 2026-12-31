package daemon

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/rivo/uniseg"
	"golang.org/x/term"
)

func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
}

func summary(j Job) string {
	name := j.OutDir
	if len(j.Files) > 0 {
		name = filepath.Base(j.Files[0])
	}
	if len(j.Records) > 0 {
		name = filepath.Base(j.Records[0].Path)
	}
	if n := max(len(j.Files), len(j.Records)); n > 1 {
		name += fmt.Sprintf(" +%d", n-1)
	}
	return safeText(name)
}

func speed(j Job) string {
	if j.State == Running && j.Speed != "" {
		return j.Speed
	}
	if j.State == Completed && j.Duration > 0 {
		var size int64
		for _, f := range j.Records {
			size += f.Size
		}
		return fmt.Sprintf("%.1f kB/s", float64(size)/1000/j.Duration.Seconds())
	}
	return "-"
}

func details(j Job) string {
	return fmt.Sprintf("%-4s %-9s %-6s %3d%% %12s  %s", j.Direction, j.State, j.Priority, j.Percent, speed(j), summary(j))
}

// PrintJobs prints full IDs for the CLI, with checksums in history only.
func PrintJobs(w io.Writer, jobs []Job, history bool) {
	if len(jobs) == 0 {
		fmt.Fprintln(w, "No transfers.")
		return
	}
	for _, j := range jobs {
		fmt.Fprintf(w, "%s  %s\n", j.ID, details(j))
		if j.Error != "" {
			fmt.Fprintln(w, "  ", safeText(j.Error))
		}
		if history {
			fmt.Fprintf(w, "  %s  duration %s\n", j.UpdatedAt.Local().Format(time.RFC3339), j.Duration.Round(time.Millisecond))
			for _, f := range j.Records {
				fmt.Fprintf(w, "  %s  %d bytes  SHA-256 %s\n", safeText(f.Path), f.Size, f.SHA256)
			}
		}
	}
}

func clip(s string, width int) string {
	if uniseg.StringWidth(s) <= width {
		return s
	}
	g := uniseg.NewGraphemes(s)
	end := 0
	for g.Next() {
		width -= g.Width()
		if width < 1 {
			break
		}
		_, end = g.Positions()
	}
	return s[:end] + "…"
}

func screen(jobs []Job, index, width, height int, notice string) string {
	var b strings.Builder
	line := func(s string) {
		fmt.Fprint(&b, clip(s, max(1, width-1)), "\x1b[K\r\n")
	}
	line(fmt.Sprintf("CROC  /  Transfers    %d jobs    refresh 500 ms", len(jobs)))
	line("  ID       MODE STATE     PRIOR. DONE        SPEED  FILE")
	count := max(1, height-6)
	start := max(0, index-count+1)
	if len(jobs) == 0 {
		line("  No transfers.")
	}
	for i := start; i < min(len(jobs), start+count); i++ {
		marker := "  "
		if i == index {
			marker = "> "
		}
		line(fmt.Sprintf("%s%-8.8s %s", marker, jobs[i].ID, details(jobs[i])))
	}
	if len(jobs) > 0 {
		j := jobs[index]
		line(j.ID + "  " + safeText(j.Error))
	}
	line("↑/↓ select   p pause/resume   x cancel   q quit")
	line(safeText(notice))
	return b.String()
}

func readKeys(ctx context.Context, r io.Reader, keys chan<- byte) {
	defer close(keys)
	var buf [1]byte
	for {
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return
		}
		key := buf[0]
		if key == 27 {
			if _, err := io.ReadFull(r, buf[:]); err != nil {
				return
			}
			if buf[0] != '[' && buf[0] != 'O' {
				continue
			}
			if _, err := io.ReadFull(r, buf[:]); err != nil {
				return
			}
			switch buf[0] {
			case 'A':
				key = 'k'
			case 'B':
				key = 'j'
			default:
				continue
			}
		}
		select {
		case keys <- key:
		case <-ctx.Done():
			return
		}
		if key == 'q' || key == 3 {
			return
		}
	}
}

func (c *Client) Top(ctx context.Context) error {
	in, out := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(in) || !term.IsTerminal(out) {
		jobs, err := c.Jobs(ctx, false)
		if err == nil {
			PrintJobs(os.Stdout, jobs, false)
		}
		return err
	}
	old, err := term.MakeRaw(in)
	if err != nil {
		return err
	}
	defer term.Restore(in, old)
	restore, err := enableScreen()
	if err != nil {
		return err
	}
	defer restore()
	fmt.Print("\x1b[?1049h\x1b[?25l")
	defer fmt.Print("\x1b[?25h\x1b[?1049l")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	keys := make(chan byte)
	go readKeys(ctx, os.Stdin, keys)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	index, notice := 0, ""
	for {
		jobs, err := c.Jobs(ctx, false)
		if err != nil {
			return err
		}
		index = max(0, min(index, len(jobs)-1))
		width, height, err := term.GetSize(out)
		if err != nil {
			return err
		}
		fmt.Print("\x1b[H", screen(jobs, index, width, height, notice), "\x1b[J")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		case k, ok := <-keys:
			if !ok || k == 'q' || k == 3 {
				return nil
			}
			notice = ""
			switch k {
			case 'k':
				index--
			case 'j':
				index++
			case 'p', 'x':
				if len(jobs) == 0 {
					continue
				}
				j := jobs[index]
				action := "cancel"
				if k == 'p' {
					action = "pause"
					if j.State == Paused {
						action = "resume"
					}
				}
				if err := c.Change(ctx, j.ID, action); err != nil {
					notice = err.Error()
				}
			}
		}
	}
}
