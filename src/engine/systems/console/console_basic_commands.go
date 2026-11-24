package console

import (
	"fmt"
	"log/slog"
)

func (c *Console) registerDefaults() {
	c.RegisterCommand("test mul", "", func(cmd ConsoleCommand, lhs, rhs int) error {
		slog.Info(fmt.Sprintf("%d", lhs*rhs))
		return nil
	})
	c.RegisterCommand("test div", "", func(cmd ConsoleCommand, lhs, rhs int) error {
		slog.Info(fmt.Sprintf("%d", lhs/rhs))
		return nil
	})
	c.RegisterCommand("test hello", "", func(cmd ConsoleCommand) error {
		slog.Info("HELLO")
		return nil
	})
}
