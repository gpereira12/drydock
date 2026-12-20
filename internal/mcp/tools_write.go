package mcp

import (
	"context"
	"drydock/internal/domain"
	"drydock/internal/groups"
	"fmt"
	"strings"
	"sync"
)

func (s *Server) handleContainerAction(ctx context.Context, args map[string]any) (string, bool) {
	if s.readOnly {
		return readOnlyBlockedMsg, true
	}
	id := strArg(args, "container_id")
	action := strArg(args, "action")
	if err := s.checkContainerAccessByID(ctx, id, true); err != nil {
		return err.Error(), true
	}
	if err := s.execAction(ctx, id, action); err != nil {
		return err.Error(), true
	}
	return fmt.Sprintf("container %s %s completed", id, action), false
}

func (s *Server) handleGroupAction(ctx context.Context, args map[string]any) (string, bool) {
	if s.readOnly {
		return readOnlyBlockedMsg, true
	}
	groupName := strArg(args, "group_name")
	action := strArg(args, "action")
	target, grps, err := s.resolveWritableGroup(groupName)
	if err != nil {
		return err.Error(), true
	}

	containers, err := s.engine.ListContainers(ctx)
	if err != nil {
		return err.Error(), true
	}
	ids, matched, lastPolicyErr := collectWritableGroupContainerIDs(*target, grps, containers)
	if len(ids) == 0 {
		if matched > 0 && lastPolicyErr != nil {
			return lastPolicyErr.Error(), true
		}
		return fmt.Sprintf("no containers matched group %q", groupName), false
	}
	if errMsg := s.runGroupActions(ctx, ids, action); errMsg != "" {
		return errMsg, true
	}
	return fmt.Sprintf("group %q (%d containers) %s completed", target.Name, len(ids), action), false
}

func (s *Server) resolveWritableGroup(groupName string) (*domain.ContainerGroup, []domain.ContainerGroup, error) {
	grps, err := s.groupStore.List()
	if err != nil {
		return nil, nil, err
	}
	for i := range grps {
		if strings.EqualFold(grps[i].Name, groupName) || strings.EqualFold(grps[i].ID, groupName) {
			if err := CheckGroupWrite(grps[i]); err != nil {
				return nil, nil, err
			}
			return &grps[i], grps, nil
		}
	}
	return nil, nil, fmt.Errorf("group %q not found", groupName)
}

func collectWritableGroupContainerIDs(target domain.ContainerGroup, grps []domain.ContainerGroup, containers []domain.ContainerSummary) ([]string, int, error) {
	var ids []string
	var matched int
	var lastErr error
	for _, c := range containers {
		if !groups.MatchesContainer(target, c) {
			continue
		}
		matched++
		if err := CheckContainerWrite(c, grps); err != nil {
			lastErr = err
			continue
		}
		ids = append(ids, c.ID)
	}
	return ids, matched, lastErr
}

func (s *Server) runGroupActions(ctx context.Context, ids []string, action string) string {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []string
	for _, id := range ids {
		wg.Add(1)
		go func(cid string) {
			defer wg.Done()
			if err := s.execAction(ctx, cid, action); err != nil {
				mu.Lock()
				errs = append(errs, err.Error())
				mu.Unlock()
			}
		}(id)
	}
	wg.Wait()
	return strings.Join(errs, "; ")
}

func (s *Server) handleCreateContainer(ctx context.Context, args map[string]any) (string, bool) {
	if s.readOnly {
		return readOnlyBlockedMsg, true
	}
	autoStart := true
	if v, ok := args["auto_start"].(bool); ok {
		autoStart = v
	}
	id, err := s.engine.CreateContainer(ctx, domain.CreateContainerRequest{
		Image:     strArg(args, "image"),
		Name:      strArg(args, "name"),
		AutoStart: autoStart,
	})
	if err != nil {
		return err.Error(), true
	}
	return fmt.Sprintf("container created: %s", id), false
}

func (s *Server) handleStartBuild(args map[string]any) (string, bool) {
	if s.readOnly {
		return readOnlyBlockedMsg, true
	}
	if s.builds == nil {
		return "build runner unavailable", true
	}
	rec, err := s.builds.Start(domain.BuildRequest{
		ContextDir: strArg(args, "context_dir"),
		Mode:       strArg(args, "mode"),
		Tag:        strArg(args, "tag"),
	})
	if err != nil {
		return err.Error(), true
	}
	return toJSON(rec), false
}
