package transport

import (
	"context"

	"npc_service/internal/executor"
	"npc_service/internal/router"
)

// mockRouter for testing
type mockRouter struct {
	plan router.RoutePlan
	err  error
}

func (m *mockRouter) Plan(req router.RouteRequest) (router.RoutePlan, error) {
	if m.err != nil {
		return router.RoutePlan{}, m.err
	}
	return m.plan, nil
}

// mockExecutor for testing
type mockExecutor struct {
	response string
	deltas   []string
	err      error
}

func (m *mockExecutor) Execute(ctx context.Context, req executor.ExecuteRequest) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	
	var fullResponse string
	
	if len(m.deltas) > 0 {
		for _, delta := range m.deltas {
			if req.DeltaCallback != nil {
				if err := req.DeltaCallback(delta); err != nil {
					return fullResponse, err
				}
			}
			fullResponse += delta
		}
		return fullResponse, nil
	}
	
	if m.response != "" {
		if req.DeltaCallback != nil {
			if err := req.DeltaCallback(m.response); err != nil {
				return "", err
			}
		}
		return m.response, nil
	}
	
	return "", nil
}

// newMockRouterExecutor creates a simple mock router+executor pair for tests
func newMockRouterExecutor(response string, err error) (*mockRouter, *mockExecutor) {
	rtr := &mockRouter{
		plan: router.RoutePlan{
			Models: []router.ModelTarget{
				{Name: "test-model", Endpoint: "http://test", TimeoutMs: 5000},
			},
		},
	}
	exec := &mockExecutor{
		response: response,
		err:      err,
	}
	return rtr, exec
}

// newMockRouterExecutorMultiDelta creates mocks for multi-delta streaming tests
func newMockRouterExecutorMultiDelta(deltas []string) (*mockRouter, *mockExecutor) {
	rtr := &mockRouter{
		plan: router.RoutePlan{
			Models: []router.ModelTarget{
				{Name: "test-model", Endpoint: "http://test", TimeoutMs: 5000},
			},
		},
	}
	exec := &mockExecutor{
		deltas: deltas,
	}
	return rtr, exec
}
