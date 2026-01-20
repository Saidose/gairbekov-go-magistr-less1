package main

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	statsURL             = "http://srv.msk01.gigacorp.local/_stats"
	pollInterval         = 1 * time.Second
	requestTimeout       = 2 * time.Second
	errLimit             = 3
	loadLimit            = 30.0
	memoryLimitPct       = 80.0
	diskLimitPct         = 90.0
	netLimitPct          = 90.0
	bytesInMiB           = 1024 * 1024
	bitsInMbit			 = 1000000
)

func main() {
	client := &http.Client{Timeout: requestTimeout}

	consecutiveErrors := 0
	errorReported := false

	for {
		line, err := fetchStats(client)
		if err != nil {
			consecutiveErrors++
			if consecutiveErrors >= errLimit && !errorReported {
				fmt.Println("Unable to fetch server statistic")
				errorReported = true
			}
			time.Sleep(pollInterval)
			continue
		}

		consecutiveErrors = 0
		errorReported = false
		processLine(line)
		time.Sleep(pollInterval)
	}
}

func fetchStats(client *http.Client) (string, error) {
	req, err := http.NewRequest(http.MethodGet, statsURL, nil)
	if err != nil {
		return "", err
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("bad status: %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	body := strings.TrimSpace(string(b))
	if body == "" {
		return "", fmt.Errorf("empty response")
	}

	return body, nil
}

func processLine(body string) {
	parts := strings.Split(strings.TrimSpace(body), ",")
	if len(parts) != 7 {
		return
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" {
			return
		}
	}

	// 1. Load average
	loadStr := parts[0]
	loadVal, err := strconv.ParseFloat(loadStr, 64)
	if err != nil {
		return
	}
	if loadVal > loadLimit {
		fmt.Printf("Load Average is too high: %s\n", loadStr)
	}

	// 2. Memory total
	memTotal, err := parseUint(parts[1])
	if err != nil || memTotal == 0 {
		return
	}

	// 3. Memory used
	memUsed, err := parseUint(parts[2])
	if err != nil {
		return
	}
	memPct := (float64(memUsed) / float64(memTotal)) * 100.0
	if memPct > memoryLimitPct {
		fmt.Printf("Memory usage too high: %d%%\n", int(memPct))
	}

	// 4. Disk total
	diskTotal, err := parseUint(parts[3])
	if err != nil || diskTotal == 0 {
		return
	}

	// 5. Disk used
	diskUsed, err := parseUint(parts[4])
	if err != nil {
		return
	}
	diskPct := (float64(diskUsed) / float64(diskTotal)) * 100.0
	if diskPct > diskLimitPct {
		freeBytes := int64(diskTotal) - int64(diskUsed)
		if freeBytes < 0 {
			freeBytes = 0
		}
		freeMiB := freeBytes / bytesInMiB
		fmt.Printf("Free disk space is too low: %d Mb left\n", freeMiB)
	}

	// 6. Network total (bytes/s)
	netTotal, err := parseUint(parts[5])
	if err != nil || netTotal == 0 {
		return
	}

	// 7. Network used (bytes/s)
	netUsed, err := parseUint(parts[6])
	if err != nil {
		return
	}
	netPct := (float64(netUsed) / float64(netTotal)) * 100.0
	if netPct > netLimitPct {
		freeBytesPerSecond := int64(netTotal) - int64(netUsed) // bytes/s
		if freeBytesPerSecond < 0 {
			freeBytesPerSecond = 0
		}
		freeMbit := freeBytesPerSecond / bitsInMbit
		fmt.Printf("Network bandwidth usage high: %d Mbit/s available\n", int(freeMbit))
	}
}

func parseUint(s string) (uint64, error) {
	return strconv.ParseUint(s, 10, 64)
}
