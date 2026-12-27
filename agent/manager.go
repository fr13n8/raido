package agent

import (
	"fmt"
	"maps"
	"sync"
)

type Manager struct {
	agents  map[string]*Agent
	rwMutex sync.RWMutex
}

func NewAgentManager() *Manager {
	return &Manager{agents: make(map[string]*Agent)}
}

func (m *Manager) GetAgent(id string) *Agent {
	m.rwMutex.RLock()
	defer m.rwMutex.RUnlock()

	return m.agents[id]
}

// RemoveAgent is idempotent for disconnect cleanup racing an explicit removal.
func (m *Manager) RemoveAgent(id string) error {
	_, err := m.RemoveAgentIfPresent(id)
	return err
}

// RemoveAgentIfPresent reports whether this call claimed the session.
func (m *Manager) RemoveAgentIfPresent(id string) (bool, error) {
	m.rwMutex.Lock()
	a, ok := m.agents[id]
	delete(m.agents, id)
	m.rwMutex.Unlock()
	if !ok {
		return false, nil
	}

	if err := a.Close(); err != nil {
		return true, fmt.Errorf("failed to close agent: %w", err)
	}

	return true, nil
}

func (m *Manager) AddAgent(a *Agent) *Agent {
	m.rwMutex.Lock()
	defer m.rwMutex.Unlock()

	m.agents[a.ID] = a

	return m.agents[a.ID]
}

func (m *Manager) GetAllAgents() map[string]*Agent {
	m.rwMutex.RLock()
	defer m.rwMutex.RUnlock()
	return maps.Clone(m.agents)
}
