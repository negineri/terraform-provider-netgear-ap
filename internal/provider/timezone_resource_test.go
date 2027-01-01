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

func TestTimezoneMerge(t *testing.T) {
	a, b := client.DSTRule{Month: 3, Week: 2, Weekday: 0, Hour: 2}, client.DSTRule{Month: 11, Week: 1, Weekday: 6, Hour: 3}
	cur := client.Timezone{Name: "UTC+09:00 Japan, Korea", DSTStart: a, DSTEnd: a}
	tests := []struct {
		name string
		m    timezoneModel
		want client.Timezone
		errs int
	}{
		{"nothing set", timezoneModel{DSTStart: types.ObjectUnknown(dstRuleTypes)}, cur, 0},
		{"rules", timezoneModel{DSTEnabled: types.BoolValue(true), DSTEnd: dstRuleObject(b)},
			client.Timezone{Name: cur.Name, DSTEnabled: true, DSTStart: a, DSTEnd: b}, 0},
		{"same rule while off", timezoneModel{DSTStart: dstRuleObject(a)}, cur, 0},
		{"other rules while off", timezoneModel{DSTStart: dstRuleObject(b), DSTEnd: dstRuleObject(b)}, client.Timezone{}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cur
			diags := tt.m.merge(context.Background(), &got)
			if diags.ErrorsCount() != tt.errs {
				t.Fatalf("got %d errors, want %d: %v", diags.ErrorsCount(), tt.errs, diags)
			}
			if tt.errs == 0 && got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// restoreTimezoneAfterTest saves the time zone settings and writes them back
// when the test finishes, as destroying netgear_timezone leaves them
// unchanged.
func restoreTimezoneAfterTest(t *testing.T) {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		return // resource.Test skips the test
	}
	testAccPreCheck(t)
	c := testAccClient(t)
	ctx := context.Background()
	orig, err := c.GetTimezone(ctx)
	if err != nil {
		t.Fatalf("saving time zone settings: %v", err)
	}
	t.Cleanup(func() {
		// The rules are only saved while daylight saving is enabled.
		if !orig.DSTEnabled {
			tz := *orig
			tz.DSTEnabled = true
			if err := c.UpdateTimezone(ctx, &tz); err != nil {
				t.Errorf("restoring time zone settings: %v", err)
				return
			}
		}
		if err := c.UpdateTimezone(ctx, orig); err != nil {
			t.Errorf("restoring time zone settings: %v", err)
		}
	})
}

// The acceptance test changes the time zone of the device and restores it
// afterwards.
func TestAccTimezoneResource(t *testing.T) {
	restoreTimezoneAfterTest(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "netgear_timezone" "test" {
  timezone                = "UTC-08:00 Pacific Time"
  daylight_saving_enabled = true
  daylight_saving_start   = { month = 3, week = 2, weekday = "sunday", hour = 2 }
  daylight_saving_end     = { month = 11, week = 1, weekday = "sunday", hour = 2 }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netgear_timezone.test", "id", "timezone"),
					resource.TestCheckResourceAttr("netgear_timezone.test", "timezone", "UTC-08:00 Pacific Time"),
					resource.TestCheckResourceAttr("netgear_timezone.test", "daylight_saving_start.week", "2"),
					resource.TestCheckResourceAttr("netgear_timezone.test", "daylight_saving_end.month", "11"),
				),
			},
			{
				ResourceName:      "netgear_timezone.test",
				ImportState:       true,
				ImportStateId:     "timezone",
				ImportStateVerify: true,
			},
			{
				Config: `
resource "netgear_timezone" "test" {
  timezone                = "UTC+09:00 Japan, Korea"
  daylight_saving_enabled = false
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netgear_timezone.test", "timezone", "UTC+09:00 Japan, Korea"),
					resource.TestCheckResourceAttr("netgear_timezone.test", "daylight_saving_enabled", "false"),
					resource.TestCheckResourceAttr("netgear_timezone.test", "daylight_saving_start.month", "3"),
				),
			},
			{
				Config: `
resource "netgear_timezone" "test" {
  timezone                = "UTC+09:00 Japan, Korea"
  daylight_saving_enabled = false
  daylight_saving_start   = { month = 4, week = 1, weekday = "monday", hour = 1 }
}
`,
				ExpectError: regexp.MustCompile("Attribute cannot be changed"),
			},
		},
	})
}
