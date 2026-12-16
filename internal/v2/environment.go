package v2

import (
	"fmt"
)

var seasonOrder = []string{"spring", "summer", "autumn", "winter"}

var seasonNames = map[string]string{
	"spring": "春", "summer": "夏", "autumn": "秋", "winter": "冬",
}

func seasonName(season string) string {
	if name, ok := seasonNames[season]; ok {
		return name
	}
	return season
}

func crisisName(level int64) string {
	switch level {
	case 0:
		return "正常"
	case 1:
		return "储备紧张"
	case 2:
		return "资源短缺"
	case 3:
		return "严重短缺"
	case 4:
		return "饥荒/缺水危机"
	case 5:
		return "社会失序"
	case 6:
		return "城市衰败"
	default:
		return "城市废弃"
	}
}

func seasonIndex(season string) int {
	for i, s := range seasonOrder {
		if s == season {
			return i
		}
	}
	return 0
}

func seasonAt(rule Rule, tick int64) (season string, seasonDay int64, year int64, yearDay int64) {
	start := configString(rule, "startSeason", "spring")
	length := configInt(rule, "seasonLength", 90)
	if length <= 0 {
		length = 90
	}
	yearLen := configInt(rule, "yearLength", 360)
	if yearLen <= 0 {
		yearLen = length * 4
	}
	dayIdx := tick - 1
	if dayIdx < 0 {
		dayIdx = 0
	}
	idx := (seasonIndex(start) + int(dayIdx/length)) % len(seasonOrder)
	return seasonOrder[idx], dayIdx%length + 1, dayIdx/yearLen + 1, dayIdx
}

func calcRainfall(rule Rule, droughtBP int64, season string) int64 {
	base := configInt(rule, "baseRainfallBp", 10000)
	sens := configInt(rule, "rainDroughtSensitivityBp", 7000)
	rain := mulBP(base, clampInt(10000-droughtBP*sens/10000, 0, 10000))
	seasonRain := configMap(rule, "seasonRainBp")
	if seasonRain != nil {
		rain = mulBP(rain, mapIntValue(seasonRain, season, 10000))
	}
	return clampInt(rain, 0, 20000)
}

func weatherLabel(droughtBP, rainfallBP int64) string {
	switch {
	case droughtBP >= 6000:
		return "旱"
	case rainfallBP < 3500:
		return "干旱"
	case rainfallBP < 6500:
		return "少雨"
	case rainfallBP < 9000:
		return "多云"
	default:
		return "降雨"
	}
}

// initEnvironment 按 DROUGHT_EFFECT 配置生成第 0 日的环境状态。
func initEnvironment(rule Rule) Environment {
	start := configString(rule, "startSeason", "spring")
	drought := clampInt(configInt(rule, "startDroughtBp", 0), 0, 10000)
	rain := calcRainfall(rule, drought, start)
	return Environment{
		DayIndex: 0, Season: start, SeasonDay: 0, DroughtBP: drought, RainfallBP: rain,
		Weather: weatherLabel(drought, rain), LastReportedDroughtBP: drought, UpdatedTick: 0,
	}
}

// updateEnvironment 推进一天的环境：季节、旱情随机游走、降雨。
// 旱情可以形成、持续、加剧、缓解、结束；不存在写死的「每日 -10 粮」。
func updateEnvironment(st *SimState, tick int64) []eventSpec {
	rule, ok := st.Rules["DROUGHT_EFFECT"]
	if !ok || !rule.Enabled {
		return nil
	}
	if st.Env.UpdatedTick >= tick && tick > 0 {
		return nil
	}
	prev := st.Env
	season, seasonDay, year, yearDay := seasonAt(rule, tick)

	rng := dayRand(st.World.Seed, tick, "drought")
	drift := configInt(rule, "droughtDriftBp", 110)
	delta := int64(0)
	if drift > 0 {
		delta = rng.Int63n(2*drift+1) - drift
	}
	mean := configInt(rule, "droughtMeanBp", 4500)
	delta += (mean - prev.DroughtBP) / 40
	next := clampInt(prev.DroughtBP+delta, 0, 10000)
	if next > 7000 && prev.DroughtBP > 0 {
		next = clampInt(next-configInt(rule, "droughtRecoveryBp", 35), 0, 10000)
	}

	rain := calcRainfall(rule, next, season)
	noise := int64(10000) + (rng.Int63n(1601) - 800)
	rain = clampInt(rain*noise/10000, 0, 20000)
	weather := weatherLabel(next, rain)

	out := []eventSpec{}
	payload := map[string]any{
		"droughtBp": next, "rainfallBp": rain, "season": season, "weather": weather,
		"dayIndex": tick, "year": year, "seasonDay": seasonDay, "yearDay": yearDay,
	}
	baseIdx := -1

	if prev.Season != "" && prev.Season != season {
		out = append(out, eventSpec{
			TickNo: tick, Kind: "SeasonChanged", Class: "Canon", CauseIdx: -1,
			Summary: fmt.Sprintf("时令更替：进入%s（第 %d 年）", seasonName(season), year),
			Payload: map[string]any{"season": season, "seasonName": seasonName(season), "year": year, "dayIndex": tick},
		})
	}

	lastReported := prev.LastReportedDroughtBP
	if lastReported < 0 {
		lastReported = prev.DroughtBP
	}
	beganBP := configInt(rule, "droughtBeganBp", 6000)
	endedBP := configInt(rule, "droughtEndedBp", 3000)
	step := configInt(rule, "droughtAlertStepBp", 1200)

	switch {
	case lastReported < beganBP && next >= beganBP:
		out = append(out, eventSpec{
			TickNo: tick, Kind: "DroughtBegan", Class: "Canon", CauseIdx: baseIdx,
			Summary: fmt.Sprintf("旱灾形成：旱情指数 %d%%，降雨指数 %d%%", next/100, rain/100),
			Payload: payload,
		})
		lastReported = next
	case lastReported >= endedBP && next < endedBP:
		out = append(out, eventSpec{
			TickNo: tick, Kind: "DroughtEnded", Class: "Canon", CauseIdx: baseIdx,
			Summary: fmt.Sprintf("旱灾缓解结束：旱情指数降至 %d%%，降雨指数 %d%%", next/100, rain/100),
			Payload: payload,
		})
		lastReported = next
	case absInt64(next-lastReported) >= step && step > 0:
		verb := "缓解"
		if next > lastReported {
			verb = "加剧"
		}
		out = append(out, eventSpec{
			TickNo: tick, Kind: "DroughtChanged", Class: "Canon", CauseIdx: baseIdx,
			Summary: fmt.Sprintf("旱情%s：旱情指数 %d%% → %d%%（降雨指数 %d%%）", verb, lastReported/100, next/100, rain/100),
			Payload: payload,
		})
		lastReported = next
	}

	st.Env = Environment{
		WorldID: st.World.ID, DayIndex: tick, Season: season, SeasonDay: seasonDay,
		DroughtBP: next, RainfallBP: rain, Weather: weather,
		LastReportedDroughtBP: lastReported, UpdatedTick: tick,
	}
	return out
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
