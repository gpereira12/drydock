package mcp

import (
	"drydock/internal/domain"
	"drydock/internal/groups"
	"fmt"
	"strings"
)

const (
	PolicyReadWrite = "read-write"
	PolicyReadOnly  = "read-only"
	PolicyDeny      = "deny"
)

// NormalizePolicy returns a valid MCP policy, defaulting to read-write.
func NormalizePolicy(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case PolicyDeny:
		return PolicyDeny
	case PolicyReadOnly:
		return PolicyReadOnly
	default:
		return PolicyReadWrite
	}
}

// EffectiveContainerPolicy evaluates the most restrictive policy across all groups
// matching container c (precedence: deny > read-only > read-write).
func EffectiveContainerPolicy(c domain.ContainerSummary, grps []domain.ContainerGroup) (string, string) {
	effective := PolicyReadWrite
	sourceGroup := ""
	for _, g := range grps {
		if !groups.MatchesContainer(g, c) {
			continue
		}
		p := NormalizePolicy(g.MCPPolicy)
		if p == PolicyDeny {
			return PolicyDeny, g.Name
		}
		if p == PolicyReadOnly && effective != PolicyDeny {
			effective = PolicyReadOnly
			sourceGroup = g.Name
		}
	}
	return effective, sourceGroup
}

// CheckContainerRead blocks access if any matching group has policy "deny".
func CheckContainerRead(c domain.ContainerSummary, grps []domain.ContainerGroup) error {
	policy, grp := EffectiveContainerPolicy(c, grps)
	if policy == PolicyDeny {
		return fmt.Errorf("access denied by MCP group policy on group %q", grp)
	}
	return nil
}

// CheckContainerWrite blocks mutating actions if any matching group has policy "deny" or "read-only".
func CheckContainerWrite(c domain.ContainerSummary, grps []domain.ContainerGroup) error {
	policy, grp := EffectiveContainerPolicy(c, grps)
	if policy == PolicyDeny {
		return fmt.Errorf("action denied by MCP group policy on group %q", grp)
	}
	if policy == PolicyReadOnly {
		return fmt.Errorf("action blocked: group %q is set to MCP read-only", grp)
	}
	return nil
}

// CheckGroupWrite blocks mutating group actions if the group itself is deny or read-only.
func CheckGroupWrite(g domain.ContainerGroup) error {
	switch NormalizePolicy(g.MCPPolicy) {
	case PolicyDeny:
		return fmt.Errorf("action denied: group %q has MCP policy 'deny'", g.Name)
	case PolicyReadOnly:
		return fmt.Errorf("action blocked: group %q has MCP policy 'read-only'", g.Name)
	default:
		return nil
	}
}
