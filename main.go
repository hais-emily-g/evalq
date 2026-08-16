package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultStatePath = ".evalq-state.json"

const usageText = `evalq - priority queue for evaluation jobs

usage:
  evalq add <cases.ini> [--prio N] [--state PATH]
  evalq run [--limit N] [--fail] [--state PATH]
  evalq report [--state PATH]

Case files hold one case per line; blank lines and # comments are skipped.
`

type state struct {
	NextID int    `json:"next_id"`
	Jobs   []*Job `json:"jobs"`
}

func loadState(path string) (*state, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &state{NextID: 1}, nil
	}
	if err != nil {
		return nil, err
	}
	var st state
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("state file %s: %w", path, err)
	}
	if st.NextID < 1 {
		st.NextID = 1
	}
	return &st, nil
}

func saveState(path string, st *state) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// pendingQueue rebuilds the heap from the queued jobs in the state file.
func pendingQueue(st *state) (*Queue, error) {
	q := NewQueue()
	for _, job := range st.Jobs {
		if job.Status != StatusQueued {
			continue
		}
		if err := q.Add(job); err != nil {
			return nil, err
		}
	}
	return q, nil
}

func statePath(flags map[string]string) string {
	if path := flags["state"]; path != "" {
		return path
	}
	return defaultStatePath
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "evalq:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		return errors.New("missing command")
	}
	switch args[0] {
	case "add":
		return cmdAdd(args[1:])
	case "run":
		return cmdRun(args[1:])
	case "report":
		return cmdReport(args[1:])
	case "help", "-h", "--help":
		fmt.Print(usageText)
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func cmdAdd(args []string) error {
	flags, pos, err := splitArgs(args, map[string]bool{"prio": true, "state": true}, nil)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("add takes exactly one case file")
	}
	prio := 0
	if raw, ok := flags["prio"]; ok {
		prio, err = strconv.Atoi(raw)
		if err != nil {
			return fmt.Errorf("bad --prio %q", raw)
		}
	}
	file, err := os.Open(pos[0])
	if err != nil {
		return err
	}
	defer file.Close()
	cases, err := countCases(file)
	if err != nil {
		return err
	}
	if cases == 0 {
		return fmt.Errorf("%s holds no case lines", pos[0])
	}
	path := statePath(flags)
	st, err := loadState(path)
	if err != nil {
		return err
	}
	job := &Job{
		ID:       st.NextID,
		Name:     strings.TrimSuffix(filepath.Base(pos[0]), filepath.Ext(pos[0])),
		Priority: prio,
		Cases:    cases,
		Status:   StatusQueued,
	}
	st.NextID++
	st.Jobs = append(st.Jobs, job)
	if err := saveState(path, st); err != nil {
		return err
	}
	fmt.Printf("queued %s (%d cases, priority %d) as job %d\n", job.Name, job.Cases, job.Priority, job.ID)
	return nil
}

func cmdRun(args []string) error {
	flags, _, err := splitArgs(args, map[string]bool{"limit": true, "state": true}, map[string]bool{"fail": true})
	if err != nil {
		return err
	}
	limit := 0
	if raw, ok := flags["limit"]; ok {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 0 {
			return fmt.Errorf("bad --limit %q", raw)
		}
	}
	path := statePath(flags)
	st, err := loadState(path)
	if err != nil {
		return err
	}
	q, err := pendingQueue(st)
	if err != nil {
		return err
	}
	ran := 0
	for limit == 0 || ran < limit {
		job, err := q.Pop()
		if errors.Is(err, ErrEmptyQueue) {
			break
		}
		if err != nil {
			return err
		}
		job.EndedAt = time.Now()
		job.Status = StatusCompleted
		if flags["fail"] == "true" {
			job.Status = StatusFailed
		}
		ran++
		fmt.Printf("job %d %s finished as %s\n", job.ID, job.Name, job.Status)
	}
	if ran == 0 {
		fmt.Println("nothing queued")
	}
	return saveState(path, st)
}

func cmdReport(args []string) error {
	flags, _, err := splitArgs(args, map[string]bool{"state": true}, nil)
	if err != nil {
		return err
	}
	st, err := loadState(statePath(flags))
	if err != nil {
		return err
	}
	rep := Summarize(st.Jobs)
	fmt.Printf("completed=%d failed=%d cases=%d wall=%s\n", rep.Completed, rep.Failed, rep.Cases, rep.Wall.Round(time.Second))
	fmt.Printf("throughput=%.2f jobs/min median=%s slowest=%s\n", rep.PerMinute, rep.Median, rep.Slowest)
	return nil
}

func countCases(r io.Reader) (int, error) {
	scanner := bufio.NewScanner(r)
	total := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		total++
	}
	return total, scanner.Err()
}

// splitArgs pulls --flag value pairs out of args so flags may appear before or
// after positional arguments.
func splitArgs(args []string, valueFlags, boolFlags map[string]bool) (map[string]string, []string, error) {
	flags := make(map[string]string)
	var pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			pos = append(pos, arg)
			continue
		}
		key := strings.TrimLeft(arg, "-")
		if boolFlags[key] {
			flags[key] = "true"
			continue
		}
		if !valueFlags[key] {
			return nil, nil, fmt.Errorf("unknown flag %s", arg)
		}
		if i+1 >= len(args) {
			return nil, nil, fmt.Errorf("flag --%s needs a value", key)
		}
		flags[key] = args[i+1]
		i++
	}
	return flags, pos, nil
}
