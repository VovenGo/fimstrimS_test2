package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

type metricsResp struct {
	Counters map[string]any `json:"counters"`
	SFU      map[string]any `json:"sfu"`
	TS       string         `json:"ts"`
}

func main() {
	var (
		baseURL = flag.String("base", "http://localhost:8080", "api base url")
		dur     = flag.Duration("duration", 5*time.Minute, "sampling duration")
		intv    = flag.Duration("interval", 10*time.Second, "sampling interval")
	)
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *dur)
	defer cancel()

	client := &http.Client{Timeout: 5 * time.Second}
	var mu sync.Mutex
	samples := make([]metricsResp, 0, 64)

	ticker := time.NewTicker(*intv)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			out, _ := json.MarshalIndent(samples, "", "  ")
			fmt.Println(string(out))
			return
		case <-ticker.C:
			resp, err := client.Get(*baseURL + "/api/v1/ops/metrics")
			if err != nil {
				log.Printf("metrics request error: %v", err)
				continue
			}
			var m metricsResp
			if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
				_ = resp.Body.Close()
				log.Printf("decode error: %v", err)
				continue
			}
			_ = resp.Body.Close()
			mu.Lock()
			samples = append(samples, m)
			mu.Unlock()
			log.Printf("sample: ws=%v sfu_participants=%v tracks=%v", m.Counters["ws_connected_total"], m.SFU["participants"], m.SFU["tracks"])
		}
	}
}
