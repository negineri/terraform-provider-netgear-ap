package client

import "testing"

const testTimezonePage = `<script>
var JSONDATA_SYSTEM={"telnet":{".type":"telnet","enable":"off"},"cfg01e48a":{".type":"system","zonenumber":"1","timezone":"UTC-9"},"ntp":{".type":"timeserver","enable_server":"1","server":["pool.ntp.org"]}};
var JSONDATA_NTP={"daylightsaving":{"DayLightEnable":"1","startMonth":"3","startWeek":"2","startDay":"0","startHour":"2","endMonth":"11","endWeek":"1","endDay":"6","endHour":"3",".index":0}};
var ntp_array={
zone:[
	["PST8","UTC-08:00 Pacific Time"],
	["UTC-9","UTC+09:00 Japan, Korea"]]
};
var daylight_array = {
mon:[
	["1","January"]]
};
</script>
<form name="form" method="post">
<input type="text" name="man_year" value="2027
"><input type="text" name="man_mon" value="01
"><input type="text" name="man_day" value="02
"><input type="text" name="man_hour" value="13
"><input type="text" name="man_min" value="05
">
<input type="text" name="ntp_server" value="pool.ntp.org">
</form>`

func TestParseTimeSettings(t *testing.T) {
	s, err := parseTimeSettings(testTimezonePage)
	if err != nil {
		t.Fatal(err)
	}
	want := Timezone{
		Name: "UTC+09:00 Japan, Korea", DSTEnabled: true,
		DSTStart: DSTRule{Month: 3, Week: 2, Weekday: 0, Hour: 2}, DSTEnd: DSTRule{Month: 11, Week: 1, Weekday: 6, Hour: 3},
	}
	if s.Timezone != want {
		t.Errorf("got %+v, want %+v", s.Timezone, want)
	}
	if len(s.zones) != 2 || !s.ntpEnabled || s.ntpServer != "pool.ntp.org" || s.clock != [5]string{"2027", "01", "02", "13", "05"} {
		t.Errorf("unexpected result: %+v", *s)
	}
	if _, err := parseTimeSettings("<html>error</html>"); err == nil {
		t.Error("expected an error for an unexpected page")
	}
}

func TestBuildTimezoneForm(t *testing.T) {
	cur, err := parseTimeSettings(testTimezonePage)
	if err != nil {
		t.Fatal(err)
	}
	tz := cur.Timezone
	tz.Name = "UTC-08:00 Pacific Time"
	check := func(want string) {
		t.Helper()
		f, err := buildTimezoneForm(cur, &tz)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Encode(); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
		if !f.Checksum {
			t.Error("the device ignores the form without a checksum")
		}
	}
	check("ntpserverEnable=1&ntp_server=pool.ntp.org&time_zone=0&daylight_enable=on" +
		"&day_s_mon=3&day_s_week_idx=2&day_s_week=0&day_s_time=2&day_e_mon=11&day_e_week_idx=1&day_e_week=6&day_e_time=3" +
		"&submitType=1&setTime=&timeZone=PST8&zoneName=Pacific+Time&daylightStatus=1&form_submit=1&val_csrf=&cbi.apply=Apply")

	// Without NTP the clock is submitted, as the web UI does.
	cur.ntpEnabled, tz.DSTEnabled = false, false
	check("ntpserverEnable=0&man_year=2027&man_mon=01&man_day=02&man_hour=13&man_min=05&time_zone=0" +
		"&submitType=1&setTime=2027-01-02+13%3A05&timeZone=PST8&zoneName=Pacific+Time&daylightStatus=0&form_submit=1&val_csrf=&cbi.apply=Apply")

	tz.Name = "UTC+00:00 Nowhere"
	if _, err := buildTimezoneForm(cur, &tz); err == nil {
		t.Error("expected an error for an unknown time zone")
	}
}
