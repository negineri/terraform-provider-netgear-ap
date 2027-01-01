package provider

import (
	"context"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/negineri/terraform-provider-netgear-ap/internal/client"
)

func TestSyslogMerge(t *testing.T) {
	off := client.Syslog{Enabled: true, Level: "all", RemoteServer: "0.0.0.0", RemotePort: 514}
	on := client.Syslog{Enabled: true, Level: "all", RemoteEnabled: true, RemoteServer: "192.0.2.1", RemotePort: 514}
	tests := []struct {
		name string
		cur  client.Syslog
		m    syslogModel
		want client.Syslog
		errs int
	}{
		{"nothing set", on, syslogModel{RemotePort: types.Int64Unknown()}, on, 0},
		{"enable remote", off, syslogModel{RemoteEnabled: types.BoolValue(true), RemoteServer: types.StringValue("192.0.2.1")}, on, 0},
		{"enable remote without server", off, syslogModel{RemoteEnabled: types.BoolValue(true)}, client.Syslog{}, 1},
		{"remote values while remote is off", off, syslogModel{
			RemoteServer: types.StringValue("192.0.2.1"), RemotePort: types.Int64Value(1), RemoteTrafficLog: types.BoolValue(true),
		}, client.Syslog{}, 3},
		{"same remote values while remote is off", off, syslogModel{RemotePort: types.Int64Value(514)}, off, 0},
		{"level while disabled", off, syslogModel{Enabled: types.BoolValue(false), Level: types.StringValue("error")}, client.Syslog{}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.cur
			diags := tt.m.merge(&got)
			if diags.ErrorsCount() != tt.errs {
				t.Fatalf("got %d errors, want %d: %v", diags.ErrorsCount(), tt.errs, diags)
			}
			if tt.errs == 0 && got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// restoreSyslogAfterTest saves the syslog settings and writes them back when
// the test finishes, as destroying netgear_syslog leaves them unchanged.
func restoreSyslogAfterTest(t *testing.T) {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		return // resource.Test skips the test
	}
	testAccPreCheck(t)
	c := testAccClient(t)
	ctx := context.Background()
	orig, err := c.GetSyslog(ctx)
	if err != nil {
		t.Fatalf("saving syslog settings: %v", err)
	}
	t.Cleanup(func() {
		// The values are only saved while the features are enabled.
		if !orig.Enabled || !orig.RemoteEnabled {
			s := *orig
			s.Enabled, s.RemoteEnabled = true, true
			if err := c.UpdateSyslog(ctx, &s); err != nil {
				t.Errorf("restoring syslog settings: %v", err)
				return
			}
		}
		if err := c.UpdateSyslog(ctx, orig); err != nil {
			t.Errorf("restoring syslog settings: %v", err)
		}
	})
}

// The acceptance test changes the syslog settings of the device and restores
// them afterwards. The log is sent to a documentation address (RFC 5737).
func TestAccSyslogResource(t *testing.T) {
	restoreSyslogAfterTest(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "netgear_syslog" "test" {
  enabled            = true
  level              = "warning"
  remote_enabled     = true
  remote_traffic_log = true
  remote_server      = "192.0.2.1"
  remote_port        = 5514
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netgear_syslog.test", "id", "syslog"),
					resource.TestCheckResourceAttr("netgear_syslog.test", "level", "warning"),
					resource.TestCheckResourceAttr("netgear_syslog.test", "remote_server", "192.0.2.1"),
					resource.TestCheckResourceAttr("netgear_syslog.test", "remote_port", "5514"),
				),
			},
			{
				ResourceName:      "netgear_syslog.test",
				ImportState:       true,
				ImportStateId:     "syslog",
				ImportStateVerify: true,
			},
			{
				Config: `
resource "netgear_syslog" "test" {
  remote_enabled = false
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netgear_syslog.test", "remote_enabled", "false"),
					resource.TestCheckResourceAttr("netgear_syslog.test", "remote_server", "192.0.2.1"),
				),
			},
			{
				Config: `
resource "netgear_syslog" "test" {
  remote_enabled = false
  remote_port    = 514
}
`,
				ExpectError: regexp.MustCompile("Attribute cannot be changed"),
			},
		},
	})
}
