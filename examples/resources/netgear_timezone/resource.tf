resource "netgear_timezone" "this" {
  timezone                = "UTC+09:00 Japan, Korea"
  daylight_saving_enabled = false
}

# With daylight saving time:
#
# resource "netgear_timezone" "this" {
#   timezone                = "UTC-08:00 Pacific Time"
#   daylight_saving_enabled = true
#   # 02:00 on the 2nd Sunday of March
#   daylight_saving_start = { month = 3, week = 2, weekday = "sunday", hour = 2 }
#   # 02:00 on the 1st Sunday of November
#   daylight_saving_end = { month = 11, week = 1, weekday = "sunday", hour = 2 }
# }
