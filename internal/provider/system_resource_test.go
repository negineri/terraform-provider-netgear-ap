package provider

import (
	"context"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// restoreSystemNameAfterTest saves the AP name and writes it back when the
// test finishes, as destroying netgear_system leaves it unchanged.
func restoreSystemNameAfterTest(t *testing.T) {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		return // resource.Test skips the test
	}
	testAccPreCheck(t)
	c := testAccClient(t)
	ctx := context.Background()
	orig, err := c.GetSystemName(ctx)
	if err != nil {
		t.Fatalf("saving the AP name: %v", err)
	}
	t.Cleanup(func() {
		if err := c.UpdateSystemName(ctx, orig); err != nil {
			t.Errorf("restoring the AP name %q: %v", orig, err)
		}
	})
}

// The acceptance test changes the AP name and restores it afterwards.
func TestAccSystemResource(t *testing.T) {
	restoreSystemNameAfterTest(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      `resource "netgear_system" "test" { name = "tf_acc" }`,
				ExpectError: regexp.MustCompile("Invalid AP name"),
			},
			{
				Config: `
resource "netgear_system" "test" {
  name = "tf-acc-test"
}

data "netgear_device" "test" {
  depends_on = [netgear_system.test]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("netgear_system.test", "id", "system"),
					resource.TestCheckResourceAttr("netgear_system.test", "name", "tf-acc-test"),
					resource.TestCheckResourceAttr("data.netgear_device.test", "name", "tf-acc-test"),
				),
			},
			{
				ResourceName:      "netgear_system.test",
				ImportState:       true,
				ImportStateId:     "system",
				ImportStateVerify: true,
			},
		},
	})
}
