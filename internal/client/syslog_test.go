package client

import "testing"

const testSyslogPage = `<script>
	if('1' == null)
		document.getElementsByName("syslogEnable")[0].checked=true;
	else
		document.getElementsByName("syslogEnable")[('1'=="1")?0:1].checked=true;
	document.getElementsByName("remote_trafficLogEnable")[(''=="1")?0:1].checked=true;
	document.getElementsByName("remoteLogEnable")[('1'=="1")?0:1].checked=true;
	if('7' == null)
		$('#log_type').val(9);
	else
		$('#log_type').val('7');
</script>
<form name="form" method="post">
<input type="radio" name="remoteLogEnable" value="1"/>
<input type="radio" name="remoteLogEnable" value="0" checked/>
<input type="text" name="remote_ip" value="192.0.2.1">
<input type="text" name="remote_port" value="5514">
</form>`

func TestParseSyslog(t *testing.T) {
	s, err := parseSyslog(testSyslogPage)
	if err != nil {
		t.Fatal(err)
	}
	want := Syslog{Enabled: true, Level: "information", RemoteEnabled: true, RemoteServer: "192.0.2.1", RemotePort: 5514}
	if *s != want {
		t.Errorf("got %+v, want %+v", *s, want)
	}
	if _, err := parseSyslog("<html>error</html>"); err == nil {
		t.Error("expected an error for an unexpected page")
	}
}

func TestBuildSyslogForm(t *testing.T) {
	f, err := buildSyslogForm(&Syslog{Enabled: true, Level: "warning", RemoteServer: "192.0.2.1", RemotePort: 514})
	if err != nil {
		t.Fatal(err)
	}
	const want = "syslogEnable=1&log_type=5&remoteLogEnable=0&remote_trafficLogEnable=0&remote_ip=192.0.2.1&remote_port=514&submitType=1&cbi.apply=Apply&form_submit=1&val_csrf="
	if got := f.Encode(); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if !f.Checksum {
		t.Error("the device ignores the form without a checksum")
	}
	if _, err := buildSyslogForm(&Syslog{Level: "verbose"}); err == nil {
		t.Error("expected an error for an invalid level")
	}
}

func TestFormChecksum(t *testing.T) {
	// printf 'a1bx%%2Dy19930408\n' | md5
	const want = "d196a9ee9e34f48b91d3820bdcb0c8ba"
	if got := formChecksum("a=1&cbi.apply=Apply&b=x-%2Dy"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// A space is "+" in the form, but "%20" in the checksum.
	// printf 'zoneNameJapan%%2C%%20Korea19930408\n' | md5
	const wantSpace = "6d9c9320c365320ff3a607a88c28cd30"
	if got := formChecksum("zoneName=Japan%2C+Korea"); got != wantSpace {
		t.Errorf("got %s, want %s", got, wantSpace)
	}
}

func TestSyslogValidate(t *testing.T) {
	for _, s := range []Syslog{
		{RemoteServer: "log.example.com", RemotePort: 514},
		{RemoteServer: "2001:db8::1", RemotePort: 514},
		{RemoteServer: "192.0.2.1", RemotePort: 0},
		{RemoteServer: "127.0.0.1", RemotePort: 514, RemoteEnabled: true},
		{RemoteServer: "224.0.0.1", RemotePort: 514, RemoteEnabled: true},
	} {
		if err := s.Validate(); err == nil {
			t.Errorf("%+v should be invalid", s)
		}
	}
	if err := (&Syslog{RemoteServer: "0.0.0.0", RemotePort: 514}).Validate(); err != nil {
		t.Errorf("factory default: %v", err)
	}
}
