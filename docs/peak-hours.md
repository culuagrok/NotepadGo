# Peak and off-peak hours

In a Markdown file or untitled note, press **Ctrl+Shift+P** (**Cmd+Shift+P** on macOS) and choose **Insert Peak Hours**. The command turns on live preview and adds this schedule.

```peak-hours
Mon-Fri UTC: 01:00-04:00, 06:00-10:00
Off-peak: 50%
Holidays: CN
```

The peak rate applies from 01:00 to 04:00 and from 06:00 to 10:00 UTC, Monday through Friday. At 04:00 and 10:00 the rate drops to half price. All other hours cost half price too, including entire weekends and Chinese public holidays. A Saturday or Sunday designated as a make-up workday still counts as a weekend.

The badge shows the current rate as a percentage of the peak rate, next to your computer's clock and UTC offset. The bar covers today in your local time. Amber marks peak hours, green marks off-peak hours and the vertical line marks the current time. The next change appears in local time with a countdown. The preview updates every minute without editing the note.

When the schedule's zone differs from your computer's, the card lists the peak hours twice: converted to local time, then as written. For example, a computer set to UTC+7 shows the sample schedule as 08:00–11:00 and 13:00–17:00 local.

## Edit a schedule

Click the preview to edit the block. Move the caret outside it to see the result. **Ctrl+Shift+V** toggles Markdown preview.

- **Mon-Fri UTC** accepts one or more comma-separated time ranges in 24-hour format. Keep them in chronological order with a gap between ranges. Each range starts and ends on the same day in the schedule's zone.
- The zone after **Mon-Fri** sets the time zone the ranges, weekdays and holidays are written in. Use `UTC`, `GMT` or a fixed offset from UTC−12 to UTC+14, such as `UTC+8`, `GMT+7`, `UTC-05:00` or `UTC+5:30`. Abbreviations like `EST` or `CST` are rejected because they are ambiguous. For a price list published in China time, write `Mon-Fri UTC+8: …`.
- **Off-peak** sets the percentage of the peak rate paid outside those ranges. Use a whole number from `0%` to `100%`.
- **Holidays** accepts `CN` for Chinese public holidays or `none` for a weekday schedule without holiday exceptions.

If a field is missing or invalid, the block stays visible as code. Each note can contain several schedules.

## Holiday coverage

The app uses the published Chinese holiday breaks for [2026](https://www.beijing.gov.cn/zhengce/zhengcefagui/202511/t20251104_4258873.html) and [2027](https://english.www.gov.cn/policies/latestreleases/202611/06/content_WS6aed74dcc6d00ca5f9a0e22e.html). Dates are checked in the schedule's zone, so a `UTC+8` schedule follows the holidays as observed in China. The calendar works offline. When a needed year is unavailable, the preview flags the missing calendar and omits the next change.
