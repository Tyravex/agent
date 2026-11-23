package installation

import "context"

// Kill stops only an owned service container, without removing persistent data.
func (m *Manager) Kill(ctx context.Context, id string) error {
	if err := m.ownedContainer(ctx, id); err != nil {
		return err
	}
	_, err := m.command(ctx, "container", "stop", "--time", "0", containerName(id))
	return err
}
