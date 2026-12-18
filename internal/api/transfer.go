package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wjhdec/freerdp-cli/internal/model"
)

// ImportFile imports either a .rdp file or a JSON backup, chosen by extension.
func (s *Service) ImportFile(path string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".rdp":
		c, err := s.ImportRDPFile(path)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("已导入连接「%s」", c.Name), nil
	case ".json":
		n, err := s.ImportJSON(path)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("已导入 %d 个连接", n), nil
	default:
		return "", fmt.Errorf("不支持的文件类型: %s", ext)
	}
}

// ImportRDPFile parses a Windows .rdp file and stores it as a connection.
func (s *Service) ImportRDPFile(path string) (model.Connection, error) {
	conn, err := ParseRDPFile(path)
	if err != nil {
		return model.Connection{}, err
	}
	conn.ID = newID("conn")
	conn.CreatedAt = time.Now().UnixMilli()
	conn.Sort = s.nextConnectionSort("")
	if err := s.store.CreateConnection(conn); err != nil {
		return model.Connection{}, err
	}
	s.emitCatalog("connection")
	return conn, nil
}

// ParseRDPFile reads a Windows .rdp file into a connection.
func ParseRDPFile(path string) (model.Connection, error) {
	f, err := os.Open(path)
	if err != nil {
		return model.Connection{}, fmt.Errorf("打开文件失败: %w", err)
	}
	defer func() { _ = f.Close() }()

	kv := map[string]string{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		if len(parts) < 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		value := strings.TrimSpace(parts[len(parts)-1])
		kv[key] = value
	}
	if err := scanner.Err(); err != nil {
		return model.Connection{}, fmt.Errorf("读取文件失败: %w", err)
	}

	conn := model.Connection{
		Name: filepath.Base(path),
		Port: 3389,
	}
	if strings.HasSuffix(strings.ToLower(conn.Name), ".rdp") {
		conn.Name = strings.TrimSuffix(conn.Name, filepath.Ext(conn.Name))
	}

	if addr := kv["full address"]; addr != "" {
		host, port := splitHostPort(addr)
		conn.Host = host
		if port > 0 {
			conn.Port = port
		}
	}
	if conn.Host == "" {
		return model.Connection{}, fmt.Errorf("文件缺少 full address 字段")
	}
	if v := kv["alternate full address"]; v != "" && kv["full address"] == "" {
		conn.Host, _ = splitHostPort(v)
	}

	var st model.Settings
	if v := kv["username"]; v != "" {
		st.Username = &v
	}
	if v := kv["domain"]; v != "" {
		st.Domain = &v
	}
	if v, err := strconv.Atoi(kv["session bpp"]); err == nil && v > 0 {
		st.ColorDepth = &v
	}
	if v, err := strconv.Atoi(kv["screen mode id"]); err == nil && v == 2 {
		st.Resolution = &model.Resolution{Mode: model.ResolutionFullscreen}
	} else {
		w, _ := strconv.Atoi(kv["desktopwidth"])
		h, _ := strconv.Atoi(kv["desktopheight"])
		if w > 0 && h > 0 {
			st.Resolution = &model.Resolution{Mode: model.ResolutionFixed, Width: w, Height: h}
		}
	}
	if v, err := strconv.Atoi(kv["audiomode"]); err == nil {
		mode := model.AudioLocal
		if v == 2 {
			mode = model.AudioOff
		}
		st.Audio = &mode
	}
	if v, err := strconv.Atoi(kv["redirectclipboard"]); err == nil {
		mode := model.ClipboardOff
		if v == 1 {
			mode = model.ClipboardBoth
		}
		st.Clipboard = &mode
	}
	if v, err := strconv.Atoi(kv["administrative session"]); err == nil && v == 1 {
		admin := true
		st.AdminSession = &admin
	}
	if gw := kv["gatewayhostname"]; gw != "" {
		host, port := splitHostPort(gw)
		g := &model.Gateway{Host: host}
		if port > 0 {
			g.Port = port
		}
		st.Gateway = g
	}
	if shell := kv["alternate shell"]; shell != "" {
		st.ExtraArgs = append(st.ExtraArgs, "/shell:"+shell)
	}
	if v, err := strconv.Atoi(kv["disable wallpaper"]); err == nil && v == 1 {
		st.ExtraArgs = append(st.ExtraArgs, "-wallpaper")
	}
	if v, err := strconv.Atoi(kv["disable full window drag"]); err == nil && v == 1 {
		st.ExtraArgs = append(st.ExtraArgs, "-window-drag")
	}

	conn.Settings = st
	return conn, nil
}

func splitHostPort(addr string) (string, int) {
	addr = strings.TrimSpace(addr)
	if strings.HasPrefix(addr, "[") {
		if i := strings.Index(addr, "]"); i > 0 {
			host := addr[1:i]
			rest := strings.TrimPrefix(addr[i+1:], ":")
			p, _ := strconv.Atoi(rest)
			return host, p
		}
	}
	if i := strings.LastIndex(addr, ":"); i > 0 {
		if p, err := strconv.Atoi(addr[i+1:]); err == nil {
			return addr[:i], p
		}
	}
	return addr, 0
}

// ExportJSON writes the whole catalog (without secrets) to path.
func (s *Service) ExportJSON(path string) error {
	ws, err := s.store.Workspace()
	if err != nil {
		return err
	}
	groups, err := s.store.Groups()
	if err != nil {
		return err
	}
	conns, err := s.store.Connections()
	if err != nil {
		return err
	}
	proxies, err := s.store.Proxies()
	if err != nil {
		return err
	}
	bundle := ExportBundle{
		Version:     1,
		Workspace:   ws,
		Groups:      groups,
		Connections: conns,
		Proxies:     proxies,
	}
	data, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("写入文件失败: %w", err)
	}
	return nil
}

// ImportJSON merges a backup into the current catalog, regenerating IDs on
// collision. It returns the number of imported connections.
func (s *Service) ImportJSON(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("读取文件失败: %w", err)
	}
	var bundle ExportBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return 0, fmt.Errorf("解析备份失败: %w", err)
	}

	existingGroups, _ := s.store.Groups()
	groupIDs := map[string]bool{}
	for _, g := range existingGroups {
		groupIDs[g.ID] = true
	}
	remap := map[string]string{}
	for _, g := range bundle.Groups {
		newGroupID := g.ID
		if groupIDs[newGroupID] || newGroupID == "" {
			newGroupID = newID("grp")
		}
		remap[g.ID] = newGroupID
		groupIDs[newGroupID] = true
		g.ID = newGroupID
		if mapped, ok := remap[g.ParentID]; ok {
			g.ParentID = mapped
		}
		if err := s.store.CreateGroup(g); err != nil {
			return 0, err
		}
	}

	existingConns, _ := s.store.Connections()
	connIDs := map[string]bool{}
	for _, c := range existingConns {
		connIDs[c.ID] = true
	}
	imported := 0
	for _, c := range bundle.Connections {
		if connIDs[c.ID] || c.ID == "" {
			c.ID = newID("conn")
		}
		c.GroupID = remap[c.GroupID]
		c.CreatedAt = time.Now().UnixMilli()
		if err := s.store.CreateConnection(c); err != nil {
			return imported, err
		}
		imported++
	}

	existingProxies, _ := s.store.Proxies()
	proxyIDs := map[string]bool{}
	for _, p := range existingProxies {
		proxyIDs[p.ID] = true
	}
	for _, p := range bundle.Proxies {
		if proxyIDs[p.ID] || p.ID == "" {
			p.ID = newID("pxy")
		}
		if err := s.store.CreateProxy(p); err != nil {
			return imported, err
		}
	}

	s.emitCatalog("import")
	return imported, nil
}
