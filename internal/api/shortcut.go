package api

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wjhdec/freerdp-cli/internal/shortcut"
	"github.com/wjhdec/freerdp-cli/internal/store"
)

// ErrShortcutExists reports that a shortcut of the same name already exists.
var ErrShortcutExists = shortcut.ErrExists

// CreateShortcut writes a desktop or menu shortcut that opens the connection
// in this application. The shortcut carries the connection ID only, never a
// password.
func (s *Service) CreateShortcut(req ShortcutRequest) (ShortcutResult, error) {
	id := strings.TrimSpace(req.ConnectionID)
	conn, err := s.store.Connection(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ShortcutResult{}, fmt.Errorf("连接不存在: %s", id)
		}
		return ShortcutResult{}, err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = conn.Name
	}
	if name == "" {
		name = conn.Host
	}
	comment := strings.TrimSpace(req.Comment)
	if comment == "" {
		port := conn.Port
		if port == 0 {
			port = 3389
		}
		comment = fmt.Sprintf("%s · %s:%d", conn.Name, conn.Host, port)
	}

	location := shortcut.Location(req.Location)
	if location != shortcut.Desktop && location != shortcut.Menu {
		location = shortcut.Desktop
	}

	res, err := shortcut.Create(shortcut.Options{
		Name:         name,
		Comment:      comment,
		ConnectionID: conn.ID,
		Location:     location,
		Overwrite:    req.Overwrite,
	})
	if err != nil {
		return ShortcutResult{}, err
	}
	s.log.Info("shortcut created", "connection", conn.ID, "path", res.Path)
	return ShortcutResult{Path: res.Path, Warning: res.Warning}, nil
}
