package main

import (
	"container/heap"
	"errors"
	"fmt"
	"sort"
	"time"
)

// Status describes where a job sits in the evaluation lifecycle.
type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

// ErrEmptyQueue is returned when no job is waiting.
var ErrEmptyQueue = errors.New("evalq: queue is empty")

// Job is one evaluation request loaded from a case file.
type Job struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Priority  int       `json:"priority"`
	Cases     int       `json:"cases"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at"`
	index     int
}

// jobHeap orders jobs by descending priority, then arrival time, then id.
type jobHeap []*Job

func (h jobHeap) Len() int { return len(h) }

func (h jobHeap) Less(i, j int) bool {
	if h[i].Priority != h[j].Priority {
		return h[i].Priority > h[j].Priority
	}
	if !h[i].CreatedAt.Equal(h[j].CreatedAt) {
		return h[i].CreatedAt.Before(h[j].CreatedAt)
	}
	return h[i].ID < h[j].ID
}

func (h jobHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}

func (h *jobHeap) Push(x any) {
	job := x.(*Job)
	job.index = len(*h)
	*h = append(*h, job)
}

func (h *jobHeap) Pop() any {
	old := *h
	n := len(old)
	job := old[n-1]
	old[n-1] = nil
	job.index = -1
	*h = old[:n-1]
	return job
}

// Queue holds the pending jobs; finished jobs live in the state file.
type Queue struct {
	pending jobHeap
	now     func() time.Time
}

// NewQueue returns an empty queue driven by the wall clock.
func NewQueue() *Queue {
	q := &Queue{now: time.Now}
	heap.Init(&q.pending)
	return q
}

// Add pushes a job. CreatedAt is kept when the job was loaded from disk.
func (q *Queue) Add(job *Job) error {
	if job.Cases < 0 {
		return fmt.Errorf("evalq: job %d has negative case count", job.ID)
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = q.now()
	}
	job.Status = StatusQueued
	heap.Push(&q.pending, job)
	return nil
}

// Pop removes the highest priority job and marks it running.
func (q *Queue) Pop() (*Job, error) {
	if q.pending.Len() == 0 {
		return nil, ErrEmptyQueue
	}
	job := heap.Pop(&q.pending).(*Job)
	job.Status = StatusRunning
	job.StartedAt = q.now()
	return job, nil
}

// Report summarises throughput over a set of finished jobs.
type Report struct {
	Completed int
	Failed    int
	Cases     int
	Wall      time.Duration
	PerMinute float64
	Median    time.Duration
	Slowest   time.Duration
}

// Summarize builds a report from finished jobs sorted by end time.
func Summarize(jobs []*Job) Report {
	rep := Report{}
	durations := make([]time.Duration, 0, len(jobs))
	var first, last time.Time
	for _, job := range jobs {
		if job.Status != StatusCompleted && job.Status != StatusFailed {
			continue
		}
		rep.Completed++
		if job.Status == StatusFailed {
			rep.Failed++
		}
		rep.Cases += job.Cases
		durations = append(durations, job.EndedAt.Sub(job.StartedAt))
		if first.IsZero() || job.StartedAt.Before(first) {
			first = job.StartedAt
		}
		if job.EndedAt.After(last) {
			last = job.EndedAt
		}
	}
	if len(durations) == 0 {
		return rep
	}
	rep.Wall = last.Sub(first)
	if rep.Wall > 0 {
		rep.PerMinute = float64(rep.Completed) / rep.Wall.Minutes()
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	rep.Median = durations[len(durations)/2]
	rep.Slowest = durations[len(durations)-1]
	return rep
}
