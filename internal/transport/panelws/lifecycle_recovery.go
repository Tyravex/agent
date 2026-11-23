package panelws

// lifecycleIdle includes disconnected sessions whose executor has not finished.
// It observes execution state only and never retries a command.
func (c *Client) lifecycleIdle() bool {
	c.lifecycle.mu.Lock()
	defer c.lifecycle.mu.Unlock()
	for session := range c.lifecycle.sessions {
		session.commandState.mu.Lock()
		active := session.commandState.active
		session.commandState.mu.Unlock()
		if active {
			return false
		}
	}
	return true
}
