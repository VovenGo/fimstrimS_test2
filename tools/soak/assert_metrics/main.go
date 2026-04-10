package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

type sample struct {
	Counters struct {
		WSResumeEvents int64 `json:"ws_resume_events_total"`
		WSReplayEvents int64 `json:"ws_replay_events_total"`
		WSReplayGap    int64 `json:"ws_replay_gap_total"`
	} `json:"counters"`
}

func main() {
	var (
		filePath      = flag.String("file", "", "path to sampler json")
		minResumes    = flag.Int64("min-resumes", 1, "minimum resume events")
		maxReplayGap  = flag.Int64("max-replay-gap", 200, "max allowed replay gap total")
		minReplayEvts = flag.Int64("min-replay-events", 1, "minimum replay events")
	)
	flag.Parse()

	if *filePath == "" {
		fmt.Fprintln(os.Stderr, "-file is required")
		os.Exit(2)
	}

	b, err := os.ReadFile(*filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read file: %v\n", err)
		os.Exit(2)
	}

	var arr []sample
	if err := json.Unmarshal(b, &arr); err != nil {
		fmt.Fprintf(os.Stderr, "decode json: %v\n", err)
		os.Exit(2)
	}
	if len(arr) == 0 {
		fmt.Fprintln(os.Stderr, "no samples collected")
		os.Exit(1)
	}
	last := arr[len(arr)-1]
	if last.Counters.WSResumeEvents < *minResumes {
		fmt.Fprintf(os.Stderr, "resume events too low: got=%d need>=%d\n", last.Counters.WSResumeEvents, *minResumes)
		os.Exit(1)
	}
	if last.Counters.WSReplayEvents < *minReplayEvts {
		fmt.Fprintf(os.Stderr, "replay events too low: got=%d need>=%d\n", last.Counters.WSReplayEvents, *minReplayEvts)
		os.Exit(1)
	}
	if last.Counters.WSReplayGap > *maxReplayGap {
		fmt.Fprintf(os.Stderr, "replay gap too high: got=%d max=%d\n", last.Counters.WSReplayGap, *maxReplayGap)
		os.Exit(1)
	}

	fmt.Printf("OK resumes=%d replay_events=%d replay_gap=%d\n", last.Counters.WSResumeEvents, last.Counters.WSReplayEvents, last.Counters.WSReplayGap)
}
