package client

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
)

const syslogPath = "admin/status/syslog"

// SyslogLevels lists the log levels from the least to the most verbose. The
// device stores them as the numbers 1 to 9.
var SyslogLevels = []string{
	"emergency", "alert", "critical", "error", "warning", "notice", "information", "debug", "all",
}

// Syslog is the configuration of the system log.
type Syslog struct {
	Enabled bool
	// Level is one of SyslogLevels.
	Level string

	RemoteEnabled bool
	// RemoteTrafficLog also sends the traffic log to the remote server.
	RemoteTrafficLog bool
	// RemoteServer is the IPv4 address of the remote log server.
	RemoteServer string
	RemotePort   int64
}

var (
	// The markup of the radio buttons does not reflect the settings. They are
	// selected by JavaScript on page load, and so is the log level.
	reSyslogRadio = regexp.MustCompile(`getElementsByName\("([A-Za-z_]+)"\)\[\('([^']*)'=="1"\)\?0:1\]\.checked`)
	reSyslogLevel = regexp.MustCompile(`\$\('#log_type'\)\.val\('([^']*)'\)`)
)

func parseSyslog(page string) (*Syslog, error) {
	unexpected := func(what string) error {
		return fmt.Errorf("unexpected response from the device: %s not found in the log settings", what)
	}
	radios := map[string]bool{}
	for _, m := range reSyslogRadio.FindAllStringSubmatch(page, -1) {
		radios[m[1]] = m[2] == "1"
	}
	for _, name := range []string{"syslogEnable", "remoteLogEnable", "remote_trafficLogEnable"} {
		if _, ok := radios[name]; !ok {
			return nil, unexpected(name)
		}
	}
	m := reSyslogLevel.FindStringSubmatch(page)
	if m == nil {
		return nil, unexpected("log_type")
	}
	level := atoiDefault(m[1], int64(len(SyslogLevels)))
	if level < 1 || level > int64(len(SyslogLevels)) {
		return nil, fmt.Errorf("unexpected log level %q returned by the device", m[1])
	}
	f := ParseForm(page, "form")
	server, ok := f.Get("remote_ip")
	if !ok {
		return nil, unexpected("remote_ip")
	}
	port, ok := f.Get("remote_port")
	if !ok {
		return nil, unexpected("remote_port")
	}
	return &Syslog{
		Enabled:          radios["syslogEnable"],
		Level:            SyslogLevels[level-1],
		RemoteEnabled:    radios["remoteLogEnable"],
		RemoteTrafficLog: radios["remote_trafficLogEnable"],
		RemoteServer:     server,
		RemotePort:       atoiDefault(port, 514),
	}, nil
}

func (c *Client) getSyslog(ctx context.Context) (*Syslog, error) {
	page, err := c.do(ctx, http.MethodGet, syslogPath, nil)
	if err != nil {
		return nil, err
	}
	return parseSyslog(page)
}

// GetSyslog reads the configuration of the system log.
func (c *Client) GetSyslog(ctx context.Context) (*Syslog, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.getSyslog(ctx)
}

// Validate applies the same checks as the web UI, which accepts the factory
// default 0.0.0.0 as the remote server.
func (s *Syslog) Validate() error {
	ip, err := netip.ParseAddr(s.RemoteServer)
	if err != nil || !ip.Is4() {
		return fmt.Errorf("invalid remote log server %q: must be an IPv4 address", s.RemoteServer)
	}
	if s.RemoteEnabled && (ip.IsLoopback() || ip.IsMulticast() || ip.IsLinkLocalUnicast()) {
		return fmt.Errorf("invalid remote log server %q: must be a unicast address of another host", s.RemoteServer)
	}
	if s.RemotePort < 1 || s.RemotePort > 65535 {
		return fmt.Errorf("invalid remote log port %d: must be between 1 and 65535", s.RemotePort)
	}
	return nil
}

func buildSyslogForm(s *Syslog) (*Form, error) {
	level := 0
	for i, l := range SyslogLevels {
		if l == s.Level {
			level = i + 1
		}
	}
	if level == 0 {
		return nil, fmt.Errorf("invalid log level %q", s.Level)
	}
	f := &Form{Checksum: true}
	f.Add("syslogEnable", b01(s.Enabled))
	f.Add("log_type", strconv.Itoa(level))
	f.Add("remoteLogEnable", b01(s.RemoteEnabled))
	f.Add("remote_trafficLogEnable", b01(s.RemoteTrafficLog))
	f.Add("remote_ip", s.RemoteServer)
	f.Add("remote_port", strconv.FormatInt(s.RemotePort, 10))
	f.Add("submitType", "1")
	f.Add("cbi.apply", "Apply")
	f.Add("form_submit", "1")
	f.Add("val_csrf", "")
	return f, nil
}

// UpdateSyslog writes the configuration of the system log. The device only
// saves the level while the log is enabled, and the other remote settings
// while the remote log is enabled.
//
// Unlike the
// wireless settings it is not staged: the device applies it while handling
// the request, which takes 10 to 20 seconds.
func (c *Client) UpdateSyslog(ctx context.Context, s *Syslog) error {
	if err := s.Validate(); err != nil {
		return err
	}
	f, err := buildSyslogForm(s)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensureNoPendingChanges(ctx); err != nil {
		return err
	}
	if err := c.submit(ctx, syslogPath, f); err != nil {
		return err
	}
	if err := c.waitReload(ctx); err != nil {
		return err
	}
	// The device silently ignores a form it does not accept.
	got, err := c.getSyslog(ctx)
	if err != nil {
		return err
	}
	if *got != *s {
		return fmt.Errorf("the device did not save the log settings: got %+v, want %+v", *got, *s)
	}
	return nil
}
