package main

import "testing"

func TestSummarizeEmpty(t *testing.T) {
	rep := Summarize(nil)
	if rep.Completed != 0 || rep.Cases != 0 || rep.PerMinute != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestSplitArgsRejectsUnknownFlag(t *testing.T) {
	if _, _, err := splitArgs([]string{"--nope", "1", "cases.ini"}, map[string]bool{"prio": true}, nil); err == nil {
		t.Fatal("expected an error for an unknown flag")
	}
}

func TestSplitArgsRejectsMissingValue(t *testing.T) {
	if _, _, err := splitArgs([]string{"cases.ini", "--prio"}, map[string]bool{"prio": true}, nil); err == nil {
		t.Fatal("expected an error for a flag without a value")
	}
}

func TestSplitArgsKeepsPositional(t *testing.T) {
	flags, pos, err := splitArgs([]string{"cases.ini", "--prio", "5"}, map[string]bool{"prio": true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 1 || pos[0] != "cases.ini" {
		t.Fatalf("positional args: %v", pos)
	}
	if flags["prio"] != "5" {
		t.Fatalf("prio=%q", flags["prio"])
	}
}
