package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func testQueue() (*Queue, *time.Time) {
	now := time.Date(2024, 3, 1, 9, 0, 0, 0, time.UTC)
	q := NewQueue()
	q.now = func() time.Time { return now }
	return q, &now
}

func TestPopHonoursPriority(t *testing.T) {
	q, _ := testQueue()
	for _, job := range []*Job{
		{ID: 1, Name: "low", Priority: 1, Cases: 4},
		{ID: 2, Name: "high", Priority: 9, Cases: 2},
		{ID: 3, Name: "mid", Priority: 5, Cases: 3},
	} {
		if err := q.Add(job); err != nil {
			t.Fatalf("add %s: %v", job.Name, err)
		}
	}
	for _, want := range []string{"high", "mid", "low"} {
		job, err := q.Pop()
		if err != nil {
			t.Fatalf("pop: %v", err)
		}
		if job.Name != want {
			t.Fatalf("got %s, want %s", job.Name, want)
		}
	}
	if _, err := q.Pop(); !errors.Is(err, ErrEmptyQueue) {
		t.Fatalf("empty pop returned %v", err)
	}
}

func TestTiesKeepArrivalOrder(t *testing.T) {
	q, clock := testQueue()
	if err := q.Add(&Job{ID: 7, Name: "first", Priority: 3, Cases: 1}); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(time.Minute)
	if err := q.Add(&Job{ID: 8, Name: "second", Priority: 3, Cases: 1}); err != nil {
		t.Fatal(err)
	}
	job, err := q.Pop()
	if err != nil {
		t.Fatal(err)
	}
	if job.ID != 7 {
		t.Fatalf("got job %d, want 7", job.ID)
	}
}

func TestNegativeCasesRejected(t *testing.T) {
	q, _ := testQueue()
	if err := q.Add(&Job{ID: 1, Cases: -2}); err == nil {
		t.Fatal("expected an error for a negative case count")
	}
}

func TestSummarizeCountsFailures(t *testing.T) {
	start := time.Date(2024, 3, 2, 8, 0, 0, 0, time.UTC)
	jobs := []*Job{
		{ID: 1, Cases: 10, Status: StatusCompleted, StartedAt: start, EndedAt: start.Add(2 * time.Minute)},
		{ID: 2, Cases: 4, Status: StatusFailed, StartedAt: start.Add(3 * time.Minute), EndedAt: start.Add(4 * time.Minute)},
		{ID: 3, Cases: 9, Status: StatusQueued},
	}
	rep := Summarize(jobs)
	if rep.Completed != 2 || rep.Failed != 1 {
		t.Fatalf("completed=%d failed=%d", rep.Completed, rep.Failed)
	}
	if rep.Cases != 14 {
		t.Fatalf("cases=%d, want 14", rep.Cases)
	}
	if rep.Wall != 4*time.Minute {
		t.Fatalf("wall=%s, want 4m", rep.Wall)
	}
	if rep.PerMinute <= 0 {
		t.Fatalf("throughput=%f", rep.PerMinute)
	}
}

func TestCountCases(t *testing.T) {
	input := "# header\nresize=4\n\nrotate=2\n"
	total, err := countCases(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 {
		t.Fatalf("got %d cases, want 2", total)
	}
}
