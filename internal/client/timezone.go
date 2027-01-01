package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const timezonePath = "admin/system/system"

// Timezones lists the time zones offered by the web UI.
var Timezones = []string{
	"UTC-12:00 Kwajalein",
	"UTC-11:00 Midway Island, Samoa",
	"UTC-10:00 Hawaii",
	"UTC-09:00 Alaska",
	"UTC-08:00 Pacific Time",
	"UTC-07:00 Arizona",
	"UTC-07:00 Mountain Time",
	"UTC-06:00 Mexico",
	"UTC-06:00 Central Time",
	"UTC-05:00 Colombia, Panama",
	"UTC-05:00 Eastern Time",
	"UTC-04:00 Bolivia, Venezuela",
	"UTC-04:00 Atlantic Time",
	"UTC-04:00 Brazil West",
	"UTC-03:30 Newfoundland",
	"UTC-03:00 Greenland",
	"UTC-03:00 Brazil East",
	"UTC-03:00 Guyana",
	"UTC-02:00 Mid-Atlantic",
	"UTC-01:00 Azores",
	"UTC+00:00 Gambia, Liberia, Morocco",
	"UTC+00:00 England",
	"UTC+01:00 Tunisia",
	"UTC+01:00 France, Germany, Italy",
	"UTC+02:00 South Africa",
	"UTC+02:00 Greece, Ukraine, Romania, Turkey",
	"UTC+03:00 Iraq, Jordan, Kuwait",
	"UTC+03:00 Finland, Russia",
	"UTC+04:00 Armenia",
	"UTC+05:00 Pakistan, Russia",
	"UTC+05:30 Bombay, Calcutta, Madras, New Delhi",
	"UTC+06:00 Bangladesh, Russia",
	"UTC+07:00 Thailand, Russia",
	"UTC+08:00 China, Hong Kong, Western Australia, Singapore, Taiwan, Russia",
	"UTC+09:00 Japan, Korea",
	"UTC+09:30 South Australia",
	"UTC+10:00 Guam, Russia",
	"UTC+10:00 Australia",
	"UTC+11:00 Solomon Islands",
	"UTC+12:00 Fiji",
	"UTC+12:00 New Zealand",
}

// DSTRule is the moment daylight saving time starts or ends, e.g. 02:00 on
// the 2nd Sunday of March.
type DSTRule struct {
	Month int64 // 1-12
	Week  int64 // 1-5, the nth occurrence of Weekday in the month
	// Weekday is 0 (Sunday) to 6 (Saturday).
	Weekday int64
	Hour    int64 // 0-23
}

// Timezone is the time zone configuration.
type Timezone struct {
	// Name is one of Timezones.
	Name       string
	DSTEnabled bool
	DSTStart   DSTRule
	DSTEnd     DSTRule
}

// timeSettings is the content of the time settings page.
type timeSettings struct {
	Timezone
	// zones are the POSIX time zone and the name of each choice.
	zones      [][2]string
	ntpEnabled bool
	ntpServer  string
	// Date and time of the device: year, month, day, hour and minute.
	clock [5]string
}

var (
	reZoneArray = regexp.MustCompile(`(?s)var ntp_array\s*=\s*\{(.*?)\};`)
	reZone      = regexp.MustCompile(`\["([^"]+)","([^"]+)"\]`)

	clockFields = [5]string{"man_year", "man_mon", "man_day", "man_hour", "man_min"}
)

// pageJSON decodes the value assigned to a JavaScript variable of a page.
func pageJSON(page, name string, v any) error {
	_, rest, ok := strings.Cut(page, "var "+name+"=")
	if !ok {
		return fmt.Errorf("unexpected response from the device: %s not found in the time settings", name)
	}
	if err := json.NewDecoder(strings.NewReader(rest)).Decode(v); err != nil {
		return fmt.Errorf("decoding %s: %w", name, err)
	}
	return nil
}

func parseTimeSettings(page string) (*timeSettings, error) {
	s := &timeSettings{}
	if m := reZoneArray.FindStringSubmatch(page); m != nil {
		for _, z := range reZone.FindAllStringSubmatch(m[1], -1) {
			s.zones = append(s.zones, [2]string{z[1], z[2]})
		}
	}
	if len(s.zones) == 0 {
		return nil, errors.New("unexpected response from the device: time zones not found in the time settings")
	}

	var system map[string]struct {
		Type         string `json:".type"`
		ZoneNumber   string `json:"zonenumber"`
		EnableServer string `json:"enable_server"`
	}
	if err := pageJSON(page, "JSONDATA_SYSTEM", &system); err != nil {
		return nil, err
	}
	s.ntpEnabled = system["ntp"].EnableServer == "1"
	zone := ""
	for _, sec := range system {
		if sec.Type == "system" {
			zone = sec.ZoneNumber
		}
	}
	i, err := strconv.Atoi(zone)
	if err != nil || i < 0 || i >= len(s.zones) {
		return nil, fmt.Errorf("unexpected time zone number %q returned by the device", zone)
	}
	s.Name = s.zones[i][1]

	var ntp struct {
		DST struct {
			Enable     string `json:"DayLightEnable"`
			StartMonth string `json:"startMonth"`
			StartWeek  string `json:"startWeek"`
			StartDay   string `json:"startDay"`
			StartHour  string `json:"startHour"`
			EndMonth   string `json:"endMonth"`
			EndWeek    string `json:"endWeek"`
			EndDay     string `json:"endDay"`
			EndHour    string `json:"endHour"`
		} `json:"daylightsaving"`
	}
	if err := pageJSON(page, "JSONDATA_NTP", &ntp); err != nil {
		return nil, err
	}
	d := ntp.DST
	rule := func(month, week, day, hour string) DSTRule {
		return DSTRule{Month: atoiDefault(month, 1), Week: atoiDefault(week, 1), Weekday: atoiDefault(day, 0), Hour: atoiDefault(hour, 0)}
	}
	s.DSTEnabled = d.Enable == "1"
	s.DSTStart = rule(d.StartMonth, d.StartWeek, d.StartDay, d.StartHour)
	s.DSTEnd = rule(d.EndMonth, d.EndWeek, d.EndDay, d.EndHour)

	f := ParseForm(page, "form")
	get := func(name string) (string, error) {
		v, ok := f.Get(name)
		if !ok {
			return "", fmt.Errorf("unexpected response from the device: %s not found in the time settings", name)
		}
		return strings.TrimSpace(v), nil
	}
	if s.ntpServer, err = get("ntp_server"); err != nil {
		return nil, err
	}
	for i, name := range clockFields {
		if s.clock[i], err = get(name); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (c *Client) getTimeSettings(ctx context.Context) (*timeSettings, error) {
	page, err := c.do(ctx, http.MethodGet, timezonePath, nil)
	if err != nil {
		return nil, err
	}
	return parseTimeSettings(page)
}

// GetTimezone reads the time zone configuration.
func (c *Client) GetTimezone(ctx context.Context) (*Timezone, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.getTimeSettings(ctx)
	if err != nil {
		return nil, err
	}
	return &s.Timezone, nil
}

// buildTimezoneForm builds the form that changes the time zone to tz and
// keeps the other settings of the page.
func buildTimezoneForm(cur *timeSettings, tz *Timezone) (*Form, error) {
	zone := slices.IndexFunc(cur.zones, func(z [2]string) bool { return z[1] == tz.Name })
	if zone < 0 {
		return nil, fmt.Errorf("time zone %q is not available on the device", tz.Name)
	}
	// "UTC+09:00 Japan, Korea" is submitted as "Japan, Korea".
	_, zoneName, _ := strings.Cut(tz.Name, " ")

	f := &Form{Checksum: true}
	f.Add("ntpserverEnable", b01(cur.ntpEnabled))
	setTime := ""
	if cur.ntpEnabled {
		f.Add("ntp_server", cur.ntpServer)
	} else {
		// The web UI always sets the clock when NTP is off.
		for i, name := range clockFields {
			f.Add(name, cur.clock[i])
		}
		t := cur.clock
		setTime = t[0] + "-" + t[1] + "-" + t[2] + " " + t[3] + ":" + t[4]
	}
	f.Add("time_zone", strconv.Itoa(zone))
	if tz.DSTEnabled {
		f.Add("daylight_enable", "on")
		for _, r := range []struct {
			prefix string
			rule   DSTRule
		}{{"day_s_", tz.DSTStart}, {"day_e_", tz.DSTEnd}} {
			f.Add(r.prefix+"mon", strconv.FormatInt(r.rule.Month, 10))
			f.Add(r.prefix+"week_idx", strconv.FormatInt(r.rule.Week, 10))
			f.Add(r.prefix+"week", strconv.FormatInt(r.rule.Weekday, 10))
			f.Add(r.prefix+"time", strconv.FormatInt(r.rule.Hour, 10))
		}
	}
	f.Add("submitType", "1")
	f.Add("setTime", setTime)
	f.Add("timeZone", cur.zones[zone][0])
	f.Add("zoneName", zoneName)
	f.Add("daylightStatus", b01(tz.DSTEnabled))
	f.Add("form_submit", "1")
	f.Add("val_csrf", "")
	f.Add("cbi.apply", "Apply")
	return f, nil
}

// UpdateTimezone writes the time zone configuration. It is committed
// immediately, but the clock and the log keep using the old time zone until
// the services are restarted. The device only saves the daylight saving rules
// while daylight saving is enabled.
func (c *Client) UpdateTimezone(ctx context.Context, tz *Timezone) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensureNoPendingChanges(ctx); err != nil {
		return err
	}
	cur, err := c.getTimeSettings(ctx)
	if err != nil {
		return err
	}
	f, err := buildTimezoneForm(cur, tz)
	if err != nil {
		return err
	}
	if err := c.submit(ctx, timezonePath, f); err != nil {
		return err
	}
	// The device silently ignores a form it does not accept.
	got, err := c.getTimeSettings(ctx)
	if err != nil {
		return err
	}
	if got.Timezone != *tz {
		return fmt.Errorf("the device did not save the time zone settings: got %+v, want %+v", got.Timezone, *tz)
	}
	return c.restartServices(ctx, "system")
}
