package mcp

import (
	"drydock/internal/domain"
	"fmt"
	"testing"
)

func buildScalePolicyFixtures(containerCount, groupCount int) ([]domain.ContainerSummary, []domain.ContainerGroup) {
	containers := make([]domain.ContainerSummary, containerCount)
	for i := 0; i < containerCount; i++ {
		containers[i] = domain.ContainerSummary{
			ID:             fmt.Sprintf("%064x", i+1),
			ShortID:        fmt.Sprintf("%012x", i+1),
			Name:           fmt.Sprintf("svc-%02d-worker-%03d", i%10, i),
			ComposeProject: fmt.Sprintf("stack-%02d", i%10),
			ComposeService: fmt.Sprintf("worker-%03d", i),
		}
	}

	policies := []string{PolicyReadWrite, PolicyReadOnly, PolicyDeny}
	groups := make([]domain.ContainerGroup, groupCount)
	for g := 0; g < groupCount; g++ {
		groups[g] = domain.ContainerGroup{
			ID:            fmt.Sprintf("grp-%02d", g),
			Name:          fmt.Sprintf("Group %02d", g),
			MatchPatterns: []string{fmt.Sprintf("stack-%02d", g%10)},
			MCPPolicy:     policies[g%len(policies)],
		}
	}
	return containers, groups
}

func BenchmarkEffectiveContainerPolicy500x50(b *testing.B) {
	containers, groups := buildScalePolicyFixtures(500, 50)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range containers {
			_, _ = EffectiveContainerPolicy(containers[j], groups)
			_ = CheckContainerWrite(containers[j], groups)
		}
	}
}
