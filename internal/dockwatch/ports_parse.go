package dockwatch

import (
	"drydock/internal/domain"
	"math"
	"strconv"
	"strings"
)

func parseLsofListen(raw string) []domain.LocalProcess {
	type pidPort struct {
		pid  int
		port int
	}
	seen := make(map[pidPort]struct{})
	var out []domain.LocalProcess

	var curPID int
	var curName string
	for _, line := range strings.Split(raw, "\n") {
		if len(line) < 2 {
			continue
		}
		tag, val := line[0], strings.TrimSpace(line[1:])
		switch tag {
		case 'p':
			curPID, _ = strconv.Atoi(val)
			curName = ""
		case 'c':
			curName = val
		case 'n':
			port := extractPort(val)
			if curPID > 0 && port > 0 {
				key := pidPort{pid: curPID, port: port}
				if _, exists := seen[key]; !exists {
					seen[key] = struct{}{}
					out = append(out, domain.LocalProcess{
						PID:     curPID,
						Name:    curName,
						Port:    port,
						Command: curName,
					})
				}
			}
		}
	}
	return out
}

func extractPort(addr string) int {
	idx := strings.LastIndex(addr, ":")
	if idx == -1 || idx+1 >= len(addr) {
		return 0
	}
	port, err := strconv.Atoi(strings.TrimSpace(addr[idx+1:]))
	if err != nil || port <= 0 {
		return 0
	}
	return port
}

type psProcInfo struct {
	memoryMB float64
	command  string
}

func parsePSOutput(raw string) map[int]psProcInfo {
	out := make(map[int]psProcInfo)
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 {
			continue
		}
		rssKB, _ := strconv.ParseFloat(fields[1], 64)
		memMB := math.Round((rssKB/1024.0)*10) / 10
		cmd := strings.Join(fields[2:], " ")
		out[pid] = psProcInfo{memoryMB: memMB, command: cmd}
	}
	return out
}

func parseLsofCWD(raw string) map[int]string {
	out := make(map[int]string)
	var curPID int
	for _, line := range strings.Split(raw, "\n") {
		if len(line) < 2 {
			continue
		}
		switch line[0] {
		case 'p':
			curPID, _ = strconv.Atoi(strings.TrimSpace(line[1:]))
		case 'n':
			if curPID > 0 {
				out[curPID] = strings.TrimSpace(line[1:])
			}
		}
	}
	return out
}

func parseNetstatListen(raw string) []domain.LocalProcess {
	type pidPort struct {
		pid  int
		port int
	}
	seen := make(map[pidPort]struct{})
	var out []domain.LocalProcess
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") || !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		port := extractPort(fields[1])
		pid, err := strconv.Atoi(fields[4])
		if err != nil || pid <= 0 || port <= 0 {
			continue
		}
		key := pidPort{pid: pid, port: port}
		if _, exists := seen[key]; !exists {
			seen[key] = struct{}{}
			out = append(out, domain.LocalProcess{PID: pid, Port: port})
		}
	}
	return out
}

type taskProcInfo struct {
	name     string
	memoryMB float64
}

func parseTasklistCSV(raw string) map[int]taskProcInfo {
	out := make(map[int]taskProcInfo)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\",\"")
		if len(parts) < 5 {
			continue
		}
		name := strings.TrimPrefix(parts[0], "\"")
		pid, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || pid <= 0 {
			continue
		}
		memStr := strings.TrimSuffix(parts[4], "\"")
		memStr = strings.ReplaceAll(strings.TrimSuffix(memStr, " K"), ",", "")
		memStr = strings.TrimSpace(memStr)
		kb, _ := strconv.ParseFloat(memStr, 64)
		out[pid] = taskProcInfo{
			name:     name,
			memoryMB: math.Round((kb/1024.0)*10) / 10,
		}
	}
	return out
}

func joinUniquePIDs(procs []domain.LocalProcess) string {
	seen := make(map[int]struct{}, len(procs))
	parts := make([]string, 0, len(procs))
	for _, p := range procs {
		if _, ok := seen[p.PID]; !ok {
			seen[p.PID] = struct{}{}
			parts = append(parts, strconv.Itoa(p.PID))
		}
	}
	return strings.Join(parts, ",")
}
