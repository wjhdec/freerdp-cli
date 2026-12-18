package api

import (
	"fmt"
	"strings"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
	"github.com/wjhdec/freerdp-cli/internal/proxy"
)

// Workspace returns the workspace defaults.
func (s *Service) Workspace() (model.Workspace, error) { return s.store.Workspace() }

// SaveWorkspaceSettings replaces the workspace level defaults.
func (s *Service) SaveWorkspaceSettings(settings model.Settings) error {
	if err := s.store.SaveWorkspaceSettings(settings); err != nil {
		return err
	}
	s.emitCatalog("workspace")
	return nil
}

// --- groups ---

// CreateGroup adds a group.
func (s *Service) CreateGroup(in GroupInput) (model.Group, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return model.Group{}, fmt.Errorf("分组名称不能为空")
	}
	g := model.Group{
		ID:       newID("grp"),
		ParentID: in.ParentID,
		Name:     name,
		Color:    in.Color,
		Settings: in.Settings,
		Sort:     s.nextGroupSort(in.ParentID),
	}
	if err := s.store.CreateGroup(g); err != nil {
		return model.Group{}, err
	}
	s.emitCatalog("group")
	return g, nil
}

// UpdateGroup updates a group and rejects parent cycles.
func (s *Service) UpdateGroup(g model.Group) error {
	if strings.TrimSpace(g.Name) == "" {
		return fmt.Errorf("分组名称不能为空")
	}
	if g.ParentID != "" {
		groups, err := s.store.Groups()
		if err != nil {
			return err
		}
		if err := checkGroupCycle(groups, g.ID, g.ParentID); err != nil {
			return err
		}
	}
	if err := s.store.UpdateGroup(g); err != nil {
		return err
	}
	s.emitCatalog("group")
	return nil
}

// DeleteGroup removes a group and everything below it.
func (s *Service) DeleteGroup(id string) error {
	if err := s.store.DeleteGroup(id); err != nil {
		return err
	}
	s.emitCatalog("group")
	return nil
}

func (s *Service) nextGroupSort(parentID string) int {
	groups, err := s.store.Groups()
	if err != nil {
		return 0
	}
	max := -1
	for _, g := range groups {
		if g.ParentID == parentID && g.Sort > max {
			max = g.Sort
		}
	}
	return max + 1
}

// checkGroupCycle returns an error when moving id under parentID would create
// a cycle (i.e. parentID is id or one of its descendants).
func checkGroupCycle(groups []model.Group, id, parentID string) error {
	if id == parentID {
		return fmt.Errorf("分组不能成为自己的父级")
	}
	byID := make(map[string]model.Group, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}
	seen := map[string]bool{}
	cur := parentID
	for cur != "" {
		if cur == id {
			return fmt.Errorf("不能把分组移动到它自己的子分组下")
		}
		if seen[cur] {
			return fmt.Errorf("分组结构存在循环引用")
		}
		seen[cur] = true
		parent, ok := byID[cur]
		if !ok {
			break
		}
		cur = parent.ParentID
	}
	return nil
}

// --- connections ---

// CreateConnection adds a connection.
func (s *Service) CreateConnection(in ConnectionInput) (model.Connection, error) {
	name := strings.TrimSpace(in.Name)
	host := strings.TrimSpace(in.Host)
	if name == "" {
		name = host
	}
	if host == "" {
		return model.Connection{}, fmt.Errorf("主机地址不能为空")
	}
	c := model.Connection{
		ID:        newID("conn"),
		GroupID:   in.GroupID,
		Name:      name,
		Host:      host,
		Port:      normalizePort(in.Port),
		Sort:      s.nextConnectionSort(in.GroupID),
		Settings:  in.Settings,
		CreatedAt: time.Now().UnixMilli(),
	}
	if err := s.store.CreateConnection(c); err != nil {
		return model.Connection{}, err
	}
	s.emitCatalog("connection")
	return c, nil
}

// UpdateConnection updates a connection.
func (s *Service) UpdateConnection(c model.Connection) error {
	if strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("主机地址不能为空")
	}
	if strings.TrimSpace(c.Name) == "" {
		c.Name = c.Host
	}
	c.Port = normalizePort(c.Port)
	if err := s.store.UpdateConnection(c); err != nil {
		return err
	}
	s.emitCatalog("connection")
	return nil
}

// DeleteConnection removes a connection and its stored password.
func (s *Service) DeleteConnection(id string) error {
	if err := s.store.DeleteConnection(id); err != nil {
		return err
	}
	if err := s.secrets.Delete(connSecretRef(id)); err != nil {
		s.log.Warn("delete connection secret", "err", err)
	}
	s.emitCatalog("connection")
	return nil
}

// DuplicateConnection copies a connection with a new ID.
func (s *Service) DuplicateConnection(id string) (model.Connection, error) {
	src, err := s.store.Connection(id)
	if err != nil {
		return model.Connection{}, err
	}
	src.ID = newID("conn")
	src.Name = src.Name + " 副本"
	src.Sort = s.nextConnectionSort(src.GroupID)
	src.CreatedAt = time.Now().UnixMilli()
	if err := s.store.CreateConnection(src); err != nil {
		return model.Connection{}, err
	}
	s.emitCatalog("connection")
	return src, nil
}

func (s *Service) nextConnectionSort(groupID string) int {
	conns, err := s.store.Connections()
	if err != nil {
		return 0
	}
	max := -1
	for _, c := range conns {
		if c.GroupID == groupID && c.Sort > max {
			max = c.Sort
		}
	}
	return max + 1
}

func normalizePort(p int) int {
	if p <= 0 {
		return 3389
	}
	return p
}

// --- proxies ---

// Proxies lists proxy definitions.
func (s *Service) Proxies() ([]model.Proxy, error) { return s.store.Proxies() }

// SaveProxy creates or updates a proxy. An empty Password keeps the stored one.
func (s *Service) SaveProxy(in ProxyInput) (model.Proxy, error) {
	if strings.TrimSpace(in.Host) == "" {
		return model.Proxy{}, fmt.Errorf("代理地址不能为空")
	}
	if in.Port <= 0 || in.Port > 65535 {
		return model.Proxy{}, fmt.Errorf("代理端口无效")
	}
	kind := in.Type
	if kind == "" {
		kind = "socks5"
	}
	if kind != "socks5" && kind != "http" {
		return model.Proxy{}, fmt.Errorf("不支持的代理类型: %s", kind)
	}
	p := model.Proxy{
		ID:       in.ID,
		Name:     strings.TrimSpace(in.Name),
		Type:     kind,
		Host:     strings.TrimSpace(in.Host),
		Port:     in.Port,
		Username: strings.TrimSpace(in.Username),
	}
	if p.Name == "" {
		p.Name = p.Host
	}
	if p.ID == "" {
		p.ID = newID("pxy")
		if err := s.store.CreateProxy(p); err != nil {
			return model.Proxy{}, err
		}
	} else {
		if err := s.store.UpdateProxy(p); err != nil {
			return model.Proxy{}, err
		}
	}
	p.PasswordRef = proxySecretRef(p.ID)
	if in.Password != "" {
		if err := s.secrets.Set(p.PasswordRef, in.Password); err != nil {
			return model.Proxy{}, fmt.Errorf("保存代理密码失败: %w", err)
		}
	}
	s.emitCatalog("proxy")
	return p, nil
}

// DeleteProxy removes a proxy and its stored password.
func (s *Service) DeleteProxy(id string) error {
	if err := s.store.DeleteProxy(id); err != nil {
		return err
	}
	if err := s.secrets.Delete(proxySecretRef(id)); err != nil {
		s.log.Warn("delete proxy secret", "err", err)
	}
	s.emitCatalog("proxy")
	return nil
}

// TestProxy dials the given target through the proxy.
func (s *Service) TestProxy(proxyID, host string, port int) (TestResult, error) {
	p, err := s.store.Proxy(proxyID)
	if err != nil {
		return TestResult{}, err
	}
	password, _ := s.secrets.Get(p.PasswordRef)
	if host == "" {
		host = "example.com"
		port = 443
	}
	start := time.Now()
	conn, err := proxy.Dial(contextWithTimeout(8*time.Second), p, password, host, port, 8*time.Second)
	if err != nil {
		return TestResult{OK: false, Message: err.Error()}, nil
	}
	_ = conn.Close()
	return TestResult{
		OK:        true,
		LatencyMS: time.Since(start).Milliseconds(),
		Message:   fmt.Sprintf("已通过代理连接到 %s:%d", host, port),
	}, nil
}
